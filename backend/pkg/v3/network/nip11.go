package network

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// NIP-11 relay facts at runtime (network-pooling ticket 01). A relay's info
// document (https://nips.nostr.com/11) says what the relay will actually
// accept and how hard it may be leaned on: subscription caps, page-size
// caps, payment/auth walls. The node fetches it once per relay per TTL on
// successful dial — never speculatively for relays no plan named — and the
// facts steer publish plans away from relays that would silently drop the
// event, and subscription placement away from relays already at their
// connection budget. The only existing NIP-11 reader before this was the
// stand-alone relayprobe CLI whose findings are hard-coded comments in
// bootstrap.go; this is the runtime consumer.

// RelayFacts is a NIP-11 info document distilled to the fields planning
// reads. Zero-valued numeric fields mean "unknown/not declared" — a relay
// that says nothing about subscriptions is treated as uncapped, never as
// capped-at-zero.
type RelayFacts struct {
	SupportedNIPs    []int `json:"supported_nips"`
	MaxSubscriptions int   `json:"max_subscriptions"` // limitation.max_subscriptions
	MaxLimit         int   `json:"max_limit"`         // limitation.max_limit (largest page a filter returns)
	AuthRequired     bool  `json:"auth_required"`     // limitation.auth_required
	PaymentRequired  bool  `json:"payment_required"`  // limitation.payment_required
	FetchedAt        time.Time
}

// nip11Doc mirrors the NIP-11 document's relevant fields. Anything else in
// the document is ignored (the NIP's own rule: clients MUST ignore fields
// they do not understand).
type nip11Doc struct {
	SupportedNIPs []int `json:"supported_nips"`
	Limitation    *struct {
		MaxSubscriptions *int  `json:"max_subscriptions"`
		MaxLimit         *int  `json:"max_limit"`
		AuthRequired     *bool `json:"auth_required"`
		PaymentRequired  *bool `json:"payment_required"`
	} `json:"limitation"`
}

// NIP11Fetcher is the fetch seam: the HTTP client in production, a scripted
// counter in tests. Injected via NetworkView.SetNIP11Fetcher; nil (the
// default, and the browser tier's permanent state — no direct HTTP socket
// shape exists there) keeps every fetch a no-op.
type NIP11Fetcher interface {
	// FetchRelayFacts fetches and parses the relay's info document from its
	// WebSocket URL ("wss://…" or "ws://…").
	FetchRelayFacts(ctx context.Context, relayURL string) (RelayFacts, error)
}

// httpNIP11Fetcher is the production fetcher: one GET, one JSON decode,
// a hard timeout. Safe for concurrent use.
type httpNIP11Fetcher struct {
	client  *http.Client
	nowFunc func() time.Time
}

// NewHTTPNIP11Fetcher returns the HTTP fetcher. timeout bounds the whole
// request/decode; relays that hang get one failure and the backoff ladder,
// never a hanging goroutine per dial.
func NewHTTPNIP11Fetcher(timeout time.Duration) NIP11Fetcher {
	return &httpNIP11Fetcher{
		client:  &http.Client{Timeout: timeout},
		nowFunc: time.Now,
	}
}

// httpURLFor converts a relay WebSocket URL to the HTTP URL its info
// document is served on: wss→https, ws→http. Anything else is not a
// clearnet relay and has no NIP-11 doc to fetch.
func httpURLFor(relayURL string) (string, bool) {
	switch {
	case strings.HasPrefix(relayURL, "wss://"):
		return "https://" + strings.TrimPrefix(relayURL, "wss://"), true
	case strings.HasPrefix(relayURL, "ws://"):
		return "http://" + strings.TrimPrefix(relayURL, "ws://"), true
	default:
		return "", false
	}
}

// FetchRelayFacts implements NIP11Fetcher.
func (f *httpNIP11Fetcher) FetchRelayFacts(ctx context.Context, relayURL string) (RelayFacts, error) {
	url, ok := httpURLFor(relayURL)
	if !ok {
		return RelayFacts{}, fmt.Errorf("network: nip-11: relay URL %q has no http form", relayURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return RelayFacts{}, fmt.Errorf("network: nip-11: build request: %w", err)
	}
	req.Header.Set("Accept", "application/nostr+json")
	resp, err := f.client.Do(req)
	if err != nil {
		return RelayFacts{}, fmt.Errorf("network: nip-11: fetch %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// A 4xx/5xx is a policy answer, not a transport failure — but the
		// backoff ladder treats them the same: try later, not now.
		return RelayFacts{}, fmt.Errorf("network: nip-11: %s answered %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return RelayFacts{}, fmt.Errorf("network: nip-11: read %s: %w", url, err)
	}
	return parseNIP11Doc(body, f.nowFunc())
}

func parseNIP11Doc(body []byte, at time.Time) (RelayFacts, error) {
	var doc nip11Doc
	if err := json.Unmarshal(body, &doc); err != nil {
		return RelayFacts{}, fmt.Errorf("network: nip-11: parse: %w", err)
	}
	facts := RelayFacts{SupportedNIPs: doc.SupportedNIPs, FetchedAt: at}
	if doc.Limitation != nil {
		if doc.Limitation.MaxSubscriptions != nil {
			facts.MaxSubscriptions = *doc.Limitation.MaxSubscriptions
		}
		if doc.Limitation.MaxLimit != nil {
			facts.MaxLimit = *doc.Limitation.MaxLimit
		}
		if doc.Limitation.AuthRequired != nil {
			facts.AuthRequired = *doc.Limitation.AuthRequired
		}
		if doc.Limitation.PaymentRequired != nil {
			facts.PaymentRequired = *doc.Limitation.PaymentRequired
		}
	}
	return facts, nil
}

// OnDialFetchFacts is the dial hook: fetch the relay's facts asynchronously
// if a fetcher is installed, no fetch is due (TTL unexpired, backoff
// unexpired, none in flight), and the address has an HTTP form. Called by
// ConnectionManager.dial on success — and only there, which is what keeps
// the ticket's "never fetched speculatively for relays not in a plan" true:
// no dial, no fetch.
//
// Synchronous part is lock-only (cheap); the HTTP round trip runs on its
// own goroutine. One fetch per relay is in flight at a time — the in-flight
// mark is taken under the view's lock before the goroutine starts.
func (v *NetworkView) OnDialFetchFacts(relayID, relayURL string) {
	if relayID == "" {
		return
	}
	v.mu.Lock()
	if v.nip11 == nil || v.factsInFlight[relayID] || !v.factsDue(relayID) {
		v.mu.Unlock()
		return
	}
	if _, ok := httpURLFor(relayURL); !ok {
		// Not an HTTP-shaped address (ygg/p2p/tor): nothing to fetch, ever.
		// Do not spend backoff or a due-stamp on it.
		v.mu.Unlock()
		return
	}
	fetcher := v.nip11
	v.factsInFlight[relayID] = true
	v.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		facts, err := fetcher.FetchRelayFacts(ctx, relayURL)

		v.mu.Lock()
		delete(v.factsInFlight, relayID)
		now := v.clock()
		if err != nil {
			// Failure ladder: double from the last failure, capped at the
			// TTL itself — a dead HTTP endpoint can never be retried more
			// often than a fresh fact would have been.
			backoff := v.factsBackoff[relayID] * 2
			if backoff == 0 {
				backoff = NIP11BackoffInitial
			}
			if backoff > NIP11FactsTTL {
				backoff = NIP11FactsTTL
			}
			v.factsBackoff[relayID] = backoff
			v.factsNextTry[relayID] = now.Add(backoff)
		} else {
			facts.FetchedAt = now
			v.relayFacts[relayID] = facts
			v.factsBackoff[relayID] = 0
			v.factsNextTry[relayID] = now.Add(NIP11FactsTTL)
		}
		v.mu.Unlock()
	}()
}

// factsDue reports whether a fetch for relayID may start now: no
// next-try stamp, or one already past. Caller holds mu.
func (v *NetworkView) factsDue(relayID string) bool {
	next, ok := v.factsNextTry[relayID]
	if !ok {
		return true
	}
	return !v.clock().Before(next)
}

// RelayFact returns the relay's fetched facts, if any.
func (v *NetworkView) RelayFact(relayID string) (RelayFacts, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	f, ok := v.relayFacts[relayID]
	return f, ok
}

// SetNIP11Fetcher installs the fetcher (nil disables — the default, and the
// browser tier's permanent state).
func (v *NetworkView) SetNIP11Fetcher(f NIP11Fetcher) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.nip11 = f
}

// relayFactsSnapshot is the map copy readouts (ticket 05) take under RLock.
func (v *NetworkView) relayFactsSnapshot() map[string]RelayFacts {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make(map[string]RelayFacts, len(v.relayFacts))
	for id, f := range v.relayFacts {
		out[id] = f
	}
	return out
}

// RelayFactsSnapshot copies every fetched relay's facts — the map readout's
// NIP-11 half (network-pooling ticket 05).
func (v *NetworkView) RelayFactsSnapshot() map[string]RelayFacts {
	return v.relayFactsSnapshot()
}
