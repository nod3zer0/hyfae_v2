package network_test

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// signedEvent builds a validly-signed kind:1 event with a fresh keypair,
// returning both the parsed event (for its computed ID) and its raw JSON.
func signedEvent(t *testing.T, content string) (nostr.Event, []byte) {
	t.Helper()
	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	evt := nostr.Event{PubKey: pub, Kind: 1, Content: content, CreatedAt: nostr.Now()}
	if err := evt.Sign(priv); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return evt, raw
}

// scriptedPeerConn is a directly-scriptable network.PeerConn double for
// testing DirectFetcher's requester-side logic in isolation from any
// real responder implementation.
type scriptedPeerConn struct {
	peer network.PeerID
	body []byte
	err  error
}

func (c *scriptedPeerConn) Peer() network.PeerID { return c.peer }
func (c *scriptedPeerConn) Fetch(string) (io.ReadCloser, error) {
	if c.err != nil {
		return nil, c.err
	}
	return io.NopCloser(strings.NewReader(string(c.body))), nil
}
func (c *scriptedPeerConn) Deliver([]network.Note) error { return nil }
func (c *scriptedPeerConn) Close() error                 { return nil }

func TestDirectFetcher_FetchSucceedsFromAConnectedPeer(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", body: raw})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if note.ID != evt.ID || note.Content != "hi" {
		t.Fatalf("Fetch = %+v, want the signed event", note)
	}
}

func TestDirectFetcher_AnyConnectedPeerCanAnswerNotJustTheAuthor(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	// "carol" holds and answers even though she has nothing to do with
	// having authored the event — ticket 16's criterion 2.
	peers.Register(&scriptedPeerConn{peer: "carol", body: raw})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch = %+v, want the event carol served", note)
	}
}

func TestDirectFetcher_ReturnsErrNoDirectSourceWhenNobodyHasIt(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", err: &network.NotHeldError{}})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	_, err := d.Fetch("unknown-id")
	if !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch error = %v, want ErrNoDirectSource", err)
	}
}

func TestDirectFetcher_ReturnsErrNoDirectSourceWithNoConnectedPeers(t *testing.T) {
	peers := network.NewPeerManager()
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	_, err := d.Fetch("unknown-id")
	if !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch error = %v, want ErrNoDirectSource", err)
	}
}

func TestDirectFetcher_RejectsATamperedDelivery(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	tampered := strings.Replace(string(raw), "hi", "hacked", 1)
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", body: []byte(tampered)})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	_, err := d.Fetch(evt.ID)
	if !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch error = %v, want ErrNoDirectSource for a tampered/unverifiable delivery — the serving peer must not be trusted for integrity", err)
	}
}

func TestDirectFetcher_ADecliningPeersSuggestionJumpsTheQueue(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	// Alphabetically, Candidates() would try bob then dave before ever
	// reaching zoe. bob's suggestion must let zoe jump ahead of dave —
	// proving the suggestion is actually acted on, not just redundant
	// with zoe already being somewhere in the candidate list.
	peers.Register(&scriptedPeerConn{peer: "bob", err: &network.NotHeldError{Suggest: "zoe"}})
	dave := &countingPeerConn{scriptedPeerConn: scriptedPeerConn{peer: "dave", err: &network.NotHeldError{}}}
	peers.Register(dave)
	peers.Register(&scriptedPeerConn{peer: "zoe", body: raw})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))
	d.MaxHops = 2

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v, want it to jump to zoe via bob's suggestion within the hop budget", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch = %+v, want the event zoe served", note)
	}
	if dave.calls != 0 {
		t.Fatalf("dave was tried %d time(s), want 0 — zoe's suggestion should have taken dave's slot in the hop budget", dave.calls)
	}
}

// countingPeerConn wraps scriptedPeerConn to record how many times Fetch
// was called, for proving a peer was skipped rather than merely failing.
type countingPeerConn struct {
	scriptedPeerConn
	calls int
}

func (c *countingPeerConn) Fetch(hash string) (io.ReadCloser, error) {
	c.calls++
	return c.scriptedPeerConn.Fetch(hash)
}

func TestDirectFetcher_RejectsAnEventWhoseIDDoesNotMatchItsOwnContent(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	// Rewrite only the id field to some other, unrelated requested id,
	// leaving the (now-mismatched) signature untouched. CheckSignature
	// alone would still pass this — its own doc comment says it "won't
	// look at the ID field, instead it will recompute the id from the
	// entire event body" — so only CheckID (which does compare evt.ID
	// against that same recomputed hash) can catch a forged id/content
	// pairing like this one.
	forgedID := strings.Repeat("f", 64)
	forged := strings.Replace(string(raw), `"id":"`+evt.ID+`"`, `"id":"`+forgedID+`"`, 1)
	if forged == string(raw) {
		t.Fatal("test setup failed: id field was not actually replaced")
	}
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", body: []byte(forged)})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	_, err := d.Fetch(forgedID)
	if !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch error = %v, want ErrNoDirectSource — a validly-signed event whose id was overwritten to a different value than its content actually hashes to must be rejected", err)
	}
}

func TestDirectFetcher_AnUnreachableSuggestionDoesNotConsumeAHop(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	// bob suggests a peer this fetcher has no session to at all — must
	// not cost a hop, or a genuinely-reachable candidate further down
	// the queue could starve for no reason.
	peers.Register(&scriptedPeerConn{peer: "bob", err: &network.NotHeldError{Suggest: "ghost"}})
	peers.Register(&scriptedPeerConn{peer: "zoe", body: raw})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))
	d.MaxHops = 2 // exactly enough for bob + zoe, if ghost doesn't eat a slot

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v, want zoe still reached within MaxHops despite bob's unreachable suggestion", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch = %+v, want the event zoe served", note)
	}
}

func TestDirectFetcher_RespectsMaxHops(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", err: &network.NotHeldError{Suggest: "carol"}})
	peers.Register(&scriptedPeerConn{peer: "carol", err: &network.NotHeldError{Suggest: "dave"}})
	peers.Register(&scriptedPeerConn{peer: "dave", err: &network.NotHeldError{Suggest: "erin"}})
	peers.Register(&scriptedPeerConn{peer: "erin", err: &network.NotHeldError{}})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))
	d.MaxHops = 2

	_, err := d.Fetch("unknown-id")
	if !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch error = %v, want ErrNoDirectSource once MaxHops is exhausted", err)
	}
}

// loopingPeerConn declines every fetch by naming another peer, counting how
// often it was asked — so a suggestion loop that revisits a peer is a number
// the test can assert, not a hang the suite eventually dies on.
type loopingPeerConn struct {
	peer    network.PeerID
	suggest network.PeerID
	visits  map[network.PeerID]int
}

func (c *loopingPeerConn) Peer() network.PeerID { return c.peer }
func (c *loopingPeerConn) Fetch(string) (io.ReadCloser, error) {
	c.visits[c.peer]++
	return nil, &network.NotHeldError{Suggest: c.suggest}
}
func (c *loopingPeerConn) Deliver([]network.Note) error { return nil }
func (c *loopingPeerConn) Close() error                 { return nil }

// TestDirectFetcher_ASuggestionLoopTerminatesInsideTheBudget is ticket 07's
// referral-loop failure mode at the peer layer: bob says ask carol, carol
// says ask bob, and two honest decliners could keep a fetcher paying for the
// same two non-answers forever. The loop ends by construction — TWO
// mechanisms, and the counters below pin them separately because they buy
// different things: the tried-set is why each peer is VISITED once (the
// budget alone would also end the fetch, but only after paying for the same
// pair again), and the budget is the backstop that returns ErrNoDirectSource
// rather than letting anything about who suggested whom decide how long the
// fetch lives.
func TestDirectFetcher_ASuggestionLoopTerminatesInsideTheBudget(t *testing.T) {
	peers := network.NewPeerManager()
	visits := map[network.PeerID]int{}
	peers.Register(&loopingPeerConn{peer: "bob", suggest: "carol", visits: visits})
	peers.Register(&loopingPeerConn{peer: "carol", suggest: "bob", visits: visits})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	if _, err := d.Fetch("held-by-no-one"); !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch = %v, want ErrNoDirectSource once the loop has been walked once", err)
	}
	for _, p := range []network.PeerID{"bob", "carol"} {
		if visits[p] != 1 {
			t.Fatalf("%s was asked %d times, want exactly 1 — "+
				"the tried-set, not the budget backstop, is what ends a suggestion loop",
				p, visits[p])
		}
	}
}
