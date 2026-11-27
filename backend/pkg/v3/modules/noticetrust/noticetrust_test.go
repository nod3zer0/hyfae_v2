package noticetrust_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	noticetrust "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine — noticetrust and rating both
// registered, since the audit's whole point is writing the axis through
// rating's live evidence seam.
type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
	net    *enginetest.RecordingNet
}

func newUser(t *testing.T, net *enginetest.RecordingNet) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"rating":      (&rating.Rating{}).HyfaeModule(),
		"noticetrust": (&noticetrust.NoticeTrust{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	return &user{id: id, store: store, engine: e, net: net}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, mod, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), mod, op, payload)
	if err != nil {
		t.Fatalf("Handle(%s.%s): %v", mod, op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

// withShortDebounce shortens rating.TrustShareDebounce for the duration of
// a test — set before any engine constructs, the same discipline rating's
// own tests keep.
func withShortDebounce(t *testing.T) {
	t.Helper()
	original := rating.TrustShareDebounce
	rating.TrustShareDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rating.TrustShareDebounce = original })
}

// audit asks the audit op to judge one resolve outcome.
func audit(t *testing.T, u *user, req noticetrust.AuditRequest) noticetrust.AuditResponse {
	t.Helper()
	var resp noticetrust.AuditResponse
	u.handle(t, "noticetrust", "audit", req, &resp)
	return resp
}

// axisScore reads the store's projected fn:notifications score for pubkey
// the way any read-side consumer would: rehydrate and project.
func axisScore(t *testing.T, u *user, tag, pubkey string) (float64, bool) {
	t.Helper()
	eng, err := wot.Rehydrate(context.Background(), u.store.WoT())
	if err != nil {
		t.Fatalf("Rehydrate: %v", err)
	}
	return eng.GetScore(tag, pubkey)
}

// noticeEvent signs a PostNotice into a deliverable event.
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

// TestNoticeTrust_FakeNoticePenalizesOnlyTheNoticeAxis pins the asymmetry's
// penalty half end to end: the audit op's fake verdict moves the
// forwarder's fn:notifications standing well under the base rate, while
// the global axis and the neighboring expertise axis never learn anything.
func TestNoticeTrust_FakeNoticePenalizesOnlyTheNoticeAxis(t *testing.T) {
	u := newUser(t, enginetest.NewRecordingNet())
	bob := foreignPubkey(t)

	resp := audit(t, u, noticetrust.AuditRequest{
		Forwarder: bob, Author: "carol", PostID: "post-1",
		NoticedAt: time.Now().Add(-2 * network.NoticeAuditTTL),
	})
	if resp.Verdict != "fake" || !resp.Applied {
		t.Fatalf("audit = %+v, want fake applied", resp)
	}

	score, found := axisScore(t, u, noticetrust.NoticeTrustTag, bob)
	if !found {
		t.Fatal("fn:notifications position missing after a fake verdict")
	}
	if want := 1.0 / 7.0; score < want-1e-9 || score > want+1e-9 {
		t.Fatalf("fn:notifications score = %v, want %v (W=5 against the W=2 prior)", score, want)
	}
	if _, found := axisScore(t, u, "", bob); found {
		t.Fatal("global axis learned something — the notice audit must never touch global trust")
	}
	if _, found := axisScore(t, u, "fn:fact-checking", bob); found {
		t.Fatal("fn:fact-checking learned something — axes are free-form tags, not shared columns")
	}
}

// TestNoticeTrust_VerifiedNoticeClearsTheAdoptionLine pins the credit half:
// one verified notice earns R×1, whose projection (R+1)/(R+W+2) = 2/3
// clears the ServingTrustLine the covered-set gate adopts at — the exact
// bootstrap the gate's fail-closed absence read needs.
func TestNoticeTrust_VerifiedNoticeClearsTheAdoptionLine(t *testing.T) {
	u := newUser(t, enginetest.NewRecordingNet())
	bob := foreignPubkey(t)

	resp := audit(t, u, noticetrust.AuditRequest{
		Forwarder: bob, Author: "carol", PostID: "post-1",
		Found: true, SignerPubkey: "carol",
	})
	if resp.Verdict != "verified" || !resp.Applied {
		t.Fatalf("audit = %+v, want verified applied", resp)
	}

	score, found := axisScore(t, u, noticetrust.NoticeTrustTag, bob)
	if !found {
		t.Fatal("fn:notifications position missing after a verified verdict")
	}
	if want := 2.0 / 3.0; score < want-1e-9 || score > want+1e-9 {
		t.Fatalf("fn:notifications score = %v, want %v (R=1 against the W=2 prior)", score, want)
	}
	if score < network.ServingTrustLine {
		t.Fatalf("score %v under the adoption line %v — one verified notice must clear the gate", score, network.ServingTrustLine)
	}
	if _, found := axisScore(t, u, "", bob); found {
		t.Fatal("global axis learned something — the notice audit must never touch global trust")
	}
}

// TestNoticeTrust_AuditRidesTheTrustShare pins the no-extra-wiring claim at
// the wire: after the audit writes the axis through rating's live seam, the
// ordinary debounced kind:8803 trust share carries the fn:notifications row
// — peers inherit co-followers' forwarder verdicts with nothing new
// published, formatted, or routed.
func TestNoticeTrust_AuditRidesTheTrustShare(t *testing.T) {
	withShortDebounce(t)
	net := enginetest.NewRecordingNet()
	u := newUser(t, net)
	bob := foreignPubkey(t)

	audit(t, u, noticetrust.AuditRequest{
		Forwarder: bob, Author: "carol", PostID: "post-1",
		NoticedAt: time.Now().Add(-2 * network.NoticeAuditTTL),
	})

	var share *nostr.Event
	deadline := time.Now().Add(5 * rating.TrustShareDebounce)
	for time.Now().Before(deadline) {
		for _, evt := range net.OfKind(8803) {
			share = &evt
		}
		if share != nil {
			break
		}
		time.Sleep(rating.TrustShareDebounce / 4)
	}
	if share == nil {
		t.Fatal("no kind:8803 trust share published after the audit")
	}
	// The share's wire format is trust-share-slices' v2: stamped cells in
	// one of two roles. A partial share carries the freshest cells,
	// stamp-descending; the audit's penalty must ride as one cell.
	var payload struct {
		Mode  string `json:"mode"`
		Cells []struct {
			Tag    string  `json:"tag"`
			Target string  `json:"target"`
			R      float64 `json:"r"`
			W      float64 `json:"w"`
			Stamp  int64   `json:"stamp"`
		} `json:"cells"`
	}
	if err := json.Unmarshal([]byte(share.Content), &payload); err != nil {
		t.Fatalf("unmarshal trust share: %v", err)
	}
	var cell *struct {
		Tag    string  `json:"tag"`
		Target string  `json:"target"`
		R      float64 `json:"r"`
		W      float64 `json:"w"`
		Stamp  int64   `json:"stamp"`
	}
	for i := range payload.Cells {
		if payload.Cells[i].Tag == noticetrust.NoticeTrustTag && payload.Cells[i].Target == bob {
			cell = &payload.Cells[i]
		}
	}
	if cell == nil {
		t.Fatalf("trust share carries no fn:notifications cell for %s: mode=%s cells=%d",
			bob[:8], payload.Mode, len(payload.Cells))
	}
	if cell.W != 5 {
		t.Fatalf("shared fn:notifications cell = %+v, want the W=5 penalty", cell)
	}
}

// TestNoticeTrust_IntakeAnchorsTheClaimAge pins the intake's TTL anchor
// end to end: a notice delivered over the wire is held with its event
// time, so a later resolve-on-act that carries no timestamp of its own
// still ages from the claim — an old notice resolves to a verdict, not to
// a perpetual maybe.
func TestNoticeTrust_IntakeAnchorsTheClaimAge(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u := newUser(t, net)
	bob, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	claimed := time.Now().Add(-2 * network.NoticeAuditTTL)
	u.engine.DeliverEvent(noticeEvent(t, bob.Signer, network.PostNotice{
		From: bob.Signer.Pubkey(), Author: "carol", PostID: "post-1",
	}, claimed))

	// No NoticedAt: the held edition's event time is the only anchor, and
	// the TTL has passed, so unresolvable resolves to fake.
	resp := audit(t, u, noticetrust.AuditRequest{
		Forwarder: bob.Signer.Pubkey(), Author: "carol", PostID: "post-1",
	})
	if resp.Verdict != "fake" || !resp.Applied {
		t.Fatalf("audit = %+v, want fake applied from the held edition's age", resp)
	}
}

func foreignPubkey(t *testing.T) string {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	return id.Signer.Pubkey()
}
