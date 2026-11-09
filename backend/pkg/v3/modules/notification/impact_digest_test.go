package notification_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	notification "nod3zer0/hyfae-v2/backend/pkg/v3/modules/notification"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

type impactUser struct {
	pubkey string
	store  *sqlstore.SQLStore
	handle func(t *testing.T, moduleID, op string, req, resp any)
}

// quietNotification suppresses only the startup/daily worker in this
// operation-focused fixture. A real worker can consume the fixture's new rows
// between seed and explicit refresh, making the returned count timing-dependent.
type quietNotification struct{ notification.Notification }

func (*quietNotification) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID: "notification",
		New: func() module.Module {
			return &quietNotification{}
		},
	}
}

func (*quietNotification) Run(context.Context) error { return nil }

func newImpactUser(t *testing.T) *impactUser {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"notification": (&quietNotification{}).HyfaeModule(),
		"rating":       (&rating.Rating{}).HyfaeModule(),
		"wiki":         (&wiki.Wiki{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(&enginetest.FakeNetwork{}), engine.WithStore(store))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	u := &impactUser{pubkey: id.Signer.Pubkey(), store: store}
	u.handle = func(t *testing.T, moduleID, op string, req, resp any) {
		t.Helper()
		payload, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.Handle(context.Background(), moduleID, op, payload)
		if err != nil {
			t.Fatalf("Handle(%s.%s): %v", moduleID, op, err)
		}
		if resp != nil {
			if err := json.Unmarshal(out, resp); err != nil {
				t.Fatalf("unmarshal %s.%s: %v", moduleID, op, err)
			}
		}
	}
	return u
}

func TestNotification_ImpactDigestCountsExactTrustedAdoptionsOnce(t *testing.T) {
	u := newImpactUser(t)
	ctx := context.Background()
	const (
		bob      = "bob"
		dan      = "dan"
		stranger = "stranger"
	)
	for _, person := range []string{bob, dan} {
		u.handle(t, "rating", "setTrust", rating.SetTrustRequest{Person: person, Score: 0.9}, nil)
	}

	savePost := func(labeler, postID, namespace, value string, createdAt int64) {
		t.Helper()
		if err := u.store.Notes().SaveLabel(ctx, repository.PostLabel{
			PostID: postID, LabelerPubkey: labeler, Namespace: namespace,
			Value: value, CreatedAt: createdAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Exact cw adoption: two friends and one stranger must become 2, not 3.
	for i, labeler := range []string{u.pubkey, bob, dan, stranger} {
		savePost(labeler, "post-cw", "ugc", "cw-graphic", int64(i+1))
	}
	// A near miss is a different contribution, never another adoption.
	savePost(bob, "post-cw", "ugc", "nsfw", 10)
	// Ticket 02's community tags use the same digest as every post label.
	savePost(u.pubkey, "post-tag", "annotation", "tag/rust", 20)
	savePost(bob, "post-tag", "annotation", "tag/rust", 21)
	// Person and media stores participate too.
	for i, labeler := range []string{u.pubkey, bob} {
		if err := u.store.Notes().SavePersonLabel(ctx, repository.PersonLabel{
			SubjectPubkey: "carol", LabelerPubkey: labeler, Namespace: "ugc",
			Value: "spam", CreatedAt: int64(30 + i),
		}); err != nil {
			t.Fatal(err)
		}
		if err := u.store.Notes().SaveMediaLabel(ctx, repository.MediaLabel{
			SHA256: "media-hash", LabelerPubkey: labeler, Namespace: "ugc",
			Value: "nsfw", CreatedAt: int64(40 + i),
		}); err != nil {
			t.Fatal(err)
		}
	}

	var revision wiki.PublishResponse
	u.handle(t, "wiki", "publish", wiki.PublishRequest{Title: "Fix", Content: "corrected"}, &revision)
	u.handle(t, "wiki", "endorse", wiki.EndorseRequest{RevisionID: revision.Revision.ID, Verdict: "endorse"}, nil)
	if err := u.store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: revision.Revision.ID, LabelerPubkey: bob, Verdict: "endorse", CreatedAt: 60,
	}); err != nil {
		t.Fatal(err)
	}
	// A debunk is not an endorsement of the fix.
	if err := u.store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: revision.Revision.ID, LabelerPubkey: dan, Verdict: "debunk", CreatedAt: 61,
	}); err != nil {
		t.Fatal(err)
	}

	run := func() notification.ImpactDigestResponse {
		t.Helper()
		var got notification.ImpactDigestResponse
		u.handle(t, "notification", "refreshImpact", struct{}{}, &got)
		return got
	}
	list := func() []notification.ListItem {
		t.Helper()
		var got notification.ListResponse
		u.handle(t, "notification", "list", notification.ListRequest{}, &got)
		return got.Items
	}

	if got := run(); got.Raised != 5 {
		t.Fatalf("first digest raised %d rows, want post-cw/tag/person/media/wiki = 5", got.Raised)
	}
	rows := list()
	if len(rows) != 5 {
		t.Fatalf("digest list = %d rows, want 5", len(rows))
	}
	byKind := make(map[string]notification.ImpactDigestPayload)
	for _, row := range rows {
		if row.Module != "notification" || row.Type != "impact.adopted" {
			t.Fatalf("row = %s.%s, want private notification.impact.adopted", row.Module, row.Type)
		}
		var payload notification.ImpactDigestPayload
		if err := json.Unmarshal(row.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		byKind[payload.Kind+":"+payload.TargetID+":"+payload.Value] = payload
	}
	if got := byKind["post:post-cw:cw-graphic"].TrustedAdopters; got != 2 {
		t.Fatalf("cw trusted adopters = %d, want 2; stranger excluded", got)
	}
	for _, key := range []string{"post:post-tag:tag/rust", "person:carol:spam", "media:media-hash:nsfw", "wiki:" + revision.Revision.ID + ":endorse"} {
		if got := byKind[key].TrustedAdopters; got != 1 {
			t.Errorf("%s trusted adopters = %d, want Bob only", key, got)
		}
	}
	if got := run(); got.Raised != 0 || len(list()) != 5 {
		t.Fatalf("unchanged recount = %+v rows %d, want no new notification", got, len(list()))
	}
	// An unrelated contribution appears later but does not resurrect any
	// already-notified row; one exact group moves, one row is filed.
	savePost(u.pubkey, "post-tag", "annotation", "tag/go", 70)
	savePost(bob, "post-tag", "annotation", "tag/go", 71)
	if got := run(); got.Raised != 1 || len(list()) != 6 {
		t.Fatalf("new own contribution = %+v rows %d, want one new row", got, len(list()))
	}
}

func TestNotification_ImpactDigestStrangerRingRaisesNothing(t *testing.T) {
	u := newImpactUser(t)
	ctx := context.Background()
	for _, row := range []repository.PostLabel{
		{PostID: "ring", LabelerPubkey: u.pubkey, Namespace: "ugc", Value: "spam", CreatedAt: 1},
		{PostID: "ring", LabelerPubkey: "ring-a", Namespace: "ugc", Value: "spam", CreatedAt: 2},
		{PostID: "ring", LabelerPubkey: "ring-b", Namespace: "ugc", Value: "spam", CreatedAt: 3},
	} {
		if err := u.store.Notes().SaveLabel(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	var got notification.ImpactDigestResponse
	u.handle(t, "notification", "refreshImpact", struct{}{}, &got)
	if got.Raised != 0 {
		t.Fatalf("untrusted ring raised %d rows, want zero", got.Raised)
	}
	snapshot, err := u.store.Notifications().ImpactDigestSnapshot(ctx, u.pubkey)
	if err != nil || len(snapshot) != 1 {
		t.Fatalf("snapshot = %+v, %v; want the group recorded at zero", snapshot, err)
	}
	for _, count := range snapshot {
		if count != 0 {
			t.Fatalf("untrusted ring snapshot count = %d, want 0", count)
		}
	}
}
