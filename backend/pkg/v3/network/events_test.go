package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
