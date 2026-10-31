package main

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// This file is UNTAGGED on purpose: it is the contract the release sink and
// the hyfdebug sink share, so it compiles into both and runs twice — once per
// build. That is a stronger release-posture claim than a tagged file could
// make: with the verbose switch off, the tagged build passes the release
// build's own tests, including "an Info record never reaches the buffer" and
// "attrs other than error are dropped". The verbose build's extra behaviour is
// log_sink_debug_test.go's business; the ignored-and-reported request of a
// release build is log_sink_release_test.go's.

// captureLogEvents installs a recording eventSink for the span of one test,
// the pattern push_test.go established for "notification" events. It returns
// a pointer because the sink's append lands after this function returns —
// a returned slice header would be the pre-append snapshot.
func captureLogEvents(t *testing.T) *[][]byte {
	t.Helper()
	captured := &[][]byte{}
	eventSink = func(b []byte) { *captured = append(*captured, b) }
	t.Cleanup(func() { eventSink = nil })
	return captured
}

// verboseOff pins the switch to off for one test. In the release build the call
// compiles to a check that always answers "cannot"; in the tagged build it
// guarantees the shared-contract tests see the behaviour they name, whatever a
// sibling test left switched on.
func verboseOff(t *testing.T) {
	t.Helper()
	applyVerboseLoggingConfig(false)
	t.Cleanup(func() { applyVerboseLoggingConfig(false) })
}

type logEventPayload struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	Error   string `json:"error"`
}

func onlyLogEvent(t *testing.T, captured [][]byte) (EngineEvent, logEventPayload) {
	t.Helper()
	if len(captured) != 1 {
		t.Fatalf("want exactly one event, got %d", len(captured))
	}
	var evt EngineEvent
	if err := json.Unmarshal(captured[0], &evt); err != nil {
		t.Fatalf("event does not unmarshal: %v", err)
	}
	var payload logEventPayload
	if err := json.Unmarshal(evt.Payload, &payload); err != nil {
		t.Fatalf("payload does not unmarshal: %v", err)
	}
	return evt, payload
}

func discardSinkLogger() *slog.Logger {
	return slog.New(newLogSinkHandler(slog.NewTextHandler(io.Discard, nil)))
}

func TestLogSinkForwardsWarnAndError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		log       func(l *slog.Logger)
		wantLevel string
	}{
		{"warn", func(l *slog.Logger) { l.Warn("relay dial failed") }, "warn"},
		{"error", func(l *slog.Logger) { l.Error("store write failed") }, "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verboseOff(t)
			captured := captureLogEvents(t)
			log := discardSinkLogger().With("module", "relay")
			tc.log(log)

			evt, payload := onlyLogEvent(t, *captured)
			if evt.Type != "log" {
				t.Fatalf("event type = %q, want log", evt.Type)
			}
			if evt.Module != "relay" {
				t.Fatalf("module = %q, want relay", evt.Module)
			}
			if evt.Operation != "log" {
				t.Fatalf("operation = %q, want log", evt.Operation)
			}
			if payload.Level != tc.wantLevel {
				t.Fatalf("level = %q, want %q", payload.Level, tc.wantLevel)
			}
			if !strings.Contains(payload.Message, "failed") {
				t.Fatalf("message %q lost the record text", payload.Message)
			}
		})
	}
}

func TestLogSinkCarriesTheErrorAttrOnly(t *testing.T) {
	verboseOff(t)
	captured := captureLogEvents(t)
	// "body" stands in for the unvetted attr a future call site will add;
	// the veto on attrs is what keeps a log line from becoming a content leak.
	log := discardSinkLogger().With("module", "post")
	log.Error("ingest refused",
		"error", errors.New("signature mismatch"),
		"body", "PRIVATE CONTENT",
		"author", "npub1example",
	)

	_, payload := onlyLogEvent(t, *captured)
	if payload.Error != "signature mismatch" {
		t.Fatalf("error attr = %q, want the Go error text", payload.Error)
	}
	raw := string((*captured)[0])
	for _, leaked := range []string{"PRIVATE CONTENT", "npub1example"} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("unvetted attr %q reached the wire event: %s", leaked, raw)
		}
	}
}

func TestLogSinkDropsInfo(t *testing.T) {
	captured := captureLogEvents(t)
	discardSinkLogger().With("module", "post").Info("sync complete")
	if len(*captured) != 0 {
		t.Fatalf("info records reached the sink: %s", (*captured)[0])
	}
}

func TestLogSinkCapsLongText(t *testing.T) {
	captured := captureLogEvents(t)
	long := strings.Repeat("x", logEventTextCap*3)
	discardSinkLogger().Error(long, "error", errors.New(long))

	_, payload := onlyLogEvent(t, *captured)
	if len(payload.Message) != len([]rune(payload.Message)) || len(payload.Message) != logEventTextCap {
		t.Fatalf("message not capped at %d (got %d bytes)", logEventTextCap, len(payload.Message))
	}
	if len(payload.Error) != logEventTextCap {
		t.Fatalf("error attr not capped (got %d bytes)", len(payload.Error))
	}
}

func TestLogSinkToleratesNoModuleTagAndNilSink(t *testing.T) {
	eventSink = nil
	t.Cleanup(func() { eventSink = nil })
	// Untagged logger with nowhere to send must neither panic nor keep the
	// stderr copy from being written.
	discardSinkLogger().Warn("nothing is listening")
}
