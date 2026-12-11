package moderation

// The identity-state half of key-custody ticket 04 (ADR 0041, wire contract
// docs/nips/compromise-and-migration.md): a person whose account key was
// copied says so with their own signature, a replacement account claims to be
// them, other people attest that claim, and every viewer derives its own
// answer from the signatures it happens to hold plus its own trust.
//
// Three things this file deliberately is not:
//
//   - It stores no verdict. There is no `compromised` column and none gets
//     invented: quarantine is *derived* per viewer at read time (ADR 0041),
//     because a single self-signature that hid an account for everyone would
//     make silencing a victim a one-signature attack.
//   - It mints no event kind. All three statements are kind:1985 profile
//     labels (NIP-32's p-tag form) in the `annotation` namespace, so they ride
//     the ingest route, the storage table and the trust weighting that
//     flagPerson already exercises. A label carries exactly one pubkey, which
//     is why a two-pubkey statement puts the old pubkey in the label *value*
//     ("An `l` tag's value can be any string" — NIP-32).
//   - It never hides anybody. A compromised key stays reachable: profile
//     readable, DMs deliverable, its past content left in place. The
//     conversation that resolves a compromise is delivered through exactly
//     those, so a quarantine that suppressed the account would destroy the
//     only channel that clears it.

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// The three label values this NIP defines, all under the annotation
// namespace. Exported because the UI renders against the strings and a typo
// in a badge's condition is invisible in a screenshot.
const (
	// ValueKeyCompromised is the alarm: signed by the key it is about, about
	// itself. It is not retractable — see handleDeclareCompromised.
	ValueKeyCompromised = "key-compromised"
	// migrationFromPrefix + attestsFromPrefix spell the claim and its
	// attestation, each carrying the old pubkey as a lowercase-hex suffix so
	// one exact tag value names one whole statement.
	migrationFromPrefix = "migration-from:"
	attestsFromPrefix   = "attests-migration-from:"
)

// migrationValue and attestsValue build the two compound values. Kept as
// functions rather than fmt.Sprintf at each call site: the wire format must
// be spelled one way, and a reader matching a prefix has to agree with the
// writer byte for byte.
func migrationValue(oldPubkey string) string { return migrationFromPrefix + oldPubkey }
func attestsValue(oldPubkey string) string   { return attestsFromPrefix + oldPubkey }

// validHexPubkey normalizes an npub or hex key (flagPerson's accept-both
// idiom) and requires it to be a real 32-byte pubkey. It lowercases on the
// way out because the result is embedded in a label *value*, which is matched
// by exact string comparison — an uppercase pasted key would otherwise
// produce an attestation nobody could find again.
func validHexPubkey(raw string) (string, error) {
	pubkey, err := normalizeMuteKey(raw)
	if err != nil {
		return "", err
	}
	raw32, err := hex.DecodeString(pubkey)
	if err != nil || len(raw32) != 32 {
		return "", fmt.Errorf("moderation: expected a 64-character hex pubkey, got %q", truncateForError(pubkey))
	}
	return strings.ToLower(pubkey), nil
}

// truncateForError keeps attacker-supplied input out of a log line at full
// length: a value long enough to be a payload is quoted as a head plus a
// length, which is enough to diagnose a paste mistake and nothing more.
func truncateForError(s string) string {
	if len(s) <= 80 {
		return s
	}
	return s[:80] + "…"
}

// DeclareCompromisedRequest raises the alarm about this node's own key.
type DeclareCompromisedRequest struct {
	// Reason is optional prose shown to whoever reads the label. It cannot
	// make the alarm retractable, and it is not a place to put a contact
	// route — that belongs in the successor's profile.
	Reason string `json:"reason"`
}

// DeclareCompromisedResponse echoes the stored label and the wire outcome,
// FlagPersonResponse's shape.
type DeclareCompromisedResponse struct {
	Label     repository.PersonLabel `json:"label"`
	Published bool                   `json:"published"`
}

// ClaimMigrationRequest states that this node's own key continues another
// account.
type ClaimMigrationRequest struct {
	// FromPubkey is the account being left behind, hex or npub.
	FromPubkey string `json:"fromPubkey"`
	Reason     string `json:"reason"`
}

// AttestMigrationRequest signs belief in someone else's claim. It is the
// shareable artifact ADR 0041 spends its privacy consequence on: a signature
// from this pubkey linking old to new, permanent and visible to anyone who
// ever sees it.
type AttestMigrationRequest struct {
	// NewPubkey is the successor the attestation is about (and the label's
	// target, since it is the subject being vouched for).
	NewPubkey string `json:"newPubkey"`
	// FromPubkey is the old account the claim names.
	FromPubkey string `json:"fromPubkey"`
	Reason     string `json:"reason"`
}

// MigrationResponse answers a claim or an attestation: what was stored, and
// whether it reached the wire.
type MigrationResponse struct {
	Label     repository.PersonLabel `json:"label"`
	Published bool                   `json:"published"`
}

// handleDeclareCompromised signs the alarm about this node's own key.
//
// There is no matching "all clear" operation, and that is the load-bearing
// decision rather than an omission: the attacker holds the same key the victim
// does, so any retraction path is his too and the mechanism would be a no-op
// in precisely the scenario it exists for (ADR 0041). The alarm clears by
// migration — a successor this viewer's own trust endorses — or by the viewer
// deciding locally to stop hiding someone, which is a device setting and never
// a published event.
//
// It is flagged in the log as an irreversible act on the account key, because
// that is what the confirm dialog is asking the person to accept.
func (m *Moderation) handleDeclareCompromised(ctx context.Context, req DeclareCompromisedRequest) (DeclareCompromisedResponse, error) {
	// flagPerson is the one construction path for a profile label; going
	// through it means the alarm's wire shape cannot drift from every other
	// person label's, and the ingest route that stores one stores this one.
	resp, err := m.handleFlagPerson(ctx, FlagPersonRequest{
		Pubkey:    m.self,
		Namespace: labels.NamespaceAnnotation,
		Value:     ValueKeyCompromised,
		Reason:    req.Reason,
	})
	if err != nil {
		return DeclareCompromisedResponse{}, err
	}
	m.log.Warn("moderation: this account declared its own key compromised",
		"pubkey", m.self, "published", resp.Published)
	return DeclareCompromisedResponse(resp), nil
}

// handleClaimMigration labels this node's own key as the continuation of
// another account.
//
// The op is self-targeted only. A claim about somebody else's key is not a
// claim, it is an attestation, and there is an op for that — which also keeps
// this op from becoming a way to speak for a key that never asked to be
// succeeded. The NIP's "publishable by anyone, including the attacker" is
// about what the network accepts on the wire (any client can sign a kind:1985
// for any p tag, and the derivation must survive that), not about what this
// client offers to sign on someone's behalf.
func (m *Moderation) handleClaimMigration(ctx context.Context, req ClaimMigrationRequest) (MigrationResponse, error) {
	old, err := validHexPubkey(req.FromPubkey)
	if err != nil {
		return MigrationResponse{}, err
	}
	if old == m.self {
		return MigrationResponse{}, fmt.Errorf("moderation: a key cannot claim to be the successor of itself")
	}
	return m.publishPersonLabel(ctx, m.self, migrationValue(old), req.Reason, "migration claim published")
}

// handleAttestMigration signs belief in a claim: a label on the successor
// saying "this is the continuation of <old>", signed by whoever is asking.
//
// Attesting is deliberately cheap — no proof, no challenge, nothing to have
// saved in advance (ADR 0042 rejects pre-generated recovery artifacts for the
// same reason nobody would remember they existed). Its weight is entirely the
// attester's, decided by every reader's own trust, which is what lets one
// signature serve every reader without any reader trusting a figure somebody
// else computed.
func (m *Moderation) handleAttestMigration(ctx context.Context, req AttestMigrationRequest) (MigrationResponse, error) {
	fresh, err := validHexPubkey(req.NewPubkey)
	if err != nil {
		return MigrationResponse{}, err
	}
	old, err := validHexPubkey(req.FromPubkey)
	if err != nil {
		return MigrationResponse{}, err
	}
	if fresh == old {
		return MigrationResponse{}, fmt.Errorf("moderation: an account cannot attest that it is its own successor")
	}
	return m.publishPersonLabel(ctx, fresh, attestsValue(old), req.Reason, "migration attestation published")
}

// publishPersonLabel is the shared write path of the two migration ops: build
// with labels.BuildForProfile (so the wire shape cannot drift from what
// labels.Parse reads back), sign, store, publish. Same never-a-local-action,
// never-a-removal contract as flagPerson, and the same successful-but-
// unpublished answer when the store kept it and the relay did not.
func (m *Moderation) publishPersonLabel(ctx context.Context, targetPubkey, value, reason, logLine string) (MigrationResponse, error) {
	evt := labels.BuildForProfile(m.self, targetPubkey, labels.NamespaceAnnotation, value, reason, m.now())
	if err := m.identity.Sign(&evt); err != nil {
		return MigrationResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}
	label := personLabelFromEvent(evt, labels.Parse(evt))
	if err := m.notes.SavePersonLabel(ctx, label); err != nil {
		return MigrationResponse{}, fmt.Errorf("moderation: save person label: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return MigrationResponse{Label: label, Published: false}, nil
	}
	m.log.Info("moderation: "+logLine, "pubkey", m.self, "target", targetPubkey, "value", value)
	return MigrationResponse{Label: label, Published: true}, nil
}

// Migration is one stated successor relationship as this viewer sees it,
// with the tally that makes it decidable.
//
// Attestations is every distinct signer this viewer holds an attestation
// from, and TrustedAttestations the subset whose testimony this viewer would
// carry. Both are reported because the pair is the whole point: an attacker
// can manufacture five hundred attestations, and "500 attested" rendered on
// its own is exactly as much work as rendering the truth and makes the feature
// decorative. Shown together it is a decision the reader can make (ADR 0041's
// third rule), and the mismatch between two readers' figures is not a bug to
// reconcile — the disagreement is the answer.
type Migration struct {
	OldPubkey string `json:"oldPubkey"`
	NewPubkey string `json:"newPubkey"`
	// OldCompromised is whether this viewer holds a self-signed alarm about
	// the old key. A claim is publishable whether or not the alarm exists:
	// rotation for ordinary reasons is the same statement (ADR 0042).
	OldCompromised bool `json:"oldCompromised"`
	// ClaimedBySuccessor is whether the successor itself signed a claim for
	// this pair. A claim only somebody else published is a rumour about a
	// key, not a migration, and the UI says which it is holding.
	ClaimedBySuccessor bool `json:"claimedBySuccessor"`
	// Attestations is the denominator, TrustedAttestations the numerator;
	// both exclude the successor and the old key by construction, since a
	// key may never authorise a claim about itself.
	Attestations        int `json:"attestations"`
	TrustedAttestations int `json:"trustedAttestations"`
}

// IdentityStatusRequest asks what this viewer can honestly say about one key.
type IdentityStatusRequest struct {
	Pubkey string `json:"pubkey"`
}

// IdentityStatusResponse is the derived state, for both directions of a
// migration, computed from the signatures this viewer holds and this viewer's
// trust — never stored, never supplied by the account being looked at.
//
// Empty slices rather than nulls, the personFlags convention: the ABI reaches
// Dart as JSON and a screen should not have to distinguish "no rows" from
// "field absent".
type IdentityStatusResponse struct {
	Pubkey string `json:"pubkey"`
	// Compromised is this viewer's own quarantine flag for Pubkey: true when
	// this viewer holds a self-signed key-compromised label about it. It says
	// nothing about what anyone else derived, and no operation here can make
	// it true for them.
	Compromised bool `json:"compromised"`
	// Continues names the accounts Pubkey claims to be the successor of.
	Continues []Migration `json:"continues"`
	// SucceededBy names the accounts that claim to continue Pubkey — the
	// answer behind "this account is compromised, and here is where they say
	// they went".
	SucceededBy []Migration `json:"succeededBy"`
}

// handleIdentityStatus derives the state. Trust comes from a freshly
// rehydrated engine, the same per-read rule handlePersonFlags runs: a trust
// change takes effect on the next read, and an attestation from somebody this
// viewer has stopped trusting stops counting without anything having to be
// re-fetched or re-written.
func (m *Moderation) handleIdentityStatus(ctx context.Context, req IdentityStatusRequest) (IdentityStatusResponse, error) {
	pubkey, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return IdentityStatusResponse{}, err
	}

	trustEngine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return IdentityStatusResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}

	rows, err := m.notes.ListPersonLabels(ctx, pubkey)
	if err != nil {
		return IdentityStatusResponse{}, fmt.Errorf("moderation: list person labels: %w", err)
	}
	out := IdentityStatusResponse{
		Pubkey:      pubkey,
		Compromised: compromisedIn(pubkey, rows),
		Continues:   []Migration{},
		SucceededBy: []Migration{},
	}

	// The claims this key signed about itself (target == Pubkey).
	claimed := map[string]string{} // old pubkey -> the claim's signer
	for _, l := range rows {
		if l.Namespace != labels.NamespaceAnnotation {
			continue
		}
		if old, ok := strings.CutPrefix(l.Value, migrationFromPrefix); ok {
			claimed[old] = l.LabelerPubkey
		}
	}
	// Sorted, because a map's iteration order would otherwise make two reads
	// of the same labels answer in two different orders (the successors
	// below get the same treatment).
	olds := make([]string, 0, len(claimed))
	for old := range claimed {
		olds = append(olds, old)
	}
	sort.Strings(olds)
	for _, old := range olds {
		mig, err := m.migrationState(ctx, trustEngine, old, pubkey)
		if err != nil {
			return IdentityStatusResponse{}, err
		}
		mig.ClaimedBySuccessor = claimed[old] == pubkey
		out.Continues = append(out.Continues, mig)
	}

	// The claims others made about this key as the account being left.
	// A by-value lookup, unlike every other read here: the claim's target is
	// the successor, so the only way to ask "who says they are me now?" is by
	// the statement itself. Sorted by the successor's pubkey so two reads of
	// the same rows answer identically (Go's map order would not).
	successors, err := m.notes.ListPersonLabelsWithValue(ctx, migrationValue(pubkey))
	if err != nil {
		return IdentityStatusResponse{}, fmt.Errorf("moderation: list migration claims: %w", err)
	}
	sort.Slice(successors, func(i, j int) bool { return successors[i].SubjectPubkey < successors[j].SubjectPubkey })
	seen := map[string]bool{}
	for _, l := range successors {
		if l.Namespace != labels.NamespaceAnnotation || l.SubjectPubkey == pubkey || seen[l.SubjectPubkey] {
			continue
		}
		seen[l.SubjectPubkey] = true
		mig, err := m.migrationState(ctx, trustEngine, pubkey, l.SubjectPubkey)
		if err != nil {
			return IdentityStatusResponse{}, err
		}
		mig.ClaimedBySuccessor = l.LabelerPubkey == l.SubjectPubkey
		out.SucceededBy = append(out.SucceededBy, mig)
	}
	return out, nil
}

// migrationState counts the attestations held for one (old, new) pair.
//
// Three exclusions, each one a rule rather than a filter:
//
//   - the successor's own attestation of itself, because a claim is not
//     evidence;
//   - the old key's attestation of its own successor, always, whether or not
//     this viewer holds the alarm: a key may deny claims about itself and may
//     never authorise them (ADR 0041). This is the laundering attack in its
//     cheapest form — the stolen key supplying the loudest endorsement in the
//     room — so it is zeroed by construction rather than by weighting;
//   - any attester this viewer has themselves flagged as compromised, whose
//     testimony is frozen for the same reason it is frozen as a vouching
//     source.
//
// The viewer's own attestation counts, and counts as fully trusted: this is
// the viewer's own reading of their own graph, the personFlags rule again.
//
// A store failure is returned, not swallowed into a zero: a tally that could
// not be read and a tally of zero look identical to a screen, and the second
// one is a sentence the engine is not entitled to say.
//
// The per-attester quarantine check is one indexed read per attester. That is
// deliberate and worth keeping honest: it runs on a profile/status read, not
// per feed item, and ListPersonLabels is latest-per-(subject, labeler) so
// there is exactly one row — and so one check — per attester anyway. If this
// ever moves onto a feed path, it wants a batch predicate first.
func (m *Moderation) migrationState(ctx context.Context, trustEngine *wot.WoTEngine, oldPubkey, newPubkey string) (Migration, error) {
	mig := Migration{OldPubkey: oldPubkey, NewPubkey: newPubkey}
	oldCompromised, err := m.Quarantined(ctx, oldPubkey)
	if err != nil {
		return Migration{}, err
	}
	mig.OldCompromised = oldCompromised

	rows, err := m.notes.ListPersonLabels(ctx, newPubkey)
	if err != nil {
		return Migration{}, fmt.Errorf("moderation: attestations of %s: %w", newPubkey[:min(len(newPubkey), 8)], err)
	}
	want := attestsValue(oldPubkey)
	for _, l := range rows {
		if l.Namespace != labels.NamespaceAnnotation || l.Value != want {
			continue
		}
		signer := l.LabelerPubkey
		if signer == "" || signer == newPubkey || signer == oldPubkey {
			continue
		}
		mig.Attestations++
		if signer == m.self {
			mig.TrustedAttestations++
			continue
		}
		if !carriesBelief(trustEngine, signer) {
			continue
		}
		flagged, err := m.Quarantined(ctx, signer)
		if err != nil {
			return Migration{}, err
		}
		if flagged {
			continue
		}
		mig.TrustedAttestations++
	}
	return mig, nil
}

// Quarantined reports whether this viewer holds a self-signed
// key-compromised alarm about pubkey — the quarantine predicate, exported
// because vouching is frozen by its readers and not by the flagged key
// (a stolen key does not cooperatively stop vouching; that is the entire
// threat).
//
// Frozen and not zero, deliberately: the trust a quarantined key already
// earned stays in the graph, and nothing new accrues from it, so a key whose
// owner migrates or is believed again resumes where it stopped instead of
// starting cold. Suppressing the history would hand the attack its worst
// version for free.
//
// It is a read of this viewer's own labels, so two viewers get two honest
// answers and neither is authoritative. A storage error is returned as an
// error rather than as false: the caller decides whether an unreadable
// predicate means "accept the vouch" or "hold it", and "false" would make
// that choice silently.
func (m *Moderation) Quarantined(ctx context.Context, pubkey string) (bool, error) {
	if pubkey == "" || m.notes == nil {
		return false, nil
	}
	rows, err := m.notes.ListPersonLabels(ctx, pubkey)
	if err != nil {
		return false, fmt.Errorf("moderation: read quarantine state of %s: %w", pubkey[:min(len(pubkey), 8)], err)
	}
	return compromisedIn(pubkey, rows), nil
}

// FeedAuthorsHidden is the author leg of the same per-viewer feed seam
// FeedEffects is the post leg of (ADR 0030): given the authors a feed
// assembly is about to show, it returns the ones this viewer's feed must
// drop, because this viewer holds a self-signed alarm about them.
//
// Batch rather than per-note by necessity. The quarantine is a property of an
// author, and a page of a feed is usually a handful of authors repeated across
// hundreds of notes; asking once per distinct author — once per pass, on one
// exact-value read over the alarms this node holds — keeps a flag that fires
// rarely from costing a labels query per note.
//
// It answers through the effects kill-switch and nothing else: a host that
// said "badge me, do not act" gets its feed back whole, exactly as it does for
// a hidden post, and one's own notes are never dropped (the alarm is raised by
// a key that is still being used, and a client that hid the victim their own
// posts would leave them no way to see what the network sees). Errors read as
// "nobody hidden", the same fail-open FeedEffects chooses: an unreadable
// predicate must not silently empty a feed, and unlike the vouching freeze
// this one is re-derived on the next read.
func (m *Moderation) FeedAuthorsHidden(ctx context.Context, pubkeys []string) map[string]bool {
	hidden := map[string]bool{}
	if !m.effectsEnabled(ctx) || m.notes == nil || len(pubkeys) == 0 {
		return hidden
	}
	alarms, err := m.notes.ListPersonLabelsWithValue(ctx, ValueKeyCompromised)
	if err != nil {
		m.log.Warn("moderation: could not read the compromise alarms, showing a flagged author's posts", "err", err)
		return hidden
	}
	// One pass over the alarms, then membership tests: the alarms a viewer
	// holds are a handful of rows, and this is the same predicate
	// compromisedIn applies per-key, reshaped for a whole page of keys.
	raised := map[string]bool{}
	for _, l := range alarms {
		if l.LabelerPubkey == l.SubjectPubkey && l.Namespace == labels.NamespaceAnnotation {
			raised[l.SubjectPubkey] = true
		}
	}
	if len(raised) == 0 {
		return hidden
	}
	for _, pk := range pubkeys {
		if pk != "" && pk != m.self && raised[pk] {
			hidden[pk] = true
		}
	}
	return hidden
}

// compromisedIn is the predicate: an alarm counts only when the key raised it
// about itself, in the annotation namespace.
//
// The self-signature requirement is what stops "silence this person" from
// becoming a one-signature attack — a third party's key-compromised label
// about someone else is a rumour and gets no effect here, whatever namespace
// it claims. The namespace requirement is the mirror of that on the read
// side: a foreign client's ugc-shaped label with a colliding value must not
// quarantine anybody.
func compromisedIn(pubkey string, rows []repository.PersonLabel) bool {
	for _, l := range rows {
		if l.LabelerPubkey == pubkey && l.Value == ValueKeyCompromised && l.Namespace == labels.NamespaceAnnotation {
			return true
		}
	}
	return false
}
