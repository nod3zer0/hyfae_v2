//go:build !nop2p

package swarm

import (
	"context"
	"testing"
	"time"

	mocknet "github.com/libp2p/go-libp2p/p2p/net/mock"
	"github.com/libp2p/go-libp2p/core/host"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// mockRoutePeer bundles a mocknet (virtual, no real sockets) libp2p host
// with its own in-memory v3 store and the real route-gossip protocol handler
// (/hyfae/route/1.0.0), so it can be tested in isolation with fine-grained
// control over topology — mocknet is the right tool here since this
// protocol runs entirely over libp2p streams, unlike Gateway/Prefetcher
// which use real HTTP (see convergence_test.go for that path).
type mockRoutePeer struct {
	nostrPub string
	store    *sqlstore.SQLStore
	signer   identity.Signer
	host     host.Host
}

func newMockRoutePeer(t *testing.T, mn mocknet.Mocknet, name string) *mockRoutePeer {
	t.Helper()
	ctx := context.Background()

	h, err := mn.GenPeer()
	if err != nil {
		t.Fatalf("gen mocknet peer: %v", err)
	}

	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("generate identity for %s: %v", name, err)
	}
	nostrPub := id.Signer.Pubkey()

	if err := db.Nodes().Save(ctx, social.Node{Pubkey: nostrPub}); err != nil {
		t.Fatalf("save self node for %s: %v", name, err)
	}

	RegisterRouteProtocol(h, db, id.Signer)

	return &mockRoutePeer{nostrPub: nostrPub, store: db, signer: id.Signer, host: h}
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
	if err := b.store.P2P().PutBlock(ctx, repository.P2PBlock{
		CID:      "bafy-test-have",
		SHA256:   sha256Hex,
		DataPath: "/dev/null",
		Size:     4,
		Pinned:   true,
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
	if err := b.store.Nodes().Save(ctx, social.Node{Pubkey: thirdPub}); err != nil {
		t.Fatalf("save third node: %v", err)
	}
	if err := b.store.P2P().SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub:    thirdPub,
		PeerID:      "peer-c",
		Multiaddrs:  "[]",
		HTTPGateway: "http://peer-c.example:4002",
		YggAddr:     "",
		ExpiresAt:   time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed peer addr: %v", err)
	}
	if err := b.store.P2P().SaveRoute(ctx, repository.P2PRoute{
		SHA256:     sha256Hex,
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
	if err := b.store.P2P().SaveRoute(ctx, repository.P2PRoute{
		SHA256:     sha256Hex,
		PeerPub:    b.nostrPub,
		Source:     "download",
		Confidence: 1.0,
		ExpiresAt:  time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed local route on b: %v", err)
	}

	// a must know about b as a node for handleGossip to accept its routes.
	// (b's own save in newMockRoutePeer is on b's store; gossip's trust edge
	// reads the receiving side's node table.)
	if err := a.store.Nodes().Save(ctx, social.Node{Pubkey: b.nostrPub}); err != nil {
		t.Fatalf("save b as known node on a: %v", err)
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
		routes, err := a.store.P2P().GetRoutesForBlock(ctx, sha256Hex)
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
