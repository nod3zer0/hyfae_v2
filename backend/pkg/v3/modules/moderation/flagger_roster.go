package moderation

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// The flagger management reads (moderation-ux ticket 06): the roster
// of every flagger this node holds labels from, and one flagger's
// cross-target detail. Both are viewer-relative — trust, acting state,
// vote record and exclusion state are this node's own derivation, the
// same rule every label read follows (WoT is a local read-side
// computation, never a database aggregate).

// FlaggerLabelCounts is one label kind's held/trusted split for one
// flagger. Trusted is the read-side split's trusted count — the flags
// that currently pass this viewer's trust line, i.e. the ones that can
// act (person labels badge, media labels blur at render, post labels
// feed tallies).
type FlaggerLabelCounts struct {
	Held    int `json:"held"`
	Trusted int `json:"trusted"`
}

// FlaggerRosterItem is one flagger's standing as this viewer derives
// it. OverallTrust is the general WoT axis; FlagTrust is the accrued
// flagging-judgment axis (the "flag" axis the votes move — the number
// that actually speaks to their flagging record). ExcludedTags is the
// gate's scope set for this flagger, everywhere (”) first; empty means
// the switch is on everywhere.
type FlaggerRosterItem struct {
	LabelerPubkey string             `json:"labelerPubkey"`
	OverallTrust  float64            `json:"overallTrust"`
	FlagTrust     float64            `json:"flagTrust"`
	PostFlags     FlaggerLabelCounts `json:"postFlags"`
	PersonFlags   FlaggerLabelCounts `json:"personFlags"`
	MediaFlags    FlaggerLabelCounts `json:"mediaFlags"`
	// ActingPostFlags is the honest influence count: post flags this
	// viewer's own tally currently applies with this flagger's
	// contribution among the evidence. Person and media "acting" is
	// their Trusted count (a badge or a blur, not a tally).
	ActingPostFlags int      `json:"actingPostFlags"`
	ExcludedTags    []string `json:"excludedTags"`
}

// FlaggerRosterResponse lists every held flagger, ordered by impact —
// acting post flags first, then trusted-side presence, then flagging
// standing. ActingIncomplete is true when the acting pass hit the
// distinct-post cap: the flaggers tallied before the cap carry exact
// acting counts, the ones after ride their trusted counts alone
// (recorded, never silently rounded).
type FlaggerRosterResponse struct {
	Items            []FlaggerRosterItem `json:"items"`
	ActingIncomplete bool                `json:"actingIncomplete"`
}

// rosterActingPostCap bounds the acting pass: each distinct flagged
// post costs one tally read (labels + author + primary tag + the
// engine lookups the tally shares), and a node that held pathological
// label counts must not turn the roster into the fame6 sweep. Past the
// cap the remaining flaggers' acting counts stay 0 and the response
// says so.
const rosterActingPostCap = 1000

// rosterPersonLabelCap bounds the person-label half of the roster the
// same way ListAllPersonLabels bounds the inbox.
const rosterPersonLabelCap = 10000

// FlaggerRosterRequest asks for the whole roster.
type FlaggerRosterRequest struct{}

// handleFlaggerRoster groups every held label across the three label
// stores by labeler and derives each flagger's viewer-relative
// standing: trust pair, held/trusted counts, acting post flags, gate
// scopes. Self is never a roster row — the viewer's own labels are
// trusted outright before any gate runs (the split's own rule), so
// there is no switch to manage and a row would lie about having one.
func (m *Moderation) handleFlaggerRoster(ctx context.Context, _ FlaggerRosterRequest) (FlaggerRosterResponse, error) {
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return FlaggerRosterResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	excl := m.loadFlaggerPolicy(ctx).Excluded
	// One follow graph and one pair memo per roster pass (the sweep's
	// performance H4/H5): the same hoist FeedEffectsBatch uses.
	graph := m.followGraph(ctx)
	pairMemo := map[[2]string][2]int{}

	postRows, err := m.notes.ListAllPostLabels(ctx)
	if err != nil {
		return FlaggerRosterResponse{}, fmt.Errorf("moderation: list post labels: %w", err)
	}
	personRows, err := m.notes.ListAllPersonLabels(ctx, rosterPersonLabelCap)
	if err != nil {
		return FlaggerRosterResponse{}, fmt.Errorf("moderation: list person labels: %w", err)
	}
	mediaRows, err := m.notes.ListAllMediaLabels(ctx)
	if err != nil {
		return FlaggerRosterResponse{}, fmt.Errorf("moderation: list media labels: %w", err)
	}

	items := map[string]*FlaggerRosterItem{}
	item := func(labeler string) *FlaggerRosterItem {
		if labeler == m.self {
			return nil
		}
		row := items[labeler]
		if row == nil {
			row = &FlaggerRosterItem{LabelerPubkey: labeler}
			items[labeler] = row
		}
		return row
	}

	// Person and media halves first — their acting state is the trusted
	// split, one engine pass, no per-target tallies.
	for _, l := range personRows {
		row := item(l.LabelerPubkey)
		if row == nil {
			continue
		}
		row.PersonFlags.Held++
		if l.LabelerPubkey == m.self || (!excl.excluded(l.LabelerPubkey, "") && carriesBelief(engine, l.LabelerPubkey)) {
			row.PersonFlags.Trusted++
		}
	}
	for _, l := range mediaRows {
		row := item(l.LabelerPubkey)
		if row == nil {
			continue
		}
		row.MediaFlags.Held++
		if l.LabelerPubkey == m.self || (!excl.excluded(l.LabelerPubkey, "") && carriesBelief(engine, l.LabelerPubkey)) {
			row.MediaFlags.Trusted++
		}
	}

	// The post half: one tally per distinct flagged post (the batch
	// seam's rule — one rehydration up here, one exclusion set up
	// here), each labeler's contribution read out of the shared pass.
	byPost := map[string][]repository.PostLabel{}
	for _, l := range postRows {
		byPost[l.PostID] = append(byPost[l.PostID], l)
	}
	postIDs := make([]string, 0, len(byPost))
	for id := range byPost {
		postIDs = append(postIDs, id)
	}
	sort.Strings(postIDs)
	out := FlaggerRosterResponse{}
	tallied := 0
	for idx, id := range postIDs {
		if tallied >= rosterActingPostCap {
			// Past the cap the acting question goes unanswered, but the
			// held counts must not silently shrink: the remaining
			// posts' labels still count, held-only.
			out.ActingIncomplete = true
			for _, rest := range postIDs[idx:] {
				for _, l := range byPost[rest] {
					if row := item(l.LabelerPubkey); row != nil {
						row.PostFlags.Held++
					}
				}
			}
			break
		}
		tallied++
		tallies, trusted, untrusted, err := m.tallyLabelsWith(ctx, excl, engine, graph, pairMemo, id)
		if err != nil {
			// One unreadable post costs one post's acting state, not
			// the roster: hold its labels' held counts from the raw
			// rows and say the pass was partial.
			out.ActingIncomplete = true
			for _, l := range byPost[id] {
				if row := item(l.LabelerPubkey); row != nil {
					row.PostFlags.Held++
				}
			}
			continue
		}
		for _, tl := range trusted {
			row := item(tl.LabelerPubkey)
			if row == nil {
				continue
			}
			row.PostFlags.Held++
			row.PostFlags.Trusted++
			if appliesTally(tallies[[2]string{tl.Namespace, tl.Value}]) && tl.Weight > 0 {
				row.ActingPostFlags++
			}
		}
		for _, tl := range untrusted {
			row := item(tl.LabelerPubkey)
			if row == nil {
				continue
			}
			row.PostFlags.Held++
		}
	}

	// Trust pair and gate scopes for every row, then the impact order.
	ordered := make([]FlaggerRosterItem, 0, len(items))
	for labeler, row := range items {
		row.OverallTrust, _ = engine.GetScore("", labeler)
		row.FlagTrust, _ = engine.GetScore(trustTag, labeler)
		row.ExcludedTags = excludedFlaggerTags(excl, labeler)
		ordered = append(ordered, *row)
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := &ordered[i], &ordered[j]
		if a.ActingPostFlags != b.ActingPostFlags {
			return a.ActingPostFlags > b.ActingPostFlags
		}
		at := a.PostFlags.Trusted + a.PersonFlags.Trusted + a.MediaFlags.Trusted
		bt := b.PostFlags.Trusted + b.PersonFlags.Trusted + b.MediaFlags.Trusted
		if at != bt {
			return at > bt
		}
		if a.FlagTrust != b.FlagTrust {
			return a.FlagTrust > b.FlagTrust
		}
		return a.LabelerPubkey < b.LabelerPubkey
	})
	out.Items = ordered
	return out, nil
}

// excludedFlaggerTags extracts one labeler's scopes from a loaded set,
// wire-ordered (” first) — the read-side half of the exclusion shape.
func excludedFlaggerTags(fe flaggerExclusions, labeler string) []string {
	scopes := fe[labeler]
	if scopes == nil {
		return []string{}
	}
	tags := make([]string, 0, len(scopes))
	for tag := range scopes {
		tags = append(tags, tag)
	}
	sortTagsEverywhereFirst(tags)
	return tags
}

// FlaggerDetailRequest asks one flagger's full cross-target flag list.
type FlaggerDetailRequest struct {
	Labeler string `json:"labeler"`
}

// FlaggerDetailFlag is one held flag by the flagger, with what it did
// to this viewer. Effect is the acting tier's kind (hide / blur /
// detach / badge — the FeedEffects vocabulary) when the flag currently
// acts, "excluded" when the gate switches this flagger off for this
// flag's scope, and "" when the flag is inert (untrusted, or a trusted
// flag whose tally has not tipped). Weight is the contribution the
// read computed this time — zero whenever the gate is closed.
type FlaggerDetailFlag struct {
	Kind       string  `json:"kind"`
	TargetID   string  `json:"targetId"`
	Namespace  string  `json:"namespace"`
	Value      string  `json:"value"`
	Reason     string  `json:"reason"`
	CreatedAt  int64   `json:"createdAt"`
	ViewerVote *bool   `json:"viewerVote,omitempty"`
	Acting     bool    `json:"acting"`
	Effect     string  `json:"effect"`
	Weight     float64 `json:"weight"`
}

// FlaggerDetailResponse is one relationship's complete view: the
// flagger's trust pair and gate scopes, then every held flag across
// post, person and media targets, newest first.
type FlaggerDetailResponse struct {
	LabelerPubkey string              `json:"labelerPubkey"`
	OverallTrust  float64             `json:"overallTrust"`
	FlagTrust     float64             `json:"flagTrust"`
	ExcludedTags  []string            `json:"excludedTags"`
	Flags         []FlaggerDetailFlag `json:"flags"`
	// AxisTrust is the flagger's reserved flag-axis cells (the 6b
	// scorer readout): the overall `flag` axis, every flag:<value>
	// value axis, and every flag:tag/<tag> domain axis where this
	// flagger testified, each with its viewer-resolved score. A new
	// domain the flagger has never testified in is absent here —
	// absence is the zero the transfer probe reads.
	AxisTrust []FlaggerAxis `json:"axisTrust,omitempty"`
	// ActingIncomplete mirrors the roster's cap flag for a flagger
	// whose post flags outrun one read's budget.
	ActingIncomplete bool `json:"actingIncomplete"`
}

// FlaggerAxis is one reserved flag-axis cell: the axis string and the
// viewer's resolved trust score for the flagger on it.
type FlaggerAxis struct {
	Axis  string  `json:"axis"`
	Trust float64 `json:"trust"`
}

// handleFlaggerDetail answers "which posts did they flag and how did
// it affect us": every held label by one flagger, each annotated with
// its viewer-relative acting state and the viewer's own vote. Post
// flags pay one tally each (their acting state is a tally question);
// person and media flags answer from the trusted split.
func (m *Moderation) handleFlaggerDetail(ctx context.Context, req FlaggerDetailRequest) (FlaggerDetailResponse, error) {
	labeler, err := normalizeMuteKey(req.Labeler)
	if err != nil {
		return FlaggerDetailResponse{}, fmt.Errorf("moderation: %w", err)
	}
	if labeler == m.self {
		return FlaggerDetailResponse{}, fmt.Errorf("moderation: your own flags are not a management surface")
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return FlaggerDetailResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	excl := m.loadFlaggerPolicy(ctx).Excluded
	// One follow graph and one pair memo per roster pass (the sweep's
	// performance H4/H5): the same hoist FeedEffectsBatch uses.
	graph := m.followGraph(ctx)
	pairMemo := map[[2]string][2]int{}

	out := FlaggerDetailResponse{
		LabelerPubkey: labeler,
		ExcludedTags:  excludedFlaggerTags(excl, labeler),
		Flags:         []FlaggerDetailFlag{},
	}
	out.OverallTrust, _ = engine.GetScore("", labeler)
	out.FlagTrust, _ = engine.GetScore(trustTag, labeler)
	// The reserved flag axes this flagger testified in (PeerTagsFor
	// lists exactly the tags whose peer rows name them). Axis strings
	// never collide with content tags: the colon prefixes are
	// reserved by the moderation domain (valueTrustFmt, tagAxisFmt).
	for _, tag := range engine.PeerTagsFor(labeler) {
		axis := ""
		switch {
		case tag == trustTag:
			axis = tag
		case strings.HasPrefix(tag, "flag:"):
			axis = tag
		default:
			continue
		}
		score, _ := engine.GetScore(tag, labeler)
		out.AxisTrust = append(out.AxisTrust, FlaggerAxis{Axis: axis, Trust: score})
	}

	// The viewer's own vote record, one query per target kind instead
	// of one per flag. Rows read oldest-first; latest verdict wins.
	postVotes := map[[3]string]*bool{}
	{
		votes, err := m.notes.ListOwnFlagVotesByLabeler(ctx, m.self, labeler)
		if err != nil {
			return FlaggerDetailResponse{}, fmt.Errorf("moderation: list own flag votes: %w", err)
		}
		for _, v := range votes {
			agree := v.Agree
			postVotes[[3]string{v.PostID, v.Namespace, v.Value}] = &agree
		}
	}
	personVotes := map[string]*bool{}
	{
		votes, err := m.notes.ListOwnPersonFlagVotesByLabeler(ctx, m.self, labeler)
		if err != nil {
			return FlaggerDetailResponse{}, fmt.Errorf("moderation: list own person-flag votes: %w", err)
		}
		for _, v := range votes {
			agree := v.Agree
			personVotes[v.LabelEventID] = &agree
		}
	}

	// Post flags: group by post, one shared tally per post.
	postRows, err := m.notes.ListPostLabelsByLabeler(ctx, labeler)
	if err != nil {
		return FlaggerDetailResponse{}, fmt.Errorf("moderation: list post labels by labeler: %w", err)
	}
	byPost := map[string][]repository.PostLabel{}
	for _, l := range postRows {
		byPost[l.PostID] = append(byPost[l.PostID], l)
	}
	postIDs := make([]string, 0, len(byPost))
	for id := range byPost {
		postIDs = append(postIDs, id)
	}
	sort.Strings(postIDs)
	tallied := 0
	for idx, id := range postIDs {
		if tallied >= rosterActingPostCap {
			// Past the cap the acting question goes unanswered, but the
			// flags must not silently vanish: the remaining posts'
			// labels still list, acting-unknown.
			out.ActingIncomplete = true
			for _, rest := range postIDs[idx:] {
				for _, l := range byPost[rest] {
					voteKey := [3]string{l.PostID, l.Namespace, l.Value}
					out.Flags = append(out.Flags, FlaggerDetailFlag{
						Kind: "post", TargetID: l.PostID,
						Namespace: l.Namespace, Value: l.Value, Reason: l.Reason,
						CreatedAt: l.CreatedAt, ViewerVote: postVotes[voteKey],
					})
				}
			}
			break
		}
		tallied++
		tallies, trusted, untrusted, err := m.tallyLabelsWith(ctx, excl, engine, graph, pairMemo, id)
		if err != nil {
			out.ActingIncomplete = true
			for _, l := range byPost[id] {
				key := [3]string{l.PostID, l.Namespace, l.Value}
				out.Flags = append(out.Flags, FlaggerDetailFlag{
					Kind: "post", TargetID: l.PostID,
					Namespace: l.Namespace, Value: l.Value, Reason: l.Reason,
					CreatedAt: l.CreatedAt, ViewerVote: postVotes[key],
				})
			}
			continue
		}
		for _, tl := range trusted {
			if tl.LabelerPubkey != labeler {
				continue
			}
			voteKey := [3]string{tl.PostID, tl.Namespace, tl.Value}
			acting := appliesTally(tallies[[2]string{tl.Namespace, tl.Value}]) && tl.Weight > 0
			out.Flags = append(out.Flags, detailFlag("post", tl.PostID, tl.Namespace, tl.Value, tl.Reason, tl.CreatedAt,
				postVotes[voteKey], acting, excl.excluded(labeler, ""), tl.Weight))
		}
		for _, tl := range untrusted {
			if tl.LabelerPubkey != labeler {
				continue
			}
			voteKey := [3]string{tl.PostID, tl.Namespace, tl.Value}
			out.Flags = append(out.Flags, detailFlag("post", tl.PostID, tl.Namespace, tl.Value, tl.Reason, tl.CreatedAt,
				postVotes[voteKey], false, excl.excluded(labeler, ""), tl.Weight))
		}
	}

	// Person flags: the acting state is the trusted split (a profile
	// badge, never a tally).
	personRows, err := m.notes.ListPersonLabelsByLabeler(ctx, labeler)
	if err != nil {
		return FlaggerDetailResponse{}, fmt.Errorf("moderation: list person labels by labeler: %w", err)
	}
	for _, l := range personRows {
		trustedSide := l.LabelerPubkey == m.self || (!excl.excluded(l.LabelerPubkey, "") && carriesBelief(engine, l.LabelerPubkey))
		out.Flags = append(out.Flags, detailFlag("person", l.SubjectPubkey, l.Namespace, l.Value, l.Reason, l.CreatedAt,
			personVotes[l.EventID], trustedSide, excl.excluded(l.LabelerPubkey, ""), 0))
	}

	// Media flags: trusted side drives the per-attachment render effect.
	mediaRows, err := m.notes.ListMediaLabelsByLabeler(ctx, labeler)
	if err != nil {
		return FlaggerDetailResponse{}, fmt.Errorf("moderation: list media labels by labeler: %w", err)
	}
	for _, l := range mediaRows {
		trustedSide := l.LabelerPubkey == m.self || (!excl.excluded(l.LabelerPubkey, "") && carriesBelief(engine, l.LabelerPubkey))
		out.Flags = append(out.Flags, detailFlag("media", l.SHA256, l.Namespace, l.Value, l.Reason, l.CreatedAt,
			nil, trustedSide, excl.excluded(l.LabelerPubkey, ""), 0))
	}

	sort.SliceStable(out.Flags, func(i, j int) bool {
		return out.Flags[i].CreatedAt > out.Flags[j].CreatedAt
	})
	return out, nil
}

// detailFlag fills the shared row shape, including the effect
// annotation's three states: the gate first (excluded rows are inert
// and say so), then the acting tier's kind, then the inert rest.
func detailFlag(kind, targetID, namespace, value, reason string, createdAt int64, viewerVote *bool, trustedSide, excluded bool, weight float64) FlaggerDetailFlag {
	flag := FlaggerDetailFlag{
		Kind:       kind,
		TargetID:   targetID,
		Namespace:  namespace,
		Value:      value,
		Reason:     reason,
		CreatedAt:  createdAt,
		ViewerVote: viewerVote,
		Weight:     weight,
	}
	switch {
	case excluded:
		flag.Effect = "excluded"
	case trustedSide:
		flag.Acting = true
		flag.Effect = effectFor(value)
	}
	return flag
}
