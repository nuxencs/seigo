package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/config"
	"github.com/nuxencs/seigo/internal/storage"
	"github.com/rs/zerolog"
	"golang.org/x/term"
)

func recoverAuthentication(ctx context.Context, logger zerolog.Logger, configuration config.Config) error {
	password, err := recoveryPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	store, err := storage.Open(ctx, configuration.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()
	operator, err := store.RecoverAdministrator(ctx, hash, configuration.AuthEnvironment == nil)
	if err != nil {
		return err
	}
	logger.Info().Str("username", operator.Username).Msg("administrator password reset; all sessions revoked")
	if configuration.AuthEnvironment != nil {
		logger.Info().Msg("set SEIGO_PASSWORD_LOGIN_ENABLED=true before restarting seigo")
	}
	return nil
}

func recoveryPassword() (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		reader := bufio.NewReader(io.LimitReader(os.Stdin, 4097))
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if len(line) > 4096 {
			return "", errors.New("password input is too long")
		}
		return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
	}
	_, _ = fmt.Fprint(os.Stderr, "Run recovery while seigo is stopped.\nNew administrator password: ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	_, _ = fmt.Fprint(os.Stderr, "Confirm password: ")
	confirmation, err := term.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(password) != string(confirmation) {
		return "", errors.New("passwords do not match")
	}
	return string(password), nil
}
