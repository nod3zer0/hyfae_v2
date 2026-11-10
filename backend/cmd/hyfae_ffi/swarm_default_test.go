package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDesktopEngineDoesNotStartYggdrasilByDefault(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// Poll past the worker's start window rather than racing its first
	// instruction: the old default briefly answered running=false and then
	// bound the Yggdrasil/libp2p listeners.
	for i := range 5 {
		requestID := 903 + i
		req := EngineRequest{RequestID: requestID, Module: "swarm", Operation: "status", Type: "query"}
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		EnqueueRequest(string(raw))
		evt := waitForRequest(t, ch, requestID, 2*time.Second)
		if evt.Type != "result" {
			t.Fatalf("swarm.status = %s (%s), want result", evt.Type, evt.Payload)
		}
		var status struct {
			Running     bool     `json:"running"`
			PeerID      string   `json:"peerId"`
			YggAddr     string   `json:"yggAddr"`
			ListenAddrs []string `json:"listenAddrs"`
		}
		if err := json.Unmarshal(evt.Payload, &status); err != nil {
			t.Fatalf("decode swarm.status: %v", err)
		}
		if status.Running || status.PeerID != "" || status.YggAddr != "" || len(status.ListenAddrs) != 0 {
			t.Fatalf("fresh desktop boot started P2P/Yggdrasil: %+v", status)
		}
		if i < 4 {
			time.Sleep(50 * time.Millisecond)
		}
	}
}
