package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWantList_RoundTripTakesFromFromAuthor(t *testing.T) {
	w := WantList{
		IDs:       []string{"a", "b"},
		Kinds:     []int{1},
		RefEvents: []string{"E"},
		Until:     time.Unix(1730000000, 0),
	}
	note := w.ToNote(contact("requester"))
	require.Equal(t, KindWantList, note.Kind)

	got, ok := ParseWantList(note)
	require.True(t, ok)
	assert.Equal(t, "requester", got.From, "From is taken from the note author, not the payload")
	assert.Equal(t, []string{"a", "b"}, got.IDs)
	assert.Equal(t, []int{1}, got.Kinds)
	assert.Equal(t, []string{"E"}, got.RefEvents)
}

func TestParseWantList_RejectsWrongKindAndEmpty(t *testing.T) {
	// Wrong kind.
	_, ok := ParseWantList(Note{Kind: KindRelayCongestion, Content: "{}"})
	assert.False(t, ok)

	// A want-list with no selective constraint would match the whole store: rejected.
	empty := WantList{}.ToNote(contact("requester"))
	_, ok = ParseWantList(empty)
	assert.False(t, ok, "constraint-less want-list is rejected")
}

func TestWantList_Match(t *testing.T) {
	reply := Note{
		ID:      "n1",
		Kind:    1,
		Author:  contact("alice"),
		Tags:    []string{"go"},
		ReplyTo: &NoteRef{ID: "E", Root: "ROOT", Author: "bob"},
	}

	assert.True(t, WantList{IDs: []string{"n1"}}.Match(reply))
	assert.False(t, WantList{IDs: []string{"other"}}.Match(reply))

	assert.True(t, WantList{Kinds: []int{1}}.Match(reply))
	assert.False(t, WantList{Kinds: []int{7}}.Match(reply))

	assert.True(t, WantList{Authors: []string{"alice"}}.Match(reply))
	assert.False(t, WantList{Authors: []string{"carol"}}.Match(reply))

	assert.True(t, WantList{Tags: []string{"rust", "go"}}.Match(reply))
	assert.False(t, WantList{Tags: []string{"rust"}}.Match(reply))

	// RefEvents matches the direct parent or the thread root.
	assert.True(t, WantList{RefEvents: []string{"E"}}.Match(reply))
	assert.True(t, WantList{RefEvents: []string{"ROOT"}}.Match(reply))
	assert.False(t, WantList{RefEvents: []string{"X"}}.Match(reply))

	// RefPubkeys matches the reply's recipients (the author it answers).
	assert.True(t, WantList{RefPubkeys: []string{"bob"}}.Match(reply))
	assert.False(t, WantList{RefPubkeys: []string{"zoe"}}.Match(reply))

	// Multiple dimensions AND together.
	assert.True(t, WantList{Kinds: []int{1}, RefEvents: []string{"E"}}.Match(reply))
	assert.False(t, WantList{Kinds: []int{7}, RefEvents: []string{"E"}}.Match(reply))
}

func TestWantList_MatchTimeWindow(t *testing.T) {
	n := Note{ID: "n1", Timestamp: time.Unix(1000, 0)}
	assert.True(t, WantList{IDs: []string{"n1"}, Since: time.Unix(500, 0)}.Match(n))
	assert.False(t, WantList{IDs: []string{"n1"}, Since: time.Unix(1500, 0)}.Match(n))
	assert.True(t, WantList{IDs: []string{"n1"}, Until: time.Unix(1500, 0)}.Match(n))
	assert.False(t, WantList{IDs: []string{"n1"}, Until: time.Unix(500, 0)}.Match(n))
}

// TestWantList_DTagDimension proves the d-tag search (a revision of a
// parameterized-replaceable event addressed by (kind, d-tag, author?)) is a
// real constraint on the wire: round-tripped through the note, counted as a
// selective constraint by the emptiness check, and matched against a stored
// note's DTag — not just an over-matching kind filter.
func TestWantList_DTagDimension(t *testing.T) {
	w := WantList{DTag: "my-article", Kinds: []int{30818}}
	note := w.ToNote(contact("requester"))
	got, ok := ParseWantList(note)
	require.True(t, ok)
	assert.Equal(t, "my-article", got.DTag)
	assert.Equal(t, []int{30818}, got.Kinds)

	// DTag alone is a selective constraint: a want carrying it is not
	// rejected as "would match the whole store".
	_, ok = ParseWantList(WantList{DTag: "x"}.ToNote(contact("requester")))
	require.True(t, ok, "a d-tag-only want is a constrained request")

	// Matching: the d-tag must be present and equal; kind and author still
	// apply as further narrowing dimensions.
	rev := Note{ID: "r1", Kind: 30818, Author: contact("alice"), DTag: "my-article"}
	other := Note{ID: "r2", Kind: 30818, Author: contact("alice"), DTag: "other-article"}
	plain := Note{ID: "r3", Kind: 30818, Author: contact("alice")}
	assert.True(t, w.Match(rev))
	assert.False(t, w.Match(other))
	assert.False(t, w.Match(plain), "a note with no d-tag never matches a d-tag want")

	scoped := WantList{DTag: "my-article", Kinds: []int{30818}, Authors: []string{"alice"}}
	assert.True(t, scoped.Match(rev))
	assert.False(t, scoped.Match(Note{ID: "r4", Kind: 30818, Author: contact("bob"), DTag: "my-article"}))
}

func TestWantList_ToFilterIsHistoricalAndDropsRefs(t *testing.T) {
	w := WantList{IDs: []string{"a"}, Authors: []string{"alice"}, Kinds: []int{1}, RefEvents: []string{"E"}}
	f := w.ToFilter()
	assert.Equal(t, QueryHistorical, f.Mode)
	assert.Equal(t, []string{"a"}, f.IDs)
	assert.Equal(t, []string{"alice"}, f.Authors)
	assert.Equal(t, []int{1}, f.Kinds)
	// Filter has no reference-search field; those are served by peers, not relays.
}

func TestHave_RoundTripAndReject(t *testing.T) {
	note := Have{Request: "R", IDs: []string{"a", "b"}}.ToNote(contact("responder"))
	require.Equal(t, KindHave, note.Kind)

	h, ok := ParseHave(note)
	require.True(t, ok)
	assert.Equal(t, "responder", h.From, "From is taken from the note author")
	assert.Equal(t, "R", h.Request)
	assert.Equal(t, []string{"a", "b"}, h.IDs)

	// A HAVE naming no request or listing no ids is rejected.
	_, ok = ParseHave(Have{IDs: []string{"a"}}.ToNote(contact("responder")))
	assert.False(t, ok, "HAVE with no request is rejected")
	_, ok = ParseHave(Have{Request: "R"}.ToNote(contact("responder")))
	assert.False(t, ok, "HAVE with no ids is rejected")
}

func TestFetchRequest_RoundTripAndReject(t *testing.T) {
	note := FetchRequest{
		Handle:     "h1",
		IDs:        []string{"a", "b"},
		Transports: []Transport{TransportYggdrasil, TransportWSS},
	}.ToNote(contact("requester"))
	require.Equal(t, KindFetchRequest, note.Kind)

	fr, ok := ParseFetchRequest(note)
	require.True(t, ok)
	assert.Equal(t, "requester", fr.From, "From is taken from the note author")
	assert.Equal(t, "h1", fr.Handle)
	assert.Equal(t, []string{"a", "b"}, fr.IDs)
	assert.Equal(t, []Transport{TransportYggdrasil, TransportWSS}, fr.Transports)

	// A fetch request naming no ids is rejected.
	_, ok = ParseFetchRequest(FetchRequest{Handle: "h1"}.ToNote(contact("requester")))
	assert.False(t, ok, "fetch request with no ids is rejected")
}

func TestFetchReject_RoundTripAndReject(t *testing.T) {
	note := FetchReject{Request: "R", Supported: []Transport{TransportWSS}}.ToNote(contact("responder"))
	require.Equal(t, KindFetchReject, note.Kind)

	r, ok := ParseFetchReject(note)
	require.True(t, ok)
	assert.Equal(t, "responder", r.From, "From is taken from the note author")
	assert.Equal(t, "R", r.Request)
	assert.Equal(t, []Transport{TransportWSS}, r.Supported)

	// A rejection naming no request is rejected.
	_, ok = ParseFetchReject(FetchReject{Supported: []Transport{TransportWSS}}.ToNote(contact("responder")))
	assert.False(t, ok, "reject with no request is rejected")
}

func TestHandleOf_PrefersPayloadHandle(t *testing.T) {
	assert.Equal(t, "h1", handleOf(Note{ID: "R"}, "h1"), "explicit handle wins")
	assert.Equal(t, "R", handleOf(Note{ID: "R"}, ""), "falls back to the note id")
}

func TestFulfillmentMarker_RoundTrip(t *testing.T) {
	note := FulfillmentMarker{Request: "R"}.ToNote(contact("responder"))
	require.Equal(t, KindFulfillmentMarker, note.Kind)

	m, ok := ParseMarker(note)
	require.True(t, ok)
	assert.Equal(t, "R", m.Request)
	assert.Equal(t, "responder", m.From, "From is taken from the note author")

	// A marker naming no request is rejected.
	_, ok = ParseMarker(FulfillmentMarker{}.ToNote(contact("responder")))
	assert.False(t, ok)
}

// A name-search want (Query set) never matches note fields -- the
// generic matcher only gates on kind; the Fulfiller's name-search
// hook resolves the query against the nodes table instead.
func TestWantList_QueryMatchesOnlyKind(t *testing.T) {
	n1 := Note{ID: "n1", Kind: 0, Author: contact("alice")}
	n2 := Note{ID: "n2", Kind: 1, Author: contact("bob"), Content: "mentions alice"}

	w := WantList{Query: "alice", Kinds: []int{0}}
	if !w.Match(n1) {
		t.Fatal("a kind-0 must match a kind-0-gated name-search want")
	}
	if w.Match(n2) {
		t.Fatal("a kind-1 must not match a kind-0-gated name-search want, whatever its content says")
	}

	// The empty-query want keeps the ordinary semantics.
	plain := WantList{Kinds: []int{1}}
	if plain.Match(n2) != true || plain.Match(n1) != false {
		t.Fatal("an ordinary want still matches by kind alone when kinds is its only dimension")
	}
}

// Parse must reject a Query-only want? No -- Query IS a selective
// constraint (isEmpty counts it), so a query-carrying want parses.
func TestWantList_QueryIsAConstraint(t *testing.T) {
	w := WantList{Query: "alice"}
	note := w.ToNote(contact("requester"))
	parsed, ok := ParseWantList(note)
	if !ok {
		t.Fatal("a query-only want-list must parse (Query is a selective constraint)")
	}
	if parsed.Query != "alice" {
		t.Fatalf("parsed query = %q, want alice", parsed.Query)
	}
}
