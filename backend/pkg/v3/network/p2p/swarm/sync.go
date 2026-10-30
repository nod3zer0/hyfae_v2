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

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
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
//
// Nothing calls this today (the relay ingestion it fed is a dead entry point
// post-v3); keep it wired to the new store so a future re-enable is a
// call-site change, not a rewrite.
func RegisterSync(ctx context.Context, store repository.Store, registry *relay.Registry, onUiEvent EmitFunc) {
	rl := newRateLimiter()

	registry.Register(relay.Subscription{
		Name:    "swarm/nip94",
		Filters: nostr.Filters{{Kinds: []int{KindNIP94FileMetadata}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeNIP94Manifest(ctx, store, ev)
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
			storeSeederAnnouncement(ctx, store, ev)
		},
	})

	registry.Register(relay.Subscription{
		Name:    "swarm/attestation",
		Filters: nostr.Filters{{Kinds: []int{KindSeedingReport}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storePeerAttestation(ctx, store, ev)
		},
	})

	registry.Register(relay.Subscription{
		Name:    "swarm/peer-addr",
		Filters: nostr.Filters{{Kinds: []int{KindPeerAddress}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storePeerAddress(ctx, store, ev)
		},
	})

	go seederPruneLoop(ctx, store)
	go routePruneLoop(ctx, store)

	log.Println("[swarm] Registered P2P subscriptions (Kind 1063/10094/20094/30094).")
}

func storeNIP94Manifest(ctx context.Context, store repository.Store, ev *nostr.Event) {
	m, err := ParseNIP94Event(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse NIP-94 event: %v", err)
		return
	}

	// Ensure a node row exists for the author (the zero-UpdatedAt upsert is
	// the old INSERT OR IGNORE: creates if absent, never clobbers).
	if err := store.Nodes().Save(ctx, social.Node{Pubkey: ev.PubKey}); err != nil {
		log.Printf("[swarm] Failed to insert NIP-94 author node: %v", err)
	}

	sha256Short := m.SHA256
	if len(sha256Short) > 8 {
		sha256Short = sha256Short[:8]
	}
	log.Printf("[swarm] Stored NIP-94 manifest: sha256=%s url=%s from=%s", sha256Short, m.URL, ev.PubKey[:8])
}

func storeSeederAnnouncement(ctx context.Context, store repository.Store, ev *nostr.Event) {
	// Only trust announcements from nodes in our social graph
	if _, err := store.Nodes().Get(ctx, ev.PubKey); err != nil {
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
		store.P2P().SavePeer(ctx, repository.P2PPeer{
			PeerID:      a.PeerID,
			NostrPub:    ev.PubKey,
			Multiaddr:   a.Multiaddr,
			HTTPGateway: a.HTTPGateway,
			Role:        "desktop",
		})
	}

	cidStr := a.CID
	if cidStr == "" {
		cidStr = a.SHA256
	}

	store.P2P().SaveSeeder(ctx, repository.P2PSeeder{
		CID:         cidStr,
		PeerID:      a.PeerID,
		HTTPGateway: a.HTTPGateway,
		AnnouncedAt: int64(ev.CreatedAt),
		ExpiresAt:   expiresAt,
	})

	store.P2P().SaveRoute(ctx, repository.P2PRoute{
		SHA256:     a.SHA256,
		PeerPub:    ev.PubKey,
		Source:     "gossip",
		Confidence: 0.5,
		ExpiresAt:  expiresAt,
	})

	log.Printf("[swarm] Stored seeder: peer=%s cid=%s gateway=%s expires=%d",
		a.PeerID[:min(8, len(a.PeerID))], cidStr[:min(8, len(cidStr))], a.HTTPGateway, expiresAt)
}

func storePeerAttestation(ctx context.Context, store repository.Store, ev *nostr.Event) {
	a, err := ParsePeerAttestation(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse peer attestation: %v", err)
		return
	}

	if err := store.Nodes().Save(ctx, social.Node{Pubkey: ev.PubKey}); err != nil {
		log.Printf("[swarm] Failed to insert attester node: %v", err)
	}
	if err := store.Nodes().Save(ctx, social.Node{Pubkey: a.SubjectPub}); err != nil {
		log.Printf("[swarm] Failed to insert subject node: %v", err)
	}

	store.P2P().SaveAttestation(ctx, repository.P2PAttestation{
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
// UpsertPeerAddrFromPost fills in a peer's dialable libp2p multiaddr from
// one of their posts (see the "p2p" imeta field parsed at ingest time), but
// only as a fallback when we don't already know a PeerID for them — a post
// can be backfilled/historical, so its embedded info may be stale by the
// time it's ingested, and must never clobber a fresher live Kind 10094
// announcement (storePeerAddress). Stops being consulted at all once any
// address, from either source, exists — that address's own periodic
// re-announcement/TTL then takes over.
func UpsertPeerAddrFromPost(ctx context.Context, store repository.Store, nostrPub, multiaddr string) {
	if multiaddr == "" {
		return
	}
	if existing, err := store.P2P().GetPeerAddr(ctx, nostrPub); err == nil && existing.PeerID != "" {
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

	store.P2P().SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub:   nostrPub,
		PeerID:     info.ID.String(),
		Multiaddrs: string(multiaddrsJSON),
		ExpiresAt:  time.Now().Add(PeerAddressTTL).Unix(),
	})
}

func storePeerAddress(ctx context.Context, store repository.Store, ev *nostr.Event) {
	if _, err := store.Nodes().Get(ctx, ev.PubKey); err != nil {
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

	store.P2P().SavePeerAddr(ctx, repository.P2PPeerAddr{
		NostrPub:    ev.PubKey,
		PeerID:      p.PeerID,
		Multiaddrs:  string(multiaddrsJSON),
		HTTPGateway: p.HTTPGateway,
		YggAddr:     p.YggAddr,
		ExpiresAt:   expiresAt,
	})

	log.Printf("[swarm] Stored peer address from %s (peer=%s multiaddrs=%d)",
		ev.PubKey[:min(8, len(ev.PubKey))], p.PeerID[:min(8, len(p.PeerID))], len(p.Multiaddrs))
}

func routePruneLoop(ctx context.Context, store repository.Store) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := store.P2P().DeleteExpiredRoutes(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired routes: %v", err)
			}
			if err := store.P2P().DeleteExpiredPeerAddrs(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired peer addrs: %v", err)
			}
		}
	}
}

// seederPruneLoop periodically removes expired seeder records.
func seederPruneLoop(ctx context.Context, store repository.Store) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := store.P2P().DeleteExpiredSeeders(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired seeders: %v", err)
			}
		}
	}
}
