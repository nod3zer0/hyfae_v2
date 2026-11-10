package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// blockedPublishConn models a relay that accepted the websocket handshake
// but never answers an EVENT command. Publishing to several such relays must
// not multiply the per-relay wait until the frontend has already timed out.
type blockedPublishConn struct {
	noopConn
	release <-chan struct{}
}

func (c *blockedPublishConn) Publish(network.Note) error {
	<-c.release
	return fmt.Errorf("relay never accepted the event")
}

type blockedPublishDialer struct{ release <-chan struct{} }

func (blockedPublishDialer) Transport() network.Transport { return network.TransportWSS }
func (d blockedPublishDialer) Dial(addr network.Address) (network.Conn, error) {
	return &blockedPublishConn{
		noopConn: noopConn{ep: network.Endpoint{Address: addr}},
		release:  d.release,
	}, nil
}

func TestPublishCommandsAnswerBeforeTheFrontendDeadline(t *testing.T) {
	release := make(chan struct{})
	peerDialer = func() network.Dialer { return blockedPublishDialer{release: release} }
	t.Cleanup(func() {
		peerDialer = func() network.Dialer { return noopDialer{} }
	})

	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()
	defer close(release) // unblock every in-flight relay call before engine drain

	tests := []struct {
		name      string
		requestID int
		module    string
		operation string
		payload   string
	}{
		{name: "post", requestID: 901, module: "post", operation: "create", payload: `{"content":"offline is still saved","tags":["test"]}`},
		{name: "wiki", requestID: 902, module: "wiki", operation: "publish", payload: `{"title":"Offline article","content":"saved locally"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := EngineRequest{
				RequestID: tc.requestID, Module: tc.module, Operation: tc.operation,
				Type: "command", Payload: json.RawMessage(tc.payload),
			}
			raw, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			EnqueueRequest(string(raw))
			evt := waitForRequest(t, ch, tc.requestID, 3500*time.Millisecond)
			if evt.Type != "result" {
				t.Fatalf("%s.%s = %s (%s), want a persisted-but-unpublished result", tc.module, tc.operation, evt.Type, evt.Payload)
			}
			var payload struct {
				Published bool `json:"published"`
			}
			if err := json.Unmarshal(evt.Payload, &payload); err != nil {
				t.Fatalf("decode %s.%s: %v", tc.module, tc.operation, err)
			}
			if payload.Published {
				t.Fatalf("%s.%s reports published with every relay wedged", tc.module, tc.operation)
			}
			if elapsed := time.Since(start); elapsed > 3500*time.Millisecond {
				t.Fatalf("%s.%s took %v, past the frontend's four-second bound", tc.module, tc.operation, elapsed)
			}
		})
	}
}
