package network_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// fakeSource is a minimal, directly-constructed ContentSource for testing
// MultiSource's composition rules without depending on NoteStore.
type fakeSource struct {
	notes map[string]network.Note
}

func (f fakeSource) Has(id string) bool                 { _, ok := f.notes[id]; return ok }
func (f fakeSource) Get(id string) (network.Note, bool) { n, ok := f.notes[id]; return n, ok }
func (f fakeSource) Snapshot() []network.Note {
	out := make([]network.Note, 0, len(f.notes))
	for _, n := range f.notes {
		out = append(out, n)
	}
	return out
}

func TestMultiSource_HasChecksEverySourceUntilOneHits(t *testing.T) {
	a := fakeSource{notes: map[string]network.Note{"a1": {ID: "a1"}}}
	b := fakeSource{notes: map[string]network.Note{"b1": {ID: "b1"}}}
	m := network.NewMultiSource(a, b)

	if !m.Has("a1") {
		t.Fatal("Has(a1) = false, want true (held by the first source)")
	}
	if !m.Has("b1") {
		t.Fatal("Has(b1) = false, want true (held by the second source)")
	}
	if m.Has("nobody") {
		t.Fatal("Has(nobody) = true, want false")
	}
}

func TestMultiSource_GetReturnsTheFirstSourceThatHoldsIt(t *testing.T) {
	a := fakeSource{notes: map[string]network.Note{"x": {ID: "x", Content: "from a"}}}
	b := fakeSource{notes: map[string]network.Note{"x": {ID: "x", Content: "from b"}}}
	m := network.NewMultiSource(a, b)

	got, ok := m.Get("x")
	if !ok || got.Content != "from a" {
		t.Fatalf("Get(x) = %+v, ok=%v, want the first source's copy", got, ok)
	}
}

func TestMultiSource_GetOnUnknownIDReturnsFalse(t *testing.T) {
	m := network.NewMultiSource(fakeSource{notes: map[string]network.Note{}})
	if _, ok := m.Get("nobody"); ok {
		t.Fatal("Get(nobody) ok = true, want false")
	}
}

func TestMultiSource_SnapshotUnionsAndDedupesByID(t *testing.T) {
	a := fakeSource{notes: map[string]network.Note{
		"shared": {ID: "shared", Content: "from a"},
		"only-a": {ID: "only-a"},
	}}
	b := fakeSource{notes: map[string]network.Note{
		"shared": {ID: "shared", Content: "from b"},
		"only-b": {ID: "only-b"},
	}}
	m := network.NewMultiSource(a, b)

	got := m.Snapshot()
	byID := make(map[string]network.Note, len(got))
	for _, n := range got {
		byID[n.ID] = n
	}
	if len(got) != 3 {
		t.Fatalf("Snapshot returned %d notes, want 3 (deduped): %+v", len(got), got)
	}
	if byID["shared"].Content != "from a" {
		t.Fatalf("Snapshot()[shared].Content = %q, want the first source's copy to win", byID["shared"].Content)
	}
	if _, ok := byID["only-a"]; !ok {
		t.Fatal("Snapshot missing only-a")
	}
	if _, ok := byID["only-b"]; !ok {
		t.Fatal("Snapshot missing only-b")
	}
}

func TestNoteStore_SatisfiesContentSourceAndNoteSink(t *testing.T) {
	store := network.NewNoteStore(0)
	store.Put(network.Note{ID: "n1"})

	var _ network.ContentSource = store
	var _ network.NoteSink = store

	if !store.Has("n1") {
		t.Fatal("expected NoteStore to satisfy ContentSource.Has")
	}
}
