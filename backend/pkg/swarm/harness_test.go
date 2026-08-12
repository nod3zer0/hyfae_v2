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

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/yggdrasil"
)

// testYggPort is the libp2p-over-Yggdrasil port every test peer's Node uses.
// It's a coordinate within each peer's own private, in-process netstack —
// not a real OS port — so reusing the same constant across peers is safe.
const testYggPort = 4001

// testPeer wires together a full, real swarm stack (libp2p host, gateway,
// blockstore, prefetcher) over a real, privately-peered Yggdrasil mesh,
// backed by its own in-memory SQLite DB — exercising the same production
// code as a real device, including the overlay transport peers actually
// depend on to reach each other without a public IP or NAT traversal.
type testPeer struct {
	nostrPub   string
	db         *store.DB
	dataDir    string
	host       *SwarmHost
	gateway    *Gateway
	prefetcher *Prefetcher
}

// newTestPeer starts a real embedded Yggdrasil node and peers it directly to
// yggPeers (pass nil for the first peer in a chain/mesh — see
// yggPeerURI to build entries for subsequent peers).
func newTestPeer(t *testing.T, nostrPub string, yggPeers []string) *testPeer {
	t.Helper()
	ctx := context.Background()

	dataDir := t.TempDir()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db for %s: %v", nostrPub, err)
	}
	t.Cleanup(func() { db.Close() })

	if err := db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           nostrPub,
		EncryptedNostrPriv: "test-priv-" + nostrPub,
		Nickname:           nostrPub,
	}); err != nil {
		t.Fatalf("upsert user for %s: %v", nostrPub, err)
	}
	if err := db.Q.InsertNode(ctx, nostrPub); err != nil {
		t.Fatalf("insert self node for %s: %v", nostrPub, err)
	}

	seed := make([]byte, 32)
	if _, err := cryptorand.Read(seed); err != nil {
		t.Fatalf("generate yggdrasil seed for %s: %v", nostrPub, err)
	}
	yggNode, err := yggdrasil.NewNode(seed, testYggPort, yggPeers)
	if err != nil {
		t.Fatalf("start yggdrasil for %s: %v", nostrPub, err)
	}
	t.Cleanup(func() { yggNode.Close() })

	host, err := NewSwarmHost(ctx, db, dataDir, 0, yggNode)
	if err != nil {
		t.Fatalf("new swarm host for %s: %v", nostrPub, err)
	}
	t.Cleanup(func() { host.Close() })

	// The Gateway's loopback listener is a real OS socket shared by every
	// test peer in this process, so it needs a genuinely free port — unlike
	// testYggPort, which lives inside each peer's own private netstack.
	gw := NewGateway(db, host.BS, pickFreePort(t))
	if err := gw.Start(ctx); err != nil {
		t.Fatalf("start gateway for %s: %v", nostrPub, err)
	}
	t.Cleanup(func() { gw.Stop() })

	if err := db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.gateway_url", Value: gw.LocalAddr()}); err != nil {
		t.Fatalf("set gateway_url config for %s: %v", nostrPub, err)
	}

	return &testPeer{
		nostrPub:   nostrPub,
		db:         db,
		dataDir:    dataDir,
		host:       host,
		gateway:    gw,
		prefetcher: NewPrefetcher(db, dataDir, host),
	}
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
// uploaded it) and records a post/post_media row so it shows up as this
// peer's own content.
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
	if _, err := p.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   eventID,
		AuthorPub: p.nostrPub,
		Content:   "",
		Signature: "",
		CreatedAt: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("insert post: %v", err)
	}
	if err := p.db.Q.InsertPostMedia(ctx, dbgen.InsertPostMediaParams{
		PostEventID: eventID,
		Url:         "",
		Sha256Hash:  sha256Hex,
		Cid:         c.String(),
		MimeType:    "application/octet-stream",
		FileSize:    int64(len(data)),
	}); err != nil {
		t.Fatalf("insert post_media: %v", err)
	}

	return postedFile{eventID: eventID, sha256Hex: sha256Hex, cidStr: c.String(), authorPub: p.nostrPub}
}

// receiveFeedEntry simulates this peer's Nostr feed sync having already
// delivered a post's metadata (event + imeta tag) without the media bytes —
// exactly the state a real follower is in before the prefetcher runs.
func (p *testPeer) receiveFeedEntry(t *testing.T, pf postedFile) {
	t.Helper()
	ctx := context.Background()

	if err := p.db.Q.InsertNode(ctx, pf.authorPub); err != nil {
		t.Fatalf("insert author node: %v", err)
	}
	if _, err := p.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   pf.eventID,
		AuthorPub: pf.authorPub,
		Content:   "",
		Signature: "",
		CreatedAt: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("insert received post: %v", err)
	}
	if err := p.db.Q.InsertPostMedia(ctx, dbgen.InsertPostMediaParams{
		PostEventID: pf.eventID,
		Url:         "",
		Sha256Hash:  pf.sha256Hex,
		Cid:         pf.cidStr,
		MimeType:    "application/octet-stream",
	}); err != nil {
		t.Fatalf("insert received post_media: %v", err)
	}
}

// seedFollow makes `a` follow `b` and records `b`'s real dialable multiaddr
// in `a`'s own peer-address table, mirroring what a real Kind 10094
// heartbeat from `b` (relayed through the social graph) would populate.
func seedFollow(t *testing.T, a, b *testPeer) {
	t.Helper()
	ctx := context.Background()

	if err := a.db.Q.InsertNode(ctx, b.nostrPub); err != nil {
		t.Fatalf("insert followed node: %v", err)
	}
	if err := a.db.Q.InsertRelationship(ctx, dbgen.InsertRelationshipParams{
		FromPub: a.nostrPub,
		ToPub:   b.nostrPub,
		Kind:    "follow",
	}); err != nil {
		t.Fatalf("insert relationship: %v", err)
	}
	multiaddrsJSON, err := json.Marshal([]string{b.multiaddr()})
	if err != nil {
		t.Fatalf("marshal multiaddrs: %v", err)
	}
	if err := a.db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub:    b.nostrPub,
		PeerID:      b.host.PeerID.String(),
		Multiaddrs:  string(multiaddrsJSON),
		YggAddr:     "",
		ExpiresAt:   time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("upsert peer addr: %v", err)
	}
}
