package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// vouch_wire.go is the kind:11005 vouch edition's wire half
// (moderation-standing ticket 05): publish + store the author's own
// replaceable vouch set, ingest everyone's. The set is this viewer's
// published judgment — "I vouch for these flaggers" — and only the SELF
// row ever feeds the role read (loadVouches): a foreign 11005 is stored
// for wire completeness and gates nothing for this viewer, because
// roles are consumer-side policy and someone else's endorsements do not
// spend this device's trust.

// VouchesRequest replaces the viewer's whole vouch set: signs and
// publishes one kind:11005 edition AND upserts the SELF vouch_lists row
// with the same set. An empty list publishes an empty edition — the
// retract-all shape — and never deletes the row: replaceable semantics
// supersede, like every other plain-replaceable kind.
type VouchesRequest struct {
	Pubkeys []string `json:"pubkeys"`
}

// VouchesResponse echoes the stored set (sorted) and whether the signed
// edition entered the delivery queue.
type VouchesResponse struct {
	Pubkeys   []string `json:"pubkeys"`
	Published bool     `json:"published"`
}

// handleSetVouches is moderation.setVouches. Pubkeys are normalized
// hex-or-npub (the mute op's accept-both idiom); self is refused —
// vouching for yourself is a tautology, never a grant.
func (m *Moderation) handleSetVouches(ctx context.Context, req VouchesRequest) (VouchesResponse, error) {
	if m.identity == nil || m.self == "" {
		return VouchesResponse{}, fmt.Errorf("moderation: no identity configured")
	}
	set := map[string]bool{}
	pubkeys := make([]string, 0, len(req.Pubkeys))
	for _, raw := range req.Pubkeys {
		pk, err := normalizeMuteKey(raw)
		if err != nil {
			return VouchesResponse{}, fmt.Errorf("moderation: %w", err)
		}
		if pk == m.self {
			return VouchesResponse{}, fmt.Errorf("moderation: cannot vouch for yourself")
		}
		if !set[pk] {
			set[pk] = true
			pubkeys = append(pubkeys, pk)
		}
	}
	at := time.Now()
	// Canonical order for a deterministic event body: the same set
	// always signs the same edition.
	sortTagsEverywhereFirst(pubkeys)
	content, err := json.Marshal(pubkeys)
	if err != nil {
		return VouchesResponse{}, fmt.Errorf("moderation: marshal vouches: %w", err)
	}
	evt := nostr.Event{
		PubKey:    m.self,
		Kind:      network.KindVouchList,
		Content:   string(content),
		CreatedAt: nostr.Timestamp(at.Unix()),
	}
	if err := m.identity.Sign(&evt); err != nil {
		return VouchesResponse{}, fmt.Errorf("moderation: sign vouch list: %w", err)
	}
	if err := m.saveVouchList(ctx, m.self, pubkeys, at.Unix()); err != nil {
		return VouchesResponse{}, fmt.Errorf("moderation: save vouch list: %w", err)
	}
	published := true
	if err := m.publish.Publish(ctx, evt); err != nil {
		// The handleFlag split: a failed publish leaves the local row
		// authoritative and reports unpublished — the read side never
		// waits on the wire.
		published = false
	}
	return VouchesResponse{Pubkeys: pubkeys, Published: published}, nil
}

// handleGetVouches reads back the viewer's own vouch set — the SELF row
// the set op writes, the same source loadVouches gates from, so the
// profile's picker state survives a restart instead of seeding empty
// and letting the next whole-set replace silently clobber the published
// list. A missing row reads as an empty set, not an error: never having
// vouched is the honest default, the same fail-open the gate uses.
func (m *Moderation) handleGetVouches(ctx context.Context, _ struct{}) (VouchesResponse, error) {
	if m.self == "" {
		return VouchesResponse{}, fmt.Errorf("moderation: no identity configured")
	}
	pubkeys := make([]string, 0)
	switch {
	case m.store != nil:
		if row, err := m.store.Vouches().GetVouchList(ctx, m.self); err == nil {
			pubkeys = vouchPubkeysJSON(row.Pubkeys)
		}
	case m.vouches != nil:
		if row, err := m.vouches.GetVouchList(ctx, m.self); err == nil {
			pubkeys = vouchPubkeysJSON(row.Pubkeys)
		}
	}
	sortTagsEverywhereFirst(pubkeys)
	return VouchesResponse{Pubkeys: pubkeys, Published: true}, nil
}

// saveVouchList upserts one author's replaceable row through whichever
// store handle this module holds (the whole-store handle from
// Provision, or the direct repo seam a hand-built test harness wires).
func (m *Moderation) saveVouchList(ctx context.Context, author string, pubkeys []string, updatedAt int64) error {
	if m.store != nil {
		return m.store.Vouches().UpsertVouchList(ctx, author, pubkeys, updatedAt)
	}
	if m.vouches != nil {
		return m.vouches.UpsertVouchList(ctx, author, pubkeys, updatedAt)
	}
	return fmt.Errorf("moderation: no store configured")
}

// ingestVouchList stores one kind:11005 event: the author's replaceable
// edition, wholesale. No gate, no emission budget beyond the kind's
// subscriber path — a vouch list is one small row per author, and the
// latest edition always wins.
func (m *Moderation) ingestVouchList(ctx module.Context, evt *nostr.Event) error {
	if evt.PubKey == "" {
		return nil
	}
	var pubkeys []string
	if err := json.Unmarshal([]byte(evt.Content), &pubkeys); err != nil {
		return nil // malformed content stores nothing, gates nothing
	}
	if err := m.saveVouchList(ctx, evt.PubKey, pubkeys, int64(evt.CreatedAt)); err != nil {
		return err
	}
	return nil
}

