package network

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestCongestionNotice_Roundtrip(t *testing.T) {
	exp := time.Now().Add(time.Hour).Round(time.Second)
	orig := CongestionNotice{CrowdedRelay: "rX", SuggestedRelay: "rY", Tag: "go", ExpiresAt: exp}

	note := orig.ToNote(contact("peer"))
	assert.Equal(t, KindRelayCongestion, note.Kind)
	assert.Equal(t, "peer", note.Author.Node.Pubkey)

	got, ok := ParseCongestion(note)
	require.True(t, ok)
	assert.Equal(t, "peer", got.From, "From reflects the note author, not the payload")
	assert.Equal(t, "rX", got.CrowdedRelay)
	assert.Equal(t, "rY", got.SuggestedRelay)
	assert.Equal(t, "go", got.Tag)
	assert.True(t, got.ExpiresAt.Equal(exp))
}

func TestRelayMigration_Roundtrip(t *testing.T) {
	orig := RelayMigration{OldRelay: "r-old", NewRelay: "r-new", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-new"}}}

	note := orig.ToNote(contact("bob"))
	assert.Equal(t, KindRelayMigration, note.Kind)

	got, ok := ParseMigration(note)
	require.True(t, ok)
	assert.Equal(t, "bob", got.From)
	assert.Equal(t, "r-old", got.OldRelay)
	assert.Equal(t, "r-new", got.NewRelay)
	assert.Equal(t, RelayOutbox, got.Type)
}

func TestParse_WrongKindOrMalformed(t *testing.T) {
	_, ok := ParseCongestion(Note{Kind: 1, Content: "{}"})
	assert.False(t, ok, "wrong kind")

	_, ok = ParseCongestion(Note{Kind: KindRelayCongestion, Content: "not json"})
	assert.False(t, ok, "malformed payload")

	_, ok = ParseMigration(Note{Kind: KindRelayMigration, Content: `{"old_relay":"x"}`})
	assert.False(t, ok, "missing new_relay")
}

// TestWantListFilterTagsRoundTrip pins relays-as-trackers ticket 25's
// dual encoding: a signed want carries the NIP-documented tag
// projection a generic relay client can filter on, the content JSON
// stays the source of truth for Hyfae's richer semantics, and a note
// with ONLY the tags (written by a client that never spoke the JSON)
// still parses.
func TestWantListFilterTagsRoundTrip(t *testing.T) {
	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	author := social.Contact{Node: social.NewNode(pub, "")}

	since := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	until := time.Now().Truncate(time.Second)
	want := WantList{
		Handle: "rt1", Kinds: []int{KindTextNote},
		RefEvents: []string{"evt-1"}, RefPubkeys: []string{"pk-peer-a"},
		Tags: []string{"mycology"}, IDs: []string{"want-1"},
		Since: since, Until: until, Limit: 7,
	}

	signed, err := SignNote(testSigner{priv}, want.ToNote(author))
	if err != nil {
		t.Fatalf("SignNote: %v", err)
	}
	var evt nostr.Event
	if err := json.Unmarshal(signed.Raw, &evt); err != nil {
		t.Fatalf("unmarshal raw: %v", err)
	}
	find := func(name, value string) bool {
		for _, tag := range evt.Tags {
			if len(tag) == 2 && tag[0] == name && tag[1] == value {
				return true
			}
		}
		return false
	}
	if !find("d", "rt1") || !find("handle", "rt1") || !find("k", "1") ||
		!find("e", "evt-1") || !find("p", "pk-peer-a") || !find("t", "mycology") ||
		!find("i", "want-1") || !find("limit", "7") {
		t.Fatalf("tag projection incomplete: %v", evt.Tags)
	}
	if !find("since", strconv.FormatInt(since.Unix(), 10)) ||
		!find("until", strconv.FormatInt(until.Unix(), 10)) {
		t.Fatalf("time bounds missing from projection: %v", evt.Tags)
	}

	// The full-fidelity channel: our own note parses through the
	// content JSON with every field intact.
	ingested := NoteFromEvent(evt)
	parsed, ok := ParseWantList(ingested)
	if !ok {
		t.Fatal("own signed want failed to parse")
	}
	if parsed.Handle != "rt1" || len(parsed.RefEvents) != 1 || parsed.RefEvents[0] != "evt-1" ||
		len(parsed.IDs) != 1 || parsed.IDs[0] != "want-1" || len(parsed.Tags) != 1 ||
		parsed.Tags[0] != "mycology" || parsed.Limit != 7 || parsed.From != pub {
		t.Fatalf("content round-trip drifted: %+v", parsed)
	}
	if !parsed.Since.Equal(since) || !parsed.Until.Equal(until) {
		t.Fatalf("time bounds drifted: %v %v", parsed.Since, parsed.Until)
	}

	// The generic-client path: tags only, no content JSON. RefEvents
	// ride the e-tag and IDs the i-tag — exactly the grammar the NIP
	// documents.
	tagOnly := Note{
		Kind: KindWantList, Author: author, DTag: "rt2",
		ExtraTags: nostr.Tags{
			{"k", "1"}, {"e", "evt-9"}, {"p", "pk-peer-a"}, {"t", "fungi"},
			{"i", "want-9"}, {"limit", "3"}, {"handle", "rt2"},
		},
	}
	fromTags, ok := ParseWantList(tagOnly)
	if !ok {
		t.Fatal("tag-only want failed to parse")
	}
	if fromTags.Handle != "rt2" || len(fromTags.Kinds) != 1 || fromTags.Kinds[0] != KindTextNote ||
		len(fromTags.RefEvents) != 1 || fromTags.RefEvents[0] != "evt-9" ||
		len(fromTags.IDs) != 1 || fromTags.IDs[0] != "want-9" ||
		len(fromTags.Tags) != 1 || fromTags.Tags[0] != "fungi" ||
		fromTags.Limit != 3 || fromTags.From != pub {
		t.Fatalf("tag-only parse drifted: %+v", fromTags)
	}

	// A note with neither content nor selective tags is refused, same
	// as an empty JSON want — it would match the whole store.
	if _, ok := ParseWantList(Note{Kind: KindWantList, Author: author}); ok {
		t.Fatal("empty tag-only want parsed; it would fan out the whole store")
	}
}
