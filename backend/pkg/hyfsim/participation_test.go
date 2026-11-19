package hyfsim

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// participation_test.go is the two-engine acceptance leg for the
// participation ledger (relays-as-trackers ticket 05): a real fabric
// exchange — bob's backfill wants the root post his dangling comment
// references, carol's fulfiller serves it verbatim, the markers attribute
// it — files the inbound row in bob's ledger and the outbound row in
// carol's, with the directions and planes the spec locks. The stores are
// per-account by construction (one engine, one SQLite file), so the rows
// bob writes can never appear in carol's table.
func TestParticipation_TwoEngineCountersFollowTheExchange(t *testing.T) {
	w, done := backfillGateWorld(t, nil)
	defer done()
	ctx := context.Background()
	alice, carol, bob := w.Persona("alice"), w.Persona("carol"), w.Persona("bob")

	edge(t, carol, alice) // carol can reach hub 0 for alice's kind-1
	edge(t, bob, carol)   // bob's read set: his hub, and carol's hub — the same hub

	rootID := posted(t, alice, "alice's root, authored where bob cannot read it")
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, carol, rootID) }) {
		t.Fatal("carol never read alice's root across hubs")
	}

	// Carol's comment under the root is what reaches bob live and leaves
	// the root dangling — the gap his sweep detects and fetches by id.
	var cmt struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}
	if err := carol.ActJSON(ctx, "comment", "create",
		map[string]any{"rootId": rootID, "content": "carol's comment, landing where bob can read it", "agreement": 0.6, "quality": 0.8}, &cmt); err != nil {
		t.Fatalf("carol comment.create: %v", err)
	}

	// The heal: the fetched root lands in bob's repository through the
	// want-list exchange with carol.
	if !waitFor(30*time.Second, func() bool { return holdsPost(t, bob, rootID) }) {
		t.Fatal("bob never fetched the dangling root through the want-list exchange")
	}

	// The hardened marker path (relays-as-trackers ticket 07) attributes
	// the delivery on the sweep after the ids land — carol's marker pends
	// until the root is in bob's store, and the next sweep promotes it.
	// The ledger read waits for that promotion rather than racing it.
	bobIn := participationRowEventually(t, bob, "in", network.ParticipationPlaneEvent, carol.Pubkey())
	if bobIn == nil {
		t.Fatal("bob's ledger has no event-plane in row for carol")
	}
	if bobIn.Items < 1 {
		t.Fatalf("bob's in row carried %d items, want at least the fetched root", bobIn.Items)
	}
	carolOut := participationRowEventually(t, carol, "out", network.ParticipationPlaneEvent, bob.Pubkey())
	if carolOut == nil {
		t.Fatal("carol's ledger has no event-plane out row for bob")
	}
	if carolOut.Items < 1 || carolOut.Bytes < 1 {
		t.Fatalf("carol's out row = %d items/%d bytes, want both positive", carolOut.Items, carolOut.Bytes)
	}
}

// participationRowEventually polls the ledger until the bucket appears or
// the deadline passes, then returns it (or nil).
func participationRowEventually(t *testing.T, p *Persona, direction string, plane network.ParticipationPlane, peer string) *participationBucket {
	t.Helper()
	var found *participationBucket
	waitFor(10*time.Second, func() bool {
		found = participationRow(t, p, direction, plane, peer)
		return found != nil
	})
	return found
}

// participationRow finds one ledger bucket for the peer/direction/plane
// triple, or nil.
func participationRow(t *testing.T, p *Persona, direction string, plane network.ParticipationPlane, peer string) *participationBucket {
	t.Helper()
	ctx := context.Background()
	rows, err := p.store.Participation().Rows(ctx, time.Time{})
	if err != nil {
		t.Fatalf("participation rows: %v", err)
	}
	for i := range rows {
		if rows[i].Peer == peer && rows[i].Direction == direction && rows[i].Plane == string(plane) {
			return &participationBucket{Items: rows[i].Items, Bytes: rows[i].Bytes}
		}
	}
	return nil
}

// participationBucket is the two counters the assertion reads.
type participationBucket struct {
	Items int64
	Bytes int64
}
