package rating_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func mergedTrustScore(t *testing.T, u *user, tag, person string, literal bool) float64 {
	t.Helper()
	var got rating.TrustResponse
	u.handle(t, "rating", "trust", rating.TrustRequest{Tag: tag, Person: person, Literal: literal}, &got)
	return got.Score
}

func TestRating_MergedTrustPoolsManualOverrideWithCompassHistory(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	reader, author := newUser(t, net), newUser(t, net)
	declareTestAlias(t, reader, "go", "golang")
	setAliasingTrust(t, reader, "", author.pubkey(), 0.7)

	var created post.CreateResponse
	author.handle(t, "post", "create", post.CreateRequest{Content: "mixed evidence", Tags: []string{"go"}}, &created)
	reader.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1, Quality: 1}, nil)
	setAliasingTrust(t, reader, "golang", author.pubkey(), 0.9)

	goScore := mergedTrustScore(t, reader, "go", author.pubkey(), true)
	mergedScore := mergedTrustScore(t, reader, "go", author.pubkey(), false)
	if mergedScore <= goScore {
		t.Fatalf("group score %v discards exact-member manual override: literal go %v", mergedScore, goScore)
	}

	setAliasingTrust(t, reader, "golang", author.pubkey(), 0)
	mergedAfterRemoval := mergedTrustScore(t, reader, "go", author.pubkey(), false)
	goAfterRemoval := mergedTrustScore(t, reader, "go", author.pubkey(), true)
	if delta := mergedAfterRemoval - goAfterRemoval; delta > 1e-9 || delta < -1e-9 {
		t.Fatalf("override removal did not restore compass-only score: group %v, literal %v", mergedAfterRemoval, goAfterRemoval)
	}
}

func TestRating_MergedTrustPoolsPeerEvidenceWithPeerCompassHistory(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	reader, author := newUser(t, net), newUser(t, net)
	declareTestAlias(t, reader, "go", "golang")
	const peer = "peer-sender"

	var created post.CreateResponse
	author.handle(t, "post", "create", post.CreateRequest{Content: "mixed peer evidence", Tags: []string{"go"}}, &created)
	if err := reader.store.Ratings().Save(context.Background(), repository.Rating{
		PostID: created.Note.ID, RaterPubkey: peer, AuthorPubkey: author.pubkey(),
		Agreement: 1, Quality: 1, CreatedAt: time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	setAliasingTrust(t, reader, "", peer, 0.9)
	baseline := mergedTrustScore(t, reader, "go", author.pubkey(), false)

	now := time.Now()
	if err := reader.store.WoT().SavePeerCells(context.Background(), peer,
		[]wot.PeerCell{{Sender: peer, Tag: "golang", Target: author.pubkey(),
			Ev: wot.Evidence{R: 1.8, W: 0.2}, Stamp: now, LastSeen: now}}); err != nil {
		t.Fatal(err)
	}
	withPeerEvidence := mergedTrustScore(t, reader, "go", author.pubkey(), false)
	if withPeerEvidence <= baseline {
		t.Fatalf("group score %v discards peer evidence beside rating history: baseline %v", withPeerEvidence, baseline)
	}
}
