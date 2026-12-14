package noticetrust

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// fixedNow anchors every clock read in this file: the TTL arithmetic and
// the decay stamps must describe one timeline or the verdict table lies.
var fixedNow = time.Unix(1700000000, 0)

// stubResolver is the resolve half's test double, shaped exactly like the
// seam contract: found=true carries the note, found=false with nil error
// is definitive absence, error is inconclusive.
type stubResolver struct {
	note  network.Note
	found bool
	err   error

	calls int
}

func (s *stubResolver) ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error) {
	s.calls++
	return s.note, s.found, s.err
}

func newTestModule(t *testing.T) (*NoticeTrust, *sqlstore.SQLStore) {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	n := &NoticeTrust{
		self:     "me",
		wotStore: store.WoT(),
		now:      func() time.Time { return fixedNow },
		held:     make(map[string]*heldNotice),
	}
	return n, store
}

// noticeEvent signs a PostNotice into a deliverable event, the wire shape
// SignNote produces.
func noticeEvent(t *testing.T, signer identity.Signer, notice network.PostNotice, at time.Time) *nostr.Event {
	t.Helper()
	note := notice.ToNote(social.Contact{Node: social.NewNode(signer.Pubkey(), "")})
	note.Timestamp = at
	signed, err := network.SignNote(signer, note)
	if err != nil {
		t.Fatalf("SignNote: %v", err)
	}
	var evt nostr.Event
	if err := json.Unmarshal(signed.Raw, &evt); err != nil {
		t.Fatalf("unmarshal signed notice: %v", err)
	}
	return &evt
}

// axisCell reads the store's fn:notifications row for a forwarder.
func axisCell(t *testing.T, store *sqlstore.SQLStore, pubkey string) wot.Evidence {
	t.Helper()
	vector, err := store.WoT().LoadSelfVector(context.Background())
	if err != nil {
		t.Fatalf("LoadSelfVector: %v", err)
	}
	return vector[NoticeTrustTag][pubkey]
}

func TestVerdictFor(t *testing.T) {
	notice := network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}
	for _, tc := range []struct {
		name    string
		found   bool
		signer  string
		age     time.Duration
		want    auditVerdict
		because string
	}{
		{"found signed by claimed author verifies", true, "carol", 0, verdictVerified, "existence plus signature is the whole audit"},
		{"found signed by someone else is fake immediately", true, "imposter", 0, verdictFake, "false attribution needs no TTL grace"},
		{"found-but-stale still verifies", true, "carol", 2 * network.NoticeAuditTTL, verdictVerified, "stale-but-real is not lying"},
		{"unresolvable inside the TTL is inconclusive", false, "", time.Hour, verdictPending, "in flight is not a lie"},
		{"unresolvable past the TTL is fake", false, "", 2 * network.NoticeAuditTTL, verdictFake, "the TTL is when absence becomes testimony"},
		{"unresolvable exactly at the TTL is fake", false, "", network.NoticeAuditTTL, verdictFake, "at-or-past the TTL audits decisively"},
		{"undated unresolvable stays inconclusive", false, "", 0, verdictPending, "no claim time, no verdict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := verdictFor(notice, tc.found, tc.signer, tc.age)
			if got != tc.want {
				t.Fatalf("verdictFor(found=%v signer=%q age=%v) = %v, want %v — %s",
					tc.found, tc.signer, tc.age, got, tc.want, tc.because)
			}
		})
	}
}

// TestAccrueWritesOnlyTheNoticeAxis pins the axis isolation: the accrual
// reads the decayed current cell and adds the verdict on fn:notifications
// alone — no empty-tag (global) row, no neighboring expertise axis, ever.
func TestAccrueWritesOnlyTheNoticeAxis(t *testing.T) {
	n, store := newTestModule(t)
	ctx := context.Background()

	if err := n.ReportVerifiedNotice(ctx, "fwd"); err != nil {
		t.Fatalf("ReportVerifiedNotice: %v", err)
	}
	if err := n.ReportFakeNotice(ctx, "fwd"); err != nil {
		t.Fatalf("ReportFakeNotice: %v", err)
	}

	cell := axisCell(t, store, "fwd")
	if cell.R != verifiedNoticeCreditMass || cell.W != fakeNoticePenaltyMass {
		t.Fatalf("fn:notifications cell = %+v, want R=%v W=%v (credit then penalty accumulate)",
			cell, verifiedNoticeCreditMass, fakeNoticePenaltyMass)
	}
	vector, err := store.WoT().LoadSelfVector(ctx)
	if err != nil {
		t.Fatalf("LoadSelfVector: %v", err)
	}
	if len(vector[""]) != 0 {
		t.Fatalf("global axis rows = %+v, want none — the notice audit must never touch global trust", vector[""])
	}
	if len(vector["fn:fact-checking"]) != 0 {
		t.Fatalf("fn:fact-checking rows = %+v, want none — axes are free-form tags, not shared columns", vector["fn:fact-checking"])
	}

	// The module's own read: the net position after credit-then-penalty is
	// P=(1+1)/(1+5+2)=1/4, and an unknown pubkey is honestly absent.
	if score, found := n.Score(ctx, "fwd"); !found || score < 0.25-1e-9 || score > 0.25+1e-9 {
		t.Fatalf("Score(fwd) = (%v, %v), want (1/4, true)", score, found)
	}
	if score, found := n.Score(ctx, "stranger"); found || score != 0 {
		t.Fatalf("Score(stranger) = (%v, %v), want (0, false) — absent means absent", score, found)
	}
}

// TestApplyAuditDecidesAndDedups walks the audit funnel: both triggers
// converge here, the verdict writes once per edition, and an
// already-decided edition neither re-earns nor re-loses evidence.
func TestApplyAuditDecidesAndDedups(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		found    bool
		signer   string
		noticed  time.Time
		want     auditVerdict
		wantMass float64
	}{
		{"verified earns R×1", true, "carol", fixedNow.Add(-time.Hour), verdictVerified, verifiedNoticeCreditMass},
		{"fake past TTL costs W×5", false, "", fixedNow.Add(-2 * network.NoticeAuditTTL), verdictFake, fakeNoticePenaltyMass},
		{"false attribution costs W×5 immediately", true, "imposter", fixedNow.Add(-time.Hour), verdictFake, fakeNoticePenaltyMass},
		{"young unresolvable stays pending", false, "", fixedNow.Add(-time.Hour), verdictPending, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, store := newTestModule(t)
			verdict, applied, err := n.applyAudit(ctx, network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, tc.found, tc.signer, tc.noticed)
			if err != nil {
				t.Fatalf("applyAudit: %v", err)
			}
			if verdict != tc.want || applied != (tc.want != verdictPending) {
				t.Fatalf("applyAudit = (%v, applied=%v), want (%v, applied=%v)", verdict, applied, tc.want, tc.want != verdictPending)
			}
			if mass := axisCell(t, store, "fwd").Mass(); mass != tc.wantMass {
				t.Fatalf("accrued mass = %v, want %v", mass, tc.wantMass)
			}
		})
	}

	// A stale-post payload must not shortcut the TTL: the claim's age
	// anchor is the notice edition's own event time, never the payload's
	// PublishedAt — a notice about an old post is a fresh claim.
	t.Run("old-post notice claimed recently stays pending", func(t *testing.T) {
		n, store := newTestModule(t)
		verdict, applied, err := n.applyAudit(ctx,
			network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1", PublishedAt: fixedNow.Add(-2 * network.NoticeAuditTTL)},
			false, "", fixedNow.Add(-time.Hour))
		if err != nil {
			t.Fatalf("applyAudit: %v", err)
		}
		if verdict != verdictPending || applied {
			t.Fatalf("applyAudit = (%v, applied=%v), want (pending, applied=false) — the payload's publish time is not the claim's age", verdict, applied)
		}
		if cell := axisCell(t, store, "fwd"); cell.Mass() != 0 {
			t.Fatalf("accrued mass = %v, want 0", cell.Mass())
		}
	})

	// Dedup: the same edition audited twice applies once.
	n, store := newTestModule(t)
	notice := network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1", PublishedAt: fixedNow.Add(-2 * network.NoticeAuditTTL)}
	if _, applied, _ := n.applyAudit(ctx, notice, false, "", notice.PublishedAt); !applied {
		t.Fatal("first audit of a past-TTL notice did not apply")
	}
	verdict, applied, err := n.applyAudit(ctx, notice, true, "carol", notice.PublishedAt)
	if err != nil {
		t.Fatalf("second applyAudit: %v", err)
	}
	if verdict != verdictFake || applied {
		t.Fatalf("second audit = (%v, applied=%v), want (fake, applied=false) — one edition, one verdict", verdict, applied)
	}
	if cell := axisCell(t, store, "fwd"); cell.W != fakeNoticePenaltyMass || cell.R != 0 {
		t.Fatalf("cell after dedup = %+v, want W=%v R=0 — the later resolve must not rewrite history", cell, fakeNoticePenaltyMass)
	}

	// A stale resolve-on-act against a superseded worklist still audits its
	// own edition (a distinct claim), and the held edition stays pending.
	n, store = newTestModule(t)
	n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-2"}, fixedNow)
	if _, applied, _ := n.applyAudit(ctx, network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, false, "", fixedNow.Add(-2*network.NoticeAuditTTL)); !applied {
		t.Fatal("audit of the superseded edition did not apply")
	}
	entry := n.held["fwd\x00carol"]
	if entry.notice.PostID != "post-2" || entry.verdict != verdictPending {
		t.Fatalf("held entry = (%s, %v), want (post-2, pending) — the newer edition keeps its own audit state", entry.notice.PostID, entry.verdict)
	}
	if mass := axisCell(t, store, "fwd").Mass(); mass != fakeNoticePenaltyMass {
		t.Fatalf("superseded edition's mass = %v, want %v", mass, fakeNoticePenaltyMass)
	}
}

// TestHoldCollapsesEditions pins the worklist's replaceable-latest shape:
// latest edition per (forwarder, author) pair wins, and a republished
// edition of an already-decided post keeps its verdict.
func TestHoldCollapsesEditions(t *testing.T) {
	n, _ := newTestModule(t)

	n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow)
	entry := n.held["fwd\x00carol"]
	if entry == nil || entry.notice.PostID != "post-1" || entry.verdict != verdictPending {
		t.Fatalf("first Hold = %+v, want post-1 pending", entry)
	}

	// A republished edition of the same post keeps the decided verdict.
	entry.verdict = verdictVerified
	n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow.Add(time.Minute))
	if entry := n.held["fwd\x00carol"]; entry.verdict != verdictVerified || entry.noticedAt != fixedNow.Add(time.Minute) {
		t.Fatalf("republished edition = (verdict %v, at %v), want verdict kept and timestamp refreshed", entry.verdict, entry.noticedAt)
	}

	// A new post resets the audit state: a new claim is a new audit.
	n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-2"}, fixedNow.Add(2*time.Minute))
	if entry := n.held["fwd\x00carol"]; entry.notice.PostID != "post-2" || entry.verdict != verdictPending {
		t.Fatalf("new edition = (%s, %v), want (post-2, pending)", entry.notice.PostID, entry.verdict)
	}

	// Relay legs can replay an older replaceable edition after the newer
	// one. It must not move the worklist back to the old post.
	n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow.Add(time.Minute))
	if entry := n.held["fwd\x00carol"]; entry.notice.PostID != "post-2" || entry.noticedAt != fixedNow.Add(2*time.Minute) {
		t.Fatalf("older replay = (%s, %v), want latest (post-2, %v) preserved", entry.notice.PostID, entry.noticedAt, fixedNow.Add(2*time.Minute))
	}
}

// TestSweepSamplesAndAudits pins the sampler: a low-rate random minority
// of the pending worklist is re-checked per sweep, decided editions are
// never re-checked, an errored resolve is inconclusive, and a nil resolver
// means nothing is asked.
func TestSweepSamplesAndAudits(t *testing.T) {
	originalRand := auditRand
	t.Cleanup(func() { auditRand = originalRand })
	ctx := context.Background()

	restore := func(n *NoticeTrust, draw float64) *stubResolver {
		t.Helper()
		auditRand = func() float64 { return draw }
		resolver := &stubResolver{}
		n.resolve = resolver
		return resolver
	}

	t.Run("sampled notice is resolved and verified", func(t *testing.T) {
		n, store := newTestModule(t)
		resolver := restore(n, 0.01)
		resolver.note = network.Note{Author: social.Contact{Node: social.NewNode("carol", "")}}
		resolver.found = true
		n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow)

		n.sweep(ctx)

		if resolver.calls != 1 {
			t.Fatalf("resolver calls = %d, want 1", resolver.calls)
		}
		if cell := axisCell(t, store, "fwd"); cell.R != verifiedNoticeCreditMass {
			t.Fatalf("cell = %+v, want R=%v", cell, verifiedNoticeCreditMass)
		}
		if entry := n.held["fwd\x00carol"]; entry.verdict != verdictVerified {
			t.Fatalf("held verdict = %v, want verified", entry.verdict)
		}
	})

	t.Run("unsampled notice is untouched", func(t *testing.T) {
		n, store := newTestModule(t)
		resolver := restore(n, 0.99)
		n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow)

		n.sweep(ctx)

		if resolver.calls != 0 {
			t.Fatalf("resolver calls = %d, want 0 — a draw at or above the rate does not sample", resolver.calls)
		}
		if cell := axisCell(t, store, "fwd"); cell.Mass() != 0 {
			t.Fatalf("cell = %+v, want empty", cell)
		}
	})

	t.Run("draw at exactly the rate does not sample", func(t *testing.T) {
		// Boundary check: sampling is draw < rate, so a draw at equality
		// skips — pinning the comparison shape the rate's meaning rides on.
		n, _ := newTestModule(t)
		resolver := restore(n, network.NoticeAuditSamplingRate)
		n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow)

		n.sweep(ctx)

		if resolver.calls != 0 {
			t.Fatalf("resolver calls = %d, want 0 at the boundary draw", resolver.calls)
		}
	})

	t.Run("errored resolve is inconclusive", func(t *testing.T) {
		n, store := newTestModule(t)
		resolver := restore(n, 0.01)
		resolver.err = context.DeadlineExceeded
		n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow.Add(-2*network.NoticeAuditTTL))

		n.sweep(ctx)

		if cell := axisCell(t, store, "fwd"); cell.Mass() != 0 {
			t.Fatalf("cell = %+v, want empty — could not ask is not an answer", cell)
		}
		if entry := n.held["fwd\x00carol"]; entry.verdict != verdictPending {
			t.Fatalf("held verdict = %v, want pending", entry.verdict)
		}
	})

	t.Run("decided editions are never re-checked", func(t *testing.T) {
		n, _ := newTestModule(t)
		resolver := restore(n, 0.01)
		n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow)
		n.held["fwd\x00carol"].verdict = verdictFake

		n.sweep(ctx)

		if resolver.calls != 0 {
			t.Fatalf("resolver calls = %d, want 0 — a decided edition is off the worklist", resolver.calls)
		}
	})

	t.Run("nil resolver asks nothing", func(t *testing.T) {
		n, _ := newTestModule(t)
		auditRand = func() float64 { return 0.01 }
		n.Hold(network.PostNotice{From: "fwd", Author: "carol", PostID: "post-1"}, fixedNow)

		n.sweep(ctx) // must not panic and must leave the notice held
		if entry := n.held["fwd\x00carol"]; entry.verdict != verdictPending {
			t.Fatalf("held verdict = %v, want pending", entry.verdict)
		}
	})
}

// TestIntakeHoldsNoticeEditions pins the subscription: a well-formed
// foreign notice is held with its event time, a malformed one is ignored,
// and the node's own notices are never audited.
func TestIntakeHoldsNoticeEditions(t *testing.T) {
	n, _ := newTestModule(t)
	sub := n.Subscriptions()[0]
	ctx := module.NewContext(module.ContextParams{Now: func() time.Time { return fixedNow }})

	foreign, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	evt := noticeEvent(t, foreign.Signer, network.PostNotice{From: foreign.Signer.Pubkey(), Author: "carol", PostID: "post-1"}, fixedNow)
	if err := sub.Handle(ctx, evt); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	entry := n.held[foreign.Signer.Pubkey()+"\x00carol"]
	if entry == nil || entry.notice.PostID != "post-1" || !entry.noticedAt.Equal(fixedNow) {
		t.Fatalf("held entry = %+v, want post-1 anchored at the event time", entry)
	}

	// A notice without a concrete post ID gives the audit nothing to check;
	// ParsePostNotice rejects it and nothing is held.
	blank := noticeEvent(t, foreign.Signer, network.PostNotice{From: foreign.Signer.Pubkey(), Author: "carol"}, fixedNow)
	if err := sub.Handle(ctx, blank); err != nil {
		t.Fatalf("Handle(blank): %v", err)
	}
	if got := len(n.held); got != 1 {
		t.Fatalf("held pairs = %d, want 1 after a malformed notice", got)
	}

	// Own notices are skipped — the node does not audit itself.
	own := noticeEvent(t, stubSigner{pubkey: n.self}, network.PostNotice{From: n.self, Author: "carol", PostID: "post-9"}, fixedNow)
	if err := sub.Handle(ctx, own); err != nil {
		t.Fatalf("Handle(own): %v", err)
	}
	if got := len(n.held); got != 1 {
		t.Fatalf("held pairs = %d, want 1 after own notice", got)
	}
}

// stubSigner signs events under a fixed pubkey without a real keypair —
// the intake path only reads PubKey, never verifies, so the crypto ports
// error out and would fail loudly if anything ever called them.
type stubSigner struct{ pubkey string }

func (s stubSigner) Pubkey() string { return s.pubkey }
func (s stubSigner) Sign(evt *nostr.Event) error {
	evt.ID = "stub-" + evt.Content
	return nil
}
func (s stubSigner) Encrypt(_, _ string) (string, error) {
	return "", fmt.Errorf("stubSigner: encrypt is not part of the intake path")
}
func (s stubSigner) Decrypt(_, _ string) (string, error) {
	return "", fmt.Errorf("stubSigner: decrypt is not part of the intake path")
}
