package loqq

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

// SimpleHandler is a slog handler for semi-structured format.
type SimpleHandler struct {
	out         io.Writer
	level       slog.Level
	timeFormat  string
	prefixAttrs map[string]int
	mu          sync.Mutex
}

// NewSimpleHandler creates a new SimpleHandler.
func NewSimpleHandler(
	out io.Writer,
	level slog.Level,
	timeFormat string,
	prefixAttrs *[]string,
) *SimpleHandler {

	sh := SimpleHandler{
		out:        out,
		level:      level,
		timeFormat: timeFormat,
	}

	if prefixAttrs != nil && len(*prefixAttrs) > 0 {
		sh.prefixAttrs = make(map[string]int, len(*prefixAttrs))
		for i, key := range *prefixAttrs {
			sh.prefixAttrs[key] = i
		}
	} else {
		sh.prefixAttrs = make(map[string]int)
	}

	return &sh
}

// Enabled checks if the log level is enabled.
func (h *SimpleHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

// WithAttrs returns handler (ignored).
func (h *SimpleHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }

// WithGroup returns handler (ignored).
func (h *SimpleHandler) WithGroup(_ string) slog.Handler { return h }

// Handle formats and writes the log record.
func (h *SimpleHandler) Handle(_ context.Context, r slog.Record) error {

	var buf bytes.Buffer

	prxAttrs := make([]string, len(h.prefixAttrs))
	sfxAttrs := make([]slog.Attr, 0)

	r.Attrs(func(a slog.Attr) bool {
		if pxPlace, ok := h.prefixAttrs[a.Key]; ok {
			prxAttrs[pxPlace] = a.Value.String()
		} else {
			sfxAttrs = append(sfxAttrs, a)
		}
		return true
	})

	var bufPrefix bytes.Buffer
	prefixed := false
	for i, val := range prxAttrs {
		if i > 0 {
			bufPrefix.WriteByte(':')
		}
		if val != "" {
			fmt.Fprintf(&bufPrefix, "%v", val)
			prefixed = true
		}
	}

	if prefixed {
		fmt.Fprintf(
			&buf, "%s %s [%s] %s",
			r.Time.Format(h.timeFormat), r.Level, &bufPrefix, r.Message,
		)
	} else {
		fmt.Fprintf(
			&buf, "%s %s %s",
			r.Time.Format(h.timeFormat), r.Level, r.Message,
		)
	}
	if len(sfxAttrs) > 0 {
		if prefixed {
			fmt.Fprintf(&buf, " |")
		}
		for _, attr := range sfxAttrs {
			fmt.Fprintf(&buf, " %s=%v", attr.Key, attr.Value)
		}
	}
	buf.WriteByte('\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.out.Write(buf.Bytes())
	return err
}
