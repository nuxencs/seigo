package main

import (
	"context"
	"errors"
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
	"github.com/nuxencs/seigo/internal/logging"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

func main() {
	logger := logging.New(os.Stdout, zerolog.InfoLevel)
	applicationConfig, err := config.Load()
	if err != nil {
		logger.Error().Err(err).Msg("load configuration")
		os.Exit(1)
	}
	logger = logger.Level(applicationConfig.LogLevel)
	logBuild(logger)
	if err := run(logger, applicationConfig, os.Args[1:]...); err != nil {
		logger.Error().Err(err).Msg("seigo stopped")
		os.Exit(1)
	}
	logger.Info().Msg("seigo stopped")
}

func run(logger zerolog.Logger, applicationConfig config.Config, arguments ...string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if len(arguments) > 0 {
		return runCommand(ctx, logger, applicationConfig, arguments)
	}

	databaseStartedAt := time.Now()
	logger.Info().Msg("preparing database")
	store, err := storage.Open(ctx, applicationConfig.DatabaseURL)
	if err != nil {
		return err
	}
	logger.Info().
		Str("database", string(store.Dialect())).
		Int64("duration_ms", time.Since(databaseStartedAt).Milliseconds()).
		Msg("database ready")
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.Error().Err(closeErr).Msg("close database")
		}
	}()

	authService := auth.NewService(store, applicationConfig.SessionTTL)
	secretManager, err := secrets.LoadOrCreate(applicationConfig.SecretKeyFile)
	if err != nil {
		return err
	}
	if err := authService.Configure(ctx, secretManager, applicationConfig.AuthEnvironment); err != nil {
		return err
	}
	providerClient := providers.NewHTTPClient()
	defer providerClient.CloseIdleConnections()
	providerRegistry := providers.NewRegistry(providerClient)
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
		logger.Info().Str("address", applicationConfig.Address).Str("database", string(store.Dialect())).Msg("seigo listening")
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		logger.Info().Msg("shutting down")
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

func runCommand(ctx context.Context, logger zerolog.Logger, applicationConfig config.Config, arguments []string) error {
	if len(arguments) == 2 && arguments[0] == "auth" && arguments[1] == "recover" {
		return recoverAuthentication(ctx, logger, applicationConfig)
	}
	if len(arguments) != 2 || arguments[0] != "database" || arguments[1] != "compact" {
		return errors.New("usage: seigo database compact | seigo auth recover")
	}
	logger.Info().Msg("preparing database maintenance")
	store, err := storage.Open(ctx, applicationConfig.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.Error().Err(closeErr).Msg("close database")
		}
	}()
	logger.Info().Str("database", string(store.Dialect())).Msg("compacting database")
	result, err := store.Compact(ctx)
	if err != nil {
		return err
	}
	logger.Info().
		Int64("before_bytes", result.BeforeBytes).
		Int64("after_bytes", result.AfterBytes).
		Int64("freed_bytes", result.FreedBytes).
		Msg("database compaction completed")
	return nil
}
