package rendezvous

import (
	"fmt"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Capabilities person-document (network-pooling ticket 10): the publish
// leg, the ingest leg, and the shared body. See network/capabilities.go
// for the wire shape and the claim-boundary doctrine.

// buildCapabilitiesDoc stages this node's signed kind-11004 edition from
// ownProtocols. Errors like every publication path here: no identity, no
// signer — the honest refusals; an empty protocol set never publishes, the
// same rule the watermark's zero-count week carries.
func (r *Rendezvous) buildCapabilitiesDoc() (network.Note, error) {
	if r.self == "" {
		return network.Note{}, fmt.Errorf("rendezvous: no identity configured")
	}
	if r.signer == nil {
		return network.Note{}, fmt.Errorf("rendezvous: no signer configured")
	}
	if len(r.ownProtocols) == 0 {
		return network.Note{}, fmt.Errorf("rendezvous: no protocols to claim")
	}
	doc := network.NodeCapabilities{V: 1, Protocols: r.ownProtocols}
	note := doc.ToNote(social.Contact{Node: social.NewNode(r.self, "")})
	if r.resourceBinder != nil {
		bound, err := r.resourceBinder(note)
		if err != nil {
			return network.Note{}, fmt.Errorf("rendezvous: bind family capabilities: %w", err)
		}
		return bound, nil
	}
	signed, err := network.SignNote(r.signer, note)
	if err != nil {
		return network.Note{}, fmt.Errorf("rendezvous: sign capabilities: %w", err)
	}
	return signed, nil
}

// ingestCapabilitiesDoc is the subscription leg: parse, skip self's echo
// (the local publisher already knows its own word), write the whole
// edition through to the view's planner map. No trust gate — the claim
// boundary (support flags only, ADR 0046 doctrine) is what makes a
// stranger's document safe to accept on signature alone.
func (r *Rendezvous) ingestCapabilitiesDoc(ctx module.Context, evt *nostr.Event) error {
	note := network.NoteFromEvent(*evt)
	doc, ok := network.ParseNodeCapabilities(note)
	if !ok {
		// A malformed or future-versioned document is not this node's
		// error to log — the same silent-drop rule every coordination
		// parser follows.
		return nil
	}
	if doc.From == r.self {
		return nil
	}
	r.view.SetPeerCapabilities(doc.From, doc.Protocols)
	return nil
}
