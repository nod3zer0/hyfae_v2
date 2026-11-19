// Package browsercheck holds the browser-tier checks relays-as-trackers
// ticket 09 asks for: the diagnostics contract's route reporting, its
// read cost staying bounded, and the wire shapes the Flutter side parses
// matching what the Go side emits. The tests here carry a js build tag
// and run through the wasm runtime (Node via backend Makefile's
// wasmtest), which is the automated proxy for a browser run: Node backs
// os with the host disk and has no real relay transport, so what these
// tests may assert is the shape and cost of the diagnostics reads — not
// connectivity. The connectivity half lives in pkg/hyfsim's
// TestRelayResilienceVerificationRun.
package browsercheck

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// netStateFor builds the diagnostics read stack over an idle view: no
// dialer is registered, so nothing connects — the browser posture of an
// engine that booted but has no transport yet.
func netStateFor(self string) (*network.NetworkView, *network.NetState) {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	follows := social.NewFollowGraph()
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, follows), view)
	return view, network.NewNetState(view, conn)
}

// TestNetStateRouteReportingUnderWasm pins the route-reporting contract
// the diagnostics screen renders: a relay the view flagged degraded and
// temporary reads as exactly that in the snapshot, and the flags ride
// the same field names the Flutter parser reads. This is the wasm half
// of "diagnostics show the same route state" — the Go side's verdict
// fields and the JSON tags must match what net_state_provider.dart
// parses, because the browser build runs this same code.
func TestNetStateRouteReportingUnderWasm(t *testing.T) {
	view, ns := netStateFor("self")
	relay := network.Relay{
		ID:   "wss://fallback.example",
		Type: network.RelayOutbox,
	}
	view.PinRelay(relay)
	view.SetDegraded(relay.ID, true)
	view.SetTemporary(relay.ID, true)

	snap := ns.Snapshot(context.Background())
	if len(snap.Reading.Relays) != 1 {
		t.Fatalf("snapshot relay rows = %d, want the one flagged relay", len(snap.Reading.Relays))
	}
	row := snap.Reading.Relays[0]
	if !row.Degraded {
		t.Fatal("the degraded flag did not survive the snapshot")
	}
	if !row.Temporary {
		t.Fatal("the temporary flag did not survive the snapshot")
	}
	// The JSON keys are the parity contract: net_state_provider.dart
	// reads relay.degraded / relay.temporary off this payload.
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatalf("marshal relay readout: %v", err)
	}
	var keys map[string]any
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatalf("unmarshal relay readout: %v", err)
	}
	for _, key := range []string{"relay", "connected", "alive", "degraded", "temporary"} {
		if _, ok := keys[key]; !ok {
			t.Fatalf("relay readout JSON missing %q key: %s", key, data)
		}
	}
}

// TestDiagnosticsReadsStayBounded is the wasm memory check: the
// diagnostics reads a screen polls, so a leak per read would grow
// without bound in a browser tab. Ten thousand snapshot reads over one
// engine must not move the heap by more than the reads' own working set
// — a per-read leak of even 4 KiB would show up as ~40 MiB here.
func TestDiagnosticsReadsStayBounded(t *testing.T) {
	_, ns := netStateFor("self")
	ctx := context.Background()

	// Warm-up: touch the paths once so lazily-built tables and JSON
	// caches count as steady state, not as the leak under test.
	for i := 0; i < 100; i++ {
		ns.Snapshot(ctx)
	}
	runtime.GC()

	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < 10_000; i++ {
		ns.Snapshot(ctx)
	}
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	grown := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	if grown < 0 {
		grown = 0 // a shrinking heap is the opposite of a leak
	}
	const ceiling = 8 << 20 // 8 MiB: the reads' own working set, with room
	if grown > ceiling {
		t.Fatalf("heap grew %d bytes over 10k snapshot reads, ceiling %d — a per-read leak",
			grown, int64(ceiling))
	}
}

// TestDiagnosticsReadStaysResponsive is the responsiveness half: the
// diagnostics screen polls on a cadence, so one read's cost must stay
// small and must not degrade as the engine ages. The bound is generous
// — a wasm read that costs milliseconds is responsive; one that costs
// seconds is a frozen screen.
func TestDiagnosticsReadStaysResponsive(t *testing.T) {
	_, ns := netStateFor("self")
	ctx := context.Background()

	start := time.Now()
	const reads = 200
	for i := 0; i < reads; i++ {
		ns.Snapshot(ctx)
	}
	perRead := time.Since(start) / reads
	if perRead > 50*time.Millisecond {
		t.Fatalf("average snapshot read = %v, want well under 50ms under wasm", perRead)
	}
}
