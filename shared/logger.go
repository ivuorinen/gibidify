// Package shared provides logging utilities for gibidify.
package shared

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
)

// LogLevel represents available log levels.
type LogLevel string

// logLevels maps every accepted level name, including the "warning" alias, to
// its slog level. It is the single list ValidateLogLevel and SetLevel read.
var logLevels = map[LogLevel]slog.Level{
	LogLevelDebug:        slog.LevelDebug,
	LogLevelInfo:         slog.LevelInfo,
	LogLevelWarn:         slog.LevelWarn,
	LogLevelWarningAlias: slog.LevelWarn,
	LogLevelError:        slog.LevelError,
}

// swappableWriter is an io.Writer whose destination can be changed at runtime.
// The default slog handler binds to its writer at construction, so all derived
// loggers share this indirection to make SetOutput affect them uniformly.
type swappableWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *swappableWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.w.Write(p)
}

func (s *swappableWriter) set(w io.Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.w = w
}

func (s *swappableWriter) get() io.Writer {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.w
}

// Logger is gibidify's printf-style logger on top of the standard log/slog.
// out and level are shared across WithFields-derived instances so SetOutput and
// SetLevel affect the whole logger tree.
type Logger struct {
	logger *slog.Logger
	out    *swappableWriter
	level  *slog.LevelVar
}

var (
	instance *Logger
	once     sync.Once
)

// GetLogger returns the singleton logger instance.
// Default level is WARNING to reduce noise in CLI output.
func GetLogger() *Logger {
	once.Do(
		func() {
			out := &swappableWriter{w: os.Stderr}
			level := &slog.LevelVar{}
			level.Set(slog.LevelWarn) // Default to WARNING level

			handler := slog.NewTextHandler(out, &slog.HandlerOptions{
				Level: level,
				ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
					switch a.Key {
					case slog.TimeKey:
						// Drop the timestamp for concise CLI output.
						return slog.Attr{}
					case slog.LevelKey:
						// Lowercase the level (level=error) to match the prior format.
						return slog.String(slog.LevelKey, strings.ToLower(a.Value.String()))
					default:
						return a
					}
				},
			})

			instance = &Logger{
				logger: slog.New(handler),
				out:    out,
				level:  level,
			}
		},
	)

	return instance
}

// logf emits a printf-formatted message at the given level.
func (l *Logger) logf(level slog.Level, format string, args ...any) {
	if !l.logger.Enabled(context.Background(), level) {
		return
	}
	l.logger.Log(context.Background(), level, fmt.Sprintf(format, args...))
}

// Debugf logs a formatted debug message.
func (l *Logger) Debugf(format string, args ...any) { l.logf(slog.LevelDebug, format, args...) }

// Infof logs a formatted info message.
func (l *Logger) Infof(format string, args ...any) { l.logf(slog.LevelInfo, format, args...) }

// Warnf logs a formatted warning message.
func (l *Logger) Warnf(format string, args ...any) { l.logf(slog.LevelWarn, format, args...) }

// Errorf logs a formatted error message.
func (l *Logger) Errorf(format string, args ...any) { l.logf(slog.LevelError, format, args...) }

// WithFields adds structured fields to log entries.
func (l *Logger) WithFields(fields map[string]any) *Logger {
	attrs := make([]any, 0, len(fields)*2)
	for k, v := range fields {
		attrs = append(attrs, k, v)
	}

	return &Logger{
		logger: l.logger.With(attrs...),
		out:    l.out,
		level:  l.level,
	}
}

// SetLevel sets the logging level for the whole logger tree. A name
// ValidateLogLevel rejects falls back to warn, the default level, so the
// --log-level value needs no separate parsing step.
func (l *Logger) SetLevel(level LogLevel) {
	lv, ok := logLevels[level]
	if !ok {
		lv = slog.LevelWarn
	}
	l.level.Set(lv)
}

// SetOutput sets the output destination for the whole logger tree.
func (l *Logger) SetOutput(output io.Writer) {
	l.out.set(output)
}

// Output returns the output destination of the whole logger tree, so a caller
// that redirects it can put it back.
func (l *Logger) Output() io.Writer {
	return l.out.get()
}

// ValidateLogLevel reports whether level is an accepted level name. Names are
// case-sensitive.
func ValidateLogLevel(level string) bool {
	_, ok := logLevels[LogLevel(level)]

	return ok
}
