package moderation

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// FlagMediaRequest reports one content-addressed attachment. Unlike a pubkey,
// a hash has no bech32 alternative: exactly 64 hexadecimal characters are valid.
type FlagMediaRequest struct {
	SHA256    string `json:"sha256"`
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
}

type FlagMediaResponse struct {
	Label     repository.MediaLabel `json:"label"`
	Published bool                  `json:"published"`
}

type MediaFlagsRequest struct {
	SHA256 string `json:"sha256"`
}

type TrustedMediaLabel struct {
	repository.MediaLabel
	FlaggerTrust float64 `json:"flaggerTrust"`
}

// MediaFlagsResponse is the trust split plus the viewer's own blur set
// (the flipped default, the same field the post paths answer): the cw
// categories whose warnings blur — explicit demotions only.
type MediaFlagsResponse struct {
	Trusted   []TrustedMediaLabel `json:"trusted"`
	Untrusted []TrustedMediaLabel `json:"untrusted"`
	CwBlur    []string            `json:"cwBlur"`
}

func normalizeMediaHash(value string) (string, error) {
	if len(value) != 64 {
		return "", fmt.Errorf("moderation: sha256 must be exactly 64 hex characters")
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", fmt.Errorf("moderation: sha256 must be hexadecimal: %w", err)
	}
	return strings.ToLower(value), nil
}

// handleFlagMedia stores and publishes one x-targeted kind:1985 label. It need
// not resolve the attachment locally: labels may arrive before either bytes or
// their wrapping post, the same orphan-tolerant rule as post and person labels.
func (m *Moderation) handleFlagMedia(ctx context.Context, req FlagMediaRequest) (FlagMediaResponse, error) {
	hash, err := normalizeMediaHash(req.SHA256)
	if err != nil {
		return FlagMediaResponse{}, err
	}
	if !validNamespace(req.Namespace) {
		return FlagMediaResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Value == "" {
		return FlagMediaResponse{}, fmt.Errorf("moderation: value is required (open vocabulary: any string is valid)")
	}

	evt := labels.BuildForMedia(m.self, hash, req.Namespace, req.Value, req.Reason, time.Now())
	if err := m.identity.Sign(&evt); err != nil {
		return FlagMediaResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}
	label := mediaLabelFromEvent(labels.Parse(evt), evt.ID)
	if err := m.notes.SaveMediaLabel(ctx, label); err != nil {
		return FlagMediaResponse{}, fmt.Errorf("moderation: save media label: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return FlagMediaResponse{Label: label, Published: false}, nil
	}
	return FlagMediaResponse{Label: label, Published: true}, nil
}

func (m *Moderation) handleMediaFlags(ctx context.Context, req MediaFlagsRequest) (MediaFlagsResponse, error) {
	hash, err := normalizeMediaHash(req.SHA256)
	if err != nil {
		return MediaFlagsResponse{}, err
	}
	rows, err := m.notes.ListMediaLabels(ctx, hash)
	if err != nil {
		return MediaFlagsResponse{}, err
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return MediaFlagsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	// The gate (moderation-ux ticket 05): an excluded flagger's media
	// label lands untrusted — its blur/hide render effects stop. A
	// media label carries no topical domain of its own, so only the
	// everywhere scope gates here (the automation path's per-post-tag
	// blend gates through labelContribution).
	excl := m.loadFlaggerPolicy(ctx).Excluded
	out := MediaFlagsResponse{Trusted: []TrustedMediaLabel{}, Untrusted: []TrustedMediaLabel{}}
	for _, label := range rows {
		var score float64
		if label.LabelerPubkey == m.self {
			score = 1
		} else {
			score, _ = engine.GetScore("", label.LabelerPubkey)
		}
		row := TrustedMediaLabel{MediaLabel: label, FlaggerTrust: score}
		if label.LabelerPubkey == m.self || (!excl.excluded(label.LabelerPubkey, "") && carriesBelief(engine, label.LabelerPubkey)) {
			out.Trusted = append(out.Trusted, row)
		} else {
			out.Untrusted = append(out.Untrusted, row)
		}
	}
	// The same flipped default the post path answers (the card's media
	// blur consult): the categories the viewer's settings demoted to
	// blur — an unlisted category shows.
	out.CwBlur = m.cwBlurList(ctx)
	return out, nil
}

// eventID is the source event's id — the kind:5 retraction anchor
// (moderation-ux ticket 13). The ingest route passes empty: the
// subscription supplies the id at its own save site.
func mediaLabelFromEvent(label labels.Label, eventID string) repository.MediaLabel {
	return repository.MediaLabel{
		SHA256:        label.TargetSHA256,
		LabelerPubkey: label.LabelerPubkey,
		Namespace:     label.Namespace,
		Value:         label.Value,
		Reason:        label.Reason,
		CreatedAt:     label.CreatedAt,
		EventID:       eventID,
	}
}

func ingestedMediaLabel(label labels.Label) (repository.MediaLabel, bool) {
	if _, err := normalizeMediaHash(label.TargetSHA256); err != nil ||
		label.LabelerPubkey == "" || !validNamespace(label.Namespace) || label.Value == "" {
		return repository.MediaLabel{}, false
	}
	row := mediaLabelFromEvent(label, "")
	row.SHA256 = strings.ToLower(row.SHA256)
	return row, true
}
