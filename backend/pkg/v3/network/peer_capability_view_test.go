package network

// The address-book half of kind 11003: what the view remembers of an
// announcement, and what it is willing to make this node dial because of it.
//
// These sit apart from peer_capability_test.go because they are not about the
// claim's shape — they are about the write. Two relays can hand us two editions
// of one author's announcement in either order, and a relay can replay an old one
// after we have forgotten it happened; the reader (SourceSelector, ticket 04)
// cannot tell that apart from a peer who moved, so the only place the distinction
// can survive is the write itself.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetPeerCapability_KeepsTheAddressTheRegistryKnows(t *testing.T) {
	view := NewNetworkView()
	// The relay is known with an address (a pin did that — the same writer-side
	// fact issue 09 was about) before a stranger's announcement names its ID. The
	// ID is spelled as a URL because that is what a pin writes: relay.handleAdd
	// pins {ID: url, Addresses: {url}}, and a kind-10002 or a kind-11003 names the
	// same form, which is the only reason the fold below can match at all.
	view.PinRelay(Relay{
		ID:        "wss://hub.example",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://hub.example"}},
		Type:      RelayTemp,
	})

	view.SetPeerCapability(PeerCapability{
		From: "aa", Version: 1, Listen: []string{"wss://hub.example"},
	}, time.Now().UTC())

	known, ok := view.RelayByID("wss://hub.example")
	require.True(t, ok)
	require.NotEmpty(t, known.Addresses,
		"a peer's bare claim must not delete the address our own pin recorded — issue 09, new writer")
	assert.Equal(t, "wss://hub.example", known.Addresses[0].Addr)
}

// TestSetPeerCapability_OlderEditionDoesNotResurrectAPreviousListenSet is the
// monotonic write. It is written as the arrival order a node actually sees — a
// second relay replaying the edition it still holds — because that is the shape
// that a "last writer wins" map falls for.
//
// The registry half is the one with a cost attached: honouring the stale edition
// would put a relay this node has no reason to contact into the set a stranger's
// word can make us dial.
func TestSetPeerCapability_OlderEditionDoesNotResurrectAPreviousListenSet(t *testing.T) {
	view := NewNetworkView()
	now := time.Now().UTC()

	view.SetPeerCapability(PeerCapability{
		From: "aa", Version: 1, Listen: []string{"wss://current.example"},
	}, now)
	view.SetPeerCapability(PeerCapability{
		From: "aa", Version: 1, Listen: []string{"wss://replaced.example"},
	}, now.Add(-time.Hour))

	got, ok := view.PeerCapabilityOf("aa")
	require.True(t, ok)
	require.Equal(t, []string{"wss://current.example"}, got.Listen,
		"an older edition applied second must lose — otherwise a relay's replay order decides who we dial")

	_, staleKnown := view.RelayByID("wss://replaced.example")
	assert.False(t, staleKnown,
		"a rejected edition must not leave its relay in the registry: the fold is the path from a claim to a dial")
}

// Equal stamps replace rather than tie-break. Stated because the alternative is a
// coin flip on map order, and because the later writer is the one holding the note.
func TestSetPeerCapability_EqualStampsReplace(t *testing.T) {
	view := NewNetworkView()
	now := time.Now().UTC()

	view.SetPeerCapability(PeerCapability{From: "aa", Version: 1, Listen: []string{"wss://first.example"}}, now)
	view.SetPeerCapability(PeerCapability{From: "aa", Version: 2, Listen: []string{"wss://second.example"}}, now)

	got, ok := view.PeerCapabilityOf("aa")
	require.True(t, ok)
	assert.Equal(t, []string{"wss://second.example"}, got.Listen)
}

// A claim with no key to store under is dropped rather than filed under "". The
// parser always stamps From from the signature, so this is the hand-built path
// only — but a row under the empty key would be read back by a caller asking
// about an unset pubkey and answered as if it were a peer.
func TestSetCapabilityWithoutAKeyIsDropped(t *testing.T) {
	view := NewNetworkView()
	view.SetPeerCapability(PeerCapability{Version: 1, Listen: []string{"wss://somewhere.example"}}, time.Now().UTC())

	assert.Empty(t, view.HyfaePeers())
	_, known := view.RelayByID("wss://somewhere.example")
	assert.False(t, known, "a claim with no author must not reach the registry either")
}

// TestPeerCapabilityOf_PastTheFreshnessFloorAnswersSilence pins the reuse of
// ReferralFreshnessFloor: a peer that runs hyfae and stopped republishing becomes
// undiallable rather than staying diallable on year-old gossip. This is the number
// the reconcile cadence has to outrun, so it is asserted here and not only implied
// by the doc comment.
func TestPeerCapabilityOf_PastTheFreshnessFloorAnswersSilence(t *testing.T) {
	view := NewNetworkView()

	view.SetPeerCapability(PeerCapability{From: "aa", Version: 1}, time.Now().UTC().Add(-ReferralFreshnessFloor-time.Hour))
	view.SetPeerCapability(PeerCapability{From: "bb", Version: 1}, time.Now().UTC().Add(-ReferralFreshnessFloor+time.Minute))

	if _, ok := view.PeerCapabilityOf("aa"); ok {
		t.Errorf("an announcement one hour past the floor still answers: the floor is not what the read applies")
	}
	if _, ok := view.PeerCapabilityOf("bb"); !ok {
		t.Errorf("an announcement a minute inside the floor should answer: the floor is a bound, not a rounding")
	}
}

// TestHyfaePeers_ListsStrangersSortedAndSkipsTheStale is the read the peer plane's
// address book is served from. "Lists strangers" is the load-bearing half: the
// view holds no follow graph, so social proximity cannot quietly become an
// eligibility filter here — it belongs to PeerRanker's tiers, which order
// candidates inside the hop budget.
func TestHyfaePeers_ListsStrangersSortedAndSkipsTheStale(t *testing.T) {
	view := NewNetworkView()
	now := time.Now().UTC()
	view.SetPeerCapability(PeerCapability{From: "dd", Version: 1}, now)
	view.SetPeerCapability(PeerCapability{From: "bb", Version: 1}, now)
	view.SetPeerCapability(PeerCapability{From: "aa", Version: 1}, now)
	view.SetPeerCapability(PeerCapability{From: "cc", Version: 1}, now.Add(-ReferralFreshnessFloor-time.Hour))

	// Written in reverse order so the assertion below is about the sort and not
	// about map luck, and sorted because the caller hands this straight to a
	// selector whose candidate order is the order a peer gets asked in.
	assert.Equal(t, []PeerID{"aa", "bb", "dd"}, view.HyfaePeers())

	if _, ok := view.PeerCapabilityOf("cc"); ok {
		t.Error("the stale peer is still readable while absent from the list: two reads disagreeing about who is a peer")
	}
}

// TestHyfaePeers_IncludesOurOwnAnnouncement pins the shape the dial path has to
// live with rather than the view fixing: the subscription that carries kind 11003
// is kinds-only, so a relay hands back what we published. The view cannot know who
// is reading, so the exclusion sits in relayleg's peer dialer, which refuses its
// own pubkey. If this test ever starts failing because the view learned to exclude
// itself, that guard becomes dead code and should be deleted rather than left to
// imply a protection nobody needs.
func TestHyfaePeers_IncludesOurOwnAnnouncement(t *testing.T) {
	const self = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	view := NewNetworkView()
	view.SetPeerCapability(PeerCapability{From: self, Version: 1}, time.Now().UTC())

	assert.Equal(t, []PeerID{PeerID(self)}, view.HyfaePeers(),
		"the view has no notion of a reader; self-exclusion is the dialer's job")
}
