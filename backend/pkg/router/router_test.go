package router

import (
	"encoding/json"
	"errors"
	"testing"
)

type stubModule struct {
	result json.RawMessage
	err    error
}

func (m stubModule) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	return m.result, m.err
}

func TestRegisterDuplicateReturnsError(t *testing.T) {
	r := NewEngineRouter()
	if err := r.Register("mod", stubModule{}); err != nil {
		t.Fatalf("first register should succeed, got %v", err)
	}
	err := r.Register("mod", stubModule{})
	if err == nil {
		t.Fatal("expected error registering a duplicate module name, got nil")
	}
}

func TestHandleUnknownModule(t *testing.T) {
	r := NewEngineRouter()
	_, err := r.Handle("nope", "op", nil)
	if err == nil {
		t.Fatal("expected error for unknown module, got nil")
	}
}

func TestHandleDispatches(t *testing.T) {
	r := NewEngineRouter()
	want := json.RawMessage(`{"ok":true}`)
	if err := r.Register("mod", stubModule{result: want}); err != nil {
		t.Fatalf("register: %v", err)
	}

	got, err := r.Handle("mod", "op", nil)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %s, want %s", got, want)
	}

	sentinel := errors.New("boom")
	if err := r.Register("err", stubModule{err: sentinel}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := r.Handle("err", "op", nil); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
}
