package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoteStore_PutGetPreservesRaw(t *testing.T) {
	s := NewNoteStore(8)
	s.Put(Note{ID: "n1", Author: contact("a"), Content: "hi", Raw: []byte("signed-n1")})

	got, ok := s.Get("n1")
	require.True(t, ok)
	assert.Equal(t, "hi", got.Content)
	assert.Equal(t, []byte("signed-n1"), got.Raw)
}

func TestNoteStore_RepputMergesSeenOnAndKeepsRaw(t *testing.T) {
	s := NewNoteStore(8)
	// First sighting carries the original bytes and one origin relay.
	s.Put(Note{ID: "n1", SeenOn: []string{"r1"}, Raw: []byte("signed-n1")})
	// A later sighting on another relay lacks the raw bytes; it must not erase them.
	s.Put(Note{ID: "n1", SeenOn: []string{"r2"}})

	got, ok := s.Get("n1")
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"r1", "r2"}, got.SeenOn, "provenance is unioned across sightings")
	assert.Equal(t, []byte("signed-n1"), got.Raw, "original bytes survive a later raw-less sighting")
}

func TestNoteStore_FillsMissingRawLater(t *testing.T) {
	s := NewNoteStore(8)
	s.Put(Note{ID: "n1", SeenOn: []string{"r1"}})
	s.Put(Note{ID: "n1", SeenOn: []string{"r2"}, Raw: []byte("signed-n1")})

	got, _ := s.Get("n1")
	assert.Equal(t, []byte("signed-n1"), got.Raw, "a previously missing Raw is filled in")
}

func TestNoteStore_Has(t *testing.T) {
	s := NewNoteStore(8)
	s.Put(Note{ID: "n1"})

	assert.True(t, s.Has("n1"))
	assert.False(t, s.Has("nope"), "reports absent notes as missing")
}

func TestNoteStore_Snapshot(t *testing.T) {
	s := NewNoteStore(8)
	s.Put(Note{ID: "n1", Content: "a"})
	s.Put(Note{ID: "n2", Content: "b"})

	snap := s.Snapshot()
	assert.Len(t, snap, 2)
	ids := []string{snap[0].ID, snap[1].ID}
	assert.ElementsMatch(t, []string{"n1", "n2"}, ids)
}

func TestNoteStore_EvictsOldestWhenBounded(t *testing.T) {
	s := NewNoteStore(2)
	s.Put(Note{ID: "n1"})
	s.Put(Note{ID: "n2"})
	s.Put(Note{ID: "n3"}) // evicts n1

	assert.Equal(t, 2, s.Len())
	assert.False(t, s.Has("n1"), "oldest note evicted")
	assert.True(t, s.Has("n3"), "newest note retained")
}

func TestNoteStore_UnboundedRetainsAll(t *testing.T) {
	s := NewNoteStore(0) // non-positive capacity => unbounded
	for _, id := range []string{"n1", "n2", "n3", "n4", "n5"} {
		s.Put(Note{ID: id})
	}
	assert.Equal(t, 5, s.Len(), "nothing evicted when unbounded")
	assert.True(t, s.Has("n1"), "oldest note retained")
}

func TestNoteStore_IgnoresEmptyID(t *testing.T) {
	s := NewNoteStore(8)
	s.Put(Note{Content: "no id"})
	assert.Equal(t, 0, s.Len())
}
