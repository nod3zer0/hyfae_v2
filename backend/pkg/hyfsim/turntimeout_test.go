package hyfsim_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestDriver_TurnTimeoutCutsWedgedLLM is relay-robustness ticket 05's
// DoD case: the run-2 wedge replayed in miniature. The endpoint accepts
// every request and never answers — and its silence outlasts not just
// the turn deadline but is covered by a client timeout deliberately set
// longer than it, so only the per-turn deadline can cut the wait. The
// driver must log the cut, take the brain's idle fallback, and keep
// taking turns — no goroutine may park the sweep, let alone the run.
func TestDriver_TurnTimeoutCutsWedgedLLM(t *testing.T) {
	// A wedge that answers nothing: the handler parks until the test
	// ends. (Not r.Context().Done() — a blocked h1 handler is the only
	// thing that can notice a dead connection, so waiting on the
	// client's departure is a deadlock; the test's close(hold) is the
	// honest teardown.) Every client request will have long since died
	// on its own deadline by then.
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-hold
	}))
	defer func() { close(hold); srv.Close() }()

	const (
		turns      = 3
		turnBudget = 300 * time.Millisecond
	)
	cfg := &hyfsim.Config{
		TurnInterval: 2 * time.Millisecond,
		MaxTurns:     turns,
		TurnTimeout:  turnBudget,
		Personas:     []hyfsim.PersonaConfig{{Name: "p1", Card: "wedged-brain probe"}},
		// The client's own timeout is 100× the turn deadline: a turn
		// that ends on time proves the deadline did the cutting, not
		// the transport.
		LLM: &hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock", Timeout: 100 * time.Second},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}

	start := time.Now()
	got := driver.Run(context.Background()) // the wedge used to hang here forever
	elapsed := time.Since(start)
	hyfsim.ShutdownRun(world, log)

	if got != turns {
		t.Fatalf("turns = %d, want %d — the deadline must cut turns, not consume the run", got, turns)
	}
	// Each turn costs at most the deadline: 3 × 300 ms plus sweep and
	// scheduling slack. Anything near the 100 s client timeout means the
	// deadline did not fire.
	if elapsed > 10*time.Second {
		t.Fatalf("run took %v — the per-turn deadline never cut the wedged waits", elapsed)
	}

	var turnEvents, timeouts, idles, acts int
	for _, e := range readEvents(t, runDir) {
		switch e.Kind {
		case hyfsim.EventTurn:
			turnEvents++
		case hyfsim.EventTurnTimeout:
			timeouts++
			if e.Persona != "p1" {
				t.Errorf("turn-timeout for %q, want p1", e.Persona)
			}
		case hyfsim.EventThink:
			if e.Op == "idle" {
				idles++
			}
		case hyfsim.EventAct:
			acts++
		}
	}
	if turnEvents != turns {
		t.Errorf("turn events = %d, want %d — every wedged turn still ran and was counted", turnEvents, turns)
	}
	if timeouts != turns {
		t.Errorf("turn-timeout events = %d, want %d — every wedged turn must be cut and recorded", timeouts, turns)
	}
	if idles != turns {
		t.Errorf("idle think events = %d, want %d — the brain's failure fallback must take the idle path", idles, turns)
	}
	if acts != 0 {
		t.Errorf("act events = %d, want 0 — a cut turn idles, it does not dispatch", acts)
	}
}

// TestDriver_RunCancelStillStops confirms the deadline is only a turn
// budget: cancelling the run's own context must still stop the driver,
// turn-timeout suppression notwithstanding.
func TestDriver_RunCancelStillStops(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: 2 * time.Millisecond,
		TurnTimeout:  50 * time.Millisecond,
		Personas:     []hyfsim.PersonaConfig{{Name: "p1", Card: "cancel probe"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	done := make(chan struct{})
	go func() { defer close(done); driver.Run(ctx) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop on context cancellation")
	}
}
