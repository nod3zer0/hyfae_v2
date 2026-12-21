package network

// Subscription liveness: keeping a standing REQ alive across the socket drops
// every real connection eventually suffers.
//
// The property this file implements is the one three doc comments in this package
// had been promising for a long time — `ConnectionManager.Subscribe` telling
// callers "callers that want the stream kept alive across relay churn should use
// Subscriber instead of calling this raw", `Subscriber` describing itself as
// "re-establishing them on the ConnectionManager whenever relays drop or rotate",
// and `Subscription` calling that path the managed one, "kept alive across relay
// churn". Nothing re-established anything; all three sentences are corrected as
// part of this change rather than left to describe a component nobody built. When a socket died, go-nostr closed the subscription
// channel, `wssConn`'s forwarding goroutine returned, and the per-relay leg
// inside `Subscribe` returned with it — while the merged `Subscription.Notes`
// channel stayed open, because only `Cancel` closes that one. So the caller kept
// holding a live-looking subscription that would never deliver again for the rest
// of the process's life, and no layer above could see it happen: the drop is
// visible only on the per-relay leg's channel, which nothing outside this package
// holds. That is the whole reason the fix lives here rather than in the pump —
// the pump cannot re-stand what it cannot detect.
//
// The failure was worth naming precisely because of who it hits: a browser tab
// backgrounded for ten minutes, a phone network handoff, a relay restart, a
// laptop lid. On the tier this app ships on first (WASM: one worker, one websocket
// per relay) that is not an edge case but the normal shape of a session, and its
// symptom before this change was a feed that quietly stopped being current while
// every indicator still said connected.
//
// What re-standing costs, and what bounds it: each re-stand is a dial plus a new
// REQ, so an unbounded retry against a relay that is simply gone would be a dial
// per second per relay forever. Two things bound it. The backoff
// (`subRetryBackoff`) takes the retry cost to one dial a minute at the ceiling —
// still fast enough to notice a lid opening. And a re-stand asks for events from
// its own watermark forward, never from before the catch-up cap
// (`restandSince`), so a subscription that has been quietly retrying for a week
// does not come back asking a relay to replay a week of traffic — the same "no
// unbounded history on a standing stream" rule that put `Filter.Since` on the
// pump's REQs in the first place, now applied to the reconnect as well as to the
// first stand.

import (
	"fmt"
	"log"
	"slices"
	"time"
)

// DefaultSubscriptionCatchUpCap is how far back a re-stand may ask for, measured
// from the moment of the re-stand rather than from the moment of the drop.
//
// Seven days is where the cap lands, and the reason is what the standing stream
// is for: the control REQ carries the module kinds a person still wants after a
// holiday (replies, ratings, labels, wiki revisions, gift-wrapped DMs), which are
// low-rate kinds, so a week of them is a retrievable amount; and the same week is
// the boundary past which "catch me up on the live tail" has stopped being a
// subscription's job and become the pull path's (want-list broadcast, backfill,
// ADR 0015). What a re-stand does not fetch is not lost to the app — it is the gap
// the pull path exists to close, which is ADR 0024's replay semantics. The
// ingestion pump caps its own persisted watermark with this same constant so the
// two layers cannot drift apart.
//
// A negative SubscriptionCatchUpCap means no floor at all, which is what a test
// asserting the uncapped shape wants rather than a second code path.
const DefaultSubscriptionCatchUpCap = 7 * 24 * time.Hour

// subRetryBackoff is the wait before each consecutive re-stand attempt, the last
// entry repeating. It exists so that "the relay is down for the night" costs about
// sixty dials rather than one per second, while "the lid opened two seconds ago"
// is still noticed within a second.
var subRetryBackoff = []time.Duration{
	time.Second,
	2 * time.Second,
	5 * time.Second,
	10 * time.Second,
	30 * time.Second,
	time.Minute,
}

// subStreamEnd is the reason recorded when a relay's subscription stream closes
// while the subscription itself is still standing. It reaches NetworkView, and
// from there `RelayHealth.LastErr` and `SeedReport` (ticket 02's field): this
// layer has no logging of its own, so a recorded reason is the only way the
// event can be seen at all — which is why it carries a sentence rather than being
// dropped.
var subStreamEnd = fmt.Errorf("network: subscription stream ended (connection lost)")

// mediaSignalDebug restricts per-leg restand diagnostics to the media blob
// plane. A normal app stands several subscriptions per relay; logging every
// ordinary stream churn would drown the one signaling failure a user can
// actually reproduce.
func mediaSignalDebug(filter Filter) bool {
	return slices.Contains(filter.Kinds, KindMediaSignal)
}

// subLeg is one relay's leg of a subscription: the connection that carries it (so
// a dead one can be recognised and evicted), the stream to read, and the handle to
// release it.
//
// `stood` is what makes the release rules safe. The leg the subscription was built
// with belongs to the subscription's own cancelAll, which calls its cancel at
// teardown; only the legs this file stands are ours to release. The distinction is
// not pedantry: the `Conn` interface promises that cancel "also closes the channel",
// so a well-behaved implementation double-cancels into a closed-channel panic. The
// live WSS leg gets away with it behind a sync.Once; this tree's own fakes do not,
// and one of them panicked exactly here when this file first released every leg it
// saw. Hence: release what you stood, once, and leave the entry leg to the
// subscription that created it.
type subLeg struct {
	conn     Conn
	notes    <-chan Note
	cancel   func()
	stood    bool
	released bool
}

// release lets go of a leg this goroutine stood, at most once.
func (l *subLeg) release() {
	if l == nil || !l.stood || l.released || l.cancel == nil {
		return
	}
	l.released = true
	l.cancel()
}

// streamFromRelay owns one relay's leg of a subscription for that subscription's
// whole life: forward what the relay pushes, and when the push stream dies,
// re-stand the REQ on a fresh connection and keep forwarding into the same merged
// channel the caller already holds.
//
// It returns only when the subscription is cancelled, which is what keeps the
// caller's WaitGroup — and therefore its close of the merged channel — meaning
// "cancelled" rather than "the relay hung up on us".
//
// The watermark is per leg and in-memory: it is what lets a re-stand ask "from
// where I left off" instead of "from when the app started", and it deliberately
// does not outlive the subscription. Surviving a process restart is a different
// failure with a different owner: the ingestion pump persists its own watermark
// above this layer, because the network layer has no store and would have to
// invent a second one to do it here.
func (c *ConnectionManager) streamFromRelay(ep Endpoint, filter Filter, leg subLeg, out chan<- Note, done chan struct{}) {
	watermark := filter.Since
	// The leg's state belongs to this goroutine alone, so it needs no lock. The
	// subscription's cancelAll releases the leg it was handed at stand time; from
	// here this goroutine owns whatever leg is current, including the ones it
	// stands itself, so the cleanup reads the variable rather than a captured
	// first value — and re-standing in a loop must not accumulate a defer per
	// attempt.
	current := leg
	defer func() { current.release() }()

	// A bounded REQ is expected to end: a filter with an `until`, or one asking a
	// relay for history, describes a finite result, and a stream that closes after
	// delivering it is the relay finishing the job rather than dropping us. Re-standing
	// such a subscription would re-run a finished query forever, one REQ per backoff
	// step, which is a request loop dressed up as resilience. Every standing
	// subscription this app cares about — the ingestion pump's three live tails, the
	// want-list responder — is open-ended, so this costs nothing in practice and the
	// asymmetry is the safe direction: a live tail is re-held, a finished query is
	// left finished.
	bounded := !filter.Until.IsZero() || filter.Mode == QueryHistorical

	for attempt := 0; ; attempt++ {
		if cancelled := c.pumpLeg(current, ep.Relay.ID, out, done, &watermark); cancelled {
			return
		}
		if bounded {
			return
		}

		// The stream ended on its own. The connection carried it, so the
		// connection is the suspect: record the failure (which marks the relay not
		// alive and carries the verbatim reason, cleared again by the next real
		// dial) and take that connection out of the pool — `dial` hands back
		// whatever is pooled without probing it, so leaving a dead socket there
		// would have the re-stand re-subscribe on the very connection that just
		// died.
		//
		// A leg this file stood is released now rather than at return, so its dead
		// REQ stops counting against a connection the subscription's other legs may
		// still share. The leg the subscription came in with is not ours to release
		// (see subLeg.stood): cancelAll holds it and calls it at teardown, and its
		// stream closing is itself the evidence that there is nothing left to unsub.
		if mediaSignalDebug(filter) {
			log.Printf("network: media signaling leg ended relay=%s\n", ep.Relay.ID)
		}
		c.view.RecordDial(ep, subStreamEnd)
		current.release()
		c.evictConn(ep.Relay.ID, current.conn)
		// The dead socket's own close: the eviction only removes the pool
		// entry ("other legs may still read it" — the sharing posture),
		// but a conn whose stream just ended on a socket-level death has
		// no live reader to protect and no future holder — its go-nostr
		// read/ping loop pair parks forever, one pair per dropped
		// reconnect, which at subscription-roster scale was ~10k leaked
		// goroutines (the world-scale gate's dump). Healthy evictions
		// (the restand-refused case below) keep the shared-socket
		// posture: close only what the health check convicts.
		if !current.conn.Healthy() {
			go current.conn.Close()
		}

		ladder := c.SubscriptionRetryBackoff
		if len(ladder) == 0 {
			ladder = subRetryBackoff
		}
		delay := ladder[len(ladder)-1]
		if attempt < len(ladder) {
			delay = ladder[attempt]
		}
		select {
		case <-done:
			return
		case <-time.After(delay):
		}

		select {
		case <-done:
			return
		default:
		}
		conn, err := c.dial(ep)
		if err != nil {
			// dial recorded the failure in the view; keep backing off.
			continue
		}
		select {
		case <-done:
			// The dial completed after cancellation and has already pooled
			// the connection; no live owner will forget it otherwise.
			c.ForgetIdle(ep.Relay.ID)
			return
		default:
		}
		f := filter
		f.Since = c.restandSince(watermark)
		notes, cancel, err := conn.Subscribe(f)
		if err != nil {
			c.view.RecordDial(ep, err)
			// Evict but do not close on the HEALTHY case: the connection
			// may be the one the subscription's other legs are still
			// reading, and a failed REQ on it is not evidence the socket
			// is dead. A dead one has no such reader — its read/ping
			// loop pair leaks exactly like the stream-end case above.
			c.evictConn(ep.Relay.ID, conn)
			if !conn.Healthy() {
				go conn.Close()
			}
			if mediaSignalDebug(filter) {
				log.Printf("network: media signaling restand failed relay=%s err=%v\n",
					ep.Relay.ID, err)
			}
			continue
		}
		if mediaSignalDebug(filter) {
			log.Printf("network: media signaling restand relay=%s\n", ep.Relay.ID)
		}
		next := subLeg{conn: conn, notes: notes, cancel: cancel, stood: true}
		// cancelAll may have run while this REQ was in flight, in which case
		// nothing else will ever release the subscription just stood — drop it
		// here rather than leak a live REQ onto a dead subscription.
		select {
		case <-done:
			next.release()
			c.ForgetIdle(ep.Relay.ID)
			return
		default:
		}
		current = next
	}
}

// pumpLeg forwards one leg's notes into the merged subscription stream, stamping
// provenance and advancing the leg's watermark as it goes. It reports true when
// the subscription was cancelled — the one case in which the caller must not
// re-stand.
//
// Telling "cancelled" from "dropped" needs care, because a cancel closes the leg
// channel too: `cancelAll` closes `done` first and only then invokes the cancels,
// so a leg whose channel closed checks `done` before concluding anything, and the
// answer is stable.
func (c *ConnectionManager) pumpLeg(leg subLeg, relayID string, out chan<- Note, done chan struct{}, watermark *time.Time) bool {
	for {
		select {
		case <-done:
			return true
		case n, alive := <-leg.notes:
			if !alive {
				select {
				case <-done:
					return true
				default:
					return false
				}
			}
			n.SeenOn = appendUnique(n.SeenOn, relayID)
			if n.Timestamp.After(*watermark) {
				*watermark = n.Timestamp
			}
			// No replay dedup here. A ConnectionManager-scoped dedup
			// marks an event delivered when ANY leg hands it to ANY
			// consumer — but the pump's control leg and a Subscriber's
			// coordination REQ deliver to different ingests, so the
			// control leg's delivery branded the coordination REQ's
			// replay of the same archive event as seen, and the acks
			// never reached the only handler that consumes them. Replay
			// suppression is each consumer's own funnel dedup (the
			// Subscriber marks after its own handoff; the sim pump's
			// ingest dedup marks after row verification).
			select {
			case out <- n:
			case <-done:
				return true
			}
		}
	}
}

// restandSince is the `Since` a re-stand asks for: the leg's own watermark, never
// so old that a long-quiet subscription comes back and pulls the archive.
func (c *ConnectionManager) restandSince(watermark time.Time) time.Time {
	budget := c.SubscriptionCatchUpCap
	if budget == 0 {
		budget = DefaultSubscriptionCatchUpCap
	}
	if budget < 0 {
		return watermark
	}
	if floor := time.Now().Add(-budget); watermark.Before(floor) {
		return floor
	}
	return watermark
}

// evictConn takes relayID's pooled connection out of the pool so the next dial
// opens a fresh one, but only while the pool still holds the connection the caller
// is holding. A connection somebody else already replaced is left alone: another
// subscription's, an in-flight query's, or a parallel re-stand's view of it wins,
// and this one has nothing to evict.
//
// Evicting is not a tidiness measure — without it the re-stand can never succeed.
// `dial` returns whatever is pooled without probing it, and go-nostr's Relay never
// redials itself: when its read loop ends it nils its own connection and unsubscribes
// everything, and from then on every REQ on that object answers "not connected to
// <url>" for the rest of the process's life. A re-stand that reused the dead pooled
// socket would therefore fail, back off, fail, and back off forever on a relay that
// is perfectly willing to talk on a fresh connection.
//
// Deliberately not closed, unlike `Disconnect`, which is the same removal done for a
// relay the caller has decided to leave. There is one pooled connection per relay,
// shared by every subscription's leg and every in-flight query on it, so closing here
// would take down sockets that are other readers' live paths — and in the case that
// got us here the socket is already dead anyway, which is what closed the leg stream.
// The honest remainder: a relay that ends one REQ while keeping the websocket open
// leaves that shared socket open and, for this subscription, unreferenced, and this
// layer has no refcount on the pool to decide otherwise. That costs one idle socket
// per such CLOSE rather than a killed connection for everybody else, which is the
// cheaper of the two failures.
func (c *ConnectionManager) evictConn(relayID string, conn Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if current, ok := c.conns[relayID]; !ok || current != conn {
		return
	}
	delete(c.conns, relayID)
}
