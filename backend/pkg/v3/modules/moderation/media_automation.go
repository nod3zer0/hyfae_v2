package moderation

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

const suggestTagPrefix = "suggest/"

// MediaTagEffects is the tag-feed half of media-label automation. It batches
// every distinct attachment hash in the feed pass into one store read and one
// trust-graph rehydration. Spam marks a whole note for tag-feed exclusion;
// off-topic marks only the named tag. Callers deliberately keep these verdicts
// out of untagged profiles and opened threads. The effects kill-switch and a
// failed best-effort read both leave the feed unchanged.
func (m *Moderation) MediaTagEffects(ctx context.Context, notes []network.Note) (map[string]bool, map[string]map[string]bool) {
	spam := map[string]bool{}
	detached := map[string]map[string]bool{}
	if !m.effectsEnabled(ctx) || len(notes) == 0 {
		return spam, detached
	}
	byPost, hashes := mediaHashesByPost(notes)
	if len(hashes) == 0 {
		return spam, detached
	}
	rows, err := m.notes.ListMediaLabelsForHashes(ctx, hashes)
	if err != nil {
		return spam, detached
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return spam, detached
	}
	graph := m.followGraph(ctx)
	// The gate rides every weighting read (moderation-ux ticket 05):
	// loaded once for this pass, passed to each contribution call.
	excl := m.loadFlaggerExclusions(ctx)
	byHash := mediaLabelsByHash(rows)
	for _, note := range notes {
		postTags := note.Tags
		for _, hash := range byPost[note.ID] {
			for key, row := range m.tallyMediaLabelsWith(ctx, excl, engine, graph, byHash[hash], postTags) {
				if !appliesTally(row) {
					continue
				}
				switch {
				case key[1] == "spam":
					spam[note.ID] = true
				case isOffTopicValue(key[1]):
					if tag, ok := OffTopicTag(key[1]); ok {
						if detached[note.ID] == nil {
							detached[note.ID] = map[string]bool{}
						}
						detached[note.ID][strings.ToLower(strings.TrimSpace(tag))] = true
					}
				}
			}
		}
	}
	return spam, detached
}

// MediaTagSuggestionsRequest asks which community tag proposals apply to one
// held post through any of its content-addressed attachments.
type MediaTagSuggestionsRequest struct {
	PostID string `json:"postId"`
}

// MediaTagSuggestion is one applied-tier suggestion, not a mutation of the
// post's author-owned tags. If several attachments propose the same tag, Tally
// reports the strongest applied instance and FlagCount counts all carriers.
type MediaTagSuggestion struct {
	Tag       string  `json:"tag"`
	Tally     float64 `json:"tally"`
	FlagCount int     `json:"flagCount"`
}

type MediaTagSuggestionsResponse struct {
	Suggestions []MediaTagSuggestion `json:"suggestions"`
}

// handleMediaTagSuggestions exposes only fused, applied annotation/suggest/*
// labels. Strangers and below-cut tallies never reach the repair surface.
func (m *Moderation) handleMediaTagSuggestions(ctx context.Context, req MediaTagSuggestionsRequest) (MediaTagSuggestionsResponse, error) {
	out := MediaTagSuggestionsResponse{Suggestions: []MediaTagSuggestion{}}
	if req.PostID == "" {
		return out, fmt.Errorf("moderation: postId is required")
	}
	note, err := m.notes.Get(ctx, req.PostID)
	if err != nil {
		return out, fmt.Errorf("moderation: look up post %q: %w", req.PostID, err)
	}
	byPost, hashes := mediaHashesByPost([]network.Note{note})
	if len(hashes) == 0 {
		return out, nil
	}
	rows, err := m.notes.ListMediaLabelsForHashes(ctx, hashes)
	if err != nil {
		return out, fmt.Errorf("moderation: list media labels: %w", err)
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return out, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	graph := m.followGraph(ctx)
	// The gate rides every weighting read (moderation-ux ticket 05).
	excl := m.loadFlaggerExclusions(ctx)
	byHash := mediaLabelsByHash(rows)
	postTags := note.Tags
	strongest := map[string]MediaTagSuggestion{}
	for _, hash := range byPost[note.ID] {
		for key, row := range m.tallyMediaLabelsWith(ctx, excl, engine, graph, byHash[hash], postTags) {
			if key[0] != NamespaceAnnotation || !strings.HasPrefix(key[1], suggestTagPrefix) || !appliesTally(row) {
				continue
			}
			tag := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(key[1], suggestTagPrefix)))
			if tag == "" {
				continue
			}
			current := strongest[tag]
			current.Tag = tag
			current.FlagCount += row.applied.FlagCount
			if row.applied.Tally > current.Tally {
				current.Tally = row.applied.Tally
			}
			strongest[tag] = current
		}
	}
	for _, suggestion := range strongest {
		out.Suggestions = append(out.Suggestions, suggestion)
	}
	sort.Slice(out.Suggestions, func(i, j int) bool { return out.Suggestions[i].Tag < out.Suggestions[j].Tag })
	return out, nil
}

// mediaHashesByPost normalizes and deduplicates attachment hashes once for the
// batch query while retaining each post's own unique target list.
func mediaHashesByPost(notes []network.Note) (map[string][]string, []string) {
	byPost := make(map[string][]string, len(notes))
	seen := map[string]bool{}
	hashes := []string{}
	for _, note := range notes {
		local := map[string]bool{}
		for _, media := range note.Media {
			hash, err := normalizeMediaHash(media.SHA256)
			if err != nil || local[hash] {
				continue
			}
			local[hash] = true
			byPost[note.ID] = append(byPost[note.ID], hash)
			if !seen[hash] {
				seen[hash] = true
				hashes = append(hashes, hash)
			}
		}
	}
	return byPost, hashes
}

func mediaLabelsByHash(rows []repository.MediaLabel) map[string][]repository.MediaLabel {
	out := map[string][]repository.MediaLabel{}
	for _, row := range rows {
		hash, err := normalizeMediaHash(row.SHA256)
		if err != nil {
			continue
		}
		out[hash] = append(out[hash], row)
	}
	return out
}

// tallyMediaLabelsWith reuses the post-label contribution and fusion rules.
// Media has no author-self-label exemption: author is empty by design, while
// the viewer's own label still contributes full evidence. postTag supplies the
// same per-domain trust blend the carrying post's own labels would receive.
// The exclusion set rides with the engine (moderation-ux ticket 05): loaded
// once per read by the caller, checked per label inside labelContribution.
func (m *Moderation) tallyMediaLabelsWith(ctx context.Context, excl flaggerExclusions, engine *wot.WoTEngine, graph map[string]int, rows []repository.MediaLabel, postTags []string) map[[2]string]*tallyRow {
	tallies := map[[2]string]*tallyRow{}
	mediaBelievers := map[[2]string][]string{}
	for _, media := range rows {
		label := repository.PostLabel{
			PostID:        media.SHA256,
			LabelerPubkey: media.LabelerPubkey,
			Namespace:     media.Namespace,
			Value:         media.Value,
			Reason:        media.Reason,
			CreatedAt:     media.CreatedAt,
		}
		contribution := m.labelEvidenceFor(excl, engine, graph, label, "", postTags)
		key := [2]string{media.Namespace, media.Value}
		row := tallies[key]
		if row == nil {
			row = &tallyRow{applied: AppliedLabel{Namespace: media.Namespace, Value: media.Value}}
			tallies[key] = row
		}
		if contribution.bodMass == 0 {
			row.evidence = row.evidence.Add(contribution.ev)
			if contribution.ev.R > 0 && (label.LabelerPubkey == m.self || flaggerCarriesBelief(engine, label.LabelerPubkey, label.Value, postTags)) {
				row.scoredBeliever = true
				if label.LabelerPubkey == m.self {
					// The viewer's own media flag is their own voice (the
					// gate's self rule) — the media rows carry the same
					// believer shape the post rows do.
					row.viewerBeliever = true
				} else {
					mediaBelievers[key] = append(mediaBelievers[key], label.LabelerPubkey)
				}
			}
		} else {
			// BoD parks outside the scored evidence; the finalize pass in
			// this function's own tail caps it like the post tally's.
			if contribution.ev.R > 0 {
				row.bodR += contribution.bodMass
			}
			if contribution.ev.W > 0 {
				row.bodW += contribution.bodMass
			}
		}
		row.applied.FlagCount++
	}
	for key, row := range tallies {
		// The media rows clear the same cross-camp gate (one flagger's
		// word is one camp's word — a media-spam ring is the same ring
		// with a hash for a target); the viewer's own flag bypasses it.
		if !row.viewerBeliever {
			pairMemo := map[[2]string][2]int{}
			row.crossCampBelievers = m.crossCampGate(ctx, mediaBelievers[key], pairMemo)
		}
		// The same finalize rule as the post tally (ticket 11): cap BoD
		// at the scored mass once real evidence exists; a pure-BoD row
		// keeps its mass but stays un-appliable via the believer gate.
		if bod := row.bodR + row.bodW; bod > 0 {
			scored := row.evidence.R + row.evidence.W
			if scored > 0 && bod > scored {
				scale := scored / bod
				row.bodR *= scale
				row.bodW *= scale
			}
			row.evidence.R += row.bodR
			row.evidence.W += row.bodW
		}
		row.applied.Tally = row.evidence.P()
	}
	return tallies
}
