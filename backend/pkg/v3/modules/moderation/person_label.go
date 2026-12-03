package moderation

import (
	"context"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// The person-label half of block-and-report ticket 02:
// moderation.flagPerson is the social verdict on a person — a
// kind:1985 NIP-32 label whose target is a p tag (NIP-32's own
// profile-label form), through the same trust-weighted machinery as
// post labels. The verb pair is the tag-block/tag-flag precedent
// applied to persons: moderation.mute is the personal verdict
// (local-only, this device's reading choice), flagPerson is the
// social one (signed, published, seen by others, weighted by every
// reader's own WoT).

// FlagPersonRequest reports one person: a namespace/value pair plus
// optional prose, the same shape as FlagRequest with a pubkey target
// in place of the post id.
type FlagPersonRequest struct {
	Pubkey string `json:"pubkey"`
	// Namespace is "ugc", "annotation", or "appreciation" (the closed
	// set, same as post labels).
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
}

// FlagPersonResponse echoes the stored label and the wire outcome,
// FlagResponse's shape.
type FlagPersonResponse struct {
	Label     repository.PersonLabel `json:"label"`
	Published bool                   `json:"published"`
}

// PersonFlagsRequest asks how this node's trust colors the labels on
// one person.
type PersonFlagsRequest struct {
	Pubkey string `json:"pubkey"`
}

// TrustedPersonLabel is one person label as this viewer sees it —
// TrustedLabel's person-targeted sibling: the label plus the labeler's
// trust score that decided which side of the line it lands on.
type TrustedPersonLabel struct {
	repository.PersonLabel
	// FlaggerTrust is this node's overall trust in the labeler at read
	// time, 0 when unrated, 1 for the viewer's own labels.
	FlaggerTrust float64 `json:"flaggerTrust"`
}

// PersonFlagsResponse splits one person's labels by whether the viewer
// trusts the labeler — the person variant of the postLabels split. No
// tally here (deliberately): the tally's acting effects are post
// render concerns (blur, hide, detach); a person label surfaces as a
// profile badge for the reader to weigh, it never acts on its own.
type PersonFlagsResponse struct {
	Trusted   []TrustedPersonLabel `json:"trusted"`
	Untrusted []TrustedPersonLabel `json:"untrusted"`
}

// handleFlagPerson signs and publishes one kind:1985 profile label —
// handleFlag's person-targeted sibling, the same never-a-local-action,
// never-a-removal contract. The event is built by labels.BuildForProfile
// so the wire shape can never drift from what labels.Parse's p branch
// reads back.
//
// No self-label rule here, unlike handleFlag: the poster self-label
// exemption exists because own-content values (nsfw, spoiler) name
// what the author is about to show the reader, and off-topic for the
// author is a direct untag. A person label's subject is always someone
// the labeler is judging; flagging yourself is not a claim nobody made
// (it is a public self-description, harmless and weighted like any
// other label you carry) — but there is no UI path to it and no
// reason to special-case it in the op.
func (m *Moderation) handleFlagPerson(ctx context.Context, req FlagPersonRequest) (FlagPersonResponse, error) {
	// npub tolerance, mute's accept-both idiom (the review round's
	// symmetry finding): the sibling person-keyed op in this module
	// normalizes, this one must too — a pasted npub must not silently
	// become a p tag that never matches a hex-keyed profile.
	pubkey, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return FlagPersonResponse{}, err
	}
	if !validNamespace(req.Namespace) {
		return FlagPersonResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Value == "" {
		return FlagPersonResponse{}, fmt.Errorf("moderation: value is required (open vocabulary: any string is valid)")
	}

	evt := labels.BuildForProfile(m.self, pubkey, req.Namespace, req.Value, req.Reason, time.Now())
	if err := m.identity.Sign(&evt); err != nil {
		return FlagPersonResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}

	label := personLabelFromEvent(evt, labels.Parse(evt))
	if err := m.notes.SavePersonLabel(ctx, label); err != nil {
		return FlagPersonResponse{}, fmt.Errorf("moderation: save person label: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return FlagPersonResponse{Label: label, Published: false}, nil
	}
	return FlagPersonResponse{Label: label, Published: true}, nil
}

// handlePersonFlags is the person variant of handlePostLabels' legacy
// split: each labeler's label on the subject lands on the trusted or
// untrusted side of the line by this node's own overall trust in
// them, so a stranger's report about a person has no effect on what
// this viewer sees. Trust comes from a freshly rehydrated engine
// (the per-read rule): a trust change takes effect on the next read.
func (m *Moderation) handlePersonFlags(ctx context.Context, req PersonFlagsRequest) (PersonFlagsResponse, error) {
	if req.Pubkey == "" {
		return PersonFlagsResponse{}, fmt.Errorf("moderation: pubkey is required")
	}
	rows, err := m.notes.ListPersonLabels(ctx, req.Pubkey)
	if err != nil {
		return PersonFlagsResponse{}, err
	}

	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return PersonFlagsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	// The gate (moderation-ux ticket 05): an excluded flagger's person
	// label lands untrusted no matter the engine says — person labels
	// carry no topical domain, so only the everywhere scope can gate
	// them here.
	excl := m.loadFlaggerPolicy(ctx).Excluded

	out := PersonFlagsResponse{
		Trusted:   []TrustedPersonLabel{},
		Untrusted: []TrustedPersonLabel{},
	}
	for _, l := range rows {
		// This node's own labels are trusted outright, the same rule
		// handlePostLabels runs: the WoT engine tracks trust in others,
		// never a self-edge, and the viewer's own flags are by
		// definition inputs to their own filtering.
		var score float64
		if l.LabelerPubkey != m.self {
			score, _ = engine.GetScore("", l.LabelerPubkey)
		} else {
			score = 1
		}
		tl := TrustedPersonLabel{PersonLabel: l, FlaggerTrust: score}
		// The split's rule after ticket 05 retired flagThreshold: a
		// person flag counts for this viewer exactly when their fused
		// opinion carries belief mass (their testimony would move a
		// read), which for the self is true by construction — and an
		// excluded flagger never does, the gate above the belief check.
		if l.LabelerPubkey == m.self || (!excl.excluded(l.LabelerPubkey, "") && carriesBelief(engine, l.LabelerPubkey)) {
			out.Trusted = append(out.Trusted, tl)
		} else {
			out.Untrusted = append(out.Untrusted, tl)
		}
	}
	return out, nil
}

// personLabelFromEvent is labelFromEvent's person-targeted sibling:
// the thin adapter from a parsed labels.Label to the repository's
// person-label storage shape. The op's save and the ingest's save
// share it (and labelFromEvent for the post half) so the two paths can
// never drift apart on how a field is derived.
func personLabelFromEvent(evt nostr.Event, l labels.Label) repository.PersonLabel {
	return repository.PersonLabel{
		SubjectPubkey: l.TargetPubkey,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
		EventID:       evt.ID,
	}
}

// ingestedPersonLabel gates the subscription's person route: the
// parsed label routes to person_labels only when it carries a p
// target (empty for an e-targeted or both-targets label — Parse
// resolves those to the post target) and nothing usable is missing.
// Kept beside the op's adapter so the routing rule lives in one file.
func ingestedPersonLabel(evt nostr.Event, l labels.Label) (repository.PersonLabel, bool) {
	if l.TargetPubkey == "" || l.LabelerPubkey == "" || !validNamespace(l.Namespace) || l.Value == "" {
		return repository.PersonLabel{}, false // not person-targeted, or malformed
	}
	return personLabelFromEvent(evt, l), true
}
