package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// PersonFlagInboxRequest asks for the held person-flag decisions this node
// knows about. Limit bounds the inbox read; 0 uses the default cap.
type PersonFlagInboxRequest struct {
	Limit int `json:"limit"`
}

// PersonFlagInboxItem is one flag in the decision surface: the original
// person label, its flagger's trust as this viewer derives it, the viewer's
// current 8825 verdict when one is held, and the subject's personal mute
// state. ViewerVote nil means no local vote, not a neutral vote. Excluded
// is the flagger-influence gate's state (moderation-ux ticket 05): the
// flagger's labels are currently switched off for this viewer — the
// surface still renders the flag (a decision surface, not an archive),
// but a vote on it moves standing, never this viewer's acting set.
type PersonFlagInboxItem struct {
	Label        repository.PersonLabel `json:"label"`
	FlaggerTrust float64                `json:"flaggerTrust"`
	// FlaggingTrust is the flagger's accrued standing on the flag axis
	// (currentFlagTrust semantics) — the number that prices their
	// judgment, beside the overall figure the roster ticket called the
	// honesty gap (moderation-ux ticket 16's M3).
	FlaggingTrust float64               `json:"flaggingTrust"`
	AgreeCount    int                   `json:"agreeCount"`
	DisagreeCount int                   `json:"disagreeCount"`
	ViewerVote    *bool                 `json:"viewerVote,omitempty"`
	Blocked       bool                  `json:"blocked"`
	// Excluded is the flagger-influence gate's read (moderation-ux
	// ticket 05): true when this labeler's moderation influence is
	// switched off for this viewer (person labels have no topical
	// domain, so only the everywhere scope can read true here).
	Excluded bool `json:"excluded"`
}

// PersonFlagInboxResponse returns bounded inbox rows in the settled
// order (moderation-ux ticket 16 implementing ticket 03's design):
// unresolved first (no verdict from this viewer yet), then most-trusted
// flagger; within a group newest first. Empty slices rather than nulls,
// the personFlags convention.
type PersonFlagInboxResponse struct {
	Items []PersonFlagInboxItem `json:"items"`
}

// handlePersonFlagInbox is the cross-subject read the ticket asks for: every
// held person label, newest first, with per-row derived state. It is a
// decision surface, not an archive: the default limit is the ticket cap.
func (m *Moderation) handlePersonFlagInbox(ctx context.Context, req PersonFlagInboxRequest) (PersonFlagInboxResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = personFlagInboxCap
	}
	if limit > personFlagInboxCap {
		limit = personFlagInboxCap
	}
	rows, err := m.notes.ListAllPersonLabels(ctx, int64(limit))
	if err != nil {
		return PersonFlagInboxResponse{}, fmt.Errorf("moderation: list person-flag inbox: %w", err)
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return PersonFlagInboxResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	excl := m.loadFlaggerPolicy(ctx).Excluded
	var muted map[string]bool
	if m.mutes != nil {
		keys, err := m.mutes.ListMuted(ctx)
		if err != nil {
			return PersonFlagInboxResponse{}, fmt.Errorf("moderation: read muted set: %w", err)
		}
		muted = make(map[string]bool, len(keys))
		for _, key := range keys {
			muted[key] = true
		}
	}
	items := make([]PersonFlagInboxItem, 0, len(rows))
	for _, label := range rows {
		var score float64
		if label.LabelerPubkey != m.self {
			score, _ = engine.GetScore("", label.LabelerPubkey)
		} else {
			score = 1
		}
		item := PersonFlagInboxItem{
			Label:        label,
			FlaggerTrust: score,
			Blocked:      muted[label.SubjectPubkey],
			Excluded:     excl.excluded(label.LabelerPubkey, ""),
		}
		if label.EventID != "" {
			votes, err := m.notes.ListPersonFlagVotes(
				ctx, label.EventID, label.LabelerPubkey, label.Namespace, label.Value,
			)
			if err != nil {
				return PersonFlagInboxResponse{}, fmt.Errorf("moderation: read person-flag vote: %w", err)
			}
			for _, vote := range votes {
				if vote.Agree {
					item.AgreeCount++
				} else {
					item.DisagreeCount++
				}
				if vote.VoterPubkey != m.self {
					continue
				}
				agree := vote.Agree
				item.ViewerVote = &agree
			}
		}
		item.FlaggingTrust = m.currentFlagTrust(ctx, label.LabelerPubkey)
		items = append(items, item)
	}
	// The settled order (ticket 16): unresolved first, then most-trusted
	// flagger; newest first within each group (the rows arrive
	// newest-first already, and a stable sort keeps that inside groups).
	sort.SliceStable(items, func(i, j int) bool {
		unresolvedI := items[i].ViewerVote == nil
		unresolvedJ := items[j].ViewerVote == nil
		if unresolvedI != unresolvedJ {
			return unresolvedI
		}
		if items[i].FlaggingTrust != items[j].FlaggingTrust {
			return items[i].FlaggingTrust > items[j].FlaggingTrust
		}
		return false
	})
	return PersonFlagInboxResponse{Items: items}, nil
}

// VotePersonRequest is one 8825 verdict on one original person-label event.
// The anchor is that event id, not a subject string and never a post id.
type VotePersonRequest struct {
	LabelEventID string `json:"labelEventId"`
	Labeler      string `json:"labeler"`
	Namespace    string `json:"namespace"`
	Value        string `json:"value"`
	Agree        bool   `json:"agree"`
}

// VotePersonResponse echoes the vote's wire fate and the flagger's accrued
// flagging-trust, VoteResponse's person-targeted sibling.
type VotePersonResponse struct {
	Published    bool    `json:"published"`
	FlaggerTrust float64 `json:"flaggerTrust"`
}

// handleVotePerson casts one anchored person-flag verdict. The vote rides
// kind:8825 with e=the original label event, p=the flagger, and the same
// L/l value tags as the post vote — the anchor makes cross-subject votes
// unambiguous without a new event kind. Applying it is a separate person
// branch: no post-author or topical domain axis exists to consult, and the
// agreed label lands in person-label storage.
func (m *Moderation) handleVotePerson(ctx context.Context, req VotePersonRequest) (VotePersonResponse, error) {
	if req.LabelEventID == "" || req.Labeler == "" || req.Value == "" {
		return VotePersonResponse{}, fmt.Errorf("moderation: labelEventId, labeler, and value are required")
	}
	if !validNamespace(req.Namespace) {
		return VotePersonResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Labeler == m.self {
		return VotePersonResponse{}, fmt.Errorf("moderation: cannot vote on your own person flag")
	}

	rows, err := m.notes.ListAllPersonLabels(ctx, personFlagInboxCap)
	if err != nil {
		return VotePersonResponse{}, fmt.Errorf("moderation: look up person labels: %w", err)
	}
	// One bounded pass resolves the current label and its subject together.
	// The apply path must not silently drop a store failure and save an
	// empty-key "applied" label.
	subject := ""
	current := false
	for _, label := range rows {
		if label.EventID != req.LabelEventID {
			continue
		}
		if label.LabelerPubkey == req.Labeler &&
			label.Namespace == req.Namespace && label.Value == req.Value {
			current = true
			subject = label.SubjectPubkey
			break
		}
	}
	if !current {
		return VotePersonResponse{}, fmt.Errorf("moderation: no current person label under that event id")
	}

	createdAt := m.now().Unix()
	priorVotes, err := m.notes.ListPersonFlagVotes(
		ctx, req.LabelEventID, req.Labeler, req.Namespace, req.Value,
	)
	if err != nil {
		return VotePersonResponse{}, fmt.Errorf("moderation: list prior person votes: %w", err)
	}
	for _, vote := range priorVotes {
		if vote.VoterPubkey == m.self && vote.CreatedAt >= createdAt {
			createdAt = vote.CreatedAt + 1
		}
	}

	payload, err := json.Marshal(voteVerdict{Agree: req.Agree})
	if err != nil {
		return VotePersonResponse{}, fmt.Errorf("moderation: marshal person vote: %w", err)
	}
	evt := nostr.Event{
		PubKey:    m.self,
		Kind:      KindVote,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(createdAt),
		Tags: nostr.Tags{
			{"e", req.LabelEventID},
			{"p", req.Labeler},
			{"L", req.Namespace},
			{"l", req.Value, req.Namespace},
		},
	}
	if err := m.identity.Sign(&evt); err != nil {
		return VotePersonResponse{}, fmt.Errorf("moderation: sign person vote: %w", err)
	}
	if err := m.applyPersonVote(ctx, evt, subject, voteEvidenceFor(req.Agree)); err != nil {
		return VotePersonResponse{}, err
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return VotePersonResponse{Published: false, FlaggerTrust: m.currentFlagTrust(ctx, req.Labeler)}, nil
	}
	return VotePersonResponse{Published: true, FlaggerTrust: m.currentFlagTrust(ctx, req.Labeler)}, nil
}

// applyPersonVote applies one anchored person vote: the same flagger
// evidence as the post branch, the voter's skill accrual, a persisted
// person-flag-vote row, and on agree the voter's own person-label row.
// There is no topical-domain leg and no post-label write — the person path
// stays separate so the two tallies cannot drift.
func (m *Moderation) applyPersonVote(
	ctx context.Context, evt nostr.Event, subject string, delta wot.Evidence,
) error {
	var verdict voteVerdict
	if err := json.Unmarshal([]byte(evt.Content), &verdict); err != nil {
		return fmt.Errorf("moderation: parse person vote: %w", err)
	}
	var labelEventID, labeler, namespace, value string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			labelEventID = tag[1]
		case "p":
			labeler = tag[1]
		case "l":
			value = tag[1]
		case "L":
			namespace = tag[1]
		}
	}
	if labelEventID == "" || labeler == "" || value == "" {
		return nil // malformed, nothing usable
	}
	if err := m.adjustFlagTrust(ctx, labeler, trustTag, delta); err != nil {
		return err
	}
	if err := m.adjustFlagTrust(ctx, labeler, fmt.Sprintf(valueTrustFmt, value), delta); err != nil {
		return err
	}
	// (Ticket 09 / M7 removed the voter's own judgment-skill accrual
	// from here, same as applyVote: standing accrues only through
	// alignment comparisons, never from the act of voting.)

	castVote := repository.PersonFlagVote{
		LabelEventID:  labelEventID,
		LabelerPubkey: labeler,
		Namespace:     namespace,
		Value:         value,
		VoterPubkey:   evt.PubKey,
		Agree:         verdict.Agree,
		CreatedAt:     int64(evt.CreatedAt),
	}
	if err := m.notes.SavePersonFlagVote(ctx, castVote); err != nil {
		return fmt.Errorf("moderation: save person flag vote: %w", err)
	}
	if !verdict.Agree {
		return nil
	}

	// Agree applies the person flag for this viewer: their own label row
	// carries the same subject/namespace/value, tallying at full self weight.
	agree := repository.PersonLabel{
		SubjectPubkey: subject,
		LabelerPubkey: evt.PubKey,
		Namespace:     namespace,
		Value:         value,
		Reason:        "applied by agree vote",
		CreatedAt:     int64(evt.CreatedAt),
	}
	if err := m.notes.SavePersonLabel(ctx, agree); err != nil {
		return fmt.Errorf("moderation: save agreed person label: %w", err)
	}
	return nil
}

// personFlagInboxCap is the ticket's bounded decision surface. It is also
// the local label lookup's ceiling for vote application: the inbox is a
// decision surface, not an archive, and the unreleased schema is expected
// to hold the vote anchor's label in the same bounded read.
const personFlagInboxCap = 30
