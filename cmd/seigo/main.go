package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/config"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/httpapi"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger, os.Args[1:]...); err != nil {
		logger.Error("seigo stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, arguments ...string) error {
	applicationConfig, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if len(arguments) > 0 {
		return runCommand(ctx, logger, applicationConfig, arguments)
	}

	databaseStartedAt := time.Now()
	logger.Info("preparing database")
	store, err := storage.Open(ctx, applicationConfig.DatabaseURL)
	if err != nil {
		return err
	}
	logger.Info("database ready", "database", store.Dialect(), "duration_ms", time.Since(databaseStartedAt).Milliseconds())
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.Error("close database", "error", closeErr)
		}
	}()

	authService := auth.NewService(store, applicationConfig.SessionTTL)
	secretManager, err := secrets.LoadOrCreate(applicationConfig.SecretKeyFile)
	if err != nil {
		return err
	}
	providerRegistry := providers.NewRegistry(&http.Client{Timeout: 30 * time.Second})
	connectionService := connections.NewService(store, providerRegistry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, providerRegistry, logger)
	syncService := syncdomain.NewService(store, inventoryService, connectionService, peopleService, providerRegistry, logger)
	automationService := automation.NewService(store, syncService, connectionService, secretManager, logger)
	if err := automationService.Start(ctx); err != nil {
		return err
	}
	server := &http.Server{
		Addr: applicationConfig.Address,
		Handler: httpapi.NewServer(httpapi.Dependencies{
			Auth: authService, Connections: connectionService, People: peopleService, Inventory: inventoryService,
			Sync: syncService, Automation: automationService, Store: store,
		}, logger, applicationConfig.CookieSecure),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("seigo listening", "address", applicationConfig.Address, "database", store.Dialect())
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func runCommand(ctx context.Context, logger *slog.Logger, applicationConfig config.Config, arguments []string) error {
	if len(arguments) != 2 || arguments[0] != "database" || arguments[1] != "compact" {
		return errors.New("usage: seigo database compact")
	}
	logger.Info("preparing database maintenance")
	store, err := storage.Open(ctx, applicationConfig.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.Error("close database", "error", closeErr)
		}
	}()
	logger.Info("compacting database", "database", store.Dialect())
	result, err := store.Compact(ctx)
	if err != nil {
		return err
	}
	logger.Info("database compaction completed",
		"before_bytes", result.BeforeBytes,
		"after_bytes", result.AfterBytes,
		"freed_bytes", result.FreedBytes,
	)
	return nil
}
