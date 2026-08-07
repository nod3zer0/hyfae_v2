package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// StartAnnouncer runs a background loop that periodically publishes
// a Kind 10094 peer address event so friends can discover our network addresses.
func StartAnnouncer(ctx context.Context, db *store.DB, mgr *relay.Manager, peerID, multiaddr, httpGateway, yggAddr string) {
	announceAddress(ctx, db, mgr, peerID, multiaddr, httpGateway, yggAddr)

	go attestationLoop(ctx, db, mgr)

	ticker := time.NewTicker(PeerAddressInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			announceAddress(ctx, db, mgr, peerID, multiaddr, httpGateway, yggAddr)
		}
	}
}

// attestationLoop publishes peer attestations every 15 minutes.
func attestationLoop(ctx context.Context, db *store.DB, mgr *relay.Manager) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			PublishPeerAttestations(ctx, db, mgr)
		}
	}
}

func announceAddress(ctx context.Context, db *store.DB, mgr *relay.Manager, peerID, multiaddr, httpGateway, yggAddr string) {
	me, err := db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[swarm] Cannot announce: no active user")
		return
	}

	var multiaddrs []string
	if multiaddr != "" {
		multiaddrs = append(multiaddrs, multiaddr)
	}

	evt := BuildPeerAddress(PeerAddress{
		PeerID:      peerID,
		Multiaddrs:  multiaddrs,
		HTTPGateway: httpGateway,
		YggAddr:     yggAddr,
	})

	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[swarm] Failed to sign peer address event: %v", err)
		return
	}

	relay.PublishToRelays(ctx, mgr, &evt)
	log.Printf("[swarm] Published peer address (Kind 10094) to relays")
}

// PublishNIP94 creates and publishes a Kind 1063 file metadata event
// for a media file that this node is seeding.
func PublishNIP94(ctx context.Context, db *store.DB, mgr *relay.Manager, manifest NIP94Manifest) error {
	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return err
	}

	evt := BuildNIP94Event(manifest)
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return err
	}

	relay.PublishToRelays(ctx, mgr, &evt)
	log.Printf("[swarm] Published NIP-94 manifest for sha256=%s", manifest.SHA256[:min(8, len(manifest.SHA256))])
	return nil
}

// PublishPeerAttestations reads the local ledger and publishes Kind 30094
// peer attestation events for each peer we've received data from.
func PublishPeerAttestations(ctx context.Context, db *store.DB, mgr *relay.Manager) error {
	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return err
	}

	ledgers, err := db.Q.ListP2PLedgers(ctx, 100)
	if err != nil {
		return err
	}

	published := 0
	for _, l := range ledgers {
		if l.BytesReceived == 0 && l.BlocksReceived == 0 {
			continue
		}

		peer, err := db.Q.GetP2PPeer(ctx, l.PeerID)
		if err != nil || peer.NostrPub == "" {
			continue
		}

		evt := BuildPeerAttestation(PeerAttestation{
			SubjectPub:     peer.NostrPub,
			BytesReceived:  l.BytesReceived,
			BlocksReceived: l.BlocksReceived,
		})

		if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
			log.Printf("[swarm] Failed to sign peer attestation: %v", err)
			continue
		}

		relay.PublishToRelays(ctx, mgr, &evt)
		published++
	}

	if published > 0 {
		log.Printf("[swarm] Published %d peer attestation(s)", published)
	}
	return nil
}

// FindSeeders queries the local database for active seeders of a given SHA256 hash.
func FindSeeders(ctx context.Context, db *store.DB, sha256Hex string) ([]SeederInfo, error) {
	seeders, err := db.Q.GetSeedersForCID(ctx, sha256Hex)
	if err != nil {
		return nil, err
	}

	result := make([]SeederInfo, 0, len(seeders))
	for _, s := range seeders {
		peer, err := db.Q.GetP2PPeer(ctx, s.PeerID)
		if err != nil {
			result = append(result, SeederInfo{
				PeerID:      s.PeerID,
				HTTPGateway: s.HttpGateway,
			})
			continue
		}
		result = append(result, SeederInfo{
			PeerID:      s.PeerID,
			NostrPub:    peer.NostrPub,
			Multiaddr:   peer.Multiaddr,
			HTTPGateway: s.HttpGateway,
			Role:        peer.Role,
		})
	}
	return result, nil
}

// SeederInfo combines seeder and peer data for the caller.
type SeederInfo struct {
	PeerID      string `json:"peerId"`
	NostrPub    string `json:"nostrPub,omitempty"`
	Multiaddr   string `json:"multiaddr,omitempty"`
	HTTPGateway string `json:"httpGateway,omitempty"`
	Role        string `json:"role,omitempty"`
}

// CacheAndAnnounce stores media data in the blockstore and records a
// routing table entry so we know we have this block locally.
func CacheAndAnnounce(ctx context.Context, db *store.DB, dataDir, sha256Hex string, data []byte) error {
	hash := sha256.Sum256(data)
	actual := hex.EncodeToString(hash[:])
	if actual != sha256Hex {
		return fmt.Errorf("sha256 mismatch: expected %s, got %s", sha256Hex, actual)
	}

	blockDir := filepath.Join(dataDir, "blocks")
	os.MkdirAll(blockDir, 0o755)
	blockPath := filepath.Join(blockDir, sha256Hex)

	if err := os.WriteFile(blockPath, data, 0o644); err != nil {
		return fmt.Errorf("write block: %w", err)
	}

	if err := db.Q.UpsertP2PBlock(ctx, dbgen.UpsertP2PBlockParams{
		Cid:        sha256Hex,
		Sha256Hash: sha256Hex,
		DataPath:   blockPath,
		SizeBytes:  int64(len(data)),
		Pinned:     0,
	}); err != nil {
		os.Remove(blockPath)
		return fmt.Errorf("index block: %w", err)
	}

	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return nil
	}

	db.Q.UpsertP2PRoute(ctx, dbgen.UpsertP2PRouteParams{
		Sha256Hash: sha256Hex,
		PeerPub:    me.NostrPub,
		Source:     "download",
		Confidence: 1.0,
		ExpiresAt:  time.Now().Add(24 * time.Hour).Unix(),
	})

	log.Printf("[swarm] Cached block: sha256=%s (%d bytes)", sha256Hex[:min(8, len(sha256Hex))], len(data))
	return nil
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	case int:
		return int64(n)
	default:
		return 0
	}
}
