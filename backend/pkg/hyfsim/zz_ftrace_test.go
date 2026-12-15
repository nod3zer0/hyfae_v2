package hyfsim

import (
	"testing"
	"time"
)

func TestFTraceDeadHome(t *testing.T) {
	f := openTrace(t)
	w := relayFaultWorld(t, "bob", "alice")
	bob := w.Persona("bob")
	followAcrossFaultLink(t, bob, w.Persona("alice"))
	if err := w.ApplyRelayCommand(RelayCommand{Operation: "stop", Hub: 0, PeerHub: -1}); err != nil {
		t.Fatalf("stop: %v", err)
	}
	f.p("stopped hub 0 — passively waiting 20s for any window fill")
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		h := bob.stack.view.Health(bob.home.ID)
		f.p("alive=%v degraded=%v", h.Alive, h.Degraded)
		if h.Degraded {
			break
		}
	}
}
