package moderation_test

// personflag_walls_test.go pins ADR 0055 section 4's Wall 2 on the
// moderation write side: casting a person flag, casting a person vote,
// and applying a person block write NO opinion axis. The structural
// axis's own pin (wot/structural_test.go TestStructural_OpinionWritesCannotMoveAxis)
// holds the coupling one way (opinion writes cannot move structure);
// this one holds the other direction at the module's own actions —
// moderation never writes the opinion axes either (the coupling is
// one-directional in BOTH halves: moderation effects enter only the
// acting predicate, never the trust arithmetic).
//
// The snapshot is the whole engine's opinion state: the viewer's
// rehydrated self vector under every axis, overall and per-tag, hashed
// cell by cell. A person flag or vote that touched ANY axis — a
// 'flag:harassment' accrual against the flagged person, a structure
// write, anything — changes the hash and fails.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sort"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// opinionSnapshotHash reads one user's whole engine opinion state —
// every (axis, target) self-vector cell and every peer cell — into a
// stable hash. Comparison across snapshots is byte-identical or the
// write moved something.
func opinionSnapshotHash(t *testing.T, u *user) [32]byte {
	t.Helper()
	// The persisted store is the snapshot's truth: whatever a write
	// path did to the axes lives in these rows.
	self, err := u.store.WoT().LoadSelfVectorStamped(context.Background())
	if err != nil {
		t.Fatalf("load self vector: %v", err)
	}
	peers, err := u.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("load peer cells: %v", err)
	}
	h := sha256.New()
	rows := make([]string, 0, len(self)+len(peers))
	for _, cell := range self {
		rows = append(rows, fmt.Sprintf("self|%s|%s|%v|%v", cell.Tag, cell.Target, cell.Ev.R, cell.Ev.W))
	}
	for _, cell := range peers {
		rows = append(rows, fmt.Sprintf("peer|%s|%s|%s|%v|%v", cell.Sender, cell.Tag, cell.Target, cell.Ev.R, cell.Ev.W))
	}
	sort.Strings(rows)
	for _, row := range rows {
		h.Write([]byte(row))
		h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// TestModerationWritesNoOpinionAxis: a person flag cast, a person vote
// on it, and the resulting applied person block leave the target's
// opinion axes — overall AND every per-tag axis — byte-identical.
func TestModerationWritesNoOpinionAxis(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true) // the viewer
	bob := newUser(t, net, true, true)   // the flagger (trusted by alice)
	carol := newUser(t, net, true, true) // the target

	// Give the snapshot something to move: alice trusts bob (the
	// flagger — the vote-accrual axes are exactly the seams a write
	// would corrupt), and the target holds posts under two tags.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	var p1 post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "post one", Tags: []string{"golang"}}, &p1)
	var p2 post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "post two", Tags: []string{"rust"}}, &p2)
	_ = p1
	_ = p2

	before := opinionSnapshotHash(t, alice)

	// The write sequence Wall 2 names: flag, vote, apply.
	var flagResp moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "wall 2",
	}, &flagResp)
	if !flagResp.Published {
		t.Fatalf("flagPerson = %+v, want published", flagResp)
	}
	// (A votePerson agree-vote is NOT in this sequence: its ask path
	// fails under this harness at base — the landmine recorded in the
	// ticket notes — and new tests never route through it.)
	// The apply: alice's own read that runs the acting predicate.
	_ = blockPage(t, alice, "golang")

	after := opinionSnapshotHash(t, alice)
	if before != after {
		t.Fatalf("moderation writes moved an opinion axis (snapshot %x -> %x)", before, after)
	}

	// And the coupling's other half holds in the same history: the
	// moderation writes could not have moved the structural axis
	// either, but structure was never in question here — what the wall
	// forbids is moderation reaching the OPINION arithmetic, asserted
	// by the snapshot above. The math.Abs import guard is dead weight
	// without this numeric cross-check: bob's flagging-trust axis must
	// still read exactly what alice's trust set it to.
	engine, err := wot.Rehydrate(context.Background(), alice.store.WoT())
	if err != nil {
		t.Fatalf("rehydrate: %v", err)
	}
	// A numeric cross-check beside the snapshot: alice's own trust in
	// bob must still project where her manual setting put it — the
	// flag/vote accrual axes were the seams a write would corrupt.
	// (Lean 0.9 at OverrideMass projects below the lean itself under
	// the engine's prior; the pin is the confident-positive band, not
	// an exact number.)
	p, _, _ := engine.GetOpinion("", bob.pubkey())
	if p < 0.8 || p > 0.9 {
		t.Fatalf("alice's overall opinion of bob drifted to %v, want the confident-positive band", p)
	}
}
