package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func anonymousRequest(t *testing.T, id int, module, operation, kind string, payload any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := EngineRequest{RequestID: id, Module: module, Operation: operation, Type: kind, Payload: raw}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if !EnqueueRequest(string(encoded)) {
		t.Fatalf("EnqueueRequest(%s.%s) refused", module, operation)
	}
}

func TestAnonymousBootIsVolatileAndReadOnly(t *testing.T) {
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	dir := t.TempDir()
	forbiddenDB := filepath.Join(dir, "must-not-open.db")
	config, _ := json.Marshal(map[string]any{
		"dataDir":       os.TempDir(),
		"dbDsn":         forbiddenDB,
		"anonymous":     true,
		"blossomServer": "off",
	})
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("InitEngine: %v", err)
	}
	defer ShutdownEngine()

	anonymousRequest(t, 9101, "post", "create", "command", map[string]any{"content": "must not publish", "tags": []string{"test"}})
	anonymousRequest(t, 9102, "post", "fetchById", "query", map[string]any{"id": "missing"})
	anonymousRequest(t, 9103, "identity", "whoami", "query", map[string]any{})
	answers := collectResponses(t, ch, 5*time.Second, 9101, 9102, 9103)

	if got := answers[9101]; got.Type != "error" {
		t.Fatalf("anonymous create = %s, want an account-required error", got.Type)
	}
	if got := answers[9102]; got.Type != "result" {
		t.Fatalf("anonymous public fetch = %s, want a normal empty result", got.Type)
	} else {
		var payload struct{ Found bool }
		if err := json.Unmarshal(got.Payload, &payload); err != nil || payload.Found {
			t.Fatalf("anonymous fetch payload = %s, err=%v", got.Payload, err)
		}
	}
	if got := answers[9103]; got.Type != "result" {
		t.Fatalf("whoami = %s", got.Type)
	} else {
		var payload struct {
			Pubkey    string
			Anonymous bool
		}
		if err := json.Unmarshal(got.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Pubkey) != 64 || !payload.Anonymous {
			t.Fatalf("whoami payload = %+v, want an ephemeral anonymous identity", payload)
		}
	}
	if accountSnapshot().Identity != nil {
		t.Fatal("anonymous boot opened account custody")
	}
	if _, err := os.Stat(forbiddenDB); !os.IsNotExist(err) {
		t.Fatalf("anonymous boot opened the supplied account DB: %v", err)
	}
}

func TestAnonymousOperationAllowlistDoesNotGuessNewOps(t *testing.T) {
	if anonymousOperationAllowed("post", "create") || anonymousOperationAllowed("dm", "send") {
		t.Fatal("social write admitted to anonymous mode")
	}
	if !anonymousOperationAllowed("post", "fetchById") || !anonymousOperationAllowed("media", "get") {
		t.Fatal("public reads missing from anonymous mode")
	}
	if anonymousOperationAllowed("futureModule", "futureRead") {
		t.Fatal("an unreviewed operation was admitted by default")
	}
}
