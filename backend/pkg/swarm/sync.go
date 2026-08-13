package swarm

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type EmitFunc func(typ, mod, op string, payload []byte)

// rateLimiter tracks announcement rates per pubkey.
type rateLimiter struct {
	mu     sync.Mutex
	counts map[string]int
	window time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		counts: make(map[string]int),
		window: time.Now(),
	}
}

const maxAnnouncementsPerMinute = 10

func (rl *rateLimiter) allow(pubkey string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if time.Since(rl.window) > time.Minute {
		rl.counts = make(map[string]int)
		rl.window = time.Now()
	}

	rl.counts[pubkey]++
	return rl.counts[pubkey] <= maxAnnouncementsPerMinute
}

// RegisterSync registers Nostr subscriptions for P2P peer discovery events.
// Must be called before relay.StartupSync.
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry, onUiEvent EmitFunc) {
	rl := newRateLimiter()

	registry.Register(relay.Subscription{
		Name:    "swarm/nip94",
		Filters: nostr.Filters{{Kinds: []int{KindNIP94FileMetadata}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeNIP94Manifest(ctx, db, ev)
		},
	})

	registry.Register(relay.Subscription{
		Name:    "swarm/seeder",
		Filters: nostr.Filters{{Kinds: []int{KindSeederAnnouncement}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			if !rl.allow(ev.PubKey) {
				log.Printf("[swarm] Rate-limited seeder announcement from %s", ev.PubKey[:8])
				return
			}
			storeSeederAnnouncement(ctx, db, ev)
		},
	})

	registry.Register(relay.Subscription{
		Name:    "swarm/attestation",
		Filters: nostr.Filters{{Kinds: []int{KindSeedingReport}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storePeerAttestation(ctx, db, ev)
		},
	})

	registry.Register(relay.Subscription{
		Name:    "swarm/peer-addr",
		Filters: nostr.Filters{{Kinds: []int{KindPeerAddress}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storePeerAddress(ctx, db, ev)
		},
	})

	go seederPruneLoop(ctx, db)
	go routePruneLoop(ctx, db)

	log.Println("[swarm] Registered P2P subscriptions (Kind 1063/10094/20094/30094).")
}

func storeNIP94Manifest(ctx context.Context, db *store.DB, ev *nostr.Event) {
	m, err := ParseNIP94Event(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse NIP-94 event: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[swarm] Failed to insert NIP-94 author node: %v", err)
	}

	sha256Short := m.SHA256
	if len(sha256Short) > 8 {
		sha256Short = sha256Short[:8]
	}
	log.Printf("[swarm] Stored NIP-94 manifest: sha256=%s url=%s from=%s", sha256Short, m.URL, ev.PubKey[:8])
}

func storeSeederAnnouncement(ctx context.Context, db *store.DB, ev *nostr.Event) {
	// Only trust announcements from nodes in our social graph
	if _, err := db.Q.GetNodeByPub(ctx, ev.PubKey); err != nil {
		return
	}

	a, err := ParseSeederAnnouncement(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse seeder announcement: %v", err)
		return
	}

	if a.ExpiresAt > 0 && a.ExpiresAt < time.Now().Unix() {
		return
	}

	expiresAt := a.ExpiresAt
	if expiresAt == 0 {
		expiresAt = time.Now().Add(SeederAnnounceTTL).Unix()
	}

	if a.PeerID != "" {
		db.Q.UpsertP2PPeer(ctx, dbgen.UpsertP2PPeerParams{
			PeerID:      a.PeerID,
			NostrPub:    ev.PubKey,
			Multiaddr:   a.Multiaddr,
			HttpGateway: a.HTTPGateway,
			Role:        "desktop",
		})
	}

	cidStr := a.CID
	if cidStr == "" {
		cidStr = a.SHA256
	}

	db.Q.UpsertP2PSeeder(ctx, dbgen.UpsertP2PSeederParams{
		Cid:         cidStr,
		PeerID:      a.PeerID,
		HttpGateway: a.HTTPGateway,
		AnnouncedAt: int64(ev.CreatedAt),
		ExpiresAt:   expiresAt,
	})

	db.Q.UpsertP2PRoute(ctx, dbgen.UpsertP2PRouteParams{
		Sha256Hash: a.SHA256,
		PeerPub:    ev.PubKey,
		Source:     "gossip",
		Confidence: 0.5,
		ExpiresAt:  expiresAt,
	})

	log.Printf("[swarm] Stored seeder: peer=%s cid=%s gateway=%s expires=%d",
		a.PeerID[:min(8, len(a.PeerID))], cidStr[:min(8, len(cidStr))], a.HTTPGateway, expiresAt)
}

func storePeerAttestation(ctx context.Context, db *store.DB, ev *nostr.Event) {
	a, err := ParsePeerAttestation(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse peer attestation: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[swarm] Failed to insert attester node: %v", err)
	}
	if err := db.Q.InsertNode(ctx, a.SubjectPub); err != nil {
		log.Printf("[swarm] Failed to insert subject node: %v", err)
	}

	db.Q.UpsertP2PReputation(ctx, dbgen.UpsertP2PReputationParams{
		SubjectPub:     a.SubjectPub,
		AttesterPub:    ev.PubKey,
		BytesReceived:  a.BytesReceived,
		BlocksReceived: a.BlocksReceived,
		EventID:        ev.ID,
		UpdatedAt:      a.CreatedAt,
	})

	log.Printf("[swarm] Stored peer attestation from %s about %s: %d bytes, %d blocks",
		ev.PubKey[:8], a.SubjectPub[:min(8, len(a.SubjectPub))], a.BytesReceived, a.BlocksReceived)
}

// UpsertPeerAddrFromPost fills in a peer's dialable libp2p multiaddr from
// one of their posts (see the "p2p" imeta field built in pkg/twitter's
// postCreate and parsed in pkg/twitter/sync.go), but only as a fallback
// when we don't already know a PeerID for them — a post can be
// backfilled/historical, so its embedded info may be stale by the time
// it's ingested, and must never clobber a fresher live Kind 10094
// announcement (storePeerAddress). Stops being consulted at all once any
// address, from either source, exists — that address's own periodic
// re-announcement/TTL then takes over.
func UpsertPeerAddrFromPost(ctx context.Context, db *store.DB, nostrPub, multiaddr string) {
	if multiaddr == "" {
		return
	}
	if existing, err := db.Q.GetPeerAddr(ctx, nostrPub); err == nil && existing.PeerID != "" {
		return
	}

	addr, err := ma.NewMultiaddr(multiaddr)
	if err != nil {
		return
	}
	info, err := peer.AddrInfoFromP2pAddr(addr)
	if err != nil {
		return
	}
	addrs := make([]string, len(info.Addrs))
	for i, a := range info.Addrs {
		addrs[i] = a.String()
	}
	multiaddrsJSON, err := json.Marshal(addrs)
	if err != nil {
		return
	}

	db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub:   nostrPub,
		PeerID:     info.ID.String(),
		Multiaddrs: string(multiaddrsJSON),
		ExpiresAt:  time.Now().Add(PeerAddressTTL).Unix(),
	})
}

func storePeerAddress(ctx context.Context, db *store.DB, ev *nostr.Event) {
	if _, err := db.Q.GetNodeByPub(ctx, ev.PubKey); err != nil {
		return
	}

	p, err := ParsePeerAddress(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse peer address: %v", err)
		return
	}

	if p.ExpiresAt > 0 && p.ExpiresAt < time.Now().Unix() {
		return
	}

	expiresAt := p.ExpiresAt
	if expiresAt == 0 {
		expiresAt = time.Now().Add(PeerAddressTTL).Unix()
	}

	multiaddrsJSON, _ := json.Marshal(p.Multiaddrs)

	db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub:    ev.PubKey,
		PeerID:      p.PeerID,
		Multiaddrs:  string(multiaddrsJSON),
		HttpGateway: p.HTTPGateway,
		YggAddr:     p.YggAddr,
		ExpiresAt:   expiresAt,
	})

	log.Printf("[swarm] Stored peer address from %s (peer=%s multiaddrs=%d)",
		ev.PubKey[:min(8, len(ev.PubKey))], p.PeerID[:min(8, len(p.PeerID))], len(p.Multiaddrs))
}

func routePruneLoop(ctx context.Context, db *store.DB) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := db.Q.DeleteExpiredRoutes(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired routes: %v", err)
			}
			if err := db.Q.DeleteExpiredPeerAddrs(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired peer addrs: %v", err)
			}
		}
	}
}

// seederPruneLoop periodically removes expired seeder records.
func seederPruneLoop(ctx context.Context, db *store.DB) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := db.Q.DeleteExpiredSeeders(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired seeders: %v", err)
			}
		}
	}
}
