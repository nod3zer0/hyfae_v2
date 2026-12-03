package moderation_test

// realperson_test.go pins the real-person badge's weightings
// (moderation-standing ticket 07, ADR 0055 section 5): ADR 0041's
// attestation machinery on the attests-real-person annotation value.
// The tallies are derived per viewer from the signatures this viewer
// holds — never from any claimed count — and the role layer scales
// them: an excluded attester weighs zero, a vouched one carries at
// full standing with no engine history at all. Sybil self-attestations
// move nothing; a quarantined attester moves nothing.

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// attestRealPerson has u attest that target is a real person.
func attestRealPerson(t *testing.T, u *user, target string) {
	t.Helper()
	var resp moderation.AttestRealPersonResponse
	u.handle(t, "moderation", "attestRealPerson",
		moderation.AttestRealPersonRequest{Pubkey: target, Reason: "I know them"}, &resp)
	if !resp.Published {
		t.Fatalf("attestRealPerson = %+v, want published on a working network", resp)
	}
}

// standing reads the viewer's tally for target.
func standing(t *testing.T, u *user, target string) moderation.RealPersonStandingResponse {
	t.Helper()
	var resp moderation.RealPersonStandingResponse
	u.handle(t, "moderation", "realPersonStanding",
		moderation.RealPersonStandingRequest{Pubkey: target}, &resp)
	return resp
}

// TestRealPersonBadge_SybilSelfAttestationsMoveNothing is ticket 07's
// acceptance line: attestations manufactured from unevidenced keys
// accumulate in the denominator the viewer holds but move the numerator
// not at all — the arithmetic is per-signer trust, never a count. A
// Sybil farm that signs a thousand attestations is exactly as loud as
// the zero keys its members carry.
func TestRealPersonBadge_SybilSelfAttestationsMoveNothing(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	dave := newUser(t, net, false, true)  // the viewer
	bob := newUser(t, net, false, true)   // the attested target
	sybils := make([]*user, 0, 8)
	for range 8 {
		sybils = append(sybils, newUser(t, net, false, true))
	}
	for _, s := range sybils {
		attestRealPerson(t, s, bob.pubkey())
	}

	resp := standing(t, dave, bob.pubkey())
	// The denominator is honest: dave holds every signature.
	if resp.AttestedCount != len(sybils) {
		t.Fatalf("attestedCount = %d, want %d — the denominator is the signatures dave holds", resp.AttestedCount, len(sybils))
	}
	// The numerator is zero: no unevidenced key carries belief for dave.
	if resp.TrustedCount != 0 || len(resp.TrustedAttesters) != 0 {
		t.Fatalf("trusted tally = %d/%v, want zero — unevidenced attestations move nothing", resp.TrustedCount, resp.TrustedAttesters)
	}
}

// TestRealPersonBadge_VouchedFriendAttestsDayOne is the day-one
// acceptance line: a vouched attester with NO engine history carries at
// full standing — the role grant is the viewer's own published
// judgment (ticket 04), and it needs no accrued evidence to speak.
func TestRealPersonBadge_VouchedFriendAttestsDayOne(t *testing.T) {
	net := enginetest.NewRecordingNet()
	dave := newUser(t, net, false, true) // the viewer
	bob := newUser(t, net, false, true)  // the attested target
	carol := newUser(t, net, false, true) // the vouched friend

	// carol has never rated anything, been rated, or gossiped: no
	// engine history anywhere. The vouch alone grants her voice.
	var resp moderation.VouchesResponse
	dave.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{carol.pubkey()}}, &resp)
	attestRealPerson(t, carol, bob.pubkey())

	got := standing(t, dave, bob.pubkey())
	if got.AttestedCount != 1 || got.TrustedCount != 1 {
		t.Fatalf("tally = %+v, want 1/1 — a vouched attester counts day one", got)
	}
	if len(got.TrustedAttesters) != 1 || got.TrustedAttesters[0] != carol.pubkey() {
		t.Fatalf("trustedAttesters = %v, want carol", got.TrustedAttesters)
	}
}

// TestRealPersonBadge_ExcludedAttesterWeighsZero is the role layer's
// half: an excluded attester's signature lands in the denominator this
// viewer holds and nowhere else — zero weight, the same everywhere
// scope the person-flag gate runs. Flipping the exclusion back restores
// the weight: the exclusion is a read-time policy, never a deletion.
func TestRealPersonBadge_ExcludedAttesterWeighsZero(t *testing.T) {
	net := enginetest.NewRecordingNet()
	dave := newUser(t, net, false, true)  // the viewer
	bob := newUser(t, net, false, true)   // the attested target
	carol := newUser(t, net, false, true) // the attester dave distrusts as a flagger

	// carol carries real engine trust, so the exclusion — not the WoT —
	// is what must zero her.
	dave.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	attestRealPerson(t, carol, bob.pubkey())

	got := standing(t, dave, bob.pubkey())
	if got.TrustedCount != 1 {
		t.Fatalf("trustedCount = %d, want 1 before the exclusion: %+v", got.TrustedCount, got)
	}

	var policy moderation.SetFlaggerPolicyResponse
	dave.handle(t, "moderation", "flaggerPolicy.set", moderation.SetFlaggerPolicyRequest{Excluded: []string{carol.pubkey()}}, &policy)

	got = standing(t, dave, bob.pubkey())
	if got.AttestedCount != 1 {
		t.Fatalf("attestedCount = %d, want 1 — the signature is still held", got.AttestedCount)
	}
	if got.TrustedCount != 0 || len(got.TrustedAttesters) != 0 {
		t.Fatalf("tally after exclusion = %+v, want the attester zeroed", got)
	}

	dave.handle(t, "moderation", "flaggerPolicy.set", moderation.SetFlaggerPolicyRequest{Excluded: []string{}}, &policy)
	got = standing(t, dave, bob.pubkey())
	if got.TrustedCount != 1 {
		t.Fatalf("trustedCount after clearing = %d, want 1 — the exclusion is policy, not deletion", got.TrustedCount)
	}
}

// TestRealPersonBadge_TrustedFriendCarries is the WoT half: an attester
// the viewer trusts directly — no role anywhere — carries through the
// same carriesBelief rule every other trusted/untrusted split runs,
// and a quarantined attester's attestation counts zero (ADR 0041's
// freeze, inherited unchanged onto the new value).
func TestRealPersonBadge_TrustedFriendCarries(t *testing.T) {
	net := enginetest.NewRecordingNet()
	dave := newUser(t, net, false, true)  // the viewer
	bob := newUser(t, net, false, true)   // the attested target
	carol := newUser(t, net, false, true) // the trusted friend
	frank := newUser(t, net, false, true) // the quarantined attester

	dave.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	attestRealPerson(t, carol, bob.pubkey())
	attestRealPerson(t, frank, bob.pubkey())
	frank.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})

	got := standing(t, dave, bob.pubkey())
	// Both signatures are held; only carol's carries — frank's own
	// alarm froze his testimony.
	if got.AttestedCount != 2 || got.TrustedCount != 1 {
		t.Fatalf("tally = %+v, want 2 held / 1 trusted", got)
	}
	if len(got.TrustedAttesters) != 1 || got.TrustedAttesters[0] != carol.pubkey() {
		t.Fatalf("trustedAttesters = %v, want carol only", got.TrustedAttesters)
	}
}
