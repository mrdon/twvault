// Package log is a thin structured-logging wrapper around log/slog.
// Logging is off unless Init is called with a path (or TW_LOG is set).
package log

import (
	"context"
	"io"
	"log/slog"
	"os"
)

var logger = slog.New(slog.NewTextHandler(io.Discard, nil))

// Init directs logs to path at the given level. An empty path keeps logging off.
func Init(path string, level slog.Level) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	logger = slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: level}))
	return nil
}

// Enabled reports whether debug logging is on, to guard expensive tracing.
func Enabled() bool { return logger.Enabled(context.Background(), slog.LevelDebug) }

func Debug(msg string, args ...any) { logger.Debug(msg, args...) }
func Info(msg string, args ...any)  { logger.Info(msg, args...) }
func Warn(msg string, args ...any)  { logger.Warn(msg, args...) }
func Error(msg string, args ...any) { logger.Error(msg, args...) }
