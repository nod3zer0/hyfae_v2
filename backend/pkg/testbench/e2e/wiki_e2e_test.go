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

// TestE2E_WikiMergeRequestProposeAcceptApply verifies the full "fork -> edit -> publish
// back" loop end to end over real relay propagation: bob forks alice's article, publishes
// his edit under his own pubkey (article.fork, unconditional per NIP-54), then proposes
// it back to alice as a kind:818 merge request. Alice sees the incoming request (with the
// base/proposed content already joined in, so she can diff without a second round trip),
// accepts it (a NIP-25 kind-7 reaction bob must receive), and separately publishes the
// proposed content as her own new head (the frontend's "Apply to my article" action) -
// merge-request acceptance itself never auto-merges content, per NIP-54.
func TestE2E_WikiMergeRequestProposeAcceptApply(t *testing.T) {
	r1 := startLocalRelay(t)

	alice := newE2EUser(t, r1.URL, "alice")
	bob := newE2EUser(t, r1.URL, "bob")

	alice.startSync(t)
	bob.startSync(t)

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

	// bob needs alice's revision locally before he can fork it.
	waitFor(t, 5*time.Second, func() bool {
		var count int
		row := bob.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_article WHERE event_id = ?", aliceResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})

	bobForkResp, err := bob.eng.WikiService().Handle("article.fork", mustJSON(t, map[string]any{
		"dTag":            dTag,
		"title":           "Bitcoin",
		"markdown":        "# Alice's version, with Bob's correction",
		"forkOfEventId":   aliceResult.EventID,
		"forkOfAuthorPub": alice.testUser.NostrPub,
	}))
	require.NoError(t, err)
	var bobForkResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(bobForkResp, &bobForkResult))
	require.NotEmpty(t, bobForkResult.EventID)

	proposeResp, err := bob.eng.WikiService().Handle("wiki.propose_merge", mustJSON(t, map[string]any{
		"targetDTag":      dTag,
		"targetAuthorPub": alice.testUser.NostrPub,
		"baseEventId":     aliceResult.EventID,
		"proposedEventId": bobForkResult.EventID,
		"message":         "Fixed a factual error in the intro",
	}))
	require.NoError(t, err)
	var mrResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(proposeResp, &mrResult))
	require.NotEmpty(t, mrResult.EventID)

	// alice should see the merge request as incoming, with base/proposed content
	// already joined so she can diff without a second round trip.
	waitFor(t, 10*time.Second, func() bool {
		listResp, err := alice.eng.WikiService().Handle("wiki.list_merge_requests", mustJSON(t, map[string]any{"direction": "incoming"}))
		if err != nil {
			return false
		}
		var result struct {
			Items []struct {
				EventID         string `json:"eventId"`
				ProposedContent string `json:"proposedContent"`
				Verdict         string `json:"verdict"`
			} `json:"items"`
		}
		if err := json.Unmarshal(listResp, &result); err != nil {
			return false
		}
		for _, item := range result.Items {
			if item.EventID == mrResult.EventID {
				return item.ProposedContent == "# Alice's version, with Bob's correction" && item.Verdict == "pending"
			}
		}
		return false
	})

	_, err = alice.eng.WikiService().Handle("wiki.respond_merge", mustJSON(t, map[string]any{
		"mrEventId": mrResult.EventID,
		"verdict":   "accept",
	}))
	require.NoError(t, err)

	// bob should learn his proposal was accepted via the NIP-25 reaction, and alice's
	// own outgoing view (as the target, not proposer, so this checks the incoming list
	// reflects her own response) should also show it accepted.
	waitFor(t, 10*time.Second, func() bool {
		listResp, err := bob.eng.WikiService().Handle("wiki.list_merge_requests", mustJSON(t, map[string]any{"direction": "outgoing"}))
		if err != nil {
			return false
		}
		var result struct {
			Items []struct {
				EventID string `json:"eventId"`
				Verdict string `json:"verdict"`
			} `json:"items"`
		}
		if err := json.Unmarshal(listResp, &result); err != nil {
			return false
		}
		for _, item := range result.Items {
			if item.EventID == mrResult.EventID {
				return item.Verdict == "accept"
			}
		}
		return false
	})

	// Accepting never auto-merges content - alice must still explicitly publish the
	// proposed content as her own new head (the frontend's "Apply to my article" step).
	// Sleep past the current wall-clock second first: wiki_article_head's upsert is
	// created_at-guarded with a strict ">" (see UpsertWikiArticleHead), and Nostr
	// timestamps are second-granularity, so a same-second second edit wouldn't move the
	// head - a pre-existing property of ordinary re-edits too, not specific to merge
	// requests, but this test runs fast enough to hit it without the sleep.
	time.Sleep(1100 * time.Millisecond)
	applyResp, err := alice.eng.WikiService().Handle("article.edit", mustJSON(t, map[string]any{
		"articleId": dTag,
		"title":     "Bitcoin",
		"markdown":  "# Alice's version, with Bob's correction",
	}))
	require.NoError(t, err)
	var applyResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(applyResp, &applyResult))

	var headEventID string
	row := alice.eng.DB().SQL().QueryRow(
		"SELECT event_id FROM wiki_article_head WHERE d_tag = ? AND author_pub = ?",
		dTag, alice.testUser.NostrPub,
	)
	require.NoError(t, row.Scan(&headEventID))
	require.Equal(t, applyResult.EventID, headEventID, "alice's own head should now point at the applied revision")

	getResp, err := alice.eng.WikiService().Handle("article.get", mustJSON(t, map[string]any{"dTag": dTag}))
	require.NoError(t, err)
	var getResult struct {
		Primary struct {
			Content string `json:"content"`
		} `json:"primary"`
	}
	require.NoError(t, json.Unmarshal(getResp, &getResult))
	require.Equal(t, "# Alice's version, with Bob's correction", getResult.Primary.Content)
}

// TestE2E_WikiLibraryAndBacklinks verifies the personal-library split (authored vs.
// saved) and the two backlink sources (fork/defer lineage, and Obsidian-style
// [[wikilink]] mentions in an unrelated article) end to end over real relay
// propagation.
func TestE2E_WikiLibraryAndBacklinks(t *testing.T) {
	r1 := startLocalRelay(t)

	alice := newE2EUser(t, r1.URL, "alice")
	bob := newE2EUser(t, r1.URL, "bob")
	reader := newE2EUser(t, r1.URL, "reader")

	alice.startSync(t)
	bob.startSync(t)
	reader.startSync(t)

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

	// alice should see it in her own authored library.
	waitFor(t, 5*time.Second, func() bool {
		libResp, err := alice.eng.WikiService().Handle("wiki.list_library", mustJSON(t, map[string]any{}))
		if err != nil {
			return false
		}
		var result struct {
			Authored []struct {
				ID string `json:"id"`
			} `json:"authored"`
		}
		if err := json.Unmarshal(libResp, &result); err != nil {
			return false
		}
		for _, item := range result.Authored {
			if item.ID == dTag {
				return true
			}
		}
		return false
	})

	// reader needs alice's revision locally before saving or bob before forking it.
	waitFor(t, 5*time.Second, func() bool {
		var count int
		row := reader.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_article WHERE event_id = ?", aliceResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})
	waitFor(t, 5*time.Second, func() bool {
		var count int
		row := bob.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_article WHERE event_id = ?", aliceResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})

	_, err = reader.eng.WikiService().Handle("wiki.save_article", mustJSON(t, map[string]any{"dTag": dTag}))
	require.NoError(t, err)

	waitFor(t, 5*time.Second, func() bool {
		libResp, err := reader.eng.WikiService().Handle("wiki.list_library", mustJSON(t, map[string]any{}))
		if err != nil {
			return false
		}
		var result struct {
			Saved []struct {
				ID string `json:"id"`
			} `json:"saved"`
		}
		if err := json.Unmarshal(libResp, &result); err != nil {
			return false
		}
		for _, item := range result.Saved {
			if item.ID == dTag {
				return true
			}
		}
		return false
	})

	// bob forks alice's article - a fork/defer-lineage backlink source.
	_, err = bob.eng.WikiService().Handle("article.fork", mustJSON(t, map[string]any{
		"dTag":            dTag,
		"title":           "Bitcoin",
		"markdown":        "# Bob's fork of Alice's version",
		"forkOfEventId":   aliceResult.EventID,
		"forkOfAuthorPub": alice.testUser.NostrPub,
	}))
	require.NoError(t, err)

	// bob also writes a completely separate article that just mentions alice's by
	// title - a [[wikilink]]-content backlink source, not a fork/defer relationship.
	_, err = bob.eng.WikiService().Handle("article.edit", mustJSON(t, map[string]any{
		"articleId": "mining",
		"title":     "Mining",
		"markdown":  "Mining secures the network described in [[Bitcoin]].",
	}))
	require.NoError(t, err)

	waitFor(t, 10*time.Second, func() bool {
		backResp, err := alice.eng.WikiService().Handle("wiki.get_backlinks", mustJSON(t, map[string]any{"dTag": dTag}))
		if err != nil {
			return false
		}
		var result struct {
			Items []struct {
				DTag      string `json:"dTag"`
				AuthorPub string `json:"authorPub"`
			} `json:"items"`
		}
		if err := json.Unmarshal(backResp, &result); err != nil {
			return false
		}
		foundFork, foundLink := false, false
		for _, item := range result.Items {
			if item.DTag == dTag && item.AuthorPub == bob.testUser.NostrPub {
				foundFork = true
			}
			if item.DTag == "mining" {
				foundLink = true
			}
		}
		return foundFork && foundLink
	})
}
