package relayleg

// peerconn.go is the fetch side of the peer plane: the adapter that lets
// network.PeerManager treat an rtc peer session as one of its own PeerConns, so a
// direct fetch (ADR 0017's last rung) can walk a ranked candidate list without
// knowing that the candidates it is dialling speak hyfae-media/1 frames over a
// relay-signaled data channel.
//
// This file and peerserve.go are the two places in the tree allowed to know both
// vocabularies at once — one per direction — and
// its whole job is translation in two directions: an rtc session's refusal becomes
// the network error whose TYPE the fetcher branches on, and a network session death
// becomes the one sentinel the pool is allowed to evict on. Everything else passes
// through untouched, because an adapter that flattens errors to strings puts the
// distinction back where the frame code took it out.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// ErrNoPeerPlane says this leg stands no peer plane, so it cannot dial one. It is
// unreachable through PeerDialer (which returns nil in that case rather than a
// dialer that always fails) and exists for the one path where it is reachable: a
// dialer handed out before the leg's flag was read, which is a wiring bug worth
// naming instead of a nil-pointer panic in a fetch path.
var ErrNoPeerPlane = errors.New("relayleg: this leg stands no peer plane")

// ErrNoDirectDelivery says the WebRTC peer plane has no unsolicited-message leg.
// The interface demands this be an error and never a nil (network.PeerConn.Deliver's
// contract): a caller that believes a note was handed over is worse off than one
// told the rung is missing.
//
// It is not a gap to close by inventing one. The peer plane's sessions carry a
// handshake and asks; pushing arbitrary notes at a peer would need its own op
// vocabulary, its own anti-flood bounds and its own privacy argument — none of
// which anything in this tree asks for yet. A caller that wants a note delivered
// publishes it; the direct-delivery tier stays the relay plane's until it has a
// consumer.
var ErrNoDirectDelivery = errors.New("relayleg: the WebRTC peer plane carries no unsolicited notes")

// peerDialer is the leg as network.PeerDialer. It is a value around the leg rather
// than methods on Leg because the two interfaces it serves disagree about context:
// PeerDialer.Dial takes none, so the deadline has to come from somewhere the leg
// owns.
type peerDialer struct{ l *Leg }

// PeerDialer returns this leg as a peer-plane dialer, for
// network.PeerManager.Register — the call that makes "dial this peer over WebRTC"
// something the fetcher can ask for at all.
//
// It returns nil when the leg stands no peer plane (Deps.Peers was nil), and a
// composition root must check that rather than register nil: Register keys by
// transport, so a nil dialer would be a panic in the pool instead of a node that
// simply does not dial peers. The check and the flag that turned the plane on are
// the same condition, seen from two ends.
//
// The returned dialer lives as long as the leg, and so do the sessions it opens:
// Leg.Stop closes the peer plane, which closes everything it holds — dialer-opened
// sessions included, because Dial registers a session before its handshake finishes.
// That close is not a courtesy. A peer session we dialled has no ServeTTL or
// FetchCap of its own (outliving its first ask is its purpose), so with no explicit
// teardown a stopped leg would keep pion engines and their UDP sockets alive in a
// node that no longer has ears. The leg's own context covers what the pool close
// cannot reach: a handshake still in flight when Stop runs, and any dial attempted
// afterwards (see Leg.ctx).
func (l *Leg) PeerDialer() network.PeerDialer {
	l.mu.Lock()
	peers := l.peers
	l.mu.Unlock()
	if peers == nil {
		return nil
	}
	return peerDialer{l: l}
}

// Transport reports the path, which for this dialer is always the relay-signaled
// data channel. It never returns WSS: the relay plane is a different interface on
// purpose (network.PeerAddr's doc states why), and PeerManager uses this value as
// its whole routing decision.
func (d peerDialer) Transport() network.Transport { return network.TransportWebRTC }

// Dial opens — or returns the live — session with the named peer.
//
// It reads addr.Peer and nothing else. addr.Addr is legitimately empty on this
// transport (the pubkey IS the rendezvous: a WebRTC session opens by publishing
// signaling addressed to that key over relays we already speak to), and a stale
// Addr copied in from another transport's bookkeeping is a real thing that can
// arrive here, so consulting it would mean either dialling a string that means
// nothing or refusing a perfectly diallable peer.
//
// The context is the leg's, not the caller's: the interface gives Dial no ctx, and
// rtc.PeerService.Dial bounds its own attempt by Config.FetchCap, which is the
// right budget anyway — it is the same one the blob plane spends on one peer.
func (d peerDialer) Dial(addr network.PeerAddr) (network.PeerConn, error) {
	if addr.Peer == "" {
		// Nothing upstream validates this: PeerManager hands the addr to the
		// dialer verbatim, and CanDial checks only the transport.
		return nil, errors.New("relayleg: peer dial with no peer")
	}
	sess, err := d.l.dialPeer(d.l.ctx, string(addr.Peer))
	if err != nil {
		return nil, err
	}
	return &peerConn{sess: sess}, nil
}

// peerConn is one rtc session as the pool sees it.
type peerConn struct{ sess *rtc.PeerSession }

// Peer reports whose session this is — the key PeerManager pools it under.
//
// Read the tense carefully: a session accepted from an inbound offer reaches the pool
// through the accept hook (installAcceptHook, fed by Deps.Peers.Pool), and nothing more
// — this method registers nothing, and a leg stood without a Pool still forgets every
// session dialled into it. That omission is not an error anywhere in the tree: it shows
// up as a peer who is connected, healthy and holding the event, sitting in neither of
// the selector's queues so no fetch ever thinks to ask (ErrNoDirectSource at the end
// of a fetch that had a candidate all along). The only mercy is that a re-dial costs no
// second handshake, because PeerService.Dial hands back the session that already exists.
func (c *peerConn) Peer() network.PeerID { return network.PeerID(c.sess.Peer()) }

// Fetch pulls the event named by id and hands back its bytes.
//
// The bytes arrive whole rather than streamed, and that is the shape the caller
// wanted: rtc.PeerSession.Ask returns "the transfer the server promised, no byte
// more", and the event's own id and signature are verified by the fetcher afterwards
// (network.parseAndVerifyEvent), which is a stronger check than hashing. Streaming
// here would move the same bytes through a second buffer to no one's benefit.
//
// The error table below is the reason this method exists at all.
func (c *peerConn) Fetch(hash string) (io.ReadCloser, error) {
	body, err := c.sess.Ask(context.Background(), hash)
	if err != nil {
		return nil, fetchError(err)
	}
	return io.NopCloser(bytes.NewReader(body)), nil
}

// Deliver states that this plane has no such leg. See ErrNoDirectDelivery.
func (c *peerConn) Deliver([]network.Note) error {
	return ErrNoDirectDelivery
}

// Close retires this session.
//
// It does NOT remove it from the pool: PeerManager owns pooling and closes sessions
// it drops itself. Closing here would let a fetch that finished normally take down a
// session that was earned for the next one, which is the exact cost the pool exists
// to avoid.
func (c *peerConn) Close() error { return c.sess.Close() }

// fetchError is the vocabulary mapping, in this order because the order is the
// specificity:
//
//  1. A dead session → a wrap of network.ErrSessionGone, which is the only answer
//     that lets the pool evict. rtc.ErrSessionClosed is the same fact in the other
//     package's words, and both wrappings are kept (%w twice): the pool matches on
//     one, a log line reads the other, and flattening either to a string would make
//     a healthy session look dead or a dead one look alive — the two failures this
//     plane pays most for, a needless handshake and a wasted hop.
//  2. A refusal naming not_held → *network.NotHeldError, that exact type, because
//     the fetcher selects it with errors.As and nothing else will do. The suggestion
//     rides along as the order to try next, shape-checked at the frame boundary; it
//     is a contactability hint, not evidence of holdings (see rtc.Refusal.Suggest).
//  3. Any other refusal → *network.ServeDeclined carrying the peer's own words and
//     VerdictUnknown. The verdict is unknown because it genuinely is: this side ran
//     no policy, and inventing one (say VerdictDistrust for a "declined") would put
//     a trust judgement in a log that only the serving peer is entitled to make.
//  4. Anything else (a deadline, a pion failure) → passed through. The fetcher's
//     rule for an unrecognised fetch error is to try the next candidate, which is
//     the right move for a timeout and is not improved on by a wrapper here.
func fetchError(err error) error {
	if errors.Is(err, rtc.ErrSessionClosed) {
		return fmt.Errorf("%w: %w", network.ErrSessionGone, err)
	}
	var refusal *rtc.Refusal
	if !errors.As(err, &refusal) {
		return err
	}
	if refusal.Code == rtc.RefusalNotHeld {
		return &network.NotHeldError{Suggest: network.PeerID(refusal.Suggest)}
	}
	return &network.ServeDeclined{Reason: refusal.Reason, Verdict: network.VerdictUnknown}
}
