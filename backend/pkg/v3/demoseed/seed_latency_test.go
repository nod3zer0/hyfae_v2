package demoseed

// The latency budget: the seed runs inside the app process, behind the
// picker's demo row, with the row's own note line as the busy sentence.
// A reader waits for it once per device, so the budget is human: the
// seed must stay in seconds, never minutes. This test pins the ceiling
// and logs the measured figure so a regression shows up as a number,
// not as a reader tapping away.

import (
	"testing"
	"time"
)

// seedTimeBudget is the hard ceiling. The measured figure on a dev
// machine is a small number of seconds; the ceiling is set at half a
// minute so a loaded CI runner with fifteen engines booting sequentially
// does not flake — the failure this test exists to catch is an order of
// magnitude (a sleep-based drain, a per-act engine rebuild), not a few
// slow seconds.
const seedTimeBudget = 30 * time.Second

func TestSeedFinishesInInteractiveTime(t *testing.T) {
	start := time.Now()
	res := seedInto(t)
	elapsed := time.Since(start)

	t.Logf("full 15-persona seed finished in %s (budget %s; %d feed rows, %d notifications)",
		elapsed, seedTimeBudget, res.Counters["feedRows"], res.Counters["notifications"])

	if elapsed > seedTimeBudget {
		t.Fatalf("seed took %s, over the %s interactive budget — the picker's busy note is not a spinner anyone will wait minutes for",
			elapsed, seedTimeBudget)
	}
}
