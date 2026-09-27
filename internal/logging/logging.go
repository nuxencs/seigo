package logging

import (
	"context"
	"io"

	"github.com/rs/zerolog"
)

type runIDKey struct{}

func WithRunID(ctx context.Context, runID string) context.Context {
	return context.WithValue(ctx, runIDKey{}, runID)
}

// FromContext adds the automation run ID without replacing the component logger.
func FromContext(ctx context.Context, logger zerolog.Logger) zerolog.Logger {
	if runID, ok := ctx.Value(runIDKey{}).(string); ok {
		return logger.With().Str("run_id", runID).Logger()
	}
	return logger
}

// New creates the application logger. Production output stays machine-readable.
func New(output io.Writer, level zerolog.Level) zerolog.Logger {
	return zerolog.New(output).
		Level(level).
		With().
		Timestamp().
		Logger()
}
