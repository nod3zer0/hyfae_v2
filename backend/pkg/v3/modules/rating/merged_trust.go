package rating

import (
	"context"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// mergedTrustRead builds a read-only engine for the requested accepted groups.
// Direct and peer-derived evidence remain in their normal places; raw rating
// rows are pooled by DISTINCT post id before decayedQualityEvidence runs, so a
// post carrying two member tags contributes once. For each accepted member
// tag, an owner-trusted sender keeps its overall sender evidence available for
// admission and scoring. Aliasing does not create trust for unknown senders.
func (r *Rating) mergedTrustRead(ctx context.Context, requested []string) (*wot.WoTEngine, map[string]string, error) {
	st := r.snapshot()
	representatives := map[string]string{}
	groups := map[string][]string{}
	merged := false
	for _, input := range requested {
		tag := normalizeAliasTag(input)
		group, err := r.ResolveAliasGroup(ctx, tag)
		if err != nil {
			return nil, nil, err
		}
		if len(group) == 0 {
			group = []string{tag}
		}
		representatives[tag] = group[0]
		groups[group[0]] = group
		merged = merged || len(group) > 1
	}
	if !merged {
		return st.engine, representatives, nil
	}
	selfVector, err := st.wotStore.LoadSelfVector(ctx)
	if err != nil {
		return nil, nil, err
	}
	peers, err := st.wotStore.LoadPeerMatrix(ctx)
	if err != nil {
		return nil, nil, err
	}
	candidates := map[string]map[string]bool{}
	for _, group := range groups {
		rep := group[0]
		candidates[rep] = map[string]bool{}
		for _, tag := range group {
			for target := range selfVector[tag] {
				candidates[rep][target] = true
			}
		}
	}
	for _, byTag := range peers {
		for tag, byTarget := range byTag {
			if group, err := r.ResolveAliasGroup(ctx, tag); err == nil && len(group) > 0 {
				rep := group[0]
				if _, wanted := groups[rep]; wanted {
					if candidates[rep] == nil {
						candidates[rep] = map[string]bool{}
					}
					for target := range byTarget {
						candidates[rep][target] = true
					}
				}
			}
		}
	}

	engine := wot.NewWoTEngine(wot.DefaultConfig())
	now := time.Now()
	engine.SetNow(func() time.Time { return Now() })
	for rep, targets := range candidates {
		group := groups[rep]
		for target := range targets {
			history, err := st.ratings.MergedQualityHistoryForAuthor(ctx, st.self, target, group)
			if err != nil {
				return nil, nil, err
			}
			evidence := decayedQualityEvidence(history, now)
			for _, member := range group {
				memberHistory, err := st.ratings.MergedQualityHistoryForAuthor(ctx, st.self, target, []string{member})
				if err != nil {
					return nil, nil, err
				}
				// Direct evidence belongs beside pooled compass history, not
				// behind a mutually exclusive switch.
				if len(memberHistory) == 0 {
					if current, ok := st.engine.GetSelfEvidence(member, target); ok {
						evidence = evidence.Add(current)
					}
				}
				if st.isGraphMember(ctx, target) {
					pairs, err := st.ratings.EndorserAlignmentForTag(ctx, target, st.self, member)
					if err != nil {
						return nil, nil, err
					}
					evidence = evidence.Add(alignmentEvidence(pairs, now))
				}
			}
			engine.SetSelf(rep, target, evidence)
		}
	}
	engine.RecalculateScores()

	for tag, bySender := range peers {
		group, err := r.ResolveAliasGroup(ctx, tag)
		if err != nil {
			return nil, nil, err
		}
		rep := group[0]
		if _, wanted := groups[rep]; !wanted {
			continue
		}
		for sender, byTarget := range bySender {
			// The temporary merged engine must retain the owner's overall sender
			// trust, or its own IngestBulk admission gate rejects every share.
			if overall, ok := st.engine.GetSelfEvidence("", sender); ok {
				for _, member := range group {
					engine.SetSelf(member, sender, overall)
				}
			}
			updates := map[string]wot.BulkUpdate{}
			for target := range byTarget {
				history, err := st.ratings.MergedQualityHistoryForAuthor(ctx, sender, target, group)
				if err != nil {
					return nil, nil, err
				}
				evidence := decayedQualityEvidence(history, now)
				for _, member := range group {
					memberHistory, err := st.ratings.MergedQualityHistoryForAuthor(ctx, sender, target, []string{member})
					if err != nil {
						return nil, nil, err
					}
					if len(memberHistory) > 0 {
						continue
					}
					if ev, ok := byTarget[target]; ok {
						evidence = evidence.Add(ev)
					}
				}
				if evidence.Mass() > 0 {
					if updates[rep] == nil {
						updates[rep] = wot.BulkUpdate{}
					}
					updates[rep][target] = evidence
				}
			}
			engine.IngestBulk(sender, updates)
		}
	}
	engine.RecalculateScores()
	return engine, representatives, nil
}
