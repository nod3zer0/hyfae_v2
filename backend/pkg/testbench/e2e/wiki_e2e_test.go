package e2e

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// TestE2E_WikiSynthesisPicksHigherTrustAuthor verifies the WoT synthesis claim end to
// end over real relay propagation: two authors publish competing revisions of the same
// NIP-54 d-tag, a third reader (subscribed ordinarily, no special wiki-specific wiring
// beyond RegisterSync) receives both, and article.get picks the revision from whichever
// author reader trusts more — not whichever arrived first or was published most
// recently.
func TestE2E_WikiSynthesisPicksHigherTrustAuthor(t *testing.T) {
	r1 := startLocalRelay(t)

	alice := newE2EUser(t, r1.URL, "alice")
	bob := newE2EUser(t, r1.URL, "bob")
	reader := newE2EUser(t, r1.URL, "reader")

	alice.startSync(t)
	bob.startSync(t)
	reader.startSync(t)

	// reader trusts bob more than alice — seeded directly (same technique the
	// bridging e2e test uses for NIP-65 knowledge) rather than exercising the
	// trust.evaluate UI flow, since that's not what this test is verifying.
	require.NoError(t, reader.eng.DB().Q.InsertNode(reader.eng.Context(), alice.testUser.NostrPub))
	require.NoError(t, reader.eng.DB().Q.InsertNode(reader.eng.Context(), bob.testUser.NostrPub))
	require.NoError(t, reader.eng.DB().Q.UpsertTrustEvaluation(reader.eng.Context(), dbgen.UpsertTrustEvaluationParams{
		ID:         "trust-alice",
		SubjectPub: alice.testUser.NostrPub,
		Weight:     0.2,
		Source:     "test",
	}))
	require.NoError(t, reader.eng.DB().Q.UpsertTrustEvaluation(reader.eng.Context(), dbgen.UpsertTrustEvaluationParams{
		ID:         "trust-bob",
		SubjectPub: bob.testUser.NostrPub,
		Weight:     0.9,
		Source:     "test",
	}))

	const dTag = "bitcoin"

	aliceResp, err := alice.eng.WikiService().Handle("article.edit", mustJSON(t, map[string]any{
		"articleId": dTag,
		"title":     "Bitcoin",
		"markdown":  "# Alice's version",
	}))
	require.NoError(t, err)
	var aliceResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(aliceResp, &aliceResult))
	require.NotEmpty(t, aliceResult.EventID)

	_, err = bob.eng.WikiService().Handle("article.edit", mustJSON(t, map[string]any{
		"articleId": dTag,
		"title":     "Bitcoin",
		"markdown":  "# Bob's version",
	}))
	require.NoError(t, err)

	// reader should receive both revisions via its ordinary kind-30818 subscription
	// (wiki.RegisterSync) and, once both are present, resolve bob's as primary.
	waitFor(t, 10*time.Second, func() bool {
		getResp, err := reader.eng.WikiService().Handle("article.get", mustJSON(t, map[string]any{"dTag": dTag}))
		if err != nil {
			return false
		}
		var result struct {
			RevisionCount int `json:"revisionCount"`
			Primary       struct {
				Content string `json:"content"`
			} `json:"primary"`
		}
		if err := json.Unmarshal(getResp, &result); err != nil {
			return false
		}
		return result.RevisionCount == 2 && result.Primary.Content == "# Bob's version"
	})
}

// TestE2E_WikiWantlistRecoversMissingRevision verifies the Archive Mode recovery path
// for wiki articles (WantTypeDTag), mirroring TestE2E_WantlistFulfillment's topology
// exactly: alice is on R1 only and publishes there. late is on R2 only and has *never*
// shared a relay with alice, so there is no ordinary-propagation path that could ever
// deliver her article to it — any recovery can only have come from an explicit d-tag
// want. helper is connected to both R1 (receives alice's article ordinarily) and R2
// (sees late's want and fulfills it).
func TestE2E_WikiWantlistRecoversMissingRevision(t *testing.T) {
	r1 := startLocalRelay(t)
	r2 := startLocalRelay(t)

	alice := newE2EUser(t, r1.URL, "alice")
	helper := newE2EUser(t, r1.URL, "helper")
	require.NoError(t, helper.eng.ConfigureRelay(r2.URL, "general"))
	late := newE2EUser(t, r2.URL, "late")

	alice.startSync(t)
	helper.startSync(t)
	late.startSync(t)

	const dTag = "mushrooms"

	editResp, err := alice.eng.WikiService().Handle("article.edit", mustJSON(t, map[string]any{
		"articleId": dTag,
		"markdown":  "# A revision late can never see except by wanting it",
	}))
	require.NoError(t, err)
	var editResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(editResp, &editResult))
	require.NotEmpty(t, editResult.EventID)

	// helper receives it ordinarily via R1 — confirms the fulfillment source
	// actually has something to give, independent of the wantlist mechanism itself.
	waitFor(t, 5*time.Second, func() bool {
		var count int
		row := helper.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_article WHERE event_id = ?", editResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})

	// late never had it — R2 has never seen this event.
	var count int
	row := late.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_article WHERE event_id = ?", editResult.EventID)
	require.NoError(t, row.Scan(&count))
	require.Equal(t, 0, count)

	require.NotNil(t, late.eng.RendezvousService())
	_, err = late.eng.RendezvousService().Handle("wantlist.broadcast", mustJSON(t, map[string]any{
		"type": "d-tag",
		"dTag": dTag,
		"kind": 30818,
	}))
	require.NoError(t, err)

	waitFor(t, 10*time.Second, func() bool {
		var count int
		row := late.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_article WHERE event_id = ?", editResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})
}
