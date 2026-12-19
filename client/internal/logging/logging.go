// Package logging — strukturali JSON log (log/slog) + fayl rotatsiyasi (lumberjack).
//
// Rotatsiya: har fayl max 10 MB, 5 ta zaxira (siqilgan), 30 kundan eskisi o'chadi.
// Bitta komponent ~ 10 MB + 5 x ~1-2 MB (gzip) => uchala komponent birga < 100 MB.
//
// ERROR va undan yuqori yozuvlar qo'shimcha ravishda Forward funksiyasiga
// beriladi — collector ularni lokal buferga qo'yib serverga yuboradi.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

type Options struct {
	Dir      string         // log papkasi; bo'sh bo'lsa faqat stderr
	FileName string         // masalan "collector.log"
	Level    *slog.LevelVar // dinamik o'zgartirish mumkin (masofaviy config)
	Stderr   bool           // konsolga ham chiqarish (debug rejim)
	Forward  func(r Record) // ERROR loglarni serverga yuborish uchun (ixtiyoriy)
}

// Record — serverga yuboriladigan log yozuvi.
type Record struct {
	Level   string         `json:"level"`
	Message string         `json:"msg"`
	Attrs   map[string]any `json:"attrs,omitempty"`
}

// New logger va yopish uchun io.Closer qaytaradi.
func New(opts Options) (*slog.Logger, io.Closer) {
	var writers []io.Writer
	var closer io.Closer = nopCloser{}

	if opts.Dir != "" {
		if err := os.MkdirAll(opts.Dir, 0o750); err == nil {
			lj := &lumberjack.Logger{
				Filename:   filepath.Join(opts.Dir, opts.FileName),
				MaxSize:    10, // MB
				MaxBackups: 5,
				MaxAge:     30, // kun
				Compress:   true,
			}
			writers = append(writers, lj)
			closer = lj
		}
	}
	if opts.Stderr || len(writers) == 0 {
		writers = append(writers, os.Stderr)
	}

	level := opts.Level
	if level == nil {
		level = new(slog.LevelVar)
	}
	var h slog.Handler = slog.NewJSONHandler(io.MultiWriter(writers...), &slog.HandlerOptions{Level: level})
	if opts.Forward != nil {
		h = &forwardHandler{Handler: h, forward: opts.Forward}
	}
	return slog.New(h), closer
}

// ParseLevel "debug|info|warn|error" -> slog.Level (noma'lum -> info).
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// forwardHandler — oddiy handler'ni o'rab, ERROR yozuvlarini Forward'ga ham beradi.
type forwardHandler struct {
	slog.Handler
	forward func(Record)
	attrs   []slog.Attr
}

func (h *forwardHandler) Handle(ctx context.Context, r slog.Record) error {
	err := h.Handler.Handle(ctx, r)
	if r.Level >= slog.LevelError {
		attrs := make(map[string]any, r.NumAttrs()+len(h.attrs))
		for _, a := range h.attrs {
			attrs[a.Key] = a.Value.Resolve().Any()
		}
		r.Attrs(func(a slog.Attr) bool {
			v := a.Value.Resolve().Any()
			if e, ok := v.(error); ok {
				v = e.Error() // error JSON'da {} bo'lib qolmasin
			}
			attrs[a.Key] = v
			return true
		})
		h.forward(Record{Level: r.Level.String(), Message: r.Message, Attrs: attrs})
	}
	return err
}

func (h *forwardHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &forwardHandler{Handler: h.Handler.WithAttrs(attrs), forward: h.forward, attrs: append(cloneAttrs(h.attrs), attrs...)}
}

func (h *forwardHandler) WithGroup(name string) slog.Handler {
	return &forwardHandler{Handler: h.Handler.WithGroup(name), forward: h.forward, attrs: h.attrs}
}

func cloneAttrs(a []slog.Attr) []slog.Attr { return append([]slog.Attr(nil), a...) }

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
