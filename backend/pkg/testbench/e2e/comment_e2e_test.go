package e2e

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestE2E_CommentOnMergeRequest verifies the generic NIP-22 comment primitive
// (pkg/comment) end to end, wired to a wiki merge request as its root - the "easy
// discussion about a proposed merge" mechanic. bob proposes a merge request to alice,
// bob starts the discussion, alice replies in-thread, and both sides should see the
// full thread via comment.list, propagated only through the ordinary kind-1111
// subscription (no wiki-specific plumbing involved).
func TestE2E_CommentOnMergeRequest(t *testing.T) {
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

	proposeResp, err := bob.eng.WikiService().Handle("wiki.propose_merge", mustJSON(t, map[string]any{
		"targetDTag":      dTag,
		"targetAuthorPub": alice.testUser.NostrPub,
		"baseEventId":     aliceResult.EventID,
		"proposedEventId": bobForkResult.EventID,
	}))
	require.NoError(t, err)
	var mrResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(proposeResp, &mrResult))

	waitFor(t, 5*time.Second, func() bool {
		var count int
		row := alice.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM wiki_merge_request WHERE event_id = ?", mrResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})

	bobCommentResp, err := bob.eng.CommentService().Handle("comment.add", mustJSON(t, map[string]any{
		"rootEventId":   mrResult.EventID,
		"rootKind":      818,
		"rootAuthorPub": alice.testUser.NostrPub,
		"content":       "Fixed a factual error in the intro, please take a look.",
	}))
	require.NoError(t, err)
	var bobCommentResult struct {
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(bobCommentResp, &bobCommentResult))

	// alice should see bob's top-level comment via the ordinary kind-1111 subscription.
	waitFor(t, 10*time.Second, func() bool {
		listResp, err := alice.eng.CommentService().Handle("comment.list", mustJSON(t, map[string]any{"rootEventId": mrResult.EventID}))
		if err != nil {
			return false
		}
		var result struct {
			Items []struct {
				EventID string `json:"eventId"`
				Content string `json:"content"`
			} `json:"items"`
		}
		if err := json.Unmarshal(listResp, &result); err != nil {
			return false
		}
		for _, item := range result.Items {
			if item.EventID == bobCommentResult.EventID {
				return item.Content == "Fixed a factual error in the intro, please take a look."
			}
		}
		return false
	})

	// alice replies in-thread to bob's comment (parentEventId != rootEventId).
	_, err = alice.eng.CommentService().Handle("comment.add", mustJSON(t, map[string]any{
		"rootEventId":   mrResult.EventID,
		"rootKind":      818,
		"rootAuthorPub": alice.testUser.NostrPub,
		"parentEventId": bobCommentResult.EventID,
		"content":       "Thanks, looks good - accepting.",
	}))
	require.NoError(t, err)

	// bob should see both his own comment and alice's threaded reply.
	waitFor(t, 10*time.Second, func() bool {
		listResp, err := bob.eng.CommentService().Handle("comment.list", mustJSON(t, map[string]any{"rootEventId": mrResult.EventID}))
		if err != nil {
			return false
		}
		var result struct {
			Items []struct {
				Content       string `json:"content"`
				ParentEventID string `json:"parentEventId"`
			} `json:"items"`
		}
		if err := json.Unmarshal(listResp, &result); err != nil {
			return false
		}
		if len(result.Items) != 2 {
			return false
		}
		for _, item := range result.Items {
			if item.Content == "Thanks, looks good - accepting." && item.ParentEventID == bobCommentResult.EventID {
				return true
			}
		}
		return false
	})
}
