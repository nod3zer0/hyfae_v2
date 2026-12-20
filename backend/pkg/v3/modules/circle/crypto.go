package circle

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// randomHex mints n random bytes as lowercase hex: circle IDs, d tags,
// per-post group ids.
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("circle: entropy: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// randomKey mints a fresh 32-byte symmetric key, base64-encoded. Circle
// epoch keys and per-post keys are minted here — never derived from
// anything a removed member ever saw.
func randomKey() (string, [32]byte, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", raw, fmt.Errorf("circle: entropy: %w", err)
	}
	return base64.StdEncoding.EncodeToString(raw[:]), raw, nil
}

// decodeKey parses base64 key material into the 32 bytes the cipher
// consumes.
func decodeKey(b64 string) ([32]byte, error) {
	var out [32]byte
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return out, fmt.Errorf("circle: bad key encoding: %w", err)
	}
	if len(raw) != 32 {
		return out, fmt.Errorf("circle: key is %d bytes, want 32", len(raw))
	}
	copy(out[:], raw)
	return out, nil
}

// hkdfDomain splits one circle/post key into independent subkeys so the
// same 32 secret bytes never feed two algorithms: post-encryption
// (nip44's HKDF chain expects a conversation key shape), media AEAD,
// and per-media subkeys each get their own derived stream. The info
// strings are the domain separator — changing one never perturbs
// another's output.
func hkdfDomain(key [32]byte, info string) [32]byte {
	out := [32]byte{}
	r := hkdf.New(sha256.New, key[:], []byte("hyfae-circle-v1"), []byte(info))
	_, _ = r.Read(out[:])
	return out
}

// conversationKeyShape derives the [32]byte nip44 "conversation key"
// equivalent for group post encryption. nip44.Encrypt consumes this key
// directly; nip44.GenerateConversationKey (ECDH pair key) is not
// applicable to a symmetric group key, so the same HKDF construction
// nip44 itself uses — Extract(sha256, secret, "nip44-v2") — derives the
// group form. Both sides must derive identically; the constant is the
// contract.
func conversationKeyShape(key [32]byte) [32]byte {
	buf := hkdf.Extract(sha256.New, key[:], []byte("nip44-v2"))
	var out [32]byte
	copy(out[:], buf)
	return out
}

// encryptPost encrypts the payload JSON under the circle's (or local
// post's) key with nip44, producing the kind-21014 event's content.
func encryptPost(key [32]byte, payload []byte) (string, error) {
	ck := conversationKeyShape(key)
	ct, err := nip44.Encrypt(string(payload), ck)
	if err != nil {
		return "", fmt.Errorf("circle: seal post: %w", err)
	}
	return ct, nil
}

// decryptPost reverses encryptPost.
func decryptPost(key [32]byte, content string) ([]byte, error) {
	ck := conversationKeyShape(key)
	pt, err := nip44.Decrypt(content, ck)
	if err != nil {
		return nil, fmt.Errorf("circle: open post: %w", err)
	}
	return []byte(pt), nil
}

// encryptMedia seals plaintext bytes under a 32-byte key with
// XChaCha20-Poly1305 (an AEAD, because media bytes are too large for
// nip44's 64 KiB plaintext ceiling): nonce prefix, ciphertext+tag
// suffix. The 24-byte nonce is random per envelope; the key comes from
// hkdfDomain so post and media streams never share block keystreams.
func encryptMedia(key [32]byte, plaintext []byte) (nonce, ciphertext []byte, err error) {
	aeadKey := hkdfDomain(key, "media-aead")
	aead, err := chacha20poly1305.NewX(aeadKey[:])
	if err != nil {
		return nil, nil, fmt.Errorf("circle: media aead: %w", err)
	}
	nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("circle: entropy: %w", err)
	}
	return nonce, aead.Seal(nil, nonce, plaintext, nil), nil
}

// decryptMedia reverses encryptMedia; a wrong key or tampered bytes
// fail Open (authenticated encryption — the two are indistinguishable
// by design).
func decryptMedia(key [32]byte, nonce, ciphertext []byte) ([]byte, error) {
	aeadKey := hkdfDomain(key, "media-aead")
	aead, err := chacha20poly1305.NewX(aeadKey[:])
	if err != nil {
		return nil, fmt.Errorf("circle: media aead: %w", err)
	}
	pt, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("circle: media decrypt: %w", err)
	}
	return pt, nil
}

// verifySchnorrHex verifies a hex-encoded 64-byte BIP-340 schnorr
// signature over msg, made by pubkey — the same signature scheme event
// signatures use, applied off-event to the canonical document strings.
// The digest is the sha256 of the NIP-01 serialization of the
// throwaway event signBytes constructs (the msg as content, epoch 0,
// kind 0, no tags): that serialization is the bytes the signer actually
// signed, so verifier and signer agree by construction.
func verifySchnorrHex(pubkey, msg, sigHex string) error {
	pk, err := hex.DecodeString(pubkey)
	if err != nil {
		return fmt.Errorf("circle: pubkey hex: %w", err)
	}
	pub, err := schnorr.ParsePubKey(pk)
	if err != nil {
		return fmt.Errorf("circle: pubkey parse: %w", err)
	}
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return fmt.Errorf("circle: signature hex: %w", err)
	}
	sig, err := schnorr.ParseSignature(sigBytes)
	if err != nil {
		return fmt.Errorf("circle: signature parse: %w", err)
	}
	evt := nostr.Event{
		PubKey:    pubkey,
		CreatedAt: nostr.Timestamp(0),
		Kind:      0,
		Tags:      nostr.Tags{},
		Content:   msg,
	}
	digest := sha256.Sum256(evt.Serialize())
	if !sig.Verify(digest[:], pub) {
		return fmt.Errorf("circle: signature by %s is invalid", pubkey)
	}
	return nil
}

// signEntry signs one MembershipEntry with the acting admin's signer.
// The Signer port signs *nostr.Event*s, not raw strings, so the entry
// is signed by wrapping the canonical string into a signed throwaway
// event whose content is that string — a device's remote signer
// (NIP-07) signs the same bytes a local one does, and the verification
// helper checks exactly those bytes.
func signEntry(signer identity.Signer, e MembershipEntry, circleID string) (string, error) {
	return signBytes(signer, canonicalHistoryString(e, circleID))
}

// verifyEntry checks one MembershipEntry's signature against the actor.
func verifyEntry(_ identity.Signer, e MembershipEntry, circleID string) error {
	return verifySchnorrHex(e.Actor, canonicalHistoryString(e, circleID), e.Sig)
}

// verifyRosterSig checks the roster document's custodian signature: the
// last entry's actor (the admin who produced this revision) signed the
// canonical roster string.
func verifyRosterSig(_ identity.Signer, d RosterDoc, actor, sig string) error {
	return verifySchnorrHex(actor, canonicalRosterString(d), sig)
}

// signBytes signs one canonical string and returns the hex signature.
// The Signer port signs *nostr.Event*s, not raw strings, so the message
// travels as the event's content: the id the signer computes (and
// therefore signs) is the sha256 of exactly the serialized event that
// carries it, and verifySchnorrHex's digest is the sha256 of the same
// canonical string — the two agree because content is the only
// variable part of that serialization.
func signBytes(signer identity.Signer, msg string) (string, error) {
	evt := nostr.Event{
		PubKey:    signer.Pubkey(),
		CreatedAt: nostr.Timestamp(0),
		Kind:      0,
		Tags:      nostr.Tags{},
		Content:   msg,
	}
	if err := signer.Sign(&evt); err != nil {
		return "", fmt.Errorf("circle: sign: %w", err)
	}
	if evt.Sig == "" {
		return "", fmt.Errorf("circle: signer produced no signature")
	}
	return evt.Sig, nil
}

// rosterMembersKeyed returns the roster's member pubkeys in stable
// order (the delivery loop's iteration order; deterministic test
// expectations depend on it).
func rosterMembersKeyed(members []RosterMember) []string {
	out := make([]string, 0, len(members))
	for _, m := range members {
		out = append(out, m.Pubkey)
	}
	sort.Strings(out)
	return out
}

// hasMember reports membership.
func hasMember(members []RosterMember, pubkey string) bool {
	for _, m := range members {
		if m.Pubkey == pubkey {
			return true
		}
	}
	return false
}

// memberRole returns the member's role, or "" when absent.
func memberRole(members []RosterMember, pubkey string) string {
	for _, m := range members {
		if m.Pubkey == pubkey {
			return m.Role
		}
	}
	return ""
}

// validRole identifies every current access role. Readers and writers both
// receive private-circle keys; only managers may mutate membership.
func validRole(role string) bool {
	return role == roleManager || role == roleWriter || role == roleReader
}

// normalizeRole maps the owner's pre-role documents onto the current access
// model. Signed history entries keep their original bytes; derived state uses
// the normalized role.
func normalizeRole(role string) string {
	switch role {
	case "admin":
		return roleManager
	case "member":
		return roleWriter
	default:
		return role
	}
}

// normalizeRoster migrates locally stored pre-visibility documents after
// their original signatures have been verified.
func normalizeRoster(doc RosterDoc) RosterDoc {
	if doc.Visibility == "" {
		doc.Visibility = visibilityPrivate
	}
	for i := range doc.Members {
		doc.Members[i].Role = normalizeRole(doc.Members[i].Role)
	}
	return doc
}

// isManager reports membership-management authority, never content control.
func isManager(members []RosterMember, pubkey string) bool {
	return memberRole(members, pubkey) == roleManager
}

// canWrite reports whether this member may post and comment.
func canWrite(members []RosterMember, pubkey string) bool {
	role := memberRole(members, pubkey)
	return role == roleManager || role == roleWriter
}

// canWriteAtEpoch replays access roles to a public post's claimed epoch.
// It authorizes writers without treating historical membership as a read ban.
func canWriteAtEpoch(doc RosterDoc, pubkey string, epoch int64) bool {
	members := []RosterMember{}
	for _, entry := range doc.History {
		if entry.KeyEpoch > epoch {
			break
		}
		entry.Role = normalizeRole(entry.Role)
		members = applyMutation(members, entry)
	}
	return canWrite(members, pubkey)
}

// validatePubkey checks a 64-char lowercase hex pubkey.
func validatePubkey(pk string) error {
	if len(pk) != 64 {
		return fmt.Errorf("circle: pubkey %q is not 64 hex chars", pk)
	}
	if _, err := hex.DecodeString(pk); err != nil {
		return fmt.Errorf("circle: pubkey %q is not hex: %w", pk, err)
	}
	return nil
}

// normalizeTags trims, drops empties, enforces the tag cap and length
// cap, and dedups.
func normalizeTags(tags []string) ([]string, error) {
	if len(tags) > MaxTags {
		return nil, fmt.Errorf("circle: %d tags exceeds the %d cap", len(tags), MaxTags)
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if len(t) > MaxTagLen {
			return nil, fmt.Errorf("circle: tag %q exceeds the %d-char cap", t, MaxTagLen)
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out, nil
}

// dTagFor finds an event's d tag value (the circle/epoch/random triple
// on a kind-21014 post).
func dTagFor(tags nostr.Tags) string {
	for _, t := range tags {
		if len(t) >= 2 && t[0] == "d" {
			return t[1]
		}
	}
	return ""
}

// pTagFrom finds a gift wrap's recipient p tag.
func pTagFrom(tags nostr.Tags) string {
	for _, t := range tags {
		if len(t) >= 2 && t[0] == "p" {
			return t[1]
		}
	}
	return ""
}
