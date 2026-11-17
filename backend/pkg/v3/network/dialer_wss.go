package network

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// defaultWSSTimeout bounds a single publish/query round trip when no explicit
// timeout is configured.
const defaultWSSTimeout = 10 * time.Second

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

	relay, err := nostr.RelayConnect(ctx, addr.Addr)
	if err != nil {
		return nil, fmt.Errorf("network: wss dial %s: %w", addr.Addr, err)
	}
	return &wssConn{relay: relay, endpoint: Endpoint{Address: addr}}, nil
}

// wssConn is a live connection to one relay over plain websocket.
type wssConn struct {
	relay    *nostr.Relay
	endpoint Endpoint
}

var _ Conn = (*wssConn)(nil)

func (c *wssConn) Endpoint() Endpoint { return c.endpoint }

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
	return nil
}

func (c *wssConn) Query(filter Filter) ([]Note, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultWSSTimeout)
	defer cancel()
	events, err := c.relay.QuerySync(ctx, toNostrFilter(filter))
	if err != nil {
		return nil, fmt.Errorf("network: wss query: %w", err)
	}
	notes := make([]Note, len(events))
	for i, evt := range events {
		notes[i] = NoteFromEvent(*evt)
	}
	return notes, nil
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

	out := make(chan Note)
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
				select {
				case out <- NoteFromEvent(*evt):
				case <-done:
					return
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
