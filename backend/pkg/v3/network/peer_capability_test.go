package network

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The discovery claim of the direct-fetch plane, tested at the two places it can
// go wrong: the wire (a relay must accept it and the ingest gate must pass it, or
// no peer ever learns anything) and the shape (a claim accepted from a stranger
// must not be able to speak as someone else, nor make this node remember more
// relays than it is willing to dial).

func TestPeerCapabilityRoundTripsThroughTheWire(t *testing.T) {
	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	author := social.Contact{Node: social.NewNode(pub, "")}

	in := PeerCapability{
		Version: PeerCapabilityVersion,
		// A trailing slash and a duplicate are both things an author's own config
		// can contain; the wire must carry one spelling of each.
		Listen: []string{"wss://alpha.example/", "wss://beta.example", "wss://alpha.example"},
	}
	signed, err := SignNote(testSigner{priv}, in.ToNote(author))
	if err != nil {
		t.Fatalf("SignNote: %v", err)
	}
	if len(signed.Raw) == 0 {
		t.Fatal("the announcement carries no Raw, so the dialer would refuse it and no relay would ever see it")
	}

	// The same gate the direct-fetch path uses to admit an event, applied here
	// because a replaceable event a relay will not accept announces nothing.
	evt, ok := parseAndVerifyEvent(signed.ID, signed.Raw)
	if !ok {
		t.Fatalf("the signed announcement does not verify under its own key: %s", signed.Raw)
	}

	got, ok := ParsePeerCapability(NoteFromEvent(evt))
	if !ok {
		t.Fatalf("a note this node just signed itself fails to parse: %s", signed.Raw)
	}
	if got.From != pub {
		t.Fatalf("From = %q, want the signer %q", got.From, pub)
	}
	want := []string{"wss://alpha.example", "wss://beta.example"}
	if !reflect.DeepEqual(got.Listen, want) {
		t.Fatalf("Listen = %v, want %v (normalized and deduplicated on the way out, not on the way in only)", got.Listen, want)
	}
	if got.PeerID() != PeerID(pub) {
		t.Fatalf("PeerID = %q, want the announcing key", got.PeerID())
	}
}

// TestParsePeerCapabilityAcceptsAndRejects is the shape gate. What it rejects is
// chosen by one question: would acting on this claim cost this node something it
// cannot recover — a dial to the wrong peer, a hop spent reaching a key that
// never announced anything?
func TestParsePeerCapabilityAcceptsAndRejects(t *testing.T) {
	const author = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const stranger = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	note := func(kind int, content string) Note {
		return Note{Kind: kind, Content: content, Author: social.Contact{Node: social.NewNode(author, "")}}
	}

	tests := []struct {
		name     string
		note     Note
		wantOK   bool
		wantFrom string
		// wantListen is compared only when non-nil: an accepted claim with no
		// listen relays is one of the cases below, not an unstated expectation.
		wantListen []string
	}{
		{
			name:   "a well-formed announcement",
			note:   note(KindPeerCapability, `{"from":"","v":1,"listen":["wss://one.example"]}`),
			wantOK: true, wantFrom: author, wantListen: []string{"wss://one.example"},
		},
		{
			// The security case, stated as the payload's own attempt: From is
			// stamped from the verified signer by parseEvent, so a claim about
			// answering dials cannot be written against someone else's key —
			// which is what makes accepting this kind from a stranger safe at all.
			name:   "a payload naming another pubkey",
			note:   note(KindPeerCapability, `{"from":"`+stranger+`","v":1}`),
			wantOK: true, wantFrom: author,
		},
		{
			name:   "any other kind",
			note:   note(KindWantList, `{"v":1}`),
			wantOK: false,
		},
		{
			name:   "content that is not JSON",
			note:   note(KindPeerCapability, `not json`),
			wantOK: false,
		},
		{
			// Version 0 is what an absent or zero "v" decodes to — a note that never
			// stated a shape at all. Acting on it would be guessing which of the
			// fields mean what they mean now.
			name:   "no version stated",
			note:   note(KindPeerCapability, `{"listen":["wss://one.example"]}`),
			wantOK: false,
		},
		{
			// The mirror image, and the reason the gate is a floor rather than an
			// equality: rejecting a newer shape would let shipping one field turn
			// every older node blind to the peers who adopted it, which is a way for
			// a discovery mechanism to un-discover.
			name:   "a newer shape than this client writes",
			note:   note(KindPeerCapability, `{"v":`+strconv.Itoa(PeerCapabilityVersion+1)+`,"listen":["wss://one.example"],"shiny":true}`),
			wantOK: true, wantFrom: author, wantListen: []string{"wss://one.example"},
		},
		{
			// An announcement that names no relay is still an announcement: it says
			// "I run hyfae, reach me where you already reach me". Dropping it would
			// discard a real peer over an absent optional field.
			name:   "no listen relays named",
			note:   note(KindPeerCapability, `{"v":1}`),
			wantOK: true, wantFrom: author,
			wantListen: nil,
		},
		{
			// Beyond the budget the list is not information but a routing instruction
			// written by a stranger, so it is cut rather than rejected: the peer's
			// identity is the part we came for.
			name:   "more relays than the budget",
			note:   note(KindPeerCapability, `{"v":1,"listen":["wss://a.example","wss://b.example","wss://c.example","wss://d.example","wss://e.example"]}`),
			wantOK: true, wantFrom: author,
			wantListen: []string{"wss://a.example", "wss://b.example", "wss://c.example"},
		},
		{
			// The validity gate runs before normalization on purpose: NormalizeURL
			// would happily rewrite https:// as wss://, and an author's web origin is
			// not a relay they are listening on.
			name:   "a scheme that is not a relay",
			note:   note(KindPeerCapability, `{"v":1,"listen":["https://not-a-relay","wss://real.example"]}`),
			wantOK: true, wantFrom: author, wantListen: []string{"wss://real.example"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParsePeerCapability(tc.note)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (content %s)", ok, tc.wantOK, tc.note.Content)
			}
			if !ok {
				return
			}
			if got.From != tc.wantFrom {
				t.Fatalf("From = %q, want %q — the payload is never the authority on who announced", got.From, tc.wantFrom)
			}
			if tc.wantListen != nil && !reflect.DeepEqual(got.Listen, tc.wantListen) {
				t.Fatalf("Listen = %v, want %v", got.Listen, tc.wantListen)
			}
		})
	}
}

// TestNormalizeListenIsOneNumberInBothDirections pins the symmetry the budget's
// doc claims: what we publish about ourselves is cut by the same constant that
// cuts what we keep about anyone else. Asserted at both ends because the two call
// sites can drift apart silently — the publisher reads the node's own plan, the
// parser reads a stranger's — and only the pair of them makes the cap a protocol
// fact rather than a local habit.
func TestNormalizeListenIsOneNumberInBothDirections(t *testing.T) {
	var many []string
	for i := 0; i < BudgetCapabilityRelays+7; i++ {
		many = append(many, "wss://r"+strconv.Itoa(i)+".example")
	}
	if got := NormalizeListen(many); len(got) != BudgetCapabilityRelays {
		t.Fatalf("NormalizeListen kept %d of %d, want the budget %d", len(got), len(many), BudgetCapabilityRelays)
	}

	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	author := social.Contact{Node: social.NewNode(pub, "")}
	body := PeerCapability{Version: PeerCapabilityVersion, Listen: many}.ToNote(author).Content
	var onWire PeerCapability
	if err := json.Unmarshal([]byte(body), &onWire); err != nil {
		t.Fatalf("the announcement we build is not parseable JSON: %v", err)
	}
	if len(onWire.Listen) != BudgetCapabilityRelays {
		t.Fatalf("we publish %d listen relays while cutting a stranger's to %d — a cap we do not extend is not a protocol rule",
			len(onWire.Listen), BudgetCapabilityRelays)
	}
}

// TestPeerCapabilityDialAddrsNameTheTransportTheyNeed is the implicit-transport
// trap, guarded at the producer rather than only at the consumer. Transport's zero
// value is TransportWSS, which no peer dialer registers, so an address built
// without one is filtered out by PeerManager.CanDial in both SourceSelector.Known
// and DirectFetcher's addressOf — no hop, no error, no log, presenting as a direct
// tier that never engages on a node where every announcement parsed correctly.
func TestPeerCapabilityDialAddrsNameTheTransportTheyNeed(t *testing.T) {
	claim := PeerCapability{From: "cc", Version: 1, Listen: []string{"wss://one.example", "wss://two.example"}}
	addrs := claim.DialAddrs()
	if len(addrs) != 2 {
		t.Fatalf("DialAddrs = %v, want one per listen relay", addrs)
	}
	for _, a := range addrs {
		if a.Transport != TransportWebRTC {
			t.Fatalf("addr %v reports %q, want the transport this plane speaks — CanDial drops the zero value silently", a, a.Transport)
		}
		if a.Peer != "cc" {
			t.Fatalf("addr %v is not addressed to the announcer", a)
		}
		if !strings.HasPrefix(a.Addr, "wss://") {
			t.Fatalf("addr %v lost the relay it names: %+v", a, a)
		}
	}

	// The empty-listen answer still has to be diallable, and on this transport
	// that means an address with no Addr: the pubkey is the rendezvous.
	bare := PeerCapability{From: "dd", Version: 1}.DialAddrs()
	if len(bare) != 1 || bare[0].Addr != "" || bare[0].Transport != TransportWebRTC {
		t.Fatalf("an announcement naming no relay produced %v, want one addressable-without-an-Addr", bare)
	}
}
