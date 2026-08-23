package logging

import (
	"io"

	"github.com/rs/zerolog"
)

// New creates the application logger. Production output stays machine-readable.
func New(output io.Writer, level zerolog.Level) zerolog.Logger {
	return zerolog.New(output).
		Level(level).
		With().
		Timestamp().
		Logger()
}
