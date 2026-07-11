package relay

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type RelayRole string

const (
	RoleInbox   RelayRole = "inbox"
	RoleOutbox  RelayRole = "outbox"
	RoleGeneral RelayRole = "general"
	RoleTopic   RelayRole = "topic"
)

type ManagedRelay struct {
	URL         string
	Role        RelayRole
	ConnectedAt time.Time
	cancel      context.CancelFunc
}

type Manager struct {
	mu       sync.RWMutex
	pool     *nostr.SimplePool
	relays   map[string]*ManagedRelay
	db       *store.DB
	ctx      context.Context
	handlers []Subscription
}

var GlobalManager *Manager

func NewManager(ctx context.Context, pool *nostr.SimplePool, db *store.DB) *Manager {
	m := &Manager{
		pool:   pool,
		relays: make(map[string]*ManagedRelay),
		db:     db,
		ctx:    ctx,
	}
	GlobalManager = m
	return m
}

func (m *Manager) Pool() *nostr.SimplePool {
	return m.pool
}

func (m *Manager) SetHandlers(handlers []Subscription) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handlers = handlers
}

func (m *Manager) ConnectRelay(url string, role RelayRole, filters nostr.Filters) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	normalized := nostr.NormalizeURL(url)

	if existing, ok := m.relays[normalized]; ok {
		if existing.cancel != nil {
			existing.cancel()
		}
	}

	_, err := m.pool.EnsureRelay(normalized)
	if err != nil {
		return err
	}

	relayCtx, cancel := context.WithCancel(m.ctx)

	m.relays[normalized] = &ManagedRelay{
		URL:         normalized,
		Role:        role,
		ConnectedAt: time.Now(),
		cancel:      cancel,
	}

	if len(filters) > 0 && len(m.handlers) > 0 {
		go m.subscribeRelay(relayCtx, normalized, filters)
	}

	log.Printf("[relay] Connected relay %s (role=%s)", normalized, role)
	return nil
}

func (m *Manager) subscribeRelay(ctx context.Context, url string, filters nostr.Filters) {
	sub := m.pool.SubMany(ctx, []string{url}, filters) //nolint:staticcheck // SubMany accepts Filters; SubscribeMany only takes single Filter
	for ev := range sub {
		m.mu.RLock()
		handlers := m.handlers
		m.mu.RUnlock()
		for _, h := range handlers {
			if filtersMatch(h.Filters, ev.Event) {
				h.Handler(ctx, ev.Event)
			}
		}
	}
}

func (m *Manager) AddLateSubscriptions(subs []Subscription) {
	if len(subs) == 0 {
		return
	}

	m.mu.Lock()
	m.handlers = append(m.handlers, subs...)
	var urls []string
	for u := range m.relays {
		urls = append(urls, u)
	}
	m.mu.Unlock()

	var filters nostr.Filters
	for _, s := range subs {
		filters = append(filters, s.Filters...)
		log.Printf("[relay] late-registered subscription: %s", s.Name)
	}

	for _, url := range urls {
		go m.subscribeRelay(m.ctx, url, filters)
	}
}

func (m *Manager) DisconnectRelay(url string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	normalized := nostr.NormalizeURL(url)
	if mr, ok := m.relays[normalized]; ok {
		if mr.cancel != nil {
			mr.cancel()
		}
		delete(m.relays, normalized)
		log.Printf("[relay] Disconnected relay %s", normalized)
	}
}

func (m *Manager) GetConnectedRelays() []ManagedRelay {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]ManagedRelay, 0, len(m.relays))
	for _, mr := range m.relays {
		result = append(result, ManagedRelay{
			URL:         mr.URL,
			Role:        mr.Role,
			ConnectedAt: mr.ConnectedAt,
		})
	}
	return result
}

func (m *Manager) GetRelaysByRole(role RelayRole) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var urls []string
	for _, mr := range m.relays {
		if mr.Role == role {
			urls = append(urls, mr.URL)
		}
	}
	return urls
}

func (m *Manager) GetAllRelayURLs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	urls := make([]string, 0, len(m.relays))
	for _, mr := range m.relays {
		urls = append(urls, mr.URL)
	}
	return urls
}

func (m *Manager) PublishToRole(ctx context.Context, evt nostr.Event, roles ...RelayRole) {
	m.mu.RLock()
	var urls []string
	roleSet := make(map[RelayRole]bool, len(roles))
	for _, r := range roles {
		roleSet[r] = true
	}
	for _, mr := range m.relays {
		if roleSet[mr.Role] {
			urls = append(urls, mr.URL)
		}
	}
	m.mu.RUnlock()

	if len(urls) == 0 {
		return
	}

	resultsCh := m.pool.PublishMany(ctx, urls, evt)
	go func() {
		for result := range resultsCh {
			if result.Error != nil {
				log.Printf("[relay] publish to %s FAILED: %v", result.RelayURL, result.Error)
			}
		}
	}()
}

func (m *Manager) PublishToAll(ctx context.Context, evt nostr.Event) {
	urls := m.GetAllRelayURLs()
	if len(urls) == 0 {
		return
	}

	resultsCh := m.pool.PublishMany(ctx, urls, evt)
	go func() {
		for result := range resultsCh {
			if result.Error != nil {
				log.Printf("[relay] publish to %s FAILED: %v", result.RelayURL, result.Error)
			}
		}
	}()
}

func roleFromString(s string) RelayRole {
	switch s {
	case "inbox":
		return RoleInbox
	case "outbox":
		return RoleOutbox
	case "topic":
		return RoleTopic
	default:
		return RoleGeneral
	}
}
