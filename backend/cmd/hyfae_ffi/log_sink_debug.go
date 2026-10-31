//go:build hyfdebug

package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync/atomic"
)

// The verbose sink: this file REPLACES log_sink.go in a `-tags hyfdebug`
// build, and the two never compile together. That is the containment argument,
// not a configuration detail — a shipped build does not contain a verbose sink
// switched off, it contains no verbose sink at all (relays-as-trackers
// ticket 08, decision 11).
//
// What it adds, and the one rule it obeys:
//
//   - With the switch OFF it behaves exactly like the release sink: Warn and
//     Error forwarded with message, level, module and the first "error" attr,
//     nothing else. Turning the tag on changes what is possible, never what is
//     happening.
//   - With the switch ON every record becomes ONE entry carrying its level,
//     message, error text and every attr, marked verbose. Entries below Warn,
//     which the release sink never forwards at all, now reach the reader —
//     that is the point of the switch.
//   - ON is subtractive, never additive: a forwarded record produces only the
//     verbose entry, so while verbose is on, NO "log" event leaves this
//     function. The app mirrors "log" into telemetry; it has no mirror for
//     "verboseLog" (see DiagnosticsStore._onEngineEvent), and that is a
//     different type rather than a filtered list, so the payload builder
//     cannot read one even by accident. "Verbose is on" therefore means "the
//     log path sends nothing", which is a sentence a reviewer can check.
//
// The stderr copy is unchanged: every record still reaches the inner handler,
// so a terminal or browser console sees the same trace the on-screen buffer
// does. Nothing here buffers, retains, or persists — the entries live in the
// app's ring buffer and die with the process.

// verboseLogging is the session switch. Off at boot in every build, including
// this one: InitEngine sets it from the init config on every boot, and the
// config's zero value is off, so being on is always something a human asked
// for in the last-initiated session and nothing else.
var verboseLogging atomic.Bool

// verboseAttrCap bounds how many attrs one forwarded record carries. Far above
// any call site in this tree (the widest is a handful), so it only ever fires on
// an accident, and the entry then says how many attrs it left out.
const verboseAttrCap = 32

type logSinkHandler struct {
	inner slog.Handler
	attrs []slog.Attr
}

func newLogSinkHandler(inner slog.Handler) slog.Handler {
	return logSinkHandler{inner: inner}
}

func (h logSinkHandler) Enabled(ctx context.Context, level slog.Level) bool {
	// The switch opens the door for Debug records, which the inner handler's
	// own level would drop. slog.Logger consultes THIS Enabled and then calls
	// Handle directly, so overriding it is enough to get the record into both
	// copies; the inner handler writes whatever it is handed.
	if verboseLogging.Load() && level >= slog.LevelDebug {
		return true
	}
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
	if verboseLogging.Load() {
		h.emitVerbose(r)
	} else if r.Level >= slog.LevelWarn {
		h.emitLogEvent(r)
	}
	return h.inner.Handle(ctx, r)
}

// emitLogEvent is the release behaviour, duplicated verbatim rather than shared
// so that this file's diff is the whole of what the tag adds. The ceiling it
// enforces is documented on the release file, and a reader auditing a shipped
// build reads that file and finds nothing here in it.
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

// verboseLogPayload is the widened shape. It is a struct with a fixed key set
// — the attrs object is the only open map, and it is open on purpose, which is
// what the type it travels to (VerboseLogEntry, Dart) is allowed to hold and
// what TelemetryEvent is not.
type verboseLogPayload struct {
	Level   string            `json:"level"`
	Message string            `json:"message"`
	Error   string            `json:"error,omitempty"`
	Attrs   map[string]string `json:"attrs,omitempty"`
	// AttrsMore counts the attrs dropped past verboseAttrCap, so a reader sees
	// that the entry was cut rather than that the record had few attrs.
	AttrsMore int `json:"attrsMore,omitempty"`
	// Verbose rides every entry so a consumer that ever sees one out of band
	// still knows what it is holding. The routing itself keys on the event
	// TYPE ("verboseLog", not "log"): an app build that predates this path
	// drops the entry instead of mirroring it into telemetry, which is the
	// direction the mistake has to fall in.
	Verbose bool `json:"verbose"`
}

func (h logSinkHandler) emitVerbose(r slog.Record) {
	attrs, more := h.allAttrs(r)
	payload := verboseLogPayload{
		Level:     levelWord(r.Level),
		Message:   capLogText(r.Message),
		Error:     capLogText(firstErrorAttr(r)),
		Attrs:     attrs,
		AttrsMore: more,
		Verbose:   true,
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return
	}
	evt := EngineEvent{
		Type:      "verboseLog",
		Module:    sinkModule(h.attrs),
		Operation: "log",
		Payload:   payloadJSON,
	}
	evtBytes, err := json.Marshal(evt)
	if err != nil {
		return
	}
	sinkEvent(evtBytes)
}

// allAttrs flattens everything the record and the logger carry: the logger's
// attrs first, the record's after, so a value set at the call site wins the way
// slog's own precedence does. "error" and "module" are left out because they
// already have keys of their own in the payload and the envelope — duplicating
// them would put the same text in a reader's eye twice per line.
//
// Values are capped individually, the same ceiling the message gets: verbose
// entries may contain private data by design, but a call site that logged a
// whole article body must not be able to turn a diagnostics line into an
// unbounded one. The COUNT is capped too (verboseAttrCap), for the same reason
// one step up: the app's ring buffer holds hundreds of these, and a call site
// that logged thirty attrs per event would otherwise size the buffer's memory
// by accident. Dropping silently would be the worse error, so the count of what
// was dropped travels with the entry.
func (h logSinkHandler) allAttrs(r slog.Record) (map[string]string, int) {
	attrs := map[string]string{}
	more := 0
	add := func(a slog.Attr) {
		if a.Key == "error" || a.Key == "module" {
			return
		}
		if _, replaces := attrs[a.Key]; replaces {
			// A later attr with the same key is the record overriding the
			// logger, which is slog's own precedence and must still work at the
			// cap - counting it as dropped would report a cut that did not
			// happen and hide the value that did arrive.
			attrs[a.Key] = capLogText(a.Value.String())
			return
		}
		if len(attrs) >= verboseAttrCap {
			more++
			return
		}
		attrs[a.Key] = capLogText(a.Value.String())
	}
	for _, a := range h.attrs {
		add(a)
	}
	r.Attrs(func(a slog.Attr) bool {
		add(a)
		return true
	})
	if len(attrs) == 0 {
		return nil, more
	}
	return attrs, more
}

func levelWord(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "error"
	case l >= slog.LevelWarn:
		return "warn"
	case l >= slog.LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

// applyVerboseLoggingConfig is this build's half of the switch: it records the
// request and, when the answer is yes, says so on the screen the entries will
// appear on. The announcement is a normal Warn — vetted text, no attrs — so it
// survives into the shared buffer and into telemetry: that verbose was on in a
// session is safe to collect, and a run whose buffer looks thin is then
// explainable from the collector's side.
func applyVerboseLoggingConfig(requested bool) {
	was := verboseLogging.Swap(requested)
	if requested && !was {
		emitSinkLog("engine", map[string]string{
			"level": "warn",
			"message": "verbose logging is ON: every log record now reaches this buffer with all its attrs, " +
				"so it may contain private data — do not share it. No log lines leave the device while this is on.",
		})
	}
}
