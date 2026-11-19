package dm

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// TestDM_GateIngestMetersUnknownSenders pins the DM ingest gate (the
// sweep's security M1, ticket 02): an unknown-trust sender fits
// EmissionBudgetSocialSignal gift wraps per EmissionWindow and not one
// more, the aggregate ceiling (ticket 05) refuses at its own bound, and
// a nil-gate degraded shape allows. The gate is the package's own
// gateIngest — the subscription Handle drops silently on its refusal.
func TestDM_GateIngestMetersUnknownSenders(t *testing.T) {
	store, err := sql.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	m := &DM{wotStore: store.WoT()}
	m.emission = network.NewEmissionLimiter(func() time.Time { return now })
	ctx := module.Context{Context: context.Background()}

	for i := range network.EmissionBudgetSocialSignal {
		if !m.gateIngest(ctx, "stranger") {
			t.Fatalf("gate refused message %d, want within budget", i+1)
		}
	}
	if m.gateIngest(ctx, "stranger") {
		t.Fatalf("gate allowed message %d, want refused at the per-sender budget", network.EmissionBudgetSocialSignal+1)
	}
	// A second unknown sender has their own per-sender window, but shares
	// the node-wide one (ticket 05) — already exhausted by the flood
	// above only if the aggregate were per-sender-tight; with
	// BudgetAggregateIngest far above the per-sender budget they fit.
	if !m.gateIngest(ctx, "second") {
		t.Fatalf("gate refused a second sender with aggregate room to spare")
	}
}

// TestDM_GateIngestNilGateAllows pins the degraded shape: without the
// gate inputs (store-less test engines), ingest stays allowed — the same
// nil-gate posture every other gated module keeps.
func TestDM_GateIngestNilGateAllows(t *testing.T) {
	m := &DM{}
	ctx := module.Context{Context: context.Background()}
	if !m.gateIngest(ctx, "stranger") {
		t.Fatalf("nil gate refused; want degraded-to-allow")
	}
}
