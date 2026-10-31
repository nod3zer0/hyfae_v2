//go:build !hyfdebug

package main

import (
	"strings"
	"testing"
)

// The release-posture test relays-as-trackers ticket 08 asks for: a host that
// sends verboseLogging: true to a build with no verbose sink must be told, not
// silently answered with the narrow sink.
//
// Both halves matter. "Ignored" alone would let a run whose buffer looks thin
// be read later as "verbose was on, and nothing was logged anyway" — a claim
// about a switch this build never had. "Reported" alone would be a warning next
// to a sink that then quietly widened. So the test asserts the report exists,
// and that no verbosity followed it, in one pass.
func TestReleaseBuildReportsAndIgnoresAVerboseRequest(t *testing.T) {
	captured := captureLogEvents(t)
	applyVerboseLoggingConfig(true)

	evt, payload := onlyLogEvent(t, *captured)
	if evt.Type != "log" {
		t.Fatalf("event type = %q, want the normal log channel the screen already reads", evt.Type)
	}
	if payload.Level != "warn" {
		t.Fatalf("level = %q, want warn — a reader must not have to open the buffer to notice this", payload.Level)
	}
	for _, want := range []string{"verboseLogging", "ignored"} {
		if !strings.Contains(payload.Message, want) {
			t.Fatalf("report %q does not name %q", payload.Message, want)
		}
	}

	// The request changed nothing: an Info record with a payload-shaped attr is
	// still invisible, which is the whole claim of the release sink.
	discardSinkLogger().With("module", "post").Info("sync complete", "body", "PRIVATE CONTENT")
	if len(*captured) != 1 {
		t.Fatalf("the ignored request still raised verbosity: %s", (*captured)[1])
	}
}
