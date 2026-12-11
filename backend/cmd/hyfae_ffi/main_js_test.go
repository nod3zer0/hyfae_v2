//go:build js

package main

import (
	"fmt"
	"syscall/js"
	"testing"
)

func resetBrowserEventQueue(t *testing.T) {
	t.Helper()
	eventQueueMu.Lock()
	eventQueue = nil
	ingestEventPending = false
	eventQueueMu.Unlock()
	t.Cleanup(func() {
		eventQueueMu.Lock()
		eventQueue = nil
		ingestEventPending = false
		eventQueueMu.Unlock()
	})
}

func captureDirectBrowserEvents(t *testing.T) *[]string {
	t.Helper()
	global := js.Global()
	oldPostMessage := global.Get("postMessage")
	var posted []string
	callback := js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := args[0]
		if msg.Get("t").String() == "event" {
			posted = append(posted, msg.Get("json").String())
		}
		return nil
	})
	global.Set("postMessage", callback)
	t.Cleanup(func() {
		global.Set("postMessage", oldPostMessage)
		callback.Release()
	})
	return &posted
}

func TestCancelRequestExportCancelsOutstandingContext(t *testing.T) {
	requestRegistryMu.Lock()
	oldRegistry := requestRegistry
	state := newRequestState(EngineRequest{RequestID: 88})
	requestRegistry = map[int]*requestState{88: state}
	requestRegistryMu.Unlock()
	t.Cleanup(func() {
		state.cancel()
		requestRegistryMu.Lock()
		requestRegistry = oldRegistry
		requestRegistryMu.Unlock()
	})

	js.Global().Call("hy_cancel_request", 88)
	js.Global().Call("hy_cancel_request", 88)
	js.Global().Call("hy_cancel_request", 999)
	select {
	case <-state.ctx.Done():
	default:
		t.Fatal("hy_cancel_request did not cancel the registered context")
	}
}

func TestRPCResponsesBypassFullNotificationQueue(t *testing.T) {
	resetBrowserEventQueue(t)
	posted := captureDirectBrowserEvents(t)
	for range eventQueueMax {
		enqueueEventJSON(`{"type":"notification","module":"post","operation":"profile.updated","requestId":0}`)
	}
	for _, eventType := range []string{"result", "error", "ack"} {
		raw := fmt.Sprintf(`{"type":%q,"module":"identity","operation":"whoami","requestId":77}`, eventType)
		enqueueEventJSON(raw)
	}
	if got := len(*posted); got != 3 {
		t.Fatalf("direct RPC posts = %d, want 3", got)
	}
	for i, eventType := range []string{"result", "error", "ack"} {
		want := fmt.Sprintf(`{"type":%q,"module":"identity","operation":"whoami","requestId":77}`, eventType)
		if (*posted)[i] != want {
			t.Fatalf("direct post %d = %s, want %s", i, (*posted)[i], want)
		}
	}
	if got := len(drainEvents()); got != eventQueueMax {
		t.Fatalf("notification queue length = %d, want %d", got, eventQueueMax)
	}

	// A zero request ID is not an RPC response and retains queued delivery.
	enqueueEventJSON(`{"type":"result","module":"identity","operation":"whoami","requestId":0}`)
	if got := len(*posted); got != 3 {
		t.Fatalf("zero-ID result was delivered directly; posts = %d", got)
	}
	if got := len(drainEvents()); got != 1 {
		t.Fatalf("zero-ID result queue length = %d, want 1", got)
	}
}

func TestPostIngestedSignalsCoalesceUntilDrain(t *testing.T) {
	resetBrowserEventQueue(t)
	captureDirectBrowserEvents(t)
	const ingest = `{"type":"notification","module":"post","operation":"post.ingested","requestId":0,"payload":{}}`
	for range 3 {
		enqueueEventJSON(ingest)
	}
	enqueueEventJSON(`{"type":"notification","module":"post","operation":"profile.updated","requestId":0}`)
	events := drainEvents()
	if got := len(events); got != 2 {
		t.Fatalf("queued events = %d, want one ingest signal and one other event", got)
	}
	if events[0] != ingest {
		t.Fatalf("first queued event = %s, want ingest signal", events[0])
	}

	// Draining rearms coalescing for the next pending batch.
	enqueueEventJSON(ingest)
	if got := len(drainEvents()); got != 1 {
		t.Fatalf("post-drain ingest queue length = %d, want 1", got)
	}
}
