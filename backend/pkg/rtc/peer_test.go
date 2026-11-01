package rtc

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// The peer-plane tests pair two PeerServices inside one process over an
// in-memory signal bus, exactly as manager_test.go pairs the blob plane
// (LoopbackOnlyICE carries the same ticket-01 reason). One case swaps the
// honest peer for a hand-written pion endpoint, because doctrine 2 —
// "a serving peer that lies is rejected" — cannot be asked of an
// implementation that does not lie.

const (
	dialerPub      = "d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1d1a1"
	peerPub        = "9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e9e"
	strangerPub    = "5757575757575757575757575757575757575757575757575757575757575757"
	loopbackServer = "wss://relay.test/loopback"
)

func pub(i int) string { return fmt.Sprintf("%064x", i) }

// peerEnd is one node in the pair: its service, the event store its serving
// policy would read, and the asks that policy actually saw.
type peerEnd struct {
	pub   string
	svc   *PeerService
	store map[string][]byte

	// claimSize, when non-zero, makes the serving hook state that size
	// instead of the real one — the honest-code path that has to refuse a
	// source whose own claim breaks the ceiling.
	claimSize atomic.Int64

	// refuseWith, when non-nil, is what the hook returns for content this node
	// does not hold. It exists so a test can state a KIND of no (the refusal
	// codes) instead of only the fact of one, and so the wrapping a composition
	// root would do — fmt.Errorf("serve: %w", …) — is on the path being tested
	// rather than assumed away.
	refuseWith error

	// trackClose, when set, makes the hook return a closer that counts its own
	// Close — the reservation-refund invariant (answerAsk's defer sits above the
	// ceiling check on purpose) is observable only if the test can see the close
	// the refusal path is supposed to guarantee.
	trackClose *atomic.Int64

	mu   sync.Mutex
	asks []asked
}

type asked struct{ requester, id string }

// serve files body in this node's store under its content hash and returns
// the id an asker would use.
func (e *peerEnd) serve(body []byte) string {
	sum := sha256.Sum256(body)
	id := hex.EncodeToString(sum[:])
	e.store[id] = body
	return id
}

// askedOf counts the times this node's serving hook was consulted for
// id by requester — the seam ticket 05 hangs its policy on, so a test has
// to be able to say the requester's identity arrived and not just the id.
func (e *peerEnd) askedOf(requester, id string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, a := range e.asks {
		if a.requester == requester && a.id == id {
			n++
		}
	}
	return n
}

func eventBody(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// peerPair is the two-node fabric. The stores and serving hooks exist on
// both sides because the plane is bidirectional: whichever end dialled,
// either may ask.
type peerPair struct {
	a, b   *peerEnd
	offers atomic.Int64

	mu    sync.Mutex
	aSigs []Signal // everything the dialing side emitted, for the fan-out assertions
}

// newPeerPair stands the pair. A false `serves` installs a nil PeerAsk on
// that side — the fetches-and-never-serves posture, which must still dial.
func newPeerPair(t *testing.T, aServes, bServes bool, tune func(*Config)) *peerPair {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("pion's js shim drives the browser's RTCPeerConnection and Node has none; " +
			"wasmtest runs this package's logic minus real sessions on purpose")
	}
	cfg := Config{
		ServeTTL:        20 * time.Second,
		FetchCap:        20 * time.Second,
		ChunkSize:       16 << 10,
		LoopbackOnlyICE: true,
	}
	if tune != nil {
		tune(&cfg)
	}
	p := &peerPair{}
	p.a = &peerEnd{pub: dialerPub, store: map[string][]byte{}}
	p.b = &peerEnd{pub: peerPub, store: map[string][]byte{}}

	aOut := make(chan Signal, 256)
	bOut := make(chan Signal, 256)
	p.a.svc = NewPeerService(cfg, func() string { return p.a.pub }, p.a.hook(aServes), aOut)
	p.b.svc = NewPeerService(cfg, func() string { return p.b.pub }, p.b.hook(bServes), bOut)

	stop := make(chan struct{})
	t.Cleanup(func() {
		_ = p.a.svc.Close()
		_ = p.b.svc.Close()
		close(stop)
	})
	go func() {
		for {
			select {
			case s := <-aOut:
				p.mu.Lock()
				p.aSigs = append(p.aSigs, s)
				p.mu.Unlock()
				if s.Op == OpOffer {
					p.offers.Add(1)
				}
				p.b.svc.Ingest(s)
			case <-stop:
				return
			}
		}
	}()
	go func() {
		for {
			select {
			case s := <-bOut:
				p.a.svc.Ingest(s)
			case <-stop:
				return
			}
		}
	}()
	return p
}

// hook is this node's serving policy as the peer plane sees it: consult,
// record who asked, then read the store. claimSize lets a test make the
// node state a size it does not mean.
func (e *peerEnd) hook(serves bool) PeerAsk {
	if !serves {
		return nil
	}
	return func(_ context.Context, requester, id string) (io.ReadCloser, int64, error) {
		e.mu.Lock()
		e.asks = append(e.asks, asked{requester: requester, id: id})
		e.mu.Unlock()
		body, ok := e.store[id]
		if !ok {
			if e.refuseWith != nil {
				return nil, 0, e.refuseWith
			}
			return nil, 0, fmt.Errorf("network: event %s not held", shortHash(id))
		}
		if n := e.claimSize.Load(); n > 0 {
			return e.closer(bytes.NewReader(body)), n, nil
		}
		return e.closer(bytes.NewReader(body)), int64(len(body)), nil
	}
}

// closer wraps the served body so the Close the serving side owes the
// reservation is countable when the test asked for it.
func (e *peerEnd) closer(r io.Reader) io.ReadCloser {
	if e.trackClose == nil {
		return io.NopCloser(r)
	}
	return &countingCloser{Reader: r, closes: e.trackClose}
}

type countingCloser struct {
	io.Reader
	closes *atomic.Int64
}

func (c *countingCloser) Close() error {
	c.closes.Add(1)
	return nil
}

// TestPeerAskLoopback is the plane's whole promise in one assertion: a dial
// crosses the bus, one ask returns the bytes verbatim, the requester's
// identity reached the serving hook, and every signal this node emitted was
// addressed to exactly one peer — doctrine 3's "never broadcast", checked on
// the emit side where a widening would actually appear.
func TestPeerAskLoopback(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	body := eventBody(200 << 10) // straddles ChunkSize: a multi-frame answer
	id := p.b.serve(body)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	got, err := sess.Ask(ctx, id)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("served bytes differ: %d vs %d", len(got), len(body))
	}
	if n := p.b.askedOf(dialerPub, id); n != 1 {
		t.Fatalf("serving hook saw %d asks from the dialer for %s, want 1 — the requester identity is what ticket 05's policy reads", n, shortHash(id))
	}
	if n := p.offers.Load(); n != 1 {
		t.Fatalf("one dial emitted %d offers, want 1", n)
	}
	p.mu.Lock()
	sigs := append([]Signal(nil), p.aSigs...)
	p.mu.Unlock()
	for _, s := range sigs {
		if len(s.To) != 1 || s.To[0] != peerPub {
			t.Fatalf("%s signal addressed to %v, want exactly [%s]", s.Op, s.To, shortHash(peerPub))
		}
		if s.From != dialerPub {
			t.Fatalf("%s signal left unstamped (From %q)", s.Op, s.From)
		}
	}
}

// TestSecondAskCostsNoHandshake pins the reason this plane exists at all:
// the session outlives its first answer, so the second ask is frames and
// not a handshake. A re-dial here would be a silent regression to paying
// for SDP per event.
func TestSecondAskCostsNoHandshake(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	first := eventBody(3 << 10)
	second := eventBody(9 << 10)
	idA, idB := p.b.serve(first), p.b.serve(second)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	for _, want := range []struct {
		id   string
		body []byte
	}{{idA, first}, {idB, second}} {
		got, err := sess.Ask(ctx, want.id)
		if err != nil {
			t.Fatalf("ask %s: %v", shortHash(want.id), err)
		}
		if !bytes.Equal(got, want.body) {
			t.Fatalf("ask %s returned %d bytes, want %d", shortHash(want.id), len(got), len(want.body))
		}
	}
	if n := p.offers.Load(); n != 1 {
		t.Fatalf("two asks took %d handshakes, want 1", n)
	}
	if _, ok := p.a.svc.Session(peerPub); !ok {
		t.Fatal("session was dropped after its first answer")
	}
}

// TestPeerAskMissIsAnswered pins doctrine 2's uncomfortable half: "no" is
// an answer, and it must not cost the session. The alternative — treating a
// miss as a protocol failure — would let one absent event end a session a
// peer paid a handshake for, and would make the fetcher's hop budget
// burnable by a peer that simply does not have much.
func TestPeerAskMissIsAnswered(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	body := eventBody(2 << 10)
	id := p.b.serve(body)
	absent := strings.Repeat("a", 64)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if _, err := sess.Ask(ctx, absent); err == nil {
		t.Fatal("an ask for an event the peer does not hold returned bytes")
	} else if !strings.Contains(err.Error(), "not held") {
		t.Fatalf("miss must be the server's stated reason, got %v", err)
	}
	got, err := sess.Ask(ctx, id)
	if err != nil {
		t.Fatalf("session did not survive a miss: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatal("the answer after a miss was not the bytes on offer")
	}
}

// suggestedPeer is a pubkey-shaped string that a serving hook can name as worth
// asking instead. Deliberately not peerPub: a suggestion naming the peer we are
// already talking to would pass a test that cannot tell "carried" from "echoed".
const suggestedPeer = "d5f8a3b1c7e0426918ab3dc4ef5067129b8cda7e3f014526c9be8d70a4f31e62"

// TestPeerRefusalNamesItsKind is the ERR frame's machine-readable half crossing
// a real session: the kind the serving hook chose is the kind the asker reads,
// through the wrapping a composition root does, and a hook that named no kind
// still arrives with its words and no invented kind.
//
// The framing is deliberate — the codes are produced here and *consumed* two
// packages away (relayleg turns them into network.NotHeldError /
// network.ServeDeclined, and the fetcher's next move differs between them), so
// what this test owns is that the distinction survives the wire. Which code a
// policy picks is those packages' test.
func TestPeerRefusalNamesItsKind(t *testing.T) {
	cases := []struct {
		name        string
		serves      bool
		refuse      error
		wantCode    string
		wantText    string
		wantSuggest string
	}{
		{
			name:     "declared kind, wrapped as a host would wrap it",
			serves:   true,
			refuse:   fmt.Errorf("serve: %w", &Refusal{Code: RefusalNotHeld, Reason: "event not held", Suggest: suggestedPeer}),
			wantCode: RefusalNotHeld,
			wantText: "not held",
			// The one case on this plane where a suggestion is worth its bytes: a
			// miss plus a name changes which peer the fetcher knocks on next.
			wantSuggest: suggestedPeer,
		},
		{
			name:     "a window refusal says so",
			serves:   true,
			refuse:   fmt.Errorf("serve: %w", &Refusal{Code: RefusalDeclined, Reason: "exhausted"}),
			wantCode: RefusalDeclined,
			wantText: "exhausted",
		},
		{
			name:     "an undeclared no keeps its words and gains no kind",
			serves:   true,
			refuse:   errors.New("held but corrupt"),
			wantCode: "",
			wantText: "held but corrupt",
		},
		{
			// The nil-hook path is not a policy answer at all, so it gets the one
			// code this package may state about itself.
			name:     "a node that serves nothing",
			serves:   false,
			wantCode: RefusalUnavailable,
			wantText: "serves no peer asks",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPeerPair(t, false, tc.serves, nil)
			p.b.refuseWith = tc.refuse
			absent := strings.Repeat("c", 64)

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			sess, err := p.a.svc.Dial(ctx, peerPub)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			_, err = sess.Ask(ctx, absent)
			if err == nil {
				t.Fatal("a refusing peer returned bytes")
			}
			var refusal *Refusal
			if !errors.As(err, &refusal) {
				t.Fatalf("a stated refusal must arrive as one, got %T (%v)", err, err)
			}
			if refusal.Code != tc.wantCode {
				t.Fatalf("refusal code = %q, want %q — the asker branches on this", refusal.Code, tc.wantCode)
			}
			if !strings.Contains(refusal.Reason, tc.wantText) {
				t.Fatalf("refusal reason = %q, want it to carry %q verbatim", refusal.Reason, tc.wantText)
			}
			// Every path that names nobody must arrive naming nobody: a refusal that
			// invented a suggestion would send a fetcher dialling a peer nobody
			// mentioned, which is worse than no suggestion at all.
			if refusal.Suggest != tc.wantSuggest {
				t.Fatalf("suggestion = %q, want %q", refusal.Suggest, tc.wantSuggest)
			}
			if strings.Contains(err.Error(), tc.wantSuggest) && tc.wantSuggest != "" {
				t.Fatalf("the suggestion crossed twice, once as a field and once in the reason: %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("the wrapped error reads %q, which loses the refuser's words", err)
			}
			// The other half of the rule this plane lives by: a refusal is an
			// answer, and an answer does not retire an association.
			if _, ok := p.a.svc.Session(peerPub); !ok {
				t.Fatal("the refusal closed the session")
			}
		})
	}
}

// TestPeerAskOnAClosedSessionStatesItsDeath is the (nil, nil) bug, pinned. Close
// carries no sticky error — it runs on the healthy path too, when the peer hangs up
// or the host shuts the plane down — so before deadErr named the case an ask on a
// closed session returned no bytes AND no error. The caller then verifies empty
// bytes, blames the content rather than the association, and keeps a corpse pooled.
//
// This is the case 04c's adapter keys off: wrapping ErrSessionClosed is how rtc
// says "drop this session" as opposed to "she said no", and the network side turns
// it into network.ErrSessionGone.
func TestPeerAskOnAClosedSessionStatesItsDeath(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	body := eventBody(1 << 10)
	id := p.b.serve(body)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if got, err := sess.Ask(ctx, id); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("ask before close: %d bytes, %v", len(got), err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	got, err := sess.Ask(ctx, id)
	if err == nil {
		t.Fatalf("an ask on a closed session returned %d bytes and no error — the caller cannot tell that from an empty answer", len(got))
	}
	if got != nil {
		t.Fatalf("a dead session returned %d bytes", len(got))
	}
	if !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("ask after close = %v, want it to wrap ErrSessionClosed", err)
	}
	var refusal *Refusal
	if errors.As(err, &refusal) {
		t.Fatalf("a dead session was reported as a refusal (%v) — the pool would keep it", err)
	}
}

// TestPeerAskIsBidirectional is the case 04c depends on: a peer that dialled
// us handed us a working association, and fetching over it must work. A
// reader that understood only its own direction would make every inbound
// session a session we can serve but never use.
func TestPeerAskIsBidirectional(t *testing.T) {
	p := newPeerPair(t, true, true, nil)
	mine := eventBody(4 << 10)
	theirs := eventBody(5 << 10)
	mineID, theirID := p.a.serve(mine), p.b.serve(theirs)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := p.a.svc.Dial(ctx, peerPub); err != nil {
		t.Fatalf("dial: %v", err)
	}
	back, ok := p.b.svc.Session(dialerPub)
	if !ok {
		t.Fatal("the accepting side kept no session with the dialer")
	}
	got, err := back.Ask(ctx, mineID)
	if err != nil {
		t.Fatalf("ask back over the accepted session: %v", err)
	}
	if !bytes.Equal(got, mine) {
		t.Fatal("the reverse answer was not the bytes on offer")
	}
	// And the dialer's own ask still works on the same session, so the
	// reverse answer did not consume the one slot the frame protocol allows.
	forwards, ok := p.a.svc.Session(peerPub)
	if !ok {
		t.Fatal("the dialer lost its session")
	}
	got2, err := forwards.Ask(ctx, theirID)
	if err != nil {
		t.Fatalf("forward ask after the reverse one: %v", err)
	}
	if !bytes.Equal(got2, theirs) {
		t.Fatal("the forward answer after a reverse one was wrong")
	}
}

// TestPeerServesNothingStillDials: the fetch-and-never-serve posture is the
// common one for a phone, and it must still get its answers. The refusal is
// stated (ERR) rather than silent, and it does not end the session — the
// other direction is still worth having.
func TestPeerServesNothingStillDials(t *testing.T) {
	p := newPeerPair(t, true, false, nil)
	body := eventBody(2 << 10)
	id := p.a.serve(body)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("a node that serves nothing must still dial: %v", err)
	}
	if _, err := sess.Ask(ctx, strings.Repeat("b", 64)); err == nil {
		t.Fatal("the no-serving peer answered with bytes")
	} else if !strings.Contains(err.Error(), "serves no peer asks") {
		t.Fatalf("refusal must name itself, got %v", err)
	}
	back, ok := p.b.svc.Session(dialerPub)
	if !ok {
		t.Fatal("a refusal ended a session the peer had earned")
	}
	got, err := back.Ask(ctx, id)
	if err != nil {
		t.Fatalf("the session died with the refusal: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatal("the served answer was wrong")
	}
}

// TestPeerRefusesASizePastTheCeiling: the ceiling is enforced against the
// serving code's own claim, not only against the peer's OK frame — a source
// that claims 2 MiB is refused before a byte of it can be queued, because
// the promise this layer makes to the fetcher is that one ask cannot turn
// into an unbounded allocation.
func TestPeerRefusesASizePastTheCeiling(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	body := eventBody(1 << 10)
	id := p.b.serve(body)
	p.b.claimSize.Store(maxAskBytes + 1)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if _, err := sess.Ask(ctx, id); err == nil {
		t.Fatal("an over-ceiling size claim was streamed anyway")
	} else if !strings.Contains(err.Error(), "ceiling") {
		t.Fatalf("refusal must name the ceiling, got %v", err)
	}
}

// TestPeerRefusalReleasesTheReservation pins an ordering two lines from a
// metering bug: in answerAsk the defer that closes the served body is
// registered BEFORE the ceiling check, so a too-big refusal still runs the
// close. The close is not tidiness — the composition root's serve hook makes
// it the refund for what the ask reserved against the requester's welcome
// window (network.ServeFetch hands back a reservation-tracking reader), so a
// refusal that skipped it would charge the requester a full event for being
// told no. Moving the defer below the check must fail this test.
func TestPeerRefusalReleasesTheReservation(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	body := eventBody(1 << 10)
	id := p.b.serve(body)
	p.b.claimSize.Store(maxAskBytes + 1)
	closes := &atomic.Int64{}
	p.b.trackClose = closes

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if _, err := sess.Ask(ctx, id); err == nil {
		t.Fatal("an over-ceiling size claim was streamed anyway")
	}
	if n := closes.Load(); n != 1 {
		t.Fatalf("the refused serve was closed %d times, want 1 — a refusal must refund what the ask reserved", n)
	}
}

// lyingPeer is a peer-plane endpoint WITHOUT PeerService: it completes the
// SDP handshake like any peer and then writes hand-crafted frames on the
// channel. The conformance half of the test doctrine — a serving peer that
// lies is rejected — cannot be asked of an honest implementation, so the
// dishonest one is written here, in the test, where it cannot ship.
type lyingPeer struct {
	cfg Config
	out chan<- Signal
	dc  chan *webrtc.DataChannel

	mu    sync.Mutex
	pc    *webrtc.PeerConnection
	cands []Signal
}

func (l *lyingPeer) Ingest(s Signal) {
	switch s.Op {
	case OpOffer:
		go l.meet(s)
	case OpIce:
		if s.Ice == nil {
			return
		}
		l.mu.Lock()
		pc := l.pc
		if pc == nil {
			l.cands = append(l.cands, s)
		}
		l.mu.Unlock()
		if pc != nil {
			_ = pc.AddICECandidate(iceToInit(*s.Ice))
		}
	}
}

func (l *lyingPeer) meet(sig Signal) {
	pc, err := newPeerConnection(l.cfg)
	if err != nil {
		return
	}
	l.mu.Lock()
	l.pc = pc
	pending := l.cands
	l.cands = nil
	l.mu.Unlock()

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		l.out <- Signal{Op: OpIce, From: peerPub, To: []string{dialerPub}, Handle: sig.Handle, Ice: iceFromInit(c.ToJSON())}
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		select {
		case l.dc <- dc:
		default:
		}
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sig.SDP}); err != nil {
		return
	}
	for _, c := range pending {
		if c.Ice != nil {
			_ = pc.AddICECandidate(iceToInit(*c.Ice))
		}
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		return
	}
	if err := pc.SetLocalDescription(ans); err != nil {
		return
	}
	l.out <- Signal{Op: OpAnswer, From: peerPub, To: []string{dialerPub}, Handle: sig.Handle, SDP: ans.SDP}
}

// TestPeerAskRejectsALyingServer is the receiver's arithmetic, tabled: every
// way a server can misrepresent a transfer it already promised, and the
// error each one must produce. These are the cases where a peer that was
// honest enough to complete a handshake is not honest enough to be
// trusted with a size, which is the whole reason Ask returns bytes only
// after checking them against the promise.
func TestPeerAskRejectsALyingServer(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("see newPeerPair")
	}
	cfg := Config{
		ServeTTL:        20 * time.Second,
		FetchCap:        10 * time.Second,
		ChunkSize:       1 << 10,
		LoopbackOnlyICE: true,
	}
	const askSize = 4 << 10
	chunk := func(n int) []byte { return EncodeData(make([]byte, n)) }

	cases := []struct {
		name   string
		frames func(id string) [][]byte
		want   string
	}{
		{
			name: "ok past the event ceiling",
			frames: func(string) [][]byte {
				return [][]byte{EncodeOK(maxAskBytes + 1), EncodeEnd("")}
			},
			want: "past the event ceiling",
		},
		{
			name:   "data before ok",
			frames: func(string) [][]byte { return [][]byte{chunk(askSize)} },
			want:   "DATA before OK",
		},
		{
			name: "more data than promised",
			frames: func(string) [][]byte {
				return [][]byte{EncodeOK(askSize), chunk(askSize), chunk(1)}
			},
			want: "past the promised size",
		},
		{
			name: "end after a short transfer",
			frames: func(id string) [][]byte {
				return [][]byte{EncodeOK(askSize), chunk(askSize - 10), EncodeEnd(id)}
			},
			want: "short transfer",
		},
		{
			name: "end naming a different ask",
			frames: func(string) [][]byte {
				return [][]byte{EncodeOK(askSize), chunk(askSize), EncodeEnd(strings.Repeat("c", 64))}
			},
			want: "different ask",
		},
		{
			name: "a second ok",
			frames: func(string) [][]byte {
				return [][]byte{EncodeOK(askSize), EncodeOK(askSize)}
			},
			want: "second OK",
		},
		{
			name:   "a frame type off the table",
			frames: func(string) [][]byte { return [][]byte{{9, 'x'}} },
			want:   "unknown frame type",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dialOut := make(chan Signal, 256)
			lieOut := make(chan Signal, 256)
			lp := &lyingPeer{cfg: cfg, dc: make(chan *webrtc.DataChannel, 1)}
			lp.out = lieOut
			dialer := NewPeerService(cfg, func() string { return dialerPub }, nil, dialOut)
			stop := make(chan struct{})
			defer func() {
				_ = dialer.Close()
				close(stop)
			}()
			go func() {
				for {
					select {
					case s := <-dialOut:
						lp.Ingest(s)
					case <-stop:
						return
					}
				}
			}()
			go func() {
				for {
					select {
					case s := <-lieOut:
						dialer.Ingest(s)
					case <-stop:
						return
					}
				}
			}()

			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			sess, err := dialer.Dial(ctx, peerPub)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			id := strings.Repeat("d", 64)
			errs := make(chan error, 1)
			go func() {
				_, err := sess.Ask(ctx, id)
				errs <- err
			}()

			var dc *webrtc.DataChannel
			select {
			case dc = <-lp.dc:
			case <-time.After(10 * time.Second):
				t.Fatal("the lying peer never got a data channel")
			}
			for _, f := range tc.frames(id) {
				if err := dc.Send(f); err != nil {
					t.Fatalf("send planted frame: %v", err)
				}
			}
			select {
			case err := <-errs:
				if err == nil {
					t.Fatal("the lie was accepted and bytes returned")
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v, want it to say %q", err, tc.want)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the lie was neither accepted nor refused")
			}
		})
	}
}

// TestPeerOneSessionPerPeer is the dial-war bound. Two live sessions with
// one peer would double everything the plane is meant to bound — held pion
// engines, serve concurrency, and the ask slot the frame protocol allows —
// and the second offer is what a retrying peer produces by accident.
func TestPeerOneSessionPerPeer(t *testing.T) {
	out := make(chan Signal, 8)
	svc := NewPeerService(Config{}, func() string { return dialerPub }, nil, out)
	held := svc.newSession(peerPub, newHandle(), nil, false)
	if !svc.register(held) {
		t.Fatal("first session refused")
	}

	svc.Ingest(Signal{Op: OpOffer, From: peerPub, Handle: newHandle(), SDP: "v=0", SeenOn: []string{loopbackServer}})
	select {
	case sig := <-out:
		if sig.Op != OpEnd || sig.Reason != EndFailed {
			t.Fatalf("the second offer got %s/%q, want end{failed}", sig.Op, sig.Reason)
		}
		if sig.From != dialerPub {
			t.Fatalf("refusal unsigned: From %q", sig.From)
		}
		if len(sig.SeenOn) != 1 || sig.SeenOn[0] != loopbackServer {
			t.Fatalf("refusal must ride the offer's relays and nowhere else, got %v", sig.SeenOn)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a redundant offer was neither refused nor accepted")
	}

	// A dial to the same peer hands back the session rather than starting a
	// second handshake — from the caller's side there is a usable session.
	got, err := svc.Dial(context.Background(), peerPub)
	if err != nil {
		t.Fatalf("dial to a held peer: %v", err)
	}
	if got != held {
		t.Fatal("dial returned a different session than the live one")
	}
}

// TestPeerServeCapRefuses is doctrine 3 on the accept side: the number of
// pion engines a stranger collective can stack on this node is a constant,
// stated, and reaching it answers with end{failed} instead of silence — and
// on the dial side the same bound is our own error, not theirs, because
// "we are full" and "they refused" ask the caller for different behaviour.
func TestPeerServeCapRefuses(t *testing.T) {
	out := make(chan Signal, 8)
	svc := NewPeerService(Config{}, func() string { return dialerPub }, nil, out)
	for i := 0; i < maxPeerServe; i++ {
		if !svc.register(svc.newSession(pub(i), newHandle(), nil, false)) {
			t.Fatalf("session %d of %d refused", i+1, maxPeerServe)
		}
	}
	late := newHandle()
	svc.Ingest(Signal{Op: OpOffer, From: strangerPub, Handle: late, SDP: "v=0", SeenOn: []string{loopbackServer}})
	select {
	case sig := <-out:
		if sig.Op != OpEnd || sig.Reason != EndFailed || sig.Handle != late {
			t.Fatalf("the offer past the cap got %s/%q handle %q, want end{failed} on its own handle", sig.Op, sig.Reason, shortHash(sig.Handle))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an offer past the cap was neither refused nor accepted")
	}
	if _, ok := svc.Session(strangerPub); ok {
		t.Fatal("the session past the cap was pooled anyway")
	}
	if _, err := svc.Dial(context.Background(), strangerPub); !errors.Is(err, ErrPeerCapFull) {
		t.Fatalf("dial past our own cap: %v, want ErrPeerCapFull", err)
	}
}

// TestPeerIgnoresAStrangersEnd: a handle is not a secret (it is p-tagged to
// one peer, but anyone reading the relay can copy it), so teardown has to be
// keyed on who is asking. Without the sender check, any observer of the
// fabric could drop any session by replaying its handle.
func TestPeerIgnoresAStrangersEnd(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	p.a.svc.Ingest(Signal{Op: OpEnd, From: strangerPub, Handle: sess.handle, Reason: EndFailed})
	if _, ok := p.a.svc.Session(peerPub); !ok {
		t.Fatal("a stranger's end killed our session")
	}

	p.a.svc.Ingest(Signal{Op: OpEnd, From: peerPub, Handle: sess.handle, Reason: EndCancelled})
	if _, ok := p.a.svc.Session(peerPub); ok {
		t.Fatal("the peer's own end did not close the session")
	}
	if _, err := sess.Ask(ctx, strings.Repeat("e", 64)); err == nil {
		t.Fatal("an ask on a closed session returned bytes")
	}
	if n := p.offers.Load(); n != 1 {
		t.Fatalf("one session emitted %d offers, want 1", n)
	}
}

// TestPeerKeepsApplyingLateCandidates is the ticket-01 lesson on this plane:
// the candidate that gathers late — the srflx one, the one that decides
// whether a pair behind NAT connects at all — arrives after the answer, which
// is after the handshake's deadline. A drainer scoped to the dial would be
// gone by then and would drop it in silence, so what is asserted here is that
// somebody is still reading.
func TestPeerKeepsApplyingLateCandidates(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	p.a.svc.Ingest(Signal{
		Op: OpIce, From: peerPub, Handle: sess.handle,
		Ice: &IceCandidate{Candidate: "candidate:1 1 UDP 2122252543 203.0.113.9 34567 typ srflx"},
	})

	deadline := time.After(5 * time.Second)
	for len(sess.cands) != 0 {
		select {
		case <-deadline:
			t.Fatalf("%d candidate(s) sat unread after the handshake — the drainer died with the dial's deadline", len(sess.cands))
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// TestPeerUnknownFrameEndsSession: the pump's dispatch table is closed
// vocabulary. A frame we cannot classify is not something to skip past —
// the stream is misaligned from there on, and the honest answer is to drop
// the session and let the fetcher's hop budget move on.
func TestPeerUnknownFrameEndsSession(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	sess.frames <- Frame{Type: 0x7f}

	deadline := time.After(5 * time.Second)
	for {
		if _, ok := p.a.svc.Session(peerPub); !ok {
			break
		}
		select {
		case <-deadline:
			t.Fatal("an unclassifiable frame left the session live")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	if _, err := sess.Ask(ctx, strings.Repeat("f", 64)); !errors.Is(err, ErrUnknownFrame) {
		t.Fatalf("the session's last word was %v, want it to name the protocol violation", err)
	}
}

// TestPeerCloseStopsEverySession is the teardown the blob plane does not
// need: a dialled session has no deadline (outliving its first ask is its
// purpose), so nothing but an explicit close returns its pion state.
func TestPeerCloseStopsEverySession(t *testing.T) {
	p := newPeerPair(t, false, true, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := p.a.svc.Dial(ctx, peerPub)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if err := p.a.svc.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, ok := p.a.svc.Session(peerPub); ok {
		t.Fatal("Close left a live session behind")
	}
	if _, err := sess.Ask(ctx, strings.Repeat("0", 64)); err == nil {
		t.Fatal("an ask after Close returned bytes")
	}
	if err := p.a.svc.Close(); err != nil {
		t.Fatalf("Close is not idempotent: %v", err)
	}
}
