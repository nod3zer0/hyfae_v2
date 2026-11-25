package noticetrust_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	noticetrust "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// signedPost builds one ordinary kind-1 post and returns its wire event —
// the event's own ID is what a notice's PostID must cite for the arrival
// path to match.
func signedPost(t *testing.T, signer identity.Signer, content string) *nostr.Event {
	t.Helper()
	evt := nostr.Event{
		PubKey:    signer.Pubkey(),
		Kind:      network.KindTextNote,
		Content:   content,
		CreatedAt: nostr.Now(),
	}
	require.NoError(t, signer.Sign(&evt))
	return &evt
}

// deliver delivers any signed event to the engine.
func deliver(t *testing.T, u *user, evt *nostr.Event) {
	t.Helper()
	u.engine.DeliverEvent(evt)
}

// deliverNotice signs and delivers one post notice authored by signer.
func deliverNotice(t *testing.T, u *user, signer identity.Signer, notice network.PostNotice, at time.Time) {
	t.Helper()
	note := notice.ToNote(social.Contact{Node: social.NewNode(signer.Pubkey(), "")})
	note.Timestamp = at
	signed, err := network.SignNote(signer, note)
	require.NoError(t, err)
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(signed.Raw, &evt))
	deliver(t, u, &evt)
}

// TestNoticeTrust_ArrivalAuditsHeldNotices pins ticket 07's arrival shape:
// a post arriving by ANY path audits every held notice pointing at it —
// the claimed author's signature verifies the notice, and a notice citing
// another author's existing post is the false-attribution lie.
func TestNoticeTrust_ArrivalAuditsHeldNotices(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u := newUser(t, net)
	alice, err := identity.Generate()
	require.NoError(t, err)
	mallory, err := identity.Generate()
	require.NoError(t, err)

	// the referenced posts exist first, so the notices can cite their
	// real event IDs
	alicePost := signedPost(t, alice.Signer, "the honest referenced post")
	malloryPost := signedPost(t, mallory.Signer, "mallory's own post")

	// two held notices: one honest (cites alice's real post), one falsely
	// attributing mallory's existing post to alice
	deliverNotice(t, u, mallory.Signer, network.PostNotice{
		From: mallory.Signer.Pubkey(), Author: alice.Signer.Pubkey(), PostID: alicePost.ID,
	}, time.Now())
	deliverNotice(t, u, mallory.Signer, network.PostNotice{
		From: mallory.Signer.Pubkey(), Author: alice.Signer.Pubkey(), PostID: malloryPost.ID,
	}, time.Now())

	// the referenced posts arrive by ordinary paths (a feed read, a
	// backfill sweep — any delivery reaches DeliverEvent)
	deliver(t, u, alicePost)
	deliver(t, u, malloryPost)

	// the false attribution is fake immediately, the honest notice
	// verifies: net evidence W=5 + R=1 on the same forwarder
	score, ok := axisScore(t, u, "fn:notifications", mallory.Signer.Pubkey())
	require.True(t, ok, "the arrival audits wrote evidence on the axis")
	assert.Less(t, score, 0.4,
		"false attribution costs immediately; one honest notice cannot offset it")

	// the audit op agrees the editions are decided: re-auditing is a no-op
	resp := audit(t, u, noticetrust.AuditRequest{
		Forwarder: mallory.Signer.Pubkey(), Author: alice.Signer.Pubkey(), PostID: alicePost.ID,
	})
	assert.False(t, resp.Applied, "already decided by the arrival — the once-per-edition dedup holds")
}
