package post

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// HiddenFeedTag is one blocked tag's local evidence in this feed's scope.
// Count includes purged and refused note ids with a surviving tombstone.
type HiddenFeedTag struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// FeedHidden is transparency ticket 01's companion to the visible page.
// Muted counts held rows removed by the read's mute pass. Tags count
// tombstones for content refused or purged by blocked-tag verdicts.
// Verdicts counts held rows the viewer's applied-tier moderation
// tallies dropped (transparency ticket 12: a trust-applied hide is the
// strongest hiding action and gets a count like every other one).
// None of the three claims to count remote content this device never
// received or held.
type FeedHidden struct {
	Total    int             `json:"total"`
	Muted    int             `json:"muted"`
	Verdicts int             `json:"verdicts"`
	Tags     []HiddenFeedTag `json:"tags"`
	// Entries is each muted row's placeholder line (block-and-report
	// ticket 03): the feed renders a "post muted/blocked" card with its
	// undo per entry instead of a count that says content vanished.
	// Empty on older engines - the count stays the whole contract then.
	Entries []HiddenEntry `json:"entries"`
}

// HiddenEntry is one muted row's placeholder: which note left the page,
// which verdict kind removed it ('person', 'tag', 'cross'), and the tag
// the topic-scoped kinds name. The person kind's undo targets the
// note's author (a person-muted row's author is the muted person), so
// no separate author field rides the wire.
type HiddenEntry struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
	Tag    string `json:"tag,omitempty"`
	// Author is the removed row's author: the person kind's undo
	// unmutes exactly this key (a person-muted row's author is the
	// muted person), the cross kind's undo names the cross's author
	// side.
	Author string `json:"author,omitempty"`
}

// feedHiddenAccumulator dedupes mute evidence across a multi-tag union and
// orders tag rows deterministically for the wire and its consumers.
type feedHiddenAccumulator struct {
	muted    map[string]struct{}
	verdicts map[string]struct{}
	tags     map[string]int
	entries  map[string]HiddenEntry
}

func newFeedHiddenAccumulator() *feedHiddenAccumulator {
	return &feedHiddenAccumulator{
		muted:    map[string]struct{}{},
		verdicts: map[string]struct{}{},
		tags:     map[string]int{},
		entries:  map[string]HiddenEntry{},
	}
}

func (a *feedHiddenAccumulator) add(observed repository.ObservedNotes) {
	for _, note := range observed.MutedNotes {
		a.muted[note.ID] = struct{}{}
		if reason, named := observed.MutedReasons[note.ID]; named {
			a.entries[note.ID] = HiddenEntry{
				ID:     note.ID,
				Reason: reason.Kind,
				Tag:    reason.Tag,
				Author: note.Author.Node.Pubkey,
			}
		}
	}
}

// addVerdicts records the post ids an applied-tier moderation verdict
// dropped from this read (transparency ticket 12).
func (a *feedHiddenAccumulator) addVerdicts(ids []string) {
	for _, id := range ids {
		a.verdicts[id] = struct{}{}
	}
}

func (a *feedHiddenAccumulator) response() FeedHidden {
	out := FeedHidden{Muted: len(a.muted), Verdicts: len(a.verdicts), Tags: []HiddenFeedTag{}, Entries: []HiddenEntry{}}
	for _, entry := range a.entries {
		out.Entries = append(out.Entries, entry)
	}
	sort.Slice(out.Entries, func(i, j int) bool { return out.Entries[i].ID < out.Entries[j].ID })
	for tag, count := range a.tags {
		out.Tags = append(out.Tags, HiddenFeedTag{Tag: tag, Count: count})
	}
	sort.Slice(out.Tags, func(i, j int) bool { return out.Tags[i].Tag < out.Tags[j].Tag })
	out.Total = out.Muted + out.Verdicts
	for _, tag := range out.Tags {
		out.Total += tag.Count
	}
	return out
}

// newFeedHidden reads only currently standing tag verdicts in this feed's
// scope. An empty tag set is the All/author/discovery scope, where every
// current blocked-tag tombstone accounts for an exclusion from storage.
func (p *Post) newFeedHidden(ctx context.Context, tagSet []string) (*feedHiddenAccumulator, error) {
	out := newFeedHiddenAccumulator()
	if len(tagSet) > 0 {
		expanded, err := p.expandAcceptedTagSet(ctx, tagSet)
		if err != nil {
			return nil, err
		}
		tagSet = expanded
	}
	verdicts, ok := p.notes.(repository.HiddenVerdictRepository)
	if !ok {
		return out, nil
	}
	rows, err := verdicts.ListBlockedTagVerdicts(ctx)
	if err != nil {
		return nil, fmt.Errorf("feed hidden verdicts: %w", err)
	}
	var scope map[string]struct{}
	if len(tagSet) > 0 {
		scope = make(map[string]struct{}, len(tagSet))
		for _, tag := range tagSet {
			scope[normalizeTag(tag)] = struct{}{}
		}
	}
	for _, row := range rows {
		if row.Tombstones == 0 {
			continue
		}
		if scope != nil {
			if _, included := scope[row.Tag]; !included {
				continue
			}
		}
		out.tags[row.Tag] = row.Tombstones
	}
	return out, nil
}

func (p *Post) listByKindObserved(ctx context.Context, kind int) (repository.ObservedNotes, error) {
	if observed, ok := p.notes.(repository.ObservedNoteRepository); ok {
		return observed.ListByKindObserved(ctx, kind)
	}
	notes, err := p.notes.ListByKind(ctx, kind)
	return repository.ObservedNotes{Notes: notes}, err
}

func (p *Post) listByTagObserved(ctx context.Context, tag string, kind int) (repository.ObservedNotes, error) {
	if observed, ok := p.notes.(repository.ObservedNoteRepository); ok {
		return observed.ListByTagObserved(ctx, tag, kind)
	}
	notes, err := p.notes.ListByTag(ctx, tag, kind)
	return repository.ObservedNotes{Notes: notes}, err
}

func (p *Post) listDiscoveryNotesObserved(ctx context.Context) (repository.ObservedNotes, error) {
	if observed, ok := p.notes.(repository.ObservedNoteRepository); ok {
		return observed.ListDiscoveryNotesObserved(ctx)
	}
	notes, err := p.notes.ListDiscoveryNotes(ctx)
	return repository.ObservedNotes{Notes: notes}, err
}
