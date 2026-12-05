package network

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// defaultWSSTimeout bounds a single publish/query round trip when no explicit
// timeout is configured.
const defaultWSSTimeout = 10 * time.Second

// subscribeOutBuffer bounds each subscription's delivery channel. The
// forwarding goroutine drops the oldest buffered note when the consumer
// falls behind instead of blocking — a blocked forward backpressures the
// library's read loop and, through the TCP receive window, parks the
// hub's synchronous-write read loop (ticket 13's deaf-connection
// mechanism).
const subscribeOutBuffer = 1024

// defaultDialTimeout bounds establishing a connection, which is separate
// because it fails differently: a healthy relay handshakes in well under a
// second (measured 0.6s to relay.damus.io from a normal network), while an
// unreachable one blocks for the whole budget. Sharing one 10s budget between
// the two meant a relay that is simply down held every fan-out open for 10s
// per attempt; the round trips keep the longer budget because a slow-but-live
// relay can genuinely need it.
const defaultDialTimeout = 3 * time.Second

// WSSDialer is the live Dialer for plain websocket Nostr relays — the one
// transport that has ever actually worked in this codebase, and the
// minimum needed for the network layer to talk to a real relay at all.
type WSSDialer struct {
	// DialTimeout bounds how long a single Dial waits to connect. Zero
	// uses defaultDialTimeout.
	DialTimeout time.Duration

	// ByteMeter is the resource policy's daily-usage counter: every
	// wire write and every delivered note's raw size charges it. The
	// composition root installs the meter once at boot; nil (every
	// pre-policy caller and the cap-less default policy) skips
	// charging — a meter that doesn't exist costs nothing, the same
	// nil-means-today's-shape rule every other gate follows.
	ByteMeter func(int64)

	// OnRelayPressure receives the relay's NOTICE stream (its own
	// complaints: rate-limit lines, "your IP has been temporarily
	// blocked", the closed/restricted prefixes). The ConnectionManager
	// feeds matching notices into the AIMD accounting — the pressure
	// signal's real arrival point, the fix for the "no backoff, 64 rps
	// while the relay had blocked us" report: a relay that tells us to
	// slow down over its NOTICE channel tightened the allowance only
	// when a publish error happened to carry a marker substring;
	// notices went to the library's default logger and died there.
	// Nil skips (test harnesses).
	OnRelayPressure func(relayID string, notice string)
}

var _ Dialer = (*WSSDialer)(nil)

func (d *WSSDialer) Transport() Transport { return TransportWSS }

// Dial opens a websocket connection to addr.Addr (a "ws://" or "wss://"
// URL). addr.Transport is not checked here — ConnectionManager only ever
// routes a WSS-addressed Endpoint to this dialer.
func (d *WSSDialer) Dial(addr Address) (Conn, error) {
	timeout := d.DialTimeout
	if timeout == 0 {
		timeout = defaultDialTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// The NOTICE handler is the pressure channel (see OnRelayPressure):
	// the relay's own complaints flow here, and every notice that
	// matches a rejection marker tightens the AIMD allowance — not just
	// publish errors, which is all the old wiring saw. Every dial passes
	// the handler, so a relay that blocked us is punished the moment it
	// says so, before the next publish even tries.
	relay, err := nostr.RelayConnect(ctx, addr.Addr, nostr.WithNoticeHandler(func(notice string) {
		if d.OnRelayPressure == nil {
			return
		}
		d.OnRelayPressure(addr.Addr, notice)
	}))
	if err != nil {
		return nil, fmt.Errorf("network: wss dial %s: %w", addr.Addr, err)
	}
	return &wssConn{relay: relay, endpoint: Endpoint{Address: addr}, byteMeter: d.ByteMeter}, nil
}

// wssConn is a live connection to one relay over plain websocket.
type wssConn struct {
	relay    *nostr.Relay
	endpoint Endpoint
	// byteMeter charges the daily usage meter (see WSSDialer.ByteMeter);
	// nil skips charging.
	byteMeter func(int64)
}

var _ Conn = (*wssConn)(nil)

func (c *wssConn) Endpoint() Endpoint { return c.endpoint }

// Healthy reports whether the relay connection is still live — the pool's
// reuse check reads it before handing the conn to another Subscribe. When
// it reports false it also logs the library's recorded connection error:
// the read loop's death reason, which is how the fabric's connection
// churn gets attributed.
func (c *wssConn) Healthy() bool {
	if c.relay.IsConnected() {
		return true
	}
	log.Printf("network: wss conn to %s is dead: %v", c.endpoint.Address.Addr, c.relay.ConnectionError)
	return false
}

// Publish requires note.Raw to already be a signed wire event — carry,
// don't transcode (ADR 0002). Signing happens above this layer, at
// whatever point a module builds and signs a Note; a Dialer never signs
// or otherwise mutates an event, only moves bytes.
func (c *wssConn) Publish(note Note) error {
	if len(note.Raw) == 0 {
		return fmt.Errorf("network: cannot publish a note with no signed Raw form")
	}
	var evt nostr.Event
	if err := json.Unmarshal(note.Raw, &evt); err != nil {
		return fmt.Errorf("network: note.Raw is not a valid event: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultWSSTimeout)
	defer cancel()
	if err := c.relay.Publish(ctx, evt); err != nil {
		return fmt.Errorf("network: wss publish: %w", err)
	}
	// Outgoing bytes charge the daily meter after a successful write:
	// a failed publish was no spend.
	if c.byteMeter != nil {
		c.byteMeter(int64(len(note.Raw)))
	}
	return nil
}

// Query runs one REQ+EOSE round trip on the pooled connection.
//
// The subscription's lifecycle is owned HERE rather than delegated to
// go-nostr's QueryEvents: QueryEvents' watcher goroutine races the
// caller's range loop on EOSE, and whoever loses stops reading — with
// the watcher unsubscribing the moment it wins, a live event dispatched
// in the same window is dropped silently. Owning the lifecycle makes
// the boundary explicit: everything sent before EOSE is collected
// (go-nostr's storedwg orders the EOSE send after every stored
// dispatch's send completes, so a stored event cannot be lost), then
// the subscription ends before late live events can inflate the
// stored answer.
func (c *wssConn) Query(filter Filter) ([]Note, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultWSSTimeout)
	defer cancel()
	sub, err := c.relay.Subscribe(ctx, nostr.Filters{toNostrFilter(filter)})
	if err != nil {
		return nil, fmt.Errorf("network: wss query: %w", err)
	}
	var events []*nostr.Event
	for {
		select {
		case evt, open := <-sub.Events:
			if !open {
				return finishQuery(sub, events, filter.Limit), nil
			}
			events = append(events, evt)
		case <-sub.EndOfStoredEvents:
			// EOSE is the stored-set boundary. Drain Events to quiescence
			// (anything queued there was dispatched before EOSE), then
			// end the subscription — a live event that arrives later
			// belongs to the next subscription, not to a "newest edition
			// of this author" query whose stored answer is complete.
			// Unsub releases a still-blocked dispatcher through its
			// context-done arm instead of leaking it.
			for {
				select {
				case evt, open := <-sub.Events:
					if !open {
						return finishQuery(sub, events, filter.Limit), nil
					}
					events = append(events, evt)
				case <-ctx.Done():
					sub.Unsub()
					return nil, fmt.Errorf("network: wss query: %w", ctx.Err())
				default:
					sub.Unsub()
					return finishQuery(sub, events, filter.Limit), nil
				}
			}
		case <-ctx.Done():
			sub.Unsub()
			return nil, fmt.Errorf("network: wss query: %w", ctx.Err())
		}
	}
}

// finishQuery unsubscribes (idempotent), caps the result to the filter's
// limit keeping the newest events (the hub clamps only its stored replay;
// a live event that slipped in before the unsubscribe is dropped here, not
// returned as an overshoot), and converts the collected wire events into
// the storage representation. Stable on ties: earlier arrival wins, and
// arrival order is preserved.
func finishQuery(sub *nostr.Subscription, events []*nostr.Event, limit int) []Note {
	sub.Unsub()
	if limit > 0 && len(events) > limit {
		sorted := make([]*nostr.Event, len(events))
		copy(sorted, events)
		sort.SliceStable(sorted, func(a, b int) bool {
			return sorted[a].CreatedAt > sorted[b].CreatedAt
		})
		sorted = sorted[:limit]
		kept := make([]*nostr.Event, 0, limit)
		for _, e := range events {
			for _, s := range sorted {
				if s == e {
					kept = append(kept, e)
					break
				}
			}
		}
		events = kept
	}
	notes := make([]Note, len(events))
	for i, evt := range events {
		notes[i] = NoteFromEvent(*evt)
	}
	return notes
}

// Subscribe's forwarding goroutine guards its send on out against done, not
// just the read from sub.Events: without that guard, a goroutine blocked
// mid-send when cancel is called (because nothing is reading out anymore)
// would leak forever, since sub.Unsub alone does not unblock a pending send.
func (c *wssConn) Subscribe(filter Filter) (<-chan Note, func(), error) {
	nf := toNostrFilter(filter)
	if slices.Contains(filter.Kinds, KindMediaSignal) {
		log.Printf("network: media signaling REQ relay=%s kinds=%v tags=%v\n",
			c.endpoint.Address.Addr, nf.Kinds, nf.Tags)
	}
	sub, err := c.relay.Subscribe(context.Background(), nostr.Filters{nf})
	if err != nil {
		return nil, nil, fmt.Errorf("network: wss subscribe: %w", err)
	}

	// out is bounded with drop-oldest on purpose. The forwarding
	// goroutine must never block on its consumer: a blocked forward
	// backpressures the library's read loop, the client's TCP receive
	// window fills, the hub's writes (including the inline pong a ping
	// gets) block, and khatru's read loop — which writes synchronously
	// — parks with it. That is the deaf-connection mechanism ticket 13
	// fingerprinted: TCP ESTABLISHED, the hub's un-read REQ frames
	// sitting in its receive buffer, every later REQ on the connection
	// vanishing. The consumer (the pump) drains at its own pace; a
	// sustained overflow drops the oldest replayed events, which the
	// since-window re-request recovers, rather than stalling the wire.
	out := make(chan Note, subscribeOutBuffer)
	done := make(chan struct{})
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			close(done)
			sub.Unsub()
		})
	}

	go func() {
		defer close(out)
		for {
			select {
			case evt, ok := <-sub.Events:
				if !ok {
					return
				}
				// Every event the library hands this leg. Cross-check
				// against the hub's own store count to split "the hub
				// never sent it" from "the subscriber never read it".
				// The counters increment unconditionally — the atomic
				// add is negligible per event, and a diagnostic read
				// without the env set must still see the totals. The
				// replay dedup does NOT live here: marking at wire-read
				// time branded events that the leg's drop-oldest buffer
				// then evicted as seen-forever. It lives in pumpLeg,
				// after successful downstream handoff.
				wsReads.Add(1)
				if evt.Kind == 31007 {
					wsAckReads.Add(1)
				}
				if os.Getenv("HYFSIM_NOTICE_TRACE") != "" && evt.Kind == KindWantList {
					wssWantReads.Add(1)
				}
				select {
				case out <- NoteFromEvent(*evt):
				default:
					// Drop the oldest buffered note to make room,
					// then retry once; if the send still races a
					// full buffer the newest note is dropped, which
					// a re-request recovers.
					select {
					case <-out:
					default:
					}
					select {
					case out <- NoteFromEvent(*evt):
					default:
					}
				}
			case <-done:
				return
			}
		}
	}()

	return out, cancel, nil
}

func (c *wssConn) Close() error {
	return c.relay.Close()
}

// toNostrFilter maps this layer's transport-agnostic Filter onto the wire
// filter shape a Nostr relay actually understands.
func toNostrFilter(f Filter) nostr.Filter {
	nf := nostr.Filter{
		IDs:     f.IDs,
		Authors: f.Authors,
		Kinds:   f.Kinds,
	}
	if len(f.Tags) > 0 {
		nf.Tags = nostr.TagMap{"t": f.Tags}
	}
	// Tag values ride the same Tags map under their own single-letter
	// keys (i18n ticket 05): nostr.TagMap marshals each key as "#<key>"
	// on the wire, which is exactly the NIP-01 indexed-tag REQ form.
	// The topic path and the value path share the map without collision
	// - "t" is the topic key by convention, TagValues' keys are every
	// other letter.
	for letter, values := range f.TagValues {
		if len(nf.Tags) == 0 {
			nf.Tags = nostr.TagMap{}
		}
		nf.Tags[letter] = values
	}
	if !f.Since.IsZero() {
		ts := nostr.Timestamp(f.Since.Unix())
		nf.Since = &ts
	}
	if !f.Until.IsZero() {
		ts := nostr.Timestamp(f.Until.Unix())
		nf.Until = &ts
	}
	if f.Limit > 0 {
		nf.Limit = f.Limit
	}
	return nf
}

// wssWantReads counts want editions read off the wire by this process's
// websocket subscription pumps — the diagnostic counter the studies read
// against the Subscriber's kind-switch counter to split socket-read loss
// from ingest-pipeline loss.
var wssWantReads atomic.Int64

// WSSWantReads reads the diagnostic counter for the studies.
func WSSWantReads() int64 { return wssWantReads.Load() }

// wsReads and wsAckReads count every event this process's subscription
// pumps read off the wire, and the kind-31007 subset, under
// HYFSIM_WS_TRACE. The hub's own store count minus wsAckReads convicts
// the wire/broadcast half; wsAckReads minus the ingest trace's ack count
// convicts the pumpLeg/out/funnel chain.
var wsReads, wsAckReads atomic.Int64

// WSReadStats reads the diagnostic counters (total reads, ack reads).
func WSReadStats() (int64, int64) { return wsReads.Load(), wsAckReads.Load() }
