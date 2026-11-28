package network

import (
	"errors"
	"strings"
	"testing"
)

// The AIMD request-pressure contract: two consecutive failures halve the
// allowance, a five-success streak recovers one step toward the default,
// and a rate-limited query skip is an ERROR the caller can distinguish
// from an empty answer - the difference between "try again later" and
// "there is nothing there".
func newRateTestManager(t *testing.T) *ConnectionManager {
	t.Helper()
	view := NewNetworkView()
	return NewConnectionManager(NewRendezvous(view, "self", nil), view)
}

func TestRelayRateAIMDHalvesAndRecovers(t *testing.T) {
	c := newRateTestManager(t)
	const relayID = "wss://relay.example"

	if !c.relayRateAllow(relayID) {
		t.Fatal("a fresh relay must have allowance")
	}

	// One failure: nothing halves yet.
	c.relayRateFailure(relayID)
	if p := c.RelayPressureSnapshot(relayID); p.ReqPerSec != float64(relayRateDefault) {
		t.Fatalf("one failure must not halve: got %v", p.ReqPerSec)
	}

	// The second consecutive failure halves.
	c.relayRateFailure(relayID)
	if p := c.RelayPressureSnapshot(relayID); p.ReqPerSec >= float64(relayRateDefault) {
		t.Fatalf("two consecutive failures must halve: got %v", p.ReqPerSec)
	}

	// A five-success streak recovers one step.
	for range relaySuccessRecover {
		c.relayRateSuccess(relayID)
	}
	if p := c.RelayPressureSnapshot(relayID); p.ReqPerSec <= float64(relayRateFloor) || p.ReqPerSec >= float64(relayRateDefault) {
		t.Fatalf("the recovery step must sit between the floor and the default: got %v", p.ReqPerSec)
	}

	// The floor: repeated failure never drops below one request per
	// eight seconds, so a recovering relay can still say so.
	for range 10 {
		c.relayRateFailure(relayID)
	}
	if p := c.RelayPressureSnapshot(relayID); p.ReqPerSec < float64(relayRateFloor) {
		t.Fatalf("the floor must hold: got %v", p.ReqPerSec)
	}
}

func TestRelayRateSkipIsAnErrorNotAnEmptyAnswer(t *testing.T) {
	c := newRateTestManager(t)
	const relayID = "wss://relay.example"

	// Drain the burst so the next ask is rate-limited.
	for range relayRateBurst {
		if !c.relayRateAllow(relayID) {
			t.Fatal("the burst must cover exactly relayRateBurst asks")
		}
	}
	if c.relayRateAllow(relayID) {
		t.Fatal("an exhausted burst must deny the next ask")
	}
	err := errRateLimited(relayID)
	if err == nil || !strings.Contains(err.Error(), relayID) {
		t.Fatalf("the skip must name the relay: %v", err)
	}
	if errors.Unwrap(err) != nil {
		t.Fatal("the skip is a pacing decision, not a wrapped transport failure")
	}
}
