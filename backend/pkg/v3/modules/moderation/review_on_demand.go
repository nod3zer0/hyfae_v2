package moderation

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// MediaReviewRequired is the media module's sibling seam. A trusted severe
// accusation pauses automatic retrieval and durable caching; it never prevents
// an explicit ephemeral review. Untrusted accusations and ordinary CWs do not
// alter retrieval. A local badge/none preference disables the gate for that
// value, just as it disables other presentation effects.
func (m *Moderation) MediaReviewRequired(ctx context.Context, sha256 string) bool {
	if !m.effectsEnabled(ctx) || m.notes == nil {
		return false
	}
	hash, err := normalizeMediaHash(sha256)
	if err != nil {
		return false
	}
	rows, err := m.notes.ListMediaLabels(ctx, hash)
	if err != nil {
		return false
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return false
	}
	excluded := m.loadFlaggerPolicy(ctx).Excluded
	prefs := m.effectPrefs(ctx)
	for _, label := range rows {
		if !requiresReviewOnDemand(label.Value) {
			continue
		}
		if pref := prefs[label.Value]; pref == prefNone || pref == EffectBadge {
			continue
		}
		if label.LabelerPubkey == m.self || (!excluded.excluded(label.LabelerPubkey, "") && carriesBelief(engine, label.LabelerPubkey)) {
			return true
		}
	}
	return false
}

// purgeAutomaticallyCachedReviewMedia handles the opposite arrival order:
// bytes may have been precached before the accusation. Once a trusted severe
// label is held, only automatically cached (unpinned) bytes are removed.
// Explicit review uses transient storage and never calls this hook.
func (m *Moderation) purgeAutomaticallyCachedReviewMedia(ctx context.Context, sha256 string) {
	if m.mediaPurge == nil || !m.MediaReviewRequired(ctx, sha256) {
		return
	}
	execution := m.mediaPurge.PurgeCacheMedia(ctx, repository.MediaPurgeRequest{
		Items: []repository.MediaPurgeItem{{SHA256: sha256}}, TargetedItems: true,
	})
	for _, err := range execution.Errors {
		if m.log != nil {
			m.log.Warn("moderation: severe-media cache purge failed", "cid", err.CID, "code", err.Code)
		}
	}
}
