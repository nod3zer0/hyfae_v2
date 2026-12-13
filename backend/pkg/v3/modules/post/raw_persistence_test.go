package post_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// Regression: a locally authored post (own create, and a quote of a held
// post) must persist its signed raw event so post.get's view carries Raw
// data — the raw view of one's own post used to show "no raw event
// stored" while the wire event existed.
func TestPost_CreatePersistsSignedRawEvent(t *testing.T) {
	alice := newUser(t, enginetest.NewRecordingNet())

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "signed locally", Tags: []string{"testing"},
	}, &created)
	require.True(t, created.Published)
	require.NotEmpty(t, created.Note.Raw, "create response must carry Raw")

	// The stored row has the signed bytes.
	stored, err := alice.store.Notes().Get(context.Background(), created.Note.ID)
	require.NoError(t, err)
	require.NotEmpty(t, stored.Raw, "stored note must carry raw event")

	var evt nostr.Event
	require.NoError(t, json.Unmarshal(stored.Raw, &evt))
	require.Equal(t, created.Note.ID, evt.ID)
	require.Equal(t, "signed locally", evt.Content)
	require.NotEmpty(t, evt.Sig, "raw event must be signed")
	require.Equal(t, alice.pubkey(), evt.PubKey)

	// post.get's view carries the same raw bytes.
	var got post.GetResponse
	alice.handle(t, "get", post.GetRequest{PostID: created.Note.ID}, &got)
	require.NotEmpty(t, got.Post.Note.Raw, "post.get view must carry raw event")
	var evt2 nostr.Event
	require.NoError(t, json.Unmarshal(got.Post.Note.Raw, &evt2))
	require.Equal(t, evt.ID, evt2.ID)
}

func TestPost_CreateQuotePersistsSignedRawEventWithQLink(t *testing.T) {
	alice := newUser(t, enginetest.NewRecordingNet())

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "the quoted sentence", Tags: []string{"mycology"},
	}, &original)
	var quote post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "my commentary", Tags: []string{"mycology"},
		QuoteID: original.Note.ID,
	}, &quote)
	require.True(t, quote.Published)

	stored, err := alice.store.Notes().Get(context.Background(), quote.Note.ID)
	require.NoError(t, err)
	require.NotEmpty(t, stored.Raw)

	var evt nostr.Event
	require.NoError(t, json.Unmarshal(stored.Raw, &evt))
	require.Equal(t, quote.Note.ID, evt.ID)
	require.Equal(t, "my commentary", evt.Content)
	q := evt.Tags.Find("q")
	require.NotEmpty(t, q, "quote raw event must carry the q tag")
	require.Equal(t, original.Note.ID, q[1])
	require.Equal(t, original.Note.ID, stored.QuoteID)
}
