package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"unicode/utf8"
)

// The engine-side half of user-testing ticket 07 ("nothing fails invisibly").
//
// Modules write warnings and errors through ctx.Log, a slog logger tagged
// with the module id, and on every tier that output goes where the reader
// cannot see it: a terminal nobody runs on desktop, a console nobody opens
// in the browser, logcat on Android. InitEngine hands the engine a logger
// whose records go to BOTH places: stderr through the default handler,
// unchanged, and — for Warn and Error — sinkEvent as a "log" event, the
// same wire notifications use, which is how the app's diagnostics buffer
// learns about them. Info stays stderr-only: the app asks for failures,
// not a trace.
//
// The sink rides engine.WithLogger, not slog.SetDefault, for one measured
// reason: SetDefault makes the stdlib log package write THROUGH the new
// handler, this codebase also calls log.Printf directly, and the wrapped
// default handler writes back through the stdlib log's own mutex —
// handler-in-log-in-handler deadlocks on entry (engine_init_failure_test's
// initFailed path hung the suite for exactly this). Direct log.Printf
// callers therefore keep their stderr-only status; initFailed is already
// reported through hy_last_error_json, so nothing the reader needs hides
// behind that choice.
//
// What a log event may carry is decided here, for the same reason
// redactedConfigJSON exists: the record's message, its level, the module it
// was tagged with, and the first "error" attr's text. Every OTHER attr stays
// on the stderr copy only. Messages and error texts come from call sites
// this codebase reviews; attrs are where a future call site would put the
// unreviewed thing (a post id is public, a note body is not), so attrs do
// not get a pass. log_sink_test.go walks that line.

// The ceiling a message or error text reaches the app under. Comfortably
// longer than any real log line, short enough that a leaked fragment cannot
// become a content channel.
const logEventTextCap = 400

type logSinkHandler struct {
	inner slog.Handler
	attrs []slog.Attr
}

func newLogSinkHandler(inner slog.Handler) slog.Handler {
	return logSinkHandler{inner: inner}
}

func (h logSinkHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h logSinkHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logSinkHandler{inner: h.inner.WithAttrs(attrs), attrs: append(h.attrs, attrs...)}
}

func (h logSinkHandler) WithGroup(name string) slog.Handler {
	// The module tag is a plain attr on this codebase's loggers, never a
	// group; grouping the inner handler remains correct for the stderr copy.
	return logSinkHandler{inner: h.inner.WithGroup(name), attrs: h.attrs}
}

func (h logSinkHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn {
		h.emitLogEvent(r)
	}
	return h.inner.Handle(ctx, r)
}

func (h logSinkHandler) emitLogEvent(r slog.Record) {
	level := "warn"
	if r.Level >= slog.LevelError {
		level = "error"
	}
	payload := map[string]string{
		"level":   level,
		"message": capLogText(r.Message),
	}
	if errText := firstErrorAttr(r); errText != "" {
		payload["error"] = capLogText(errText)
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return
	}
	module := ""
	for _, a := range h.attrs {
		if a.Key == "module" {
			module = a.Value.String()
		}
	}
	evt := EngineEvent{
		Type:      "log",
		Module:    module,
		Operation: "log",
		Payload:   json.RawMessage(payloadJSON),
	}
	evtBytes, err := json.Marshal(evt)
	if err != nil {
		return
	}
	sinkEvent(evtBytes)
}

// firstErrorAttr takes the text of the first record-level attr named
// "error". The attrs convention across the modules is "error" for the Go
// error; anything else is unvetted and stays on stderr only.
func firstErrorAttr(r slog.Record) string {
	found := ""
	r.Attrs(func(a slog.Attr) bool {
		if found == "" && a.Key == "error" {
			found = a.Value.String()
		}
		return found == ""
	})
	return found
}

func capLogText(s string) string {
	if utf8.RuneCountInString(s) <= logEventTextCap {
		return s
	}
	runes := []rune(s)
	return string(runes[:logEventTextCap])
}
