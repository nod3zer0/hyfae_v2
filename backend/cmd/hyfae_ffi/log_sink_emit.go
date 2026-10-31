package main

import (
	"encoding/json"
	"log/slog"
	"unicode/utf8"
)

// The ceiling a message or error text reaches the app under. Comfortably
// longer than any real log line, short enough that a leaked fragment cannot
// become a content channel.
const logEventTextCap = 400

// This file holds what BOTH log sinks share — the envelope a line arrives in,
// the cap it is trimmed to, and the "error" attr convention — because
// log_sink.go (release) and log_sink_debug.go (hyfdebug) compile mutually
// exclusively. Anything left in either of those files exists twice, and the
// copies drift the day the envelope or the cap moves.

// emitSinkLog is the one place a composition-root log line becomes an engine
// event: it marshals the payload, wraps it in the envelope the app's
// diagnostics buffer reads, and hands it to the sink.
//
// It lives in an untagged file for a build-tag reason, not a tidiness one.
// log_sink.go (release) and log_sink_debug.go (hyfdebug) compile mutually
// exclusively, and both need to put a vetted line on the reader's screen:
// the release build reports that a verboseLogging config it cannot honour was
// ignored, the debug build announces that verbose is ON. Putting the marshal in
// either file would mean the other one re-implements it, and the day the
// envelope changes shape the two copies would drift apart silently — which is
// worse than duplication looks, because the release copy is the one shipped.
//
// Both errors are swallowed on purpose: a log line that cannot be encoded must
// not become a failure in the code that was logging, and the condition that
// triggers either (no sink registered yet, an unencodable map of strings) has
// nowhere useful to report to.
func emitSinkLog(module string, payload map[string]string) {
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return
	}
	evt := EngineEvent{
		Type:      "log",
		Module:    module,
		Operation: "log",
		Payload:   payloadJSON,
	}
	evtBytes, err := json.Marshal(evt)
	if err != nil {
		return
	}
	sinkEvent(evtBytes)
}

// sinkModule reads the module tag off a logger's accumulated attrs — the
// "module" attr engine.WithLogger's per-module loggers carry
// (pkg/v3/engine/engine.go tags every ctx.Log with it). Last write wins, as
// slog's own attr precedence does.
func sinkModule(attrs []slog.Attr) string {
	module := ""
	for _, a := range attrs {
		if a.Key == "module" {
			module = a.Value.String()
		}
	}
	return module
}

// firstErrorAttr takes the text of the first record-level attr named "error".
// The attrs convention across the modules is "error" for the Go error; anything
// else is unvetted and stays on stderr only in the release build. The verbose
// build reads it the same way — the two sinks differ on what ELSE they forward,
// never on what this line's error text is.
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

// capLogText trims in runes, not bytes: a log line that lands mid-emoji or
// mid-UTF8-sequence would otherwise reach the reader as replacement
// characters, and the cap's whole purpose is readability.
func capLogText(s string) string {
	if utf8.RuneCountInString(s) <= logEventTextCap {
		return s
	}
	runes := []rune(s)
	return string(runes[:logEventTextCap])
}
