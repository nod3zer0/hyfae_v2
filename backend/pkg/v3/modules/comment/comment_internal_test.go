package comment

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// TestComment_GateIngestMetersUnknownSenders pins the comment ingest
// gate (the sweep's security M2, ticket 03): an unknown-trust sender
// fits EmissionBudgetSocialSignal kind-1111 comments per EmissionWindow
// and not one more; a nil-gate degraded shape allows. The gate is the
// package's own gateIngest — the subscription Handle drops silently on
// its refusal.
func TestComment_GateIngestMetersUnknownSenders(t *testing.T) {
	store, err := sql.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	c := &Comment{wotStore: store.WoT()}
	c.emission = network.NewEmissionLimiter(func() time.Time { return now })
	ctx := module.Context{Context: context.Background()}

	for i := range network.EmissionBudgetSocialSignal {
		if !c.gateIngest(ctx, "stranger") {
			t.Fatalf("gate refused comment %d, want within budget", i+1)
		}
	}
	if c.gateIngest(ctx, "stranger") {
		t.Fatalf("gate allowed comment %d, want refused at the per-sender budget", network.EmissionBudgetSocialSignal+1)
	}
}

// TestComment_GateIngestNilGateAllows pins the degraded shape: without
// the gate inputs (store-less test engines), ingest stays allowed — the
// same nil-gate posture every other gated module keeps.
func TestComment_GateIngestNilGateAllows(t *testing.T) {
	c := &Comment{}
	ctx := module.Context{Context: context.Background()}
	if !c.gateIngest(ctx, "stranger") {
		t.Fatalf("nil gate refused; want degraded-to-allow")
	}
}
