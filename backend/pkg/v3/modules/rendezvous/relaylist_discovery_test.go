package rendezvous_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestRelayListFetch_FallsBackToPeerWant pins the peer fallback: when the
// reachable relays do not know a target's relay list, the module publishes an
// author-shaped kind:30008 want naming kind:10002. Peers that already hold the
// list answer with a Have, and the requester fetches the real author-signed
// event verbatim.
func TestRelayListFetch_FallsBackToPeerWant(t *testing.T) {
	we, id, store := watermarkSetup(t)
	ctx := context.Background()

	require.NoError(t, store.Follows().ReplaceAll(ctx, id.Signer.Pubkey(), []string{"alice"}, 100))

	baseline := we.pub.count()
	resp := invoke(t, we.e, "relayList.fetch", struct{}{})
	require.NotNil(t, resp)

	var note network.Note
	var ok bool
	require.Eventually(t, func() bool {
		note, ok = latestOfKind(we.pub, network.KindWantList)
		return ok
	}, time.Second, 5*time.Millisecond, "the relay-list fallback must publish a want")
	assert.Greater(t, we.pub.count(), baseline)
	want, ok := network.ParseWantList(note)
	require.True(t, ok)
	assert.Equal(t, []string{"alice"}, want.Authors)
	assert.Equal(t, []int{10002}, want.Kinds)
}
