package sql_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func newP2PStore(t *testing.T) repository.P2PRepository {
	t.Helper()
	s, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s.P2P()
}

func TestP2PRepo_IdentityRoundTripAndYggPreservation(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()

	_, err := r.GetIdentity(ctx)
	require.ErrorIs(t, err, repository.ErrNotFound)

	require.NoError(t, r.SaveIdentity(ctx, repository.P2PIdentity{
		PeerID:        "12D3KooWpeer",
		PrivateKey:    []byte{1, 2, 3},
		YggPrivateKey: []byte{9, 9},
	}))
	// A re-save that doesn't know the ygg key (host.go passes nil when the
	// seed lives in settings) must preserve the stored one.
	require.NoError(t, r.SaveIdentity(ctx, repository.P2PIdentity{
		PeerID:        "12D3KooWpeer",
		PrivateKey:    []byte{4, 5, 6},
		YggPrivateKey: nil,
	}))

	got, err := r.GetIdentity(ctx)
	require.NoError(t, err)
	assert.Equal(t, "12D3KooWpeer", got.PeerID)
	assert.Equal(t, []byte{4, 5, 6}, got.PrivateKey)
	assert.Equal(t, []byte{9, 9}, got.YggPrivateKey)
}

func TestP2PRepo_BlockRoundTripAndFixupOverwrite(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()

	require.NoError(t, r.PutBlock(ctx, repository.P2PBlock{
		CID: "bafkroot", SHA256: "deadbeef", Pinned: true, Size: 7,
	}))
	// PutFileChunked's fix-up overwrites the root row the first Put
	// (generic block shape) wrote with the real file-level values.
	require.NoError(t, r.PutBlock(ctx, repository.P2PBlock{
		CID: "bafkroot", SHA256: "cafe", DataPath: "/data/blocks/cafe",
		Size: 12345, Pinned: true,
	}))

	got, err := r.GetBlock(ctx, "bafkroot")
	require.NoError(t, err)
	assert.Equal(t, "cafe", got.SHA256)
	assert.Equal(t, "/data/blocks/cafe", got.DataPath)
	assert.Equal(t, int64(12345), got.Size)
	assert.True(t, got.Pinned)

	bySHA, err := r.GetBlockBySHA256(ctx, "cafe")
	require.NoError(t, err)
	assert.Equal(t, "bafkroot", bySHA.CID)

	_, err = r.GetBlock(ctx, "bafkmissing")
	require.ErrorIs(t, err, repository.ErrNotFound)

	require.NoError(t, r.PutBlock(ctx, repository.P2PBlock{CID: "bafkleaf", SHA256: "aa"}))
	count, err := r.CountBlocks(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)

	page, err := r.ListBlocksPage(ctx, 10, 0)
	require.NoError(t, err)
	require.Len(t, page, 2)
	assert.Equal(t, "bafkleaf", page[0].CID, "pages walk in CID order for AllKeysChan")
	assert.Equal(t, "bafkroot", page[1].CID)

	require.NoError(t, r.DeleteBlock(ctx, "bafkroot"))
	require.NoError(t, r.DeleteBlock(ctx, "bafkroot"), "delete is a no-op when absent")
	count, err = r.CountBlocks(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestP2PRepo_PeerRoundTrip(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()

	_, err := r.GetPeer(ctx, "12D3KooWnone")
	require.ErrorIs(t, err, repository.ErrNotFound)

	require.NoError(t, r.SavePeer(ctx, repository.P2PPeer{
		PeerID: "12D3KooWa", NostrPub: "puba", Multiaddr: "/ip4/1.2.3.4/tcp/4001",
		HTTPGateway: "https://gw.a", Role: "desktop",
	}))
	require.NoError(t, r.SavePeer(ctx, repository.P2PPeer{
		PeerID: "12D3KooWb", NostrPub: "pubb", Role: "desktop",
	}))

	got, err := r.GetPeer(ctx, "12D3KooWa")
	require.NoError(t, err)
	assert.Equal(t, "puba", got.NostrPub)
	assert.Equal(t, "/ip4/1.2.3.4/tcp/4001", got.Multiaddr)

	peers, err := r.ListPeers(ctx, 10)
	require.NoError(t, err)
	assert.Len(t, peers, 2)
}

func TestP2PRepo_SeederExpiry(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()
	future := time.Now().Unix() + 3600

	require.NoError(t, r.SaveSeeder(ctx, repository.P2PSeeder{
		CID: "bafkfile", PeerID: "12D3KooWlive", AnnouncedAt: 100, ExpiresAt: future,
	}))
	require.NoError(t, r.SaveSeeder(ctx, repository.P2PSeeder{
		CID: "bafkfile", PeerID: "12D3KooWdead", AnnouncedAt: 50, ExpiresAt: 2,
	}))

	seeders, err := r.GetSeedersForCID(ctx, "bafkfile")
	require.NoError(t, err)
	require.Len(t, seeders, 1, "expired announcements are not served")
	assert.Equal(t, "12D3KooWlive", seeders[0].PeerID)

	require.NoError(t, r.DeleteExpiredSeeders(ctx))
	require.NoError(t, r.SaveSeeder(ctx, repository.P2PSeeder{
		CID: "bafkprobe", PeerID: "12D3KooWdead", ExpiresAt: 2,
	}))
	got, err := r.GetSeedersForCID(ctx, "bafkprobe")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestP2PRepo_LedgerReadsAreLegacyOnly(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()

	// The ledger has no writer post-port (ticket 03 census T1), so the
	// summary of an empty table is the zeros the stats ops always saw.
	summary, err := r.GetLedgerSummary(ctx)
	require.NoError(t, err)
	assert.Equal(t, repository.P2PLedgerSummary{}, summary)

	ledgers, err := r.ListLedgers(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, ledgers)
}

func TestP2PRepo_AttestationStaleGuard(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()

	require.NoError(t, r.SaveAttestation(ctx, repository.P2PAttestation{
		SubjectPub: "subject", AttesterPub: "attester",
		BytesReceived: 1000, BlocksReceived: 2, EventID: "evt-new", UpdatedAt: 200,
	}))
	// A replayed older attestation must not clobber the newer row.
	require.NoError(t, r.SaveAttestation(ctx, repository.P2PAttestation{
		SubjectPub: "subject", AttesterPub: "attester",
		BytesReceived: 1, BlocksReceived: 0, EventID: "evt-stale", UpdatedAt: 100,
	}))

	rep, err := r.ListReputation(ctx, 10)
	require.NoError(t, err)
	require.Len(t, rep, 1)
	assert.Equal(t, "subject", rep[0].NostrPub)
	assert.Equal(t, int64(1000), rep[0].BytesServed)
	assert.Equal(t, int64(1), rep[0].Attesters)
}

func TestP2PRepo_Routes(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()
	future := time.Now().Unix() + 3600

	require.NoError(t, r.SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub: "peerpub", PeerID: "12D3KooWpeer", HTTPGateway: "https://gw",
		ExpiresAt: future,
	}))
	require.NoError(t, r.SaveRoute(ctx, repository.P2PRoute{
		SHA256: "abc", PeerPub: "peerpub", Source: "download", Confidence: 0.9, ExpiresAt: future,
	}))
	// A weaker, contradictory fact never wins the upsert.
	require.NoError(t, r.SaveRoute(ctx, repository.P2PRoute{
		SHA256: "abc", PeerPub: "peerpub", Source: "gossip", Confidence: 0.1, ExpiresAt: future,
	}))

	routes, err := r.GetRoutesForBlock(ctx, "abc")
	require.NoError(t, err)
	require.Len(t, routes, 1)
	assert.Equal(t, "download", routes[0].Source, "weaker gossip must not clobber download")
	assert.Equal(t, 0.9, routes[0].Confidence)
	assert.Equal(t, "12D3KooWpeer", routes[0].AddrPeerID, "route is enriched with the announced addr")
	assert.Equal(t, "https://gw", routes[0].AddrHTTPGateway)

	count, err := r.CountRoutes(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)

	local, err := r.ListLocalRoutes(ctx, "peerpub", 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"abc"}, local)

	require.NoError(t, r.SaveRoute(ctx, repository.P2PRoute{
		SHA256: "ghost", PeerPub: "peerpub", Source: "gossip", Confidence: 1, ExpiresAt: 2,
	}))
	gone, err := r.GetRoutesForBlock(ctx, "ghost")
	require.NoError(t, err)
	assert.Empty(t, gone, "expired routes are not served")
	require.NoError(t, r.DeleteExpiredRoutes(ctx))
	count, err = r.CountRoutes(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestP2PRepo_PeerAddrs(t *testing.T) {
	r := newP2PStore(t)
	ctx := context.Background()
	future := time.Now().Unix() + 3600

	_, err := r.GetPeerAddr(ctx, "pubnone")
	require.ErrorIs(t, err, repository.ErrNotFound)

	// Online: has a ygg address and is unexpired.
	require.NoError(t, r.SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub: "pubonline", YggAddr: "200::1", ExpiresAt: future,
	}))
	// Offline-shaped: no reachable way in.
	require.NoError(t, r.SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub: "pubquiet", ExpiresAt: future,
	}))
	// Expired.
	require.NoError(t, r.SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub: "pubdead", YggAddr: "200::2", ExpiresAt: 2,
	}))

	online, err := r.GetPeerAddrIfOnline(ctx, "pubonline")
	require.NoError(t, err)
	assert.Equal(t, "200::1", online.YggAddr)
	_, err = r.GetPeerAddrIfOnline(ctx, "pubquiet")
	require.ErrorIs(t, err, repository.ErrNotFound)

	live, err := r.ListPeerAddrsLive(ctx)
	require.NoError(t, err)
	assert.Len(t, live, 2, "expired rows drop out; online-filtering stays the caller's job")

	require.NoError(t, r.DeleteExpiredPeerAddrs(ctx))
	live, err = r.ListPeerAddrsLive(ctx)
	require.NoError(t, err)
	assert.Len(t, live, 2)
	_, err = r.GetPeerAddr(ctx, "pubdead")
	require.ErrorIs(t, err, repository.ErrNotFound, "prune removed the expired row")
}
