//go:build !nop2p

package swarm

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/yggdrasil"
)

// testYggPort is the libp2p-over-Yggdrasil port every test peer's Node uses.
// It's a coordinate within each peer's own private, in-process netstack —
// not a real OS port — so reusing the same constant across peers is safe.
const testYggPort = 4001

// testPeer wires together a full, real swarm stack (libp2p host, gateway,
// blockstore, prefetcher) over a real, privately-peered Yggdrasil mesh,
// backed by its own in-memory v3 store — exercising the same production
// code as a real device, including the overlay transport peers actually
// depend on to reach each other without a public IP or NAT traversal.
type testPeer struct {
	nostrPub   string
	store      *sqlstore.SQLStore
	signer     identity.Signer
	dataDir    string
	host       *SwarmHost
	gateway    *Gateway
	prefetcher *Prefetcher

	// pendingItems is this peer's injected precache candidate list: the
	// prefetcher's production candidate source (pendingMedia) is dormant
	// post-cutover — the post/post_media tables it queried are gone with no
	// successor yet — so the e2e tests feed candidates through the
	// pendingOverride seam instead. receiveFeedEntry appends here.
	pendingItems []*pendingItem
}

// newTestPeer starts a real embedded Yggdrasil node and peers it directly to
// yggPeers (pass nil for the first peer in a chain/mesh — see
// yggPeerURI to build entries for subsequent peers).
func newTestPeer(t *testing.T, name string, yggPeers []string) *testPeer {
	t.Helper()
	ctx := context.Background()

	dataDir := t.TempDir()
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store for %s: %v", name, err)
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

	seed := make([]byte, 32)
	if _, err := cryptorand.Read(seed); err != nil {
		t.Fatalf("generate yggdrasil seed for %s: %v", name, err)
	}
	yggNode, err := yggdrasil.NewNode(seed, testYggPort, yggPeers)
	if err != nil {
		t.Fatalf("start yggdrasil for %s: %v", name, err)
	}
	t.Cleanup(func() { yggNode.Close() })

	host, err := NewSwarmHost(ctx, db, id.Signer, dataDir, 0, yggNode)
	if err != nil {
		t.Fatalf("new swarm host for %s: %v", name, err)
	}
	t.Cleanup(func() { host.Close() })

	// The Gateway's loopback listener is a real OS socket shared by every
	// test peer in this process, so it needs a genuinely free port — unlike
	// testYggPort, which lives inside each peer's own private netstack.
	gw := NewGateway(db.P2P(), host.BS, pickFreePort(t))
	if err := gw.Start(ctx); err != nil {
		t.Fatalf("start gateway for %s: %v", name, err)
	}
	t.Cleanup(func() { gw.Stop() })

	if err := db.Settings().Save(ctx, "swarm.gateway_url", gw.LocalAddr()); err != nil {
		t.Fatalf("set gateway_url setting for %s: %v", name, err)
	}

	p := &testPeer{
		nostrPub: nostrPub,
		store:    db,
		signer:   id.Signer,
		dataDir:  dataDir,
		host:     host,
		gateway:  gw,
	}
	p.prefetcher = NewPrefetcher(db, id.Signer, dataDir, host)
	// The production pending-candidate source returns nothing post-cutover
	// (see pendingMedia), so the tests inject their candidates through the
	// override seam — the same slot the media module's own precache design
	// is meant to fill when it lands.
	p.prefetcher.pendingOverride = func(context.Context) []*pendingItem { return p.pendingItems }
	return p
}

// multiaddr returns p's real dialable libp2p multiaddr, including the
// /p2p/<peerID> suffix — the same shape Prefetcher.bitswapCandidates reads
// from p2p_peer_addr.multiaddrs in production.
func (p *testPeer) multiaddr() string {
	return p.host.Host.Addrs()[0].String() + "/p2p/" + p.host.PeerID.String()
}

// yggPeerURI returns a peering URI other Yggdrasil nodes can use to connect
// directly to p, for building a private test mesh without public bootstrap
// peers. p's ListenAddr is bound to the wildcard address ("[::]:port"),
// which isn't itself dialable, so this rewrites it to loopback.
func yggPeerURI(p *testPeer) string {
	_, port, err := net.SplitHostPort(p.host.YggNode.ListenAddr)
	if err != nil {
		panic(fmt.Sprintf("yggPeerURI: invalid ListenAddr %q: %v", p.host.YggNode.ListenAddr, err))
	}
	return fmt.Sprintf("tcp://127.0.0.1:%s", port)
}

type yggPair struct{ from, to *testPeer }

// waitForYggMesh blocks until every peer can reach every other peer at the
// raw Yggdrasil transport level (a TCP dial to their libp2p listen port
// succeeds), or fails the test if that doesn't happen within timeout.
// Yggdrasil route convergence latency is variable (unlike the deterministic
// prefetcher tick loop that follows), so this keeps that variability from
// surfacing as flaky Bitswap-connect failures. Deliberately doesn't go
// through libp2p's own handshake — this only needs to prove the underlying
// mesh routes packets between these two addresses yet, not that a full
// connection succeeds (Prefetcher.connectCandidates does that later, for
// real, as part of what's under test).
//
// Pairs that have already succeeded are dropped from the retry set instead
// of being re-probed every round: with numPeers²-numPeers concurrent probes
// against real embedded netstacks all sharing one process, transient
// scheduling/CPU-contention timeouts on a handful of probes are expected
// each round even once the mesh has genuinely converged, so requiring every
// probe to succeed within the same round would never be satisfied.
func waitForYggMesh(t *testing.T, peers []*testPeer, timeout time.Duration) {
	t.Helper()

	pending := make([]yggPair, 0, len(peers)*(len(peers)-1))
	for _, from := range peers {
		for _, to := range peers {
			if from != to {
				pending = append(pending, yggPair{from, to})
			}
		}
	}

	deadline := time.Now().Add(timeout)
	for {
		var mu sync.Mutex
		var wg sync.WaitGroup
		var stillPending []yggPair
		sem := make(chan struct{}, 32)

		for _, pair := range pending {
			wg.Add(1)
			go func(pair yggPair) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				dialCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				addr := fmt.Sprintf("[%s]:%d", pair.to.host.YggNode.Address, testYggPort)
				conn, err := pair.from.host.YggNode.Stack.DialContext(dialCtx, "tcp6", addr)
				if err == nil {
					conn.Close()
					return
				}
				mu.Lock()
				stillPending = append(stillPending, pair)
				mu.Unlock()
			}(pair)
		}
		wg.Wait()

		pending = stillPending
		if len(pending) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("yggdrasil mesh did not converge within %s (%d pairs never succeeded)", timeout, len(pending))
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// pickFreePort finds an OS-assigned ephemeral port on loopback, then
// releases it immediately for reuse by the caller's own listener.
func pickFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// postedFile describes a file a testPeer has stored locally and published
// metadata for, so other peers' feeds can reference it.
type postedFile struct {
	eventID   string
	sha256Hex string
	cidStr    string
	authorPub string
}

// postFile stores data in this peer's own blockstore (as if the user
// uploaded it). Recording the file as this peer's visible-but-not-posted
// content is no longer a DB write: the legacy post/post_media tables it
// used to insert into are dead by design (v2-retirement ticket 03 census)
// — followers learn what to ask for through the injected pending-override
// candidates their receiveFeedEntry appends.
func (p *testPeer) postFile(t *testing.T, data []byte) postedFile {
	t.Helper()
	ctx := context.Background()

	sum := sha256.Sum256(data)
	sha256Hex := hex.EncodeToString(sum[:])

	tmpFile := filepath.Join(t.TempDir(), "upload.bin")
	if err := os.WriteFile(tmpFile, data, 0o644); err != nil {
		t.Fatalf("write temp upload file: %v", err)
	}

	c, err := p.host.BS.PutFile(ctx, tmpFile, sha256Hex)
	if err != nil {
		t.Fatalf("PutFile: %v", err)
	}

	eventID := "evt-" + sha256Hex
	return postedFile{eventID: eventID, sha256Hex: sha256Hex, cidStr: c.String(), authorPub: p.nostrPub}
}

// receiveFeedEntry simulates this peer's Nostr feed sync having already
// delivered a post's metadata (event + imeta tag) without the media bytes —
// exactly the state a real follower is in before the prefetcher runs. What
// used to be post/post_media rows (the prefetcher's old candidate query
// read them) is now the author node row plus an injected pending candidate:
// the production candidate source is dormant until the media module's
// precache design lands, so this seam is what keeps the convergence/prefetch
// e2e alive.
func (p *testPeer) receiveFeedEntry(t *testing.T, pf postedFile) {
	t.Helper()
	ctx := context.Background()

	if err := p.store.Nodes().Save(ctx, social.Node{Pubkey: pf.authorPub}); err != nil {
		t.Fatalf("save author node: %v", err)
	}
	p.pendingItems = append(p.pendingItems, &pendingItem{
		Cid:       pf.cidStr,
		Sha256:    pf.sha256Hex,
		URL:       "",
		AuthorPub: pf.authorPub,
	})
}

// seedFollow makes `a` follow `b` and records `b`'s real dialable multiaddr
// in `a`'s own peer-address table, mirroring what a real Kind 10094
// heartbeat from `b` (relayed through the social graph) would populate.
func seedFollow(t *testing.T, a, b *testPeer) {
	t.Helper()
	ctx := context.Background()

	if err := a.store.Nodes().Save(ctx, social.Node{Pubkey: b.nostrPub}); err != nil {
		t.Fatalf("save followed node: %v", err)
	}
	// The v3 follow plane is edition-based replace-all, not per-edge
	// inserts, so extend the stored list rather than write a lone edge.
	existing, err := a.store.Follows().List(ctx, a.nostrPub)
	if err != nil {
		t.Fatalf("list existing follows: %v", err)
	}
	present := false
	for _, pub := range existing {
		if pub == b.nostrPub {
			present = true
			break
		}
	}
	if !present {
		existing = append(existing, b.nostrPub)
	}
	if err := a.store.Follows().ReplaceAll(ctx, a.nostrPub, existing, time.Now().Unix()); err != nil {
		t.Fatalf("replace follow list: %v", err)
	}
	multiaddrsJSON, err := json.Marshal([]string{b.multiaddr()})
	if err != nil {
		t.Fatalf("marshal multiaddrs: %v", err)
	}
	if err := a.store.P2P().SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub:   b.nostrPub,
		PeerID:     b.host.PeerID.String(),
		Multiaddrs: string(multiaddrsJSON),
		YggAddr:    "",
		ExpiresAt:  time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("save peer addr: %v", err)
	}
}
