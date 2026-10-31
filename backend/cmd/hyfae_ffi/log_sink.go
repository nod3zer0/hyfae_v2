//go:build !hyfdebug

package main

import (
	"context"
	"log/slog"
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
//
// This file is the RELEASE sink, and the ceiling above is its whole subject:
// there is no verbosity flag in it, no branch that could widen what it
// forwards, and no code in it that a shipped build has to audit. The widened
// behaviour lives in log_sink_debug.go behind `//go:build hyfdebug`, which
// replaces this file wholesale in a tagged build — so "shipped builds cannot
// be verbose" is a fact about which file the compiler picked, not about a
// default value someone might flip. relays-as-trackers ticket 08, decision 11.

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
	emitSinkLog(sinkModule(h.attrs), payload)
}

// applyVerboseLoggingConfig is the release build's answer to a host that asked
// for verbose logging: it cannot comply, and it says so on the reader's screen
// rather than booting quietly.
//
// "Reported and ignored" is the required posture (ticket 08's release-posture
// test): a config field that silently did nothing would later be read as
// "verbose was on during that run", and every absent line in the buffer would
// be evidence for a claim this build never made. The warning rides the same
// channel it is describing, so a reader who has no idea how the switch works
// still sees it in Settings → Diagnostics.
//
// There is nothing else here — no switch to flip, no verbosity to hold — and
// that is the point: with hyfdebug absent no code path in this package can
// raise a record's verbosity, because no code in this package reads the
// request.
func applyVerboseLoggingConfig(requested bool) {
	if !requested {
		return
	}
	emitSinkLog("engine", map[string]string{
		"level": "warn",
		"message": "verboseLogging requested but this build cannot verbose — it ships the vetted log sink only; " +
			"the switch was ignored and nothing extra is being recorded",
	})
}
