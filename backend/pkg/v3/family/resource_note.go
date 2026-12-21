package family

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// SignResourceNote is the network.Note counterpart of SignResource. It keeps
// the existing normalized tags and returns the raw signed event for the ordinary
// relay publication path; social content never passes through it.
func SignResourceNote(device identity.Signer, list *DeviceList, note network.Note, now time.Time) (network.Note, error) {
	if note.Author.Node.Pubkey == "" {
		return network.Note{}, fmt.Errorf("family: resource note has no author")
	}
	at := note.Timestamp
	if at.IsZero() {
		at = now
	}
	event := nostr.Event{
		PubKey: note.Author.Node.Pubkey, Kind: note.Kind, Content: note.Content,
		CreatedAt: nostr.Timestamp(at.Unix()),
	}
	if note.DTag != "" {
		event.Tags = append(event.Tags, nostr.Tag{"d", note.DTag})
	}
	event.Tags = append(event.Tags, note.ExtraTags...)
	if err := SignResource(device, list, &event, now); err != nil {
		return network.Note{}, err
	}
	raw, err := json.Marshal(event)
	if err != nil {
		return network.Note{}, fmt.Errorf("family: marshal resource note: %w", err)
	}
	note.ID = event.ID
	note.Raw = raw
	return note, nil
}
