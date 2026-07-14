package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func collectEvents(ch chan []byte, count int, timeout time.Duration) []EngineEvent {
	var events []EngineEvent
	deadline := time.After(timeout)
	for {
		select {
		case raw := <-ch:
			var evt EngineEvent
			if err := json.Unmarshal(raw, &evt); err == nil {
				events = append(events, evt)
				if len(events) >= count {
					return events
				}
			}
		case <-deadline:
			return events
		}
	}
}

func waitForEvent(t *testing.T, ch chan []byte, timeout time.Duration) EngineEvent {
	t.Helper()
	select {
	case raw := <-ch:
		var evt EngineEvent
		if err := json.Unmarshal(raw, &evt); err != nil {
			t.Fatalf("failed to unmarshal event: %v", err)
		}
		return evt
	case <-time.After(timeout):
		t.Fatal("timed out waiting for event")
		return EngineEvent{}
	}
}

func setupTestEngine(t *testing.T) (chan []byte, string) {
	t.Helper()
	dir := t.TempDir()
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) {
		ch <- b
	}
	config, _ := json.Marshal(map[string]string{"dataDir": dir})
	InitEngine(string(config))
	return ch, dir
}

func TestInitShutdownLifecycle(t *testing.T) {
	ch, dir := setupTestEngine(t)
	defer ShutdownEngine()
	_ = ch

	dbPath := filepath.Join(dir, "hyfae.db")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Fatalf("database file not created at %s", dbPath)
	}
}

func TestRequestResponseRoundtrip(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 42,
		Module:    "identity",
		Operation: "generate",
		Type:      "command",
	}
	reqJSON, _ := json.Marshal(req)
	EnqueueRequest(string(reqJSON))

	evt := waitForEvent(t, ch, 5*time.Second)

	if evt.RequestID != 42 {
		t.Errorf("expected requestId 42, got %d", evt.RequestID)
	}
	if evt.Module != "identity" {
		t.Errorf("expected module identity, got %s", evt.Module)
	}
	if evt.Operation != "generate" {
		t.Errorf("expected operation generate, got %s", evt.Operation)
	}
	if evt.Type != "result" && evt.Type != "ack" {
		t.Errorf("expected result or ack event, got %s", evt.Type)
	}
}

func TestUnknownModuleReturnsError(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 99,
		Module:    "nonexistent_module",
		Operation: "do_something",
		Type:      "query",
	}
	reqJSON, _ := json.Marshal(req)
	EnqueueRequest(string(reqJSON))

	evt := waitForEvent(t, ch, 5*time.Second)

	if evt.Type != "error" {
		t.Errorf("expected error event for unknown module, got %s", evt.Type)
	}
	if evt.RequestID != 99 {
		t.Errorf("expected requestId 99, got %d", evt.RequestID)
	}
}

func TestQueueOverflowNoPanic(t *testing.T) {
	_, _ = setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 1,
		Module:    "core",
		Operation: "ping",
		Type:      "query",
	}
	reqJSON, _ := json.Marshal(req)

	for i := 0; i < 150; i++ {
		EnqueueRequest(string(reqJSON))
	}
}

func TestMultipleRequestsGetCorrectResponses(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	for i := 1; i <= 3; i++ {
		req := EngineRequest{
			RequestID: i,
			Module:    "identity",
			Operation: "generate",
			Type:      "command",
		}
		reqJSON, _ := json.Marshal(req)
		EnqueueRequest(string(reqJSON))
	}

	events := collectEvents(ch, 3, 5*time.Second)
	if len(events) < 3 {
		t.Fatalf("expected at least 3 events, got %d", len(events))
	}

	seen := make(map[int]bool)
	for _, evt := range events {
		seen[evt.RequestID] = true
	}
	for i := 1; i <= 3; i++ {
		if !seen[i] {
			t.Errorf("missing response for requestId %d", i)
		}
	}
}
