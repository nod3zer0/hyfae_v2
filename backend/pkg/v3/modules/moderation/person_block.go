package moderation

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// person_block.go is the acting half of person flags (the owner's
// "flag that blocks users for people who agree with the flag"):
// network-resilience ticket 05's finding was that a pile-on is many
// individually mild actions against one person with no aggregate
// state — this is the answer's smallest useful piece, built the way
// the pile-on itself works: a person's behavior accumulates in the
// person-label layer, and once trusted judgment about it reaches the
// applied tier, the flagged person's content leaves THIS viewer's
// feed. It is trust-weighted per-viewer defense, never a global ban —
// the same boundary the post flags keep (ADR 0022: nothing deletes,
// no removal applies network-wide).

// PersonBlockValues is the extensible acting set for person flags: a
// person label carrying one of these values, tallied to the applied
// tier, hides the flagged person's content from the trusting viewer.
// harassment is the pile-on verdict the owner named; spam and bot are
// the coordinated-ring shapes (a bot ring acquires trust, then floods
// — its members' person labels accumulate the same way); impersonation
// covers the catfish/squatting shape. Values outside the set stay
// badges, exactly like unknown post-label values.
var PersonBlockValues = map[string]bool{
	"harassment":    true,
	"spam":          true,
	"bot":           true,
	"impersonation": true,
}

// FeedAuthorsFlagBlocked is the person-flag leg of the author seam
// FeedAuthorsHidden drives (ADR 0030's author half): which of the
// page's authors this viewer's feed drops because their behavior
// accumulated an applied-tier person flag. Same batch shape and the
// same reasoning as the compromise alarm leg: one read per distinct
// author per pass, kill-switch honored, never the viewer themselves,
// errors fail open (an unreadable predicate must not empty a feed).
//
// "For people who agree with the flag" is exactly what the tally
// implements: the viewer's own trust decides whether the flaggers'
// judgment counts. A strongly trusted flagger's person flag blocks
// the person on its own (the labelApplyP anchor — the same lone-flag
// fusion the post tier documents); strangers' flags contribute
// nothing; disagreeing with the flag lowers the flagger's standing
// and the block dissolves on the next read.
func (m *Moderation) FeedAuthorsFlagBlocked(ctx context.Context, pubkeys []string) map[string]bool {
	hidden := map[string]bool{}
	if !m.effectsEnabled(ctx) || m.notes == nil || m.wotStore == nil || len(pubkeys) == 0 {
		return hidden
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		m.log.Warn("moderation: could not rehydrate trust for person flags, showing flagged authors", "err", err)
		return hidden
	}
	graph := m.followGraph(ctx)
	for _, pk := range pubkeys {
		if pk == "" || pk == m.self || hidden[pk] {
			continue
		}
		labels, err := m.notes.ListPersonLabels(ctx, pk)
		if err != nil {
			m.log.Warn("moderation: person labels unreadable, author stays visible", "err", err, "pubkey", pk)
			continue
		}
		if personTallyApplies(engine, graph, labels, m.self) {
			hidden[pk] = true
		}
	}
	return hidden
}

// personTallyApplies fuses one person's acting-value labels into the
// per-viewer verdict: any acting value reaching the applied tier
// blocks. One tally row per value (the post tally's shape, keyed by
// value alone — a person label has no namespace split worth acting on:
// ugc is the warning namespace and the acting set lives inside it by
// convention; annotation/appreciation values are never in the acting
// set, so a foreign client's colliding value cannot act here).
func personTallyApplies(engine *wot.WoTEngine, graph map[string]int, labels []repository.PersonLabel, self string) bool {
	tallies := map[string]wot.Evidence{}
	for _, l := range labels {
		if !PersonBlockValues[l.Value] {
			continue
		}
		tallies[l.Value] = tallies[l.Value].Add(personContribution(engine, graph, l, self))
	}
	for _, evidence := range tallies {
		if evidence.P() >= labelApplyP {
			return true
		}
	}
	return false
}

// personContribution is one labeler's evidence toward one person
// flag, labelContribution's person sibling minus the legs that do not
// exist for persons: no post-author full-assertion leg (a person
// labeling THEMSELVES harassment is not trusted testimony about
// themselves — only the viewer's own label asserts outright), and no
// domain leg (a person flag has no topical domain). The general
// position (overall or accrued flagging-trust, the more assertive),
// the value-specific shrink at 0.7, the benefit-of-the-doubt floor for
// unscored in-graph flaggers, and strangers contributing nothing all
// carry over verbatim — the same discount the post tally applies, so
// flagging trust accrues against both surfaces with one currency.
func personContribution(engine *wot.WoTEngine, graph map[string]int, l repository.PersonLabel, self string) wot.Evidence {
	if l.LabelerPubkey == self {
		return wot.Evidence{R: flagEvidenceMass}
	}
	bT, dT, uT, found := fusedOpinion(engine, "", l.LabelerPubkey)
	if fb, fd, fu, fFound := fusedOpinion(engine, trustTag, l.LabelerPubkey); fFound && (!found || fb+wot.BaseRate*fu > bT+wot.BaseRate*uT) {
		bT, dT, uT, found = fb, fd, fu, true
	}
	if vb, vd, vu, vFound := fusedOpinion(engine, personValueAxis(l.Value), l.LabelerPubkey); vFound {
		if found {
			bT, dT, uT = 0.3*bT+0.7*vb, 0.3*dT+0.7*vd, 0.3*uT+0.7*vu
		} else {
			bT, dT, uT, found = vb, vd, vu, true
		}
	}
	if !found {
		if dist, in := graph[l.LabelerPubkey]; in && dist > 0 {
			return wot.Evidence{R: benefitOfDoubtMass / float64(dist)}
		}
		return wot.Evidence{}
	}
	return wot.DiscountOpinion(bT, dT, uT, wot.Evidence{R: flagEvidenceMass})
}

// personValueAxis is the value-specific trust axis a person flag's
// agree/disagree votes accrue to — the post tally's valueTrustFmt
// (flag:<value>), unchanged: the axis prices "do I trust this
// flagger's judgment about harassment", which is the same question
// whether the flagged thing was a post or a person.
func personValueAxis(value string) string {
	return "flag:" + value
}
