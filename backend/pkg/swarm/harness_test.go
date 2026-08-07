//go:build !nop2p

package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// testPeer wires together a full, real swarm stack (libp2p host, gateway,
// blockstore, prefetcher) over loopback TCP, backed by its own in-memory
// SQLite DB — exercising the same production code as a real device, minus
// Yggdrasil (yggNode=nil is an already-supported no-op path).
type testPeer struct {
	nostrPub   string
	db         *store.DB
	dataDir    string
	host       *SwarmHost
	gateway    *Gateway
	gatewayURL string
	prefetcher *Prefetcher
}

func newTestPeer(t *testing.T, nostrPub string) *testPeer {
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

	host, err := NewSwarmHost(ctx, db, dataDir, 0, nil)
	if err != nil {
		t.Fatalf("new swarm host for %s: %v", nostrPub, err)
	}
	t.Cleanup(func() { host.Close() })

	gw := NewGateway(db, host.BS, pickFreePort(t))
	if err := gw.Start(ctx); err != nil {
		t.Fatalf("start gateway for %s: %v", nostrPub, err)
	}
	t.Cleanup(func() { gw.Stop() })

	gatewayURL := gw.Addr()
	if err := db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.gateway_url", Value: gatewayURL}); err != nil {
		t.Fatalf("set gateway_url config for %s: %v", nostrPub, err)
	}

	return &testPeer{
		nostrPub:   nostrPub,
		db:         db,
		dataDir:    dataDir,
		host:       host,
		gateway:    gw,
		gatewayURL: gatewayURL,
		prefetcher: NewPrefetcher(db, dataDir),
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
	if err := p.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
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
	if err := p.db.Q.InsertPost(ctx, dbgen.InsertPostParams{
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

// seedFollow makes `a` follow `b` and records `b`'s real gateway address in
// `a`'s own peer-address table, mirroring what a real Kind 10094 heartbeat
// from `b` (relayed through the social graph) would populate.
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
	if err := a.db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub:    b.nostrPub,
		PeerID:      b.host.PeerID.String(),
		Multiaddrs:  "[]",
		HttpGateway: b.gatewayURL,
		YggAddr:     "",
		ExpiresAt:   time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("upsert peer addr: %v", err)
	}
}
