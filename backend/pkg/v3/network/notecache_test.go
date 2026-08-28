package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoteCache_PutGetPreservesRaw(t *testing.T) {
	c := NewNoteCache(8)
	c.Put(Note{ID: "n1", Author: contact("a"), Content: "hi", Raw: []byte("signed-n1")})

	got, ok := c.Get("n1")
	require.True(t, ok)
	assert.Equal(t, "hi", got.Content)
	assert.Equal(t, []byte("signed-n1"), got.Raw)
}

func TestNoteCache_RepputMergesSeenOnAndKeepsRaw(t *testing.T) {
	c := NewNoteCache(8)
	// First sighting carries the original bytes and one origin relay.
	c.Put(Note{ID: "n1", SeenOn: []string{"r1"}, Raw: []byte("signed-n1")})
	// A later sighting on another relay lacks the raw bytes; it must not erase them.
	c.Put(Note{ID: "n1", SeenOn: []string{"r2"}})

	got, ok := c.Get("n1")
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"r1", "r2"}, got.SeenOn, "provenance is unioned across sightings")
	assert.Equal(t, []byte("signed-n1"), got.Raw, "original bytes survive a later raw-less sighting")
}

func TestNoteCache_FillsMissingRawLater(t *testing.T) {
	c := NewNoteCache(8)
	c.Put(Note{ID: "n1", SeenOn: []string{"r1"}})
	c.Put(Note{ID: "n1", SeenOn: []string{"r2"}, Raw: []byte("signed-n1")})

	got, _ := c.Get("n1")
	assert.Equal(t, []byte("signed-n1"), got.Raw, "a previously missing Raw is filled in")
}

func TestNoteCache_EvictsOldestWhenOverCapacity(t *testing.T) {
	c := NewNoteCache(2)
	c.Put(Note{ID: "n1"})
	c.Put(Note{ID: "n2"})
	c.Put(Note{ID: "n3"}) // evicts n1

	assert.Equal(t, 2, c.Len())
	_, ok := c.Get("n1")
	assert.False(t, ok, "oldest note evicted")
	_, ok = c.Get("n3")
	assert.True(t, ok, "newest note retained")
}

func TestNoteCache_IgnoresEmptyID(t *testing.T) {
	c := NewNoteCache(8)
	c.Put(Note{Content: "no id"})
	assert.Equal(t, 0, c.Len())
}
