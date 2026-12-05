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

// The NOTICE pressure channel (the "no backoff, 64 rps while blocked"
// report): a relay's own complaints must tighten the AIMD allowance the
// moment they arrive, not only when a publish error happens to carry a
// marker substring. The feed is installed by RegisterDialer on the WSS
// dialer; this pins the installed handler end to end through the
// manager — including the unknown-address drop (a notice from an
// address the registry never pinned has no relay to punish).
func TestRelayNoticeFeedPunishesBlockedRelay(t *testing.T) {
	view := NewNetworkView()
	view.PinRelay(Relay{
		ID: "relay-pubkey-1",
		Addresses: []Address{
			{Transport: TransportWSS, Addr: "wss://blocked.example"},
		},
	})
	c := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	c.RegisterDialer(&WSSDialer{})

	if p := c.RelayPressureSnapshot("relay-pubkey-1"); p.Punished {
		t.Fatal("a fresh relay must not be punished")
	}

	// A dialer-less notice can only come through the installed handler:
	// dial once to confirm the WSSDialer got it (the callback mutates
	// the shared dialer, so grab it back out of the manager's map).
	d, ok := c.dialers[TransportWSS]
	if !ok {
		t.Fatal("the wss dialer must be registered")
	}
	wss, ok := d.(*WSSDialer)
	if !ok || wss.OnRelayPressure == nil {
		t.Fatal("RegisterDialer must install the notice pressure feed on the wss dialer")
	}

	// The relay's own "you are blocked" notice, verbatim the phrasing
	// the owner's relay answered with. Two arrivals: the AIMD halves on
	// the second consecutive failure, and a blocked relay complains on
	// every rejected publish, so consecutive notices are the realistic
	// stream.
	wss.OnRelayPressure("wss://blocked.example", "your IP has been temporarily blocked")
	wss.OnRelayPressure("wss://blocked.example", "your IP has been temporarily blocked")
	if p := c.RelayPressureSnapshot("relay-pubkey-1"); !p.Punished {
		t.Fatalf("a blocked notice must punish: %+v", p)
	}
	if p := c.RelayPressureSnapshot("relay-pubkey-1"); p.ReqPerSec >= float64(relayRateDefault) {
		t.Fatalf("the allowance must have tightened below the default: got %v", p.ReqPerSec)
	}

	// A benign notice (the relay's MOTD, version chatter) must not move
	// the state: pressure is the relay saying slow down, not noise.
	before := c.RelayPressureSnapshot("relay-pubkey-1")
	wss.OnRelayPressure("wss://blocked.example", "Welcome to relay.example!")
	after := c.RelayPressureSnapshot("relay-pubkey-1")
	if before != after {
		t.Fatalf("a benign notice must not change pressure: before %+v after %+v", before, after)
	}

	// An unknown address has no relay to punish — dropped, not guessed.
	wss.OnRelayPressure("wss://never-pinned.example", "your IP has been temporarily blocked")
	if p := c.RelayPressureSnapshot("wss://never-pinned.example"); p.Punished {
		t.Fatalf("an unknown address must not punish anything: %+v", p)
	}
}
