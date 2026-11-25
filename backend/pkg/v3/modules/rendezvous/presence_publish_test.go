package rendezvous

import (
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// stubSigner is the network.SignerOfEvents shape the module consumes,
// local so the presence builder is testable without an identity.
type stubSigner struct{ priv string }

func (s stubSigner) Sign(evt *nostr.Event) error { return evt.Sign(s.priv) }

func TestBuildPresenceFromSignsLiveConnectionSet(t *testing.T) {
	r := &Rendezvous{self: "pk-self", signer: stubSigner{priv: nostr.GeneratePrivateKey()}}

	note, err := r.buildPresenceFrom([]string{"wss://b", "wss://a"})
	require.NoError(t, err)
	assert.Equal(t, network.KindPresence, note.Kind)
	assert.Equal(t, "pk-self", note.Author.Node.Pubkey)

	// wire shape: the presence JSON carries the sorted relay set, and the
	// signed Raw is what a relay stores
	var got network.Presence
	require.NoError(t, json.Unmarshal([]byte(note.Content), &got))
	assert.Equal(t, []string{"wss://a", "wss://b"}, got.Relays, "ID-ordered for deterministic editions")
	assert.NotEmpty(t, note.Raw, "signed raw is the relay-storable form")

	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt))
	assert.Equal(t, evt.ID, note.ID)
	assert.True(t, evt.CheckID(), "re-marshaled raw verifies as the event it signs")
}

func TestBuildPresenceFromEmptySetIsSilenceNotAnEdition(t *testing.T) {
	r := &Rendezvous{self: "pk-self", signer: stubSigner{priv: nostr.GeneratePrivateKey()}}
	_, err := r.buildPresenceFrom(nil)
	require.Error(t, err, "a node holding no connections publishes nothing — silence, not a claim of holding nothing")

	// clipped to the wire budget: an oversized pool advertises its prefix
	relays := make([]string, network.BudgetPresenceRelays+4)
	for i := range relays {
		relays[i] = "wss://r" + string(rune('a'+i%26)) + itoa(i)
	}
	note, err := r.buildPresenceFrom(relays)
	require.NoError(t, err)
	var got network.Presence
	require.NoError(t, json.Unmarshal([]byte(note.Content), &got))
	assert.Len(t, got.Relays, network.BudgetPresenceRelays, "oversized pool clipped to the wire budget")
}

func TestBuildPresenceRequiresIdentityAndSigner(t *testing.T) {
	_, err := (&Rendezvous{signer: stubSigner{priv: nostr.GeneratePrivateKey()}}).buildPresenceFrom([]string{"wss://a"})
	require.Error(t, err, "no identity, no presence")

	_, err = (&Rendezvous{self: "pk-self"}).buildPresenceFrom([]string{"wss://a"})
	require.Error(t, err, "no signer, no presence")
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}
