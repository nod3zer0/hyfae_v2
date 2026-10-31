//go:build hyfdebug

package main

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
)

// The verbose sink's own behaviour. The shared contract — what happens while
// the switch is off — is proven by the untagged log_sink_test.go, which this
// build also compiles and passes; everything below is about what the tag adds.

// decodedVerbose reads the entry back off the wire rather than reusing the
// producer's struct: the assertion is about what a reader — the Dart store —
// actually sees, and decoding into the emitting type would let a renamed json
// tag pass while the wire shape broke.
type decodedVerbose struct {
	Level     string            `json:"level"`
	Message   string            `json:"message"`
	Error     string            `json:"error"`
	Attrs     map[string]string `json:"attrs"`
	AttrsMore int               `json:"attrsMore"`
	Verbose   bool              `json:"verbose"`
}

// verboseOn turns the switch on for one test and off afterwards. The switch is
// process-wide state, so leaving it on would hand the next test a buffer the
// release build could never have produced — and the untagged contract tests
// would fail for the wrong reason.
func verboseOn(t *testing.T) {
	t.Helper()
	applyVerboseLoggingConfig(true)
	t.Cleanup(func() { applyVerboseLoggingConfig(false) })
}

// verboseOnlyEvent asserts the invariant the containment argument rests on: one
// record produced exactly one event, and that event is on the verbose channel —
// never alongside a vetted "log" event that telemetry would mirror.
func verboseOnlyEvent(t *testing.T, captured [][]byte) (EngineEvent, decodedVerbose) {
	t.Helper()
	if len(captured) != 1 {
		t.Fatalf("want exactly one event, got %d: %s", len(captured), joinEvents(captured))
	}
	var evt EngineEvent
	if err := json.Unmarshal(captured[0], &evt); err != nil {
		t.Fatalf("event does not unmarshal: %v", err)
	}
	if evt.Type != "verboseLog" {
		t.Fatalf("event type = %q, want verboseLog — the type IS the wall: the app mirrors "+
			"log into telemetry and has no mirror for this one", evt.Type)
	}
	var payload decodedVerbose
	if err := json.Unmarshal(evt.Payload, &payload); err != nil {
		t.Fatalf("payload does not unmarshal: %v", err)
	}
	if !payload.Verbose {
		t.Fatalf("entry carries no verbose marker: %s", evt.Payload)
	}
	return evt, payload
}

func joinEvents(captured [][]byte) string {
	var sb strings.Builder
	for i, c := range captured {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.Write(c)
	}
	return sb.String()
}

func TestVerboseOnForwardsInfoWithItsAttrs(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)

	// "body" is the same stand-in the release test uses for the unvetted attr a
	// future call site will add. Here it is deliberately forwarded — that is
	// what the switch buys, and what makes the buffer unspeakable to telemetry.
	discardSinkLogger().With("module", "post").Info("ingest accepted",
		"body", "PRIVATE CONTENT",
		"author", "npub1example",
		"attempt", 3,
	)

	evt, payload := verboseOnlyEvent(t, *captured)
	if evt.Module != "post" {
		t.Fatalf("module = %q, want the logger's tag, as the release sink reads it", evt.Module)
	}
	if payload.Level != "info" {
		t.Fatalf("level = %q, want info", payload.Level)
	}
	if payload.Message != "ingest accepted" {
		t.Fatalf("message = %q", payload.Message)
	}
	if got := payload.Attrs["body"]; got != "PRIVATE CONTENT" {
		t.Fatalf("attrs[body] = %q, want the record's own text", got)
	}
	if got := payload.Attrs["author"]; got != "npub1example" {
		t.Fatalf("attrs[author] = %q", got)
	}
	if got := payload.Attrs["attempt"]; got != "3" {
		t.Fatalf("attrs[attempt] = %q, want the value stringified", got)
	}
}

func TestVerboseOnReplacesTheVettedEntryRatherThanJoiningIt(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)

	discardSinkLogger().With("module", "relay").Warn("dial failed",
		"error", errors.New("connection refused"),
		"url", "ws://127.0.0.1:1",
	)

	// Two entries for one record — the vetted one telemetry reads and the
	// verbose one it cannot — would mean "verbose is on" no longer implies
	// "the log path sent nothing".
	evt, payload := verboseOnlyEvent(t, *captured)
	if evt.Type != "verboseLog" {
		t.Fatalf("event type = %q", evt.Type)
	}
	if payload.Level != "warn" {
		t.Fatalf("level = %q, want the record's own level", payload.Level)
	}
	if payload.Error != "connection refused" {
		t.Fatalf("error = %q, want the Go error text the release entry carried", payload.Error)
	}
	if payload.Attrs["url"] != "ws://127.0.0.1:1" {
		t.Fatalf("attrs = %v, want the attrs a Warn used to lose", payload.Attrs)
	}
	if _, dup := payload.Attrs["error"]; dup {
		t.Fatalf("the error text arrived twice: %v", payload.Attrs)
	}
	if _, dup := payload.Attrs["module"]; dup {
		t.Fatalf("the module tag arrived twice (it rides the envelope): %v", payload.Attrs)
	}
}

func TestVerboseOnReachesRecordsBelowTheInnerHandlersLevel(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)

	// The discard handler is at slog's default level, Info: a Debug record can
	// only reach the sink if the handler's Enabled answers for it. Without that
	// override the switch would forward Info and still hide the lines that need
	// debugging most.
	slog.New(newLogSinkHandler(slog.NewTextHandler(io.Discard, nil))).
		With("module", "backfill").Debug("gap detected", "author", "npub1example")

	_, payload := verboseOnlyEvent(t, *captured)
	if payload.Level != "debug" {
		t.Fatalf("level = %q, want debug", payload.Level)
	}
	if payload.Attrs["author"] != "npub1example" {
		t.Fatalf("attrs = %v", payload.Attrs)
	}
}

func TestVerboseLoggerAttrsRideToo(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)

	// A logger-level attr (`.With("relay", url)`) is context the record does not
	// repeat; dropping it would hide which relay a line came from.
	discardSinkLogger().With("module", "relay", "relay", "wss://hub.example").
		Info("pump re-stood")

	_, payload := verboseOnlyEvent(t, *captured)
	if payload.Attrs["relay"] != "wss://hub.example" {
		t.Fatalf("attrs = %v, want the logger's own attrs", payload.Attrs)
	}
}

func TestVerboseSwitchStopsForwardingWhenTurnedOff(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)
	discardSinkLogger().Info("first")
	if len(*captured) != 1 {
		t.Fatalf("verbose on forwarded nothing: %d events", len(*captured))
	}

	applyVerboseLoggingConfig(false)
	before := len(*captured)
	discardSinkLogger().Info("second")
	if len(*captured) != before {
		t.Fatalf("an Info record reached the buffer after the switch went back off: %s", (*captured)[before])
	}
	// …and the narrow path is intact afterwards, so switching off mid-session
	// does not mute the failures the release sink exists to surface.
	discardSinkLogger().Error("store write failed")
	if len(*captured) != before+1 {
		t.Fatalf("switching off muted the error path: %d events", len(*captured))
	}
}

func TestVerboseOnAnnouncesItselfOnTheSharedChannel(t *testing.T) {
	// The announcement is the one log event a verbose session produces, and it
	// is deliberately on the mirrored channel: that verbose was on is safe to
	// collect, and it is what explains a thin buffer to whoever reads the
	// collector a week later.
	captured := captureLogEvents(t)
	applyVerboseLoggingConfig(true)
	t.Cleanup(func() { applyVerboseLoggingConfig(false) })

	_, payload := onlyLogEvent(t, *captured)
	if payload.Level != "warn" {
		t.Fatalf("level = %q, want warn", payload.Level)
	}
	for _, want := range []string{"ON", "do not share"} {
		if !strings.Contains(payload.Message, want) {
			t.Fatalf("announcement %q does not say %q", payload.Message, want)
		}
	}

	// Turning it on again within the session does not announce twice.
	applyVerboseLoggingConfig(true)
	if len(*captured) != 1 {
		t.Fatalf("re-applying the same setting announced again: %d events", len(*captured))
	}
}

func TestVerboseAttrCountIsBoundedAndSaysSo(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)

	// The value cap stops one long attr; this is the other half: a call site
	// that logged the whole struct per event must not size the app's buffer by
	// accident. The count of what fell off has to arrive, or a reader would
	// conclude the record had 32 fields.
	attrs := make([]any, 0, 2*(verboseAttrCap+9))
	for i := range verboseAttrCap + 9 {
		attrs = append(attrs, "k"+strconv.Itoa(i), i)
	}
	discardSinkLogger().Info("wide record", attrs...)

	_, payload := verboseOnlyEvent(t, *captured)
	if len(payload.Attrs) != verboseAttrCap {
		t.Fatalf("%d attrs forwarded, want the cap of %d", len(payload.Attrs), verboseAttrCap)
	}
	if payload.AttrsMore != 9 {
		t.Fatalf("attrsMore = %d, want the 9 that were dropped", payload.AttrsMore)
	}
}

func TestVerboseAttrsAreCapped(t *testing.T) {
	verboseOn(t)
	captured := captureLogEvents(t)

	// Verbose entries may carry private text by design; they must not carry an
	// unbounded amount of it. A log call that dumped a whole article would
	// otherwise turn a diagnostics line into a content channel with a 400-rune
	// message cap next to it.
	long := strings.Repeat("ü", logEventTextCap*3)
	discardSinkLogger().Info("ingest accepted", "body", long)

	_, payload := verboseOnlyEvent(t, *captured)
	if len([]rune(payload.Attrs["body"])) != logEventTextCap {
		t.Fatalf("attr not capped at %d runes (got %d)", logEventTextCap, len([]rune(payload.Attrs["body"])))
	}
}
