package network

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// i18n ticket 05: tag-value filters on the wire. Filter gains TagValues
// (a map keyed by single letter - "e", "l", "d"), mapped to nostr's
// native #<letter> REQ keys by toNostrFilter. The seams, in TDD order:
// the pure mapping first (this file), then local store parity, then a
// fake-relay round trip (the dialer test in tagfilter_dialer_test.go
// and the post module's scripted-conn round trip), then
// bounded-failure behaviour.

// TestToNostrFilter_MapsTagValuesToWireKeys (seam 1): a Filter with
// TagValues yields a nostr.Filter whose Tags map carries the letter
// keys, and whose JSON emits the #<letter> form a relay actually parses.
// e, l and d each asserted - the whole capability in one function,
// tested where it is cheapest.
func TestToNostrFilter_MapsTagValuesToWireKeys(t *testing.T) {
	for _, letter := range []string{"e", "l", "d"} {
		f := Filter{TagValues: map[string][]string{letter: {"abc"}}}
		nf := toNostrFilter(f)

		if got := nf.Tags[letter]; !reflect.DeepEqual(got, []string{"abc"}) {
			t.Fatalf("Tags[%q] = %v, want [abc]", letter, got)
		}
		var wire map[string]json.RawMessage
		if err := json.Unmarshal(mustJSONFilter(t, nf), &wire); err != nil {
			t.Fatalf("unmarshal wire filter: %v", err)
		}
		var vals []string
		if raw, ok := wire["#"+letter]; ok {
			if err := json.Unmarshal(raw, &vals); err != nil {
				t.Fatalf("unmarshal #%s values: %v", letter, err)
			}
		}
		if !reflect.DeepEqual(vals, []string{"abc"}) {
			t.Fatalf("wire #%s = %v, want [abc]", letter, vals)
		}
	}
}

// TestToNostrFilter_TagValuesAndTopicTagsCompose: a Filter carrying
// both a topic tag set and tag values maps both onto the wire - the t
// path and the #e path are different keys, never one overwriting the
// other. This is the guard for the ticket's own warning that
// overloading the Tags field would corrupt both meanings at once.
func TestToNostrFilter_TagValuesAndTopicTagsCompose(t *testing.T) {
	f := Filter{
		Tags:      []string{"golang"},
		TagValues: map[string][]string{"e": {"xyz"}},
	}
	nf := toNostrFilter(f)

	if got := nf.Tags["t"]; !reflect.DeepEqual(got, []string{"golang"}) {
		t.Fatalf("Tags[t] = %v, want [golang]", got)
	}
	if got := nf.Tags["e"]; !reflect.DeepEqual(got, []string{"xyz"}) {
		t.Fatalf("Tags[e] = %v, want [xyz]", got)
	}
}

// TestToNostrFilter_ExistingShapesAreUnchanged (the acceptance clause):
// the output for every pre-existing call shape is unchanged - a golden
// test over the current call shapes, ruling out a regression in the
// pump's global subscription (the risk that a generalisation of the
// filter type silently alters the ingestion REQ).
func TestToNostrFilter_ExistingShapesAreUnchanged(t *testing.T) {
	since := time.Unix(1700000000, 0)
	until := time.Unix(1800000000, 0)

	// Every Filter shape the tree constructs today: the pump's global
	// sub (kinds only, since-cutoff), the follow-scoped posts sub
	// (kinds + authors), the historical fetch (ids, hints, mode), the
	// profile fetch (authors + kinds + bootstrap fallback), the tag
	// feed widen (topic tags + kinds + limit), the backfill's author
	// page (authors + until + mode), and the heal probe (limit only).
	shapes := []Filter{
		{Kinds: []int{1, 7}, Since: since},
		{Kinds: []int{1}, Authors: []string{"abc", "def"}, Since: since},
		{IDs: []string{"feedbeef"}, Mode: QueryHistorical, FallbackToBootstrap: true},
		{Authors: []string{"pk1", "pk2"}, Kinds: []int{0}, Mode: QueryRecent, FallbackToBootstrap: true},
		{Tags: []string{"golang"}, Kinds: []int{1}, Limit: 100},
		{Tags: []string{"golang"}, Until: until, Mode: QueryHistorical},
		{Authors: []string{"an-author"}, Until: until, Mode: QueryHistorical},
		{Limit: 1},
	}

	for i, f := range shapes {
		nf := toNostrFilter(f)

		// No #<letter> key appears where none was asked for: the ONLY
		// #-key a legacy shape can emit is "#t" (topic tags were always
		// the wire's #t REQ filter), and only in the shapes that carry
		// them - any other letter is this ticket leaking into the
		// legacy shapes.
		var wire map[string]json.RawMessage
		if err := json.Unmarshal(mustJSONFilter(t, nf), &wire); err != nil {
			t.Fatalf("shape %d: unmarshal: %v", i, err)
		}
		for key := range wire {
			if len(key) >= 2 && key[0] == '#' {
				hasTopics := len(f.Tags) > 0
				if key != "#t" || !hasTopics {
					t.Fatalf("shape %d emitted unexpected wire key %q", i, key)
				}
			}
		}
		// And the semantic anchors survive the round trip: the wire
		// form decodes back to the same kinds/authors the caller set
		// (map iteration order makes byte-goldens meaningless, so the
		// golden is the decoded value).
		var roundTripped map[string]json.RawMessage
		_ = roundTripped
		var decoded struct {
			Kinds   []int    `json:"kinds,omitempty"`
			Authors []string `json:"authors,omitempty"`
		}
		if err := json.Unmarshal(mustJSONFilter(t, nf), &decoded); err != nil {
			t.Fatalf("shape %d: decode: %v", i, err)
		}
		if !reflect.DeepEqual(decoded.Kinds, f.Kinds) {
			t.Fatalf("shape %d: kinds = %v, want %v", i, decoded.Kinds, f.Kinds)
		}
		if !reflect.DeepEqual(decoded.Authors, f.Authors) {
			t.Fatalf("shape %d: authors = %v, want %v", i, decoded.Authors, f.Authors)
		}
	}
}

func mustJSONFilter(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}
