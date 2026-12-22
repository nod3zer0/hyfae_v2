package post

import (
	"context"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// mergeBoostedNotes unions followed reposters' target-shaped kind-1 posts
// into an existing feed before moderation, ranking, read state, and paging.
// The target is deduplicated against direct authorship and never replaced by
// its kind-6 wrapper.
func (p *Post) mergeBoostedNotes(
	ctx context.Context,
	notes []network.Note,
	reposters, tagSet []string,
	matchAll bool,
	exclude map[string]struct{},
) ([]network.Note, error) {
	if len(reposters) == 0 {
		return notes, nil
	}
	reader, ok := p.notes.(repository.BoostedNoteRepository)
	if !ok {
		return notes, nil
	}
	boosted, err := reader.ListBoosted(ctx, reposters, maxFeedLimit)
	if err != nil {
		return nil, err
	}
	if len(boosted) == 0 {
		return notes, nil
	}
	seen := make(map[string]struct{}, len(notes))
	for _, note := range notes {
		seen[note.ID] = struct{}{}
	}
	for _, note := range boosted {
		if _, duplicate := seen[note.ID]; duplicate || p.isMuted(ctx, note.Author.Node.Pubkey) {
			continue
		}
		matched, err := p.boostTargetMatchesTags(ctx, note, tagSet, matchAll, exclude)
		if err != nil {
			return nil, err
		}
		if !matched {
			continue
		}
		seen[note.ID] = struct{}{}
		notes = append(notes, note)
	}
	sort.Slice(notes, func(i, j int) bool {
		if notes[i].Timestamp.Equal(notes[j].Timestamp) {
			return notes[i].ID > notes[j].ID
		}
		return notes[i].Timestamp.After(notes[j].Timestamp)
	})
	return notes, nil
}

func (p *Post) boostTargetMatchesTags(
	ctx context.Context,
	note network.Note,
	tagSet []string,
	matchAll bool,
	exclude map[string]struct{},
) (bool, error) {
	carried := make(map[string]struct{}, len(note.Tags))
	for _, tag := range note.Tags {
		normalized := normalizeTag(tag)
		if _, blocked := exclude[normalized]; blocked {
			return false, nil
		}
		carried[normalized] = struct{}{}
	}
	matchedGroups := 0
	for _, requested := range tagSet {
		group, err := p.acceptedAliases(ctx, requested)
		if err != nil {
			return false, err
		}
		matched := false
		for _, member := range group {
			if _, ok := carried[normalizeTag(member)]; ok {
				matched = true
				break
			}
		}
		if matched {
			matchedGroups++
		} else if matchAll {
			return false, nil
		}
	}
	return len(tagSet) == 0 || (!matchAll && matchedGroups > 0) || (matchAll && matchedGroups == len(tagSet)), nil
}
