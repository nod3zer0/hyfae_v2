//go:build !nop2p

package swarm

import (
	"context"
	"testing"
	"time"

	mocknet "github.com/libp2p/go-libp2p/p2p/net/mock"
	"github.com/libp2p/go-libp2p/core/host"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// mockRoutePeer bundles a mocknet (virtual, no real sockets) libp2p host
// with its own in-memory DB and the real route-gossip protocol handler
// (/hyfae/route/1.0.0), so it can be tested in isolation with fine-grained
// control over topology — mocknet is the right tool here since this
// protocol runs entirely over libp2p streams, unlike Gateway/Prefetcher
// which use real HTTP (see convergence_test.go for that path).
type mockRoutePeer struct {
	nostrPub string
	db       *store.DB
	host     host.Host
}

func newMockRoutePeer(t *testing.T, mn mocknet.Mocknet, nostrPub string) *mockRoutePeer {
	t.Helper()
	ctx := context.Background()

	h, err := mn.GenPeer()
	if err != nil {
		t.Fatalf("gen mocknet peer: %v", err)
	}

	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           nostrPub,
		EncryptedNostrPriv: "test-priv-" + nostrPub,
		Nickname:           nostrPub,
	}); err != nil {
		t.Fatalf("upsert user: %v", err)
	}
	if err := db.Q.InsertNode(ctx, nostrPub); err != nil {
		t.Fatalf("insert self node: %v", err)
	}

	RegisterRouteProtocol(h, db)

	return &mockRoutePeer{nostrPub: nostrPub, db: db, host: h}
}

func TestRouteProtocol_WantHave(t *testing.T) {
	ctx := context.Background()
	mn := mocknet.New()
	t.Cleanup(func() { mn.Close() })

	a := newMockRoutePeer(t, mn, "pub-a")
	b := newMockRoutePeer(t, mn, "pub-b")

	if _, err := mn.LinkPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("link peers: %v", err)
	}
	if _, err := mn.ConnectPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("connect peers: %v", err)
	}

	const sha256Hex = "deadbeefcafef00d0000000000000000000000000000000000000000000000"
	if err := b.db.Q.UpsertP2PBlock(ctx, dbgen.UpsertP2PBlockParams{
		Cid:        "bafy-test-have",
		Sha256Hash: sha256Hex,
		DataPath:   "/dev/null",
		SizeBytes:  4,
		Pinned:     1,
	}); err != nil {
		t.Fatalf("seed block on b: %v", err)
	}

	resp, err := QueryPeerForBlock(ctx, a.host, b.host.ID(), sha256Hex)
	if err != nil {
		t.Fatalf("query peer for block: %v", err)
	}
	if resp.Type != "have" {
		t.Errorf("expected type=have, got %q (resp=%+v)", resp.Type, resp)
	}
}

func TestRouteProtocol_WantNope(t *testing.T) {
	ctx := context.Background()
	mn := mocknet.New()
	t.Cleanup(func() { mn.Close() })

	a := newMockRoutePeer(t, mn, "pub-a")
	b := newMockRoutePeer(t, mn, "pub-b")

	if _, err := mn.LinkPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("link peers: %v", err)
	}
	if _, err := mn.ConnectPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("connect peers: %v", err)
	}

	resp, err := QueryPeerForBlock(ctx, a.host, b.host.ID(), "0000nonexistent0000")
	if err != nil {
		t.Fatalf("query peer for block: %v", err)
	}
	if resp.Type != "nope" {
		t.Errorf("expected type=nope, got %q (resp=%+v)", resp.Type, resp)
	}
}

func TestRouteProtocol_WantRedirect(t *testing.T) {
	ctx := context.Background()
	mn := mocknet.New()
	t.Cleanup(func() { mn.Close() })

	a := newMockRoutePeer(t, mn, "pub-a")
	b := newMockRoutePeer(t, mn, "pub-b")

	if _, err := mn.LinkPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("link peers: %v", err)
	}
	if _, err := mn.ConnectPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("connect peers: %v", err)
	}

	// b doesn't have the block itself, but knows a route to a third peer
	// with a known HTTP gateway.
	const sha256Hex = "1111111111111111111111111111111111111111111111111111111111111111"
	const thirdPub = "pub-c"
	if err := b.db.Q.InsertNode(ctx, thirdPub); err != nil {
		t.Fatalf("insert third node: %v", err)
	}
	if err := b.db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub:    thirdPub,
		PeerID:      "peer-c",
		Multiaddrs:  "[]",
		HttpGateway: "http://peer-c.example:4002",
		YggAddr:     "",
		ExpiresAt:   time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed peer addr: %v", err)
	}
	if err := b.db.Q.UpsertP2PRoute(ctx, dbgen.UpsertP2PRouteParams{
		Sha256Hash: sha256Hex,
		PeerPub:    thirdPub,
		Source:     "gossip",
		Confidence: 0.5,
		ExpiresAt:  time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed route: %v", err)
	}

	resp, err := QueryPeerForBlock(ctx, a.host, b.host.ID(), sha256Hex)
	if err != nil {
		t.Fatalf("query peer for block: %v", err)
	}
	if resp.Type != "redirect" {
		t.Errorf("expected type=redirect, got %q (resp=%+v)", resp.Type, resp)
	}
	if resp.RedirectPub != thirdPub {
		t.Errorf("expected redirectPub=%s, got %s", thirdPub, resp.RedirectPub)
	}
	if resp.RedirectGW != "http://peer-c.example:4002" {
		t.Errorf("expected redirectGw=http://peer-c.example:4002, got %s", resp.RedirectGW)
	}
}

// TestRouteProtocol_GossipOnConnect verifies that connecting two peers
// triggers exchangeRoutesOnConnect, which pushes the connecting peer's known
// "download" routes to the other side and gets stored as a gossip route.
func TestRouteProtocol_GossipOnConnect(t *testing.T) {
	ctx := context.Background()
	mn := mocknet.New()
	t.Cleanup(func() { mn.Close() })

	a := newMockRoutePeer(t, mn, "pub-a")
	b := newMockRoutePeer(t, mn, "pub-b")

	const sha256Hex = "2222222222222222222222222222222222222222222222222222222222222222"
	// b has downloaded this block itself (source=download, matches what
	// CacheAndAnnounce records), so it's eligible for gossip advertisement.
	if err := b.db.Q.UpsertP2PRoute(ctx, dbgen.UpsertP2PRouteParams{
		Sha256Hash: sha256Hex,
		PeerPub:    b.nostrPub,
		Source:     "download",
		Confidence: 1.0,
		ExpiresAt:  time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed local route on b: %v", err)
	}

	// a must know about b as a node for handleGossip to accept its routes.
	if err := a.db.Q.InsertNode(ctx, b.nostrPub); err != nil {
		t.Fatalf("insert b as known node on a: %v", err)
	}

	if _, err := mn.LinkPeers(a.host.ID(), b.host.ID()); err != nil {
		t.Fatalf("link peers: %v", err)
	}
	if _, err := mn.ConnectPeers(b.host.ID(), a.host.ID()); err != nil {
		t.Fatalf("connect peers: %v", err)
	}

	// exchangeRoutesOnConnect fires after gossipConnDelay (2s) on the
	// connecting side; poll for the route to appear on a's side.
	deadline := time.Now().Add(gossipConnDelay + 5*time.Second)
	for time.Now().Before(deadline) {
		routes, err := a.db.Q.GetRoutesForBlock(ctx, sha256Hex)
		if err == nil && len(routes) > 0 {
			if routes[0].PeerPub != b.nostrPub {
				t.Fatalf("expected route peer_pub=%s, got %s", b.nostrPub, routes[0].PeerPub)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("gossip route from b never appeared on a within deadline")
}
