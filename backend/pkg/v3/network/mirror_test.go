package network

import (
	"fmt"
	"sync"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingDialer returns one fakeConn per address and keeps them so tests can
// assert which relays actually received a note.
type recordingDialer struct {
	transport Transport
	// refuse, when true, makes every Dial fail — the "endpoint
	// resolves but the connection is refused" state (used by the
	// Fulfiller's failed-delivery test, where transport usability is
	// fine and the DIAL is what breaks).
	refuse bool
	mu        sync.Mutex
	conns     map[string]*fakeConn
}

func (d *recordingDialer) Transport() Transport { return d.transport }
func (d *recordingDialer) Dial(addr Address) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.refuse {
		return nil, fmt.Errorf("connection refused")
	}
	if d.conns == nil {
		d.conns = make(map[string]*fakeConn)
	}
	c := d.conns[addr.Addr]
	if c == nil {
		c = &fakeConn{ep: Endpoint{Address: addr}}
		d.conns[addr.Addr] = c
	}
	return c, nil
}

func (d *recordingDialer) published(addr string) []Note {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.conns[addr]; c != nil {
		return c.published
	}
	return nil
}

// mirrorSetup wires a ConnectionManager whose Mirror path fans out over a
// recordingDialer, with self's outbox on r-self and one follower reading r-cov.
func mirrorSetup(t *testing.T) (*ConnectionManager, *recordingDialer) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("self", []Relay{relayA("r-self", RelayOutbox)})
	view.SetRelayList("fan", []Relay{relayA("r-cov", RelayInbox)})

	follows := social.NewFollowGraph()
	follows.Follow("fan", "self")

	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", follows), view)
	mgr.RegisterDialer(dialer)
	return mgr, dialer
}

func TestMirror_CopiesTrustedNoteToRelaysLackingIt(t *testing.T) {
	mgr, dialer := mirrorSetup(t)
	m := NewMirror(mgr, "self", oracle{"quality": 0.9}, 0.5)

	// A quality note already seen on r-cov: it should be copied to r-self (which
	// lacks it) but NOT back to r-cov.
	m.Offer(Note{ID: "n1", Author: contact("quality"), Content: "great", SeenOn: []string{"r-cov"}})

	assert.Len(t, dialer.published("wss://r-self"), 1, "mirrored to a relay lacking the note")
	assert.Empty(t, dialer.published("wss://r-cov"), "not copied back to the origin relay")
	// Copied verbatim: same author, not wrapped.
	require.Len(t, dialer.published("wss://r-self"), 1)
	assert.Equal(t, "quality", dialer.published("wss://r-self")[0].Author.Node.Pubkey)
}

func TestMirror_SkipsBelowThreshold(t *testing.T) {
	mgr, dialer := mirrorSetup(t)
	m := NewMirror(mgr, "self", oracle{"spam": 0.1}, 0.5)

	m.Offer(Note{ID: "n1", Author: contact("spam"), Content: "buy now"})

	assert.Empty(t, dialer.published("wss://r-self"), "low-trust author is not amplified")
}

func TestMirror_SkipsOwnAndCoordinationAndDuplicates(t *testing.T) {
	mgr, dialer := mirrorSetup(t)
	m := NewMirror(mgr, "self", oracle{"self": 1.0, "quality": 0.9}, 0.5)

	// Our own note: already propagates via Publish.
	m.Offer(Note{ID: "own", Author: contact("self"), Content: "mine"})
	// Coordination events are never content — including the whole NIP-HR want-list
	// family, not just relay congestion/migration. Each is authored by a trusted
	// peer, so only the coordination-kind classification keeps them out.
	m.Offer(CongestionNotice{CrowdedRelay: "rX", SuggestedRelay: "rY"}.ToNote(contact("quality")))
	m.Offer(WantList{Kinds: []int{1}, RefEvents: []string{"E"}}.ToNote(contact("quality")))
	m.Offer(FetchRequest{IDs: []string{"n1"}}.ToNote(contact("quality")))
	m.Offer(Have{Request: "R", IDs: []string{"n1"}}.ToNote(contact("quality")))
	m.Offer(FulfillmentMarker{Request: "R"}.ToNote(contact("quality")))
	m.Offer(FetchReject{Request: "R", Supported: []Transport{TransportWSS}}.ToNote(contact("quality")))
	assert.Empty(t, dialer.published("wss://r-self"), "no coordination kind is ever mirrored")

	// A quality note, offered twice: mirrored exactly once.
	note := Note{ID: "n1", Author: contact("quality"), Content: "great"}
	m.Offer(note)
	m.Offer(note)
	assert.Len(t, dialer.published("wss://r-self"), 1, "deduplicated across repeated observations")
}

func TestMirror_UsesCachedWholeNoteVerbatim(t *testing.T) {
	mgr, dialer := mirrorSetup(t)
	m := NewMirror(mgr, "self", oracle{"quality": 0.9}, 0.5)

	// The whole note — original signed bytes, seen only on r-cov — lives in the
	// store (as the Subscriber would have populated it on ingest).
	store := NewNoteStore(8)
	store.Put(Note{
		ID:      "n1",
		Author:  contact("quality"),
		Content: "great",
		Raw:     []byte("original-signed-event"),
		SeenOn:  []string{"r-cov"},
	})
	m.SetStore(store)

	// Offer only carries the bare ID + author (enough to qualify); the mirror must
	// resolve the stored original and copy it — with its Raw bytes — to r-self.
	m.Offer(Note{ID: "n1", Author: contact("quality")})

	sent := dialer.published("wss://r-self")
	require.Len(t, sent, 1, "mirrored the cached note to a relay lacking it")
	assert.Equal(t, []byte("original-signed-event"), sent[0].Raw, "republished verbatim with the original signature")
	assert.Empty(t, dialer.published("wss://r-cov"), "not copied back to the origin relay")
}

func TestMirror_NilOracleDisables(t *testing.T) {
	mgr, dialer := mirrorSetup(t)
	m := NewMirror(mgr, "self", nil, 0.5)

	m.Offer(Note{ID: "n1", Author: contact("anyone"), Content: "hi"})
	assert.Empty(t, dialer.published("wss://r-self"))
}
