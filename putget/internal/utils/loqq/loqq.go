// Package loqq provides MLLQ project logger. It is a wrapper around slog.
package loqq

import (
	"log/slog"
	"os"
	"strings"
	"time"
)

var logger *slog.Logger

// Config is loqq config.
type Config struct {
	Level     string            `json:"level"`
	Format    string            `json:"format"`
	Output    string            `json:"output"`
	TSFormat  string            `default:"2006-01-02T15:04:05" json:"date_format"`
	ExtraOpts map[string]string `json:"extra_opts"`
	TZ        string            `default:"UTC" json:"date_tz"`
}

func init() {
	logger = slog.New(
		slog.NewTextHandler(
			os.Stderr,
			&slog.HandlerOptions{Level: slog.LevelInfo}))
}

// Configure sets up the logger.
func Configure(cfg *Config) {
	if cfg == nil {
		return
	}

	var handler slog.Handler
	var output *os.File

	if cfg.Output == "" || cfg.Output == "-" {
		output = os.Stderr
	} else {
		f, err := os.OpenFile(cfg.Output, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			output = os.Stderr
			logger.Warn("Failed to log to file, using stderr", "file", cfg.Output, "error", err)
		} else {
			output = f
		}
	}

	options := buildSlogHandlerOptions(cfg)

	switch cfg.Format {
	case "simple":
		prxAttrs := make([]string, 0)
		if cfg.ExtraOpts != nil {
			if val, ok := cfg.ExtraOpts["prefix_attrs"]; ok && val != "" {
				prxAttrs = strings.Split(val, ",")
			}
		}
		handler = NewSimpleHandler(output, options.Level.Level(), cfg.TSFormat, &prxAttrs)
	case "json":
		handler = slog.NewJSONHandler(output, options)
	default:
		handler = slog.NewTextHandler(output, options)
	}
	logger = slog.New(handler)

}

func buildSlogHandlerOptions(cfg *Config) *slog.HandlerOptions {

	var level slog.Level
	var err error

	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	var timeTZ *time.Location
	switch cfg.TZ {
	case "utc", "":
		timeTZ = time.UTC
	default:
		timeTZ, err = time.LoadLocation(cfg.TZ)
		if err != nil {
			timeTZ = time.UTC
		}
	}

	return &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.LevelKey:
				return slog.Attr{
					Key:   a.Key,
					Value: slog.StringValue(a.Value.String()),
				}
			case slog.TimeKey:
				return slog.Attr{
					Key:   a.Key,
					Value: slog.StringValue(a.Value.Time().In(timeTZ).Format(cfg.TSFormat)),
				}
			default:
				return a
			}
		},
	}
}

// Info logs info message (slog wrapper).
func Info(msg string, args ...any) {
	logger.Info(msg, args...)
}

// Debug logs debug message (slog wrapper).
func Debug(msg string, args ...any) {
	logger.Debug(msg, args...)
}

// Warn logs warning message (slog wrapper).
func Warn(msg string, args ...any) {
	logger.Warn(msg, args...)
}

// Error logs error message (slog wrapper).
func Error(msg string, args ...any) {
	logger.Error(msg, args...)
}

// DebugInfo logs debug or info message (slog wrapper).
func DebugInfo(cond bool, msg string, args ...any) {
	if cond {
		logger.Info(msg, args...)
	} else {
		logger.Debug(msg, args...)
	}
}

// NL replaces newlines in a string with <NL>.
func NL(msg string) string {
	return strings.ReplaceAll(strings.ReplaceAll(msg, "\r", ""), "\n", "<NL>")
}
