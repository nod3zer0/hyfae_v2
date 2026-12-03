package moderation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// URL labels (the objects feature, grilling Q10): the media-label
// machinery pointed at a link object. The hash leg stays FlagMedia's —
// sha256 is already a label target — so this file is the URL half only.

// FlagObjectRequest reports one link object by its normalized URL. The
// same closed namespaces and open vocabulary as every other label.
type FlagObjectRequest struct {
	URL       string `json:"url"`
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
}

type FlagObjectResponse struct {
	Label     repository.URLLabel `json:"label"`
	Published bool                `json:"published"`
}

// ObjectFlagsRequest reads the trust-split label rows for one URL.
type ObjectFlagsRequest struct {
	URL string `json:"url"`
}

// TrustedURLLabel carries the read path's WoT score beside the row, the
// same shape TrustedMediaLabel keeps.
type TrustedURLLabel struct {
	repository.URLLabel
	FlaggerTrust float64 `json:"flaggerTrust"`
}

type ObjectFlagsResponse struct {
	Trusted   []TrustedURLLabel `json:"trusted"`
	Untrusted []TrustedURLLabel `json:"untrusted"`
}

// normalizeURLLabelTarget validates the link target. Empty is the only
// hard rejection — a URL label's target is whatever the census counts,
// already normalized at stamping; this guard only refuses a blank row.
func normalizeURLLabelTarget(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("moderation: url is required")
	}
	return value, nil
}

// handleFlagObject stores and publishes one r-targeted kind:1985 label.
// Orphan-tolerant like every label: it need not resolve a post carrying
// the link locally.
func (m *Moderation) handleFlagObject(ctx context.Context, req FlagObjectRequest) (FlagObjectResponse, error) {
	url, err := normalizeURLLabelTarget(req.URL)
	if err != nil {
		return FlagObjectResponse{}, err
	}
	if !validNamespace(req.Namespace) {
		return FlagObjectResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Value == "" {
		return FlagObjectResponse{}, fmt.Errorf("moderation: value required (open vocabulary: any string valid)")
	}
	evt := labels.BuildForURL(m.self, url, req.Namespace, req.Value, req.Reason, time.Now())
	if err := m.identity.Sign(&evt); err != nil {
		return FlagObjectResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}
	label := urlLabelFromEvent(labels.Parse(evt), evt.ID)
	if err := m.notes.SaveURLLabel(ctx, label); err != nil {
		return FlagObjectResponse{}, fmt.Errorf("moderation: save url label: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return FlagObjectResponse{Label: label, Published: false}, nil
	}
	return FlagObjectResponse{Label: label, Published: true}, nil
}

func (m *Moderation) handleObjectFlags(ctx context.Context, req ObjectFlagsRequest) (ObjectFlagsResponse, error) {
	url, err := normalizeURLLabelTarget(req.URL)
	if err != nil {
		return ObjectFlagsResponse{}, err
	}
	rows, err := m.notes.ListURLLabels(ctx, url)
	if err != nil {
		return ObjectFlagsResponse{}, err
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return ObjectFlagsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	excl := m.loadFlaggerPolicy(ctx).Excluded
	out := ObjectFlagsResponse{Trusted: []TrustedURLLabel{}, Untrusted: []TrustedURLLabel{}}
	for _, label := range rows {
		var score float64
		if label.LabelerPubkey == m.self {
			score = 1
		} else {
			score, _ = engine.GetScore("", label.LabelerPubkey)
		}
		row := TrustedURLLabel{URLLabel: label, FlaggerTrust: score}
		if label.LabelerPubkey == m.self || (!excl.excluded(label.LabelerPubkey, "") && carriesBelief(engine, label.LabelerPubkey)) {
			out.Trusted = append(out.Trusted, row)
		} else {
			out.Untrusted = append(out.Untrusted, row)
		}
	}
	return out, nil
}

func urlLabelFromEvent(label labels.Label, eventID string) repository.URLLabel {
	return repository.URLLabel{
		URL:           label.TargetURL,
		LabelerPubkey: label.LabelerPubkey,
		Namespace:     label.Namespace,
		Value:         label.Value,
		Reason:        label.Reason,
		CreatedAt:     label.CreatedAt,
		EventID:       eventID,
	}
}

// ingestedURLLabel is the subscription route's r-target leg: a valid
// URL label is any r-targeted label with a live target, labeler,
// namespace and value — the URL itself needs no hex gate (a hash's
// strictness is about bytes; a link's only identity rule is
// non-emptiness, matching NormalizeURL's own tolerance).
func ingestedURLLabel(label labels.Label) (repository.URLLabel, bool) {
	if label.TargetURL == "" || label.LabelerPubkey == "" || !validNamespace(label.Namespace) || label.Value == "" {
		return repository.URLLabel{}, false
	}
	row := urlLabelFromEvent(label, "")
	return row, true
}
