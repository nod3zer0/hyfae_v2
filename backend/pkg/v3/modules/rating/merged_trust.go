package rating

import (
	"context"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// mergedTrustRead builds the read-only engine for requested alias groups.
// Direct and peer-derived evidence remain in their normal places; raw
// rating rows are pooled by DISTINCT post id before decayedQualityEvidence
// runs, so a post carrying two member tags contributes once. For each
// accepted member tag, an owner-trusted sender keeps its overall sender
// evidence available for admission and scoring. Aliasing does not create
// unknown senders.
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
	peerCells, err := st.wotStore.LoadPeerCells(ctx)
	if err != nil {
		return nil, nil, err
	}
	// tag → target candidate view of the stored cells, for the scan below.
	byTag := map[string]map[string]bool{}
	for _, cell := range peerCells {
		if byTag[cell.Tag] == nil {
			byTag[cell.Tag] = map[string]bool{}
		}
		byTag[cell.Tag][cell.Target] = true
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
	// Group the stored cells by sender, then per sender: the temporary
	// merged engine must retain the owner's overall sender trust, or its
	// own MergePeerCells admission gate rejects every share.
	bySender := map[string][]wot.PeerCell{}
	for _, cell := range peerCells {
		bySender[cell.Sender] = append(bySender[cell.Sender], cell)
	}
	for sender, cells := range bySender {
		// The temporary merged engine must retain the owner's overall sender
		// trust, or its own MergePeerCells admission gate rejects every share.
		if overall, ok := st.engine.GetSelfEvidence("", sender); ok {
			for _, cell := range cells {
				group, err := r.ResolveAliasGroup(ctx, cell.Tag)
				if err != nil {
					return nil, nil, err
				}
				for _, member := range group {
					engine.SetSelf(member, sender, overall)
				}
			}
		}
		// Group the sender's stored cells by alias representative, fusing
		// the group's pooled rating history with the stored cell's
		// evidence — decayed to the merge instant from the sender's stamp
		// first (the wire carries raw aggregates now), so the result
		// stamps at now and the temp engine's lazy decay is a no-op,
		// never a second decay of the same testimony.
		byRep := map[string]map[string]wot.PeerCell{}
		for _, cell := range cells {
			group, err := r.ResolveAliasGroup(ctx, cell.Tag)
			if err != nil {
				return nil, nil, err
			}
			rep := group[0]
			if _, wanted := groups[rep]; !wanted {
				continue
			}
			history, err := st.ratings.MergedQualityHistoryForAuthor(ctx, sender, cell.Target, group)
			if err != nil {
				return nil, nil, err
			}
			evidence := decayedQualityEvidence(history, now)
			for _, member := range group {
				memberHistory, err := st.ratings.MergedQualityHistoryForAuthor(ctx, sender, cell.Target, []string{member})
				if err != nil {
					return nil, nil, err
				}
				if len(memberHistory) > 0 {
					continue
				}
				evidence = evidence.Add(wot.Decayed(cell.Ev, cell.Stamp, now))
			}
			if evidence.Mass() <= 0 {
				continue
			}
			if byRep[rep] == nil {
				byRep[rep] = map[string]wot.PeerCell{}
			}
			byRep[rep][cell.Target] = wot.PeerCell{
				Sender:   sender,
				Tag:      rep,
				Target:   cell.Target,
				Ev:       evidence,
				Stamp:    now,
				LastSeen: now,
			}
		}
		for _, cellsByTarget := range byRep {
			cells := make([]wot.PeerCell, 0, len(cellsByTarget))
			for _, cell := range cellsByTarget {
				cells = append(cells, cell)
			}
			engine.MergePeerCells(cells)
		}
	}
	engine.RecalculateScores()
	return engine, representatives, nil
}
