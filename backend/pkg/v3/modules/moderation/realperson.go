package moderation

// realperson.go is the real-person badge (moderation-standing ticket 07,
// ADR 0055 section 5): ADR 0041's attestation machinery on one new
// annotation value. No new kind, no new mechanism — a claim that a
// pubkey is a real person is a kind:1985 profile label through the same
// carrier flagPerson and the migration ops already run, and the tally
// is derived per viewer at read time from the signatures this viewer
// holds, never from any claimed count.
//
// This file is a profile-surface read and nothing else: nothing in the
// feed, the ordering arithmetic, or any ingest gate may consume
// realPersonStanding's answer (ADR 0055 section 5: never a gate for
// anything). The person-flag acting set (PersonBlockValues) stays
// exactly as it is — an annotation value can never act there by
// construction, the same way every other badge value cannot.

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// ValueRealPerson is the real-person attestation value, in the
// annotation namespace on a p target — the value vocabulary the
// key-compromise alarm ("key-compromised") and the migration pair
// ("migration-from:<hex>", "attests-migration-from:<hex>") spell, a
// bare hyphenated statement with no prefix. Exported because the UI
// renders against the string, identity_state.go's rule: a typo in a
// badge's condition is invisible in a screenshot.
//
// One pubkey per label (labels.Parse's p branch carries exactly one),
// so the attestation needs no compound value — unlike the migration
// pair, whose statement names two pubkeys and had to put one in the
// value. The target p tag names the attested person; the labeler
// pubkey is the attester; that is the whole statement.
const ValueRealPerson = "attests-real-person"

// RealPersonStandingRequest asks what this viewer can honestly say
// about one pubkey's real-person attestations.
type RealPersonStandingRequest struct {
	Pubkey string `json:"pubkey"`
}

// RealPersonStandingResponse is the per-viewer tally. Empty slices
// rather than nulls, the personFlags convention: the ABI reaches Dart
// as JSON and a screen should not have to distinguish "no rows" from
// "field absent".
//
// AttestedCount (the numerator) and TrustedCount (the denominator)
// render together or not at all — ADR 0041's third rule. "9 attested"
// alone is noise a Sybil farm manufactures; "9 of the 12 people you
// trust most" is a decision the reader can make. TrustedAttesters is
// the numerator spelled out: the attesters whose testimony this viewer
// carries, sorted, so a profile can name them rather than only count
// them.
type RealPersonStandingResponse struct {
	Pubkey string `json:"pubkey"`
	// AttestedCount is every distinct signer this viewer holds an
	// attestation from — the denominator, the raw signature count.
	AttestedCount int `json:"attestedCount"`
	// TrustedCount is the subset whose testimony this viewer would
	// carry — the numerator.
	TrustedCount int `json:"trustedCount"`
	// TrustedAttesters is TrustedCount's membership, sorted by pubkey
	// so two reads of the same labels answer identically.
	TrustedAttesters []string `json:"trustedAttesters"`
}

// handleRealPersonStanding derives the tally. Trust comes from a
// freshly rehydrated engine, the same per-read rule handlePersonFlags
// and handleIdentityStatus run: a trust change takes effect on the
// next read, and an attestation from somebody this viewer has stopped
// trusting stops counting without anything having to be re-fetched or
// re-written. The role policy rides the same single load
// (loadFlaggerPolicy): an excluded attester weighs zero, a vouched
// one carries at full standing.
func (m *Moderation) handleRealPersonStanding(ctx context.Context, req RealPersonStandingRequest) (RealPersonStandingResponse, error) {
	pubkey, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return RealPersonStandingResponse{}, err
	}
	if pubkey == m.self {
		return RealPersonStandingResponse{}, fmt.Errorf("moderation: a viewer does not attest to themselves")
	}

	trustEngine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return RealPersonStandingResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	policy := m.loadFlaggerPolicy(ctx)

	rows, err := m.notes.ListPersonLabels(ctx, pubkey)
	if err != nil {
		return RealPersonStandingResponse{}, fmt.Errorf("moderation: list person labels: %w", err)
	}

	out := RealPersonStandingResponse{
		Pubkey:           pubkey,
		TrustedAttesters: []string{},
	}
	seen := map[string]bool{}
	for _, l := range rows {
		if l.Namespace != labels.NamespaceAnnotation || l.Value != ValueRealPerson {
			continue
		}
		signer := l.LabelerPubkey
		if signer == "" || seen[signer] {
			continue
		}
		seen[signer] = true
		// The denominator first: every distinct signer held.
		out.AttestedCount++
		if m.realPersonAttestationCounts(ctx, trustEngine, policy, signer) {
			out.TrustedCount++
			out.TrustedAttesters = append(out.TrustedAttesters, signer)
		}
	}
	sort.Strings(out.TrustedAttesters)
	return out, nil
}

// realPersonAttestationCounts reports whether one attester's signature
// carries weight in this viewer's tally. The weightings are ADR 0041's
// unchanged, applied to the new value:
//
//   - the viewer's own attestation counts, and counts fully — this is
//     their own reading of their own graph, the personFlags rule;
//   - an excluded attester (the role layer, ticket 04) weighs zero;
//   - a vouched attester carries at full standing regardless of engine
//     history (the day-one carve-out: the role grant is the viewer's
//     own published judgment, ticket 04's rule everywhere it rides);
//   - a quarantined attester's attestation counts zero (ADR 0041: the
//     stolen key supplies the loudest endorsement in the room, so its
//     testimony is frozen — here rendered as zero, since an
//     attestation has no prior earned weight to keep);
//   - anyone else carries exactly when the viewer's fused opinion
//     holds belief mass — direct evidence plus two-hop damped
//     propagation, the same carriesBelief rule every trusted/untrusted
//     split in this module runs, never a separate propagation scheme.
func (m *Moderation) realPersonAttestationCounts(ctx context.Context, engine *wot.WoTEngine, policy flaggerPolicy, attester string) bool {
	if attester == m.self {
		return true
	}
	if policy.Excluded.excluded(attester, "") {
		return false
	}
	if policy.Vouched[attester] {
		return true
	}
	quarantined, err := m.Quarantined(ctx, attester)
	if err != nil {
		return false
	}
	if quarantined {
		return false
	}
	return carriesBelief(engine, attester)
}

// attestsRealPerson is the single write op: sign an attestation that
// target is a real person. Attesting is deliberately cheap — no proof,
// no challenge (handleAttestMigration's reasoning verbatim): its weight
// is entirely the attester's, decided by every reader's own trust.
//
// The attestation is a permanent public linkability statement — anyone
// who ever sees it learns the attester vouched for this identity as a
// real person — and ADR 0006's carry-don't-transcode propagates it
// unchanged; the UI's confirm dialog is what says so, this op only
// signs.
type AttestRealPersonRequest struct {
	Pubkey string `json:"pubkey"`
	Reason string `json:"reason"`
}

// AttestRealPersonResponse echoes the stored label and the wire
// outcome, the migration ops' shape.
type AttestRealPersonResponse struct {
	Label     repository.PersonLabel `json:"label"`
	Published bool                   `json:"published"`
}

func (m *Moderation) handleAttestRealPerson(ctx context.Context, req AttestRealPersonRequest) (AttestRealPersonResponse, error) {
	pubkey, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return AttestRealPersonResponse{}, err
	}
	if pubkey == m.self {
		return AttestRealPersonResponse{}, fmt.Errorf("moderation: a viewer does not attest to themselves")
	}
	resp, err := m.publishPersonLabel(ctx, pubkey, ValueRealPerson, req.Reason, "real-person attestation published")
	if err != nil {
		return AttestRealPersonResponse{}, err
	}
	return AttestRealPersonResponse{Label: resp.Label, Published: resp.Published}, nil
}
