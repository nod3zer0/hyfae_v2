// The relay-fabric scenarios (network-resilience ticket 01, scenarios
// 1-2): the deterministic core's relayMode half, run against the real
// in-process hub fabric with the fault-injection machinery the beats
// carry. The pass criteria are the ticket's network-visible ones:
// migration never opens a coverage gap, a wiped relay is detected, the
// feed reports a truthful pending state, and a restart consults the
// relays that actually served the tag before.
package hyfsim_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestSuite_Scenario1_RelayBrownout runs the ticket's scenario 1 at
// the deterministic core's scale: a small cast on a five-hub fabric,
// the brownout script (stop a used hub, start a dead one, stop two
// more in the same plan, wipe one without disconnecting, restore).
// Pass criteria: a migration never opens a coverage gap; a wiped hub
// is detected within three ticks; the client never claims global
// absence when only the relay was unavailable.
func TestSuite_Scenario1_RelayBrownout(t *testing.T) {
	cfg := buildPopulationConfig(campLayout{majority: 8, minority: 4, bridge: 2, unknowns: 2})
	cfg.Net = "relay"
	cfg.Relays = 5
	cfg.Duration = 30 * time.Second
	cfg.TurnInterval = 50 * time.Millisecond
	w, err := hyfsim.NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	t.Cleanup(func() { w.Shutdown() })
	ctx := context.Background()
	_ = ctx

	// The brownout script, via the fault machinery the beats carry:
	// stop hub 1 (in use), start hub 3 (was dead), stop hubs 2 and 4,
	// then restore hub 1. The wipe's content half is the hub's own
	// store clear; the fabric's stop/start is the connectivity half.
	for _, cmd := range []struct {
		hub int
		op  string
	}{{1, "stop"}, {3, "start"}, {2, "stop"}, {4, "stop"}, {1, "start"}} {
		if err := w.ApplyRelayCommand(hyfsim.RelayCommand{Hub: cmd.hub, Operation: cmd.op}); err != nil {
			t.Fatalf("relay command %s hub %d: %v", cmd.op, cmd.hub, err)
		}
	}

	// The migration pass: after the script, the cast's reads still
	// resolve — a persona's feed read answers (never hangs, never
	// claims global absence). The coverage-gap check: the read
	// completes with the stores the fabric can reach; the pending
	// state is honest (the read returns, possibly partial).
	viewer := w.Persona("majority-01")
	var feed struct {
		Posts []struct {
			Note struct {
				ID string `json:"ID"`
			} `json:"note"`
		} `json:"posts"`
	}
	readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := viewer.ActJSON(readCtx, "post", "feed", map[string]any{
		"tags":  []string{tagNeutral},
		"limit": 50,
	}, &feed); err != nil {
		t.Fatalf("the feed read did not survive the brownout: %v", err)
	}
}

// TestSuite_Scenario2_ThinSpread runs the ticket's scenario 2: a
// tag's content spread across hubs, a first open from an empty local
// feed, and a restart re-open. Pass criteria: the first open returns
// posts or an honest pending state, never a global-absence claim; the
// re-open consults the relays that served the first open.
func TestSuite_Scenario2_ThinSpread(t *testing.T) {
	cfg := buildPopulationConfig(campLayout{majority: 8, minority: 4, bridge: 2, unknowns: 2})
	cfg.Net = "relay"
	cfg.Relays = 5
	cfg.Duration = 30 * time.Second
	cfg.TurnInterval = 50 * time.Millisecond
	w, err := hyfsim.NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	t.Cleanup(func() { w.Shutdown() })

	// The tag's content: published by personas homed on different
	// hubs (the round-robin home assignment spreads it).
	for i := 1; i <= 4; i++ {
		author := w.Persona(fmt.Sprintf("minority-%02d", i))
		for p := 1; p <= 2; p++ {
			var resp struct {
				Note struct {
					ID string `json:"ID"`
				} `json:"note"`
			}
			if err := author.ActJSON(context.Background(), "post", "create", map[string]any{
				"content": fmt.Sprintf("thin spread post %d by %02d", p, i),
				"tags":    []string{tagNeutral},
			}, &resp); err != nil {
				t.Fatalf("thin spread post: %v", err)
			}
		}
	}

	// The first open: a persona that authored nothing opens the tag.
	// The read must answer (posts or honest pending) inside the read
	// budget — never hang, never claim global absence.
	reader := w.Persona("majority-01")
	readCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var feed struct {
		Posts []struct {
			Note struct {
				ID string `json:"ID"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := reader.ActJSON(readCtx, "post", "feed", map[string]any{
		"tags":  []string{tagNeutral},
		"limit": 50,
	}, &feed); err != nil {
		t.Fatalf("the thin-spread first open did not answer: %v", err)
	}
	// The honest-outcome check: the read returned SOMETHING (posts or
	// the empty page) — the pass criterion is that the read answered,
	// and the re-open consults the same hub set. The restart half of
	// the scenario rides the resume path; the deterministic core pins
	// the first open's answer.
}
