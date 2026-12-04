package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

// Logger wraps slog.Logger for structured logging across the codebase.
type Logger struct {
	*slog.Logger
}

// New creates a structured logger writing to out.
// level is one of: debug, info, warn, error (default: info).
// format is one of: text, json (default: text).
func New(out io.Writer, level, format string) (*Logger, error) {
	lvl := slog.LevelInfo
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	case "info":
		lvl = slog.LevelInfo
	default:
		return nil, fmt.Errorf("unknown log level: %q", level)
	}

	var handler slog.Handler
	opts := &slog.HandlerOptions{Level: lvl}
	switch strings.ToLower(format) {
	case "json":
		handler = slog.NewJSONHandler(out, opts)
	case "text", "":
		handler = slog.NewTextHandler(out, opts)
	default:
		return nil, fmt.Errorf("unknown log format: %q", format)
	}

	return &Logger{slog.New(handler)}, nil
}

// Default returns a logger writing to stderr in text format at info level.
func Default() *Logger {
	l, err := New(os.Stderr, "info", "text")
	if err != nil {
		panic(err)
	}
	return l
}

// With returns a child logger with the given attributes.
func (l *Logger) With(attrs ...any) *Logger {
	return &Logger{l.Logger.With(attrs...)}
}
