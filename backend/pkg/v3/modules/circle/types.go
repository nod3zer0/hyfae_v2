// Package circle implements the private-circle module (multidevice
// circles, ADR 0058): founder/admin-managed groups whose roster history,
// key epochs, and posts travel as wire kinds 21013-21016 inside NIP-59
// gift wraps, with the shared social key's consequence accepted — every
// interactive device of a member decrypts the same traffic. State
// reconciles through the shared DocumentStore plane (private plaintext,
// local only); the wire carries only ciphertext.
package circle

import (
	"encoding/json"
	"time"
)

// Wire kinds. Every one travels inside a NIP-59 gift wrap (the outer
// event on the wire is always kind 1059), so a relay never sees any of
// these numbers — they distinguish Sealer traffic streams from each
// other the way dm's kind 8821 does. See ADR 0058's sealed-message table.
const (
	// KindSyncRumor is the self-addressed circle epoch-sync rumor
	// (21016): a member device's own epoch reconciliation document,
	// sealed to self, so a device that missed a roster/key delivery
	// learns the current epoch by asking itself on the wire. 21012
	// itself belongs to the sync module's record stream (KindRecord);
	// circle takes the next free number in the family.
	KindSyncRumor = 21016
	// KindRosterRumor is the roster/key rumor (21013): the signed
	// membership/policy history document and the current key epoch's
	// key material, sealed individually to each member's social pubkey.
	KindRosterRumor = 21013
	// KindPost is the encrypted signed circle post (21014): the sealed
	// (kind-5-style) event whose content is nip44 ciphertext under the
	// circle's epoch key, signed by the posting member. It rides
	// member-to-member inside kind 21015 gift wraps, and — when the
	// circle opts into a public mailbox — goes to relays verbatim,
	// ciphertext-only.
	KindPost = 21014
	// KindDeliveryRumor is the delivery rumor (21015): the kind-21014
	// event itself, carried as the rumor inside a gift wrap to each
	// current member.
	KindDeliveryRumor = 21015
)

// Size caps. Everything crossing the wire or landing in storage is
// bounded before any parse: a sealed envelope is at most a roster
// document (the largest member list the feature is designed for, still
// small), a post's plaintext is a note-sized body plus descriptors, and
// media ciphertext goes through the blob plane, not these caps.
const (
	MaxNameLen        = 200
	MaxMembers        = 200
	MaxTags           = 20
	MaxTagLen         = 100
	MaxPostContentLen = 16_000 // under nip44's 64 KiB plaintext ceiling with descriptors and JSON headroom
	maxPostPayloadLen = 64_000 // the nip44 plaintext cap itself: reject before the cipher does
	maxMediaPerPost   = 8
	maxRecipients     = MaxMembers
	maxMediaPlaintext = 32 << 20 // media bytes are capped by the media module's own admission; this is the envelope sanity line
	maxRosterDocLen   = 128_000  // the roster document's JSON body ceiling
	maxHistoryEntries = 2000     // signed membership-history entries a roster document carries
)

// RosterNamespace prefixes every document id this module stores, both
// locally and in the shared plane: the namespace is the circle's random
// ID, so a node holding many circles keeps each one's documents in a
// clean partition. The per-circle subids suffix onto it.
const RosterNamespace = "circle/"

// admin is the roster's role for the founder (and any admin a future
// revision grants). Only admins mutate; every mutation is a signed
// history entry, so two admins that never see each other's epochs are
// detectably conflicting rather than silently merged.
const admin = "admin"

// member is the roster's role for everyone else.
const member = "member"

// MembershipEntry is one signed line of the circle's membership/policy
// history: a founder or admin recorded add/remove/rekey/promote action
// at a mutation sequence number. The roster document carries the whole
// chain; ingest replays it to verify the current roster derives
// honestly from the founder epoch.
type MembershipEntry struct {
	// Seq is the mutation sequence number, starting at 1 for the
	// founder's own genesis entry.
	Seq int64 `json:"seq"`
	// Actor is the admin whose signing key produced Sig.
	Actor string `json:"actor"`
	// Action is one of add, remove, promote, rekey.
	Action string `json:"action"`
	// Target is the member pubkey the action concerns (empty for rekey,
	// which changes the circle, not a member).
	Target string `json:"target,omitempty"`
	// Role is the target's role after an add/promote (member or admin).
	Role string `json:"role,omitempty"`
	// KeyEpoch is the key epoch this mutation produced (0 for a
	// membership-only action that rekeys implicitly — every mutation
	// rekeys, so this is always the epoch in force after the entry).
	KeyEpoch int64 `json:"keyEpoch"`
	// At is the unix-seconds timestamp the admin recorded.
	At int64 `json:"at"`
	// Sig is the actor's schnorr signature over the canonical entry
	// string (signEntry).
	Sig string `json:"sig"`
}

// KeyEpochState is one epoch's key delivery record: which members have
// been sent the epoch's key material (the roster document's author's
// view, advisory — delivery is at-least-once and recipients re-derive
// authority from the roster, not from this list).
type KeyEpochState struct {
	Epoch int64    `json:"epoch"`
	Sent  []string `json:"sent,omitempty"`
}

// RosterDoc is the circle's shared state document: the full signed
// membership history plus the current epoch counter. It is the single
// authoritative artifact; key material itself never lives here — it
// travels only inside kind 21013 rumors sealed to each member.
type RosterDoc struct {
	// CircleID is the random hex ID created at genesis. Immutable.
	CircleID string `json:"circleId"`
	// Name is the circle's display name, set at genesis.
	Name string `json:"name"`
	// PublicMailbox is the founder's choice: when true, the encrypted
	// kind-21014 post event is also published publicly (ciphertext
	// only); when false, nothing of a post ever touches a relay
	// unsealed.
	PublicMailbox bool `json:"publicMailbox"`
	// Founder is the pubkey whose genesis signature the whole history
	// chains from.
	Founder string `json:"founder"`
	// Members is the current roster derived from History.
	Members []RosterMember `json:"members"`
	// History is the full mutation chain, ordered by Seq.
	History []MembershipEntry `json:"history"`
	// MembershipEpoch is the current membership epoch: bumped by every
	// add/remove, used for staleness rejection.
	MembershipEpoch int64 `json:"membershipEpoch"`
	// KeyEpoch is the current key epoch: bumped by every mutation (so a
	// removed member's knowledge stops at the epoch before their
	// removal).
	KeyEpoch int64 `json:"keyEpoch"`
	// Seq is the last mutation sequence number issued.
	Seq int64 `json:"seq"`
	// UpdatedAt is the unix-seconds stamp of the last accepted mutation.
	UpdatedAt int64 `json:"updatedAt"`
	// Rev is the shared-plane revision this document was written under.
	Rev int64 `json:"rev"`
}

// RosterMember is one current member's derived state.
type RosterMember struct {
	Pubkey string `json:"pubkey"`
	Role   string `json:"role"`
	// AddedSeq is the history sequence that added them.
	AddedSeq int64 `json:"addedSeq"`
}

// PolicyDoc is the circle's policy document (ADR 0058's second shared
// artifact): creator-controlled settings that outlive a single
// mutation. Epoch-tagged so a stale policy write cannot attach itself
// to a newer roster.
type PolicyDoc struct {
	CircleID string `json:"circleId"`
	// KeyEpoch is the roster's key epoch when this policy was written.
	KeyEpoch int64 `json:"keyEpoch"`
	// PublicMailbox mirrors RosterDoc.PublicMailbox: the policy
	// document is what a joining member reconciles against when the
	// roster rumor carried an older view.
	PublicMailbox bool   `json:"publicMailbox"`
	UpdatedAt     int64  `json:"updatedAt"`
	Rev           int64  `json:"rev"`
	Extra         string `json:"extra,omitempty"`
}

// SyncDoc is a device's own sync-rumor payload (kind 21016): what
// epochs this device knows, published to itself so its other devices —
// sharing the social key — can pull the difference. Self-addressed by
// construction; the circle's member set never learns one device's
// private epoch gaps beyond what a shared member already knows.
type SyncDoc struct {
	CircleID string `json:"circleId"`
	// MembershipEpoch and KeyEpoch are the device's local view.
	MembershipEpoch int64 `json:"membershipEpoch"`
	KeyEpoch        int64 `json:"keyEpoch"`
	// LastSeq is the last history sequence the device has reconciled.
	LastSeq int64 `json:"lastSeq"`
	// WantRoster requests a full kind-21013 re-delivery when true.
	WantRoster bool  `json:"wantRoster,omitempty"`
	At         int64 `json:"at"`
}

// MediaDescriptor is one attachment reference inside a post's plaintext:
// the ciphertext blob's address plus the envelope a decryptor needs.
// The plaintext of a post never contains an unencrypted-media pointer —
// every field here addresses ciphertext.
type MediaDescriptor struct {
	// CID and SHA256 address the ciphertext blob exactly as the media
	// module indexes it.
	CID    string `json:"cid,omitempty"`
	SHA256 string `json:"sha256"`
	// Nonce is the base64 media-envelope nonce (per-blob, derived from
	// the post's key via signMediaSubkey's domain separation).
	Nonce string `json:"nonce"`
	// Size is the ciphertext size in bytes.
	Size int64 `json:"size,omitempty"`
	// MIMEType describes the *plaintext* media type; it rides the
	// encrypted payload so relays and bystanders learn nothing.
	MIMEType string `json:"mimeType,omitempty"`
	// Width/Height are plaintext-only presentation hints.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Name is the plaintext file name.
	Name string `json:"name,omitempty"`
	// PerMediaKey is the per-post/per-media key material for local
	// posts: base64, delivered inside the encrypted post payload only
	// (never on the shared circle key). Empty for shared-circle posts,
	// which encrypt media under the circle epoch key directly.
	PerMediaKey string `json:"perMediaKey,omitempty"`
	// DecryptedSHA256 is the plaintext media's hash — the integrity
	// check a decryptor runs after Open, before rendering.
	DecryptedSHA256 string `json:"decryptedSha256,omitempty"`
}

// Caps for the rich post metadata (lang, mentions, geohash, quote,
// repost, threading): bounded like every other wire field so a payload
// stays inside nip44's ceiling and a mention list cannot become a
// recipient-list leak by size.
const (
	maxMentionsPerPost = 50
	maxLangLen         = 16
	maxGeohashLen      = 12 // NIP-52's geohash form
)

type PostTranslation struct {
	Lang    string `json:"lang"`
	Content string `json:"content"`
}

type RatingPayload struct {
	TargetID  string  `json:"targetId"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
}

type RatingRequest struct {
	CircleID  string  `json:"circleId"`
	PostID    string  `json:"postId"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
}

type RatingSummary struct {
	NumRaters    int     `json:"numRaters"`
	AvgQuality   float64 `json:"avgQuality"`
	AvgAgreement float64 `json:"avgAgreement"`
}

// PostPayload is the nip44 plaintext JSON inside a kind-21014 event:
// body, tags, encrypted media descriptors, and the rich interaction
// metadata — all inside the encrypted payload, never on the wire in the
// clear — plus, for local posts, the individually delivered media keys.
type PostPayload struct {
	Body string   `json:"body"`
	Tags []string `json:"tags,omitempty"`
	// Lang is the post's self-reported language (NIP-32 label shape).
	Lang         string            `json:"lang,omitempty"`
	Translations []PostTranslation `json:"translations,omitempty"`
	// MentionPubkeys are the members the post explicitly addresses;
	// pubkeys only, inside the ciphertext.
	MentionPubkeys []string          `json:"mentionPubkeys,omitempty"`
	Media          []MediaDescriptor `json:"media,omitempty"`
	// Geohash is the post's coarse location (NIP-52 `g` form).
	Geohash string `json:"geohash,omitempty"`
	// EventCoordinate is the NIP-52 calendar address the post references.
	EventCoordinate string `json:"eventCoordinate,omitempty"`
	// QuoteID is the id of the post this one quotes (commentary quote).
	QuoteID string `json:"quoteId,omitempty"`
	// RepostOf is the id of the post this one plain-reposts (no
	// commentary). Mutually exclusive with a QuoteID.
	RepostOf string `json:"repostOf,omitempty"`
	// ParentID threads the post under another post in the same circle
	// (a comment).
	ParentID string         `json:"parentId,omitempty"`
	Rating   *RatingPayload `json:"rating,omitempty"`
}

// LocalPostPayload is a local post's plaintext: the same shape as
// PostPayload plus the group's display label. Recipients cannot infer
// the full recipient list because each delivery is sealed to one member
// and the payload names no one but its reader.
type LocalPostPayload struct {
	Body            string            `json:"body"`
	Tags            []string          `json:"tags,omitempty"`
	Lang            string            `json:"lang,omitempty"`
	Translations    []PostTranslation `json:"translations,omitempty"`
	MentionPubkeys  []string          `json:"mentionPubkeys,omitempty"`
	Media           []MediaDescriptor `json:"media,omitempty"`
	Geohash         string            `json:"geohash,omitempty"`
	EventCoordinate string            `json:"eventCoordinate,omitempty"`
	QuoteID         string            `json:"quoteId,omitempty"`
	RepostOf        string            `json:"repostOf,omitempty"`
	ParentID        string            `json:"parentId,omitempty"`
	GroupName       string            `json:"groupName,omitempty"`
}

// postEnvelope is the internal record for a post this node has stored
// decrypted. Shared-circle and local posts share the storage shape;
// Local posts carry GroupID set to the per-post group id and GroupName
// to the display label, and are returned only by the private local feed.
type postEnvelope struct {
	ID        string            `json:"id"`
	GroupID   string            `json:"groupId"`
	GroupName string            `json:"groupName,omitempty"`
	Local     bool              `json:"local,omitempty"`
	Author    string            `json:"author"`
	Body      string            `json:"body"`
	Tags      []string          `json:"tags,omitempty"`
	Media     []MediaDescriptor `json:"media,omitempty"`
	CreatedAt int64             `json:"createdAt"`
	// EventID is the kind-21014 event id, when one exists (local posts
	// have no kind-21014 event — they are per-post-key payload
	// deliveries only).
	EventID string `json:"eventId,omitempty"`
	// KeyEpoch is the circle epoch the post was written under (0 for
	// local posts, which have no circle epoch).
	KeyEpoch int64 `json:"keyEpoch,omitempty"`

	// --- rich metadata, all decrypted-plaintext-only, never on the
	// --- wire in the clear ---

	// Lang is the post's self-reported language.
	Lang         string            `json:"lang,omitempty"`
	Translations []PostTranslation `json:"translations,omitempty"`
	// MentionPubkeys are the members the post explicitly addresses.
	MentionPubkeys []string `json:"mentionPubkeys,omitempty"`
	// Geohash is the post's coarse location (NIP-52 `g` form).
	Geohash string `json:"geohash,omitempty"`
	// EventCoordinate is the NIP-52 calendar address the post references.
	EventCoordinate string `json:"eventCoordinate,omitempty"`
	// QuoteID is the id of the post this one quotes (commentary quote).
	QuoteID string `json:"quoteId,omitempty"`
	// RepostOf is the id of the post this one plain-reposts.
	RepostOf string `json:"repostOf,omitempty"`
	// ParentID threads the post under another post in the same circle
	// (a comment).
	ParentID     string  `json:"parentId,omitempty"`
	NumRaters    int     `json:"numRaters,omitempty"`
	AvgQuality   float64 `json:"avgQuality,omitempty"`
	AvgAgreement float64 `json:"avgAgreement,omitempty"`
}

// localEnvelope is one delivered local post keyed for the private local
// feed. Deliveries for the same post id collapse (at-least-once wire),
// and no recipient list is ever recorded — the feed returns what this
// reader received, nothing about who else did.
type localEnvelope struct {
	ID              string            `json:"id"`
	GroupID         string            `json:"groupId"`
	GroupName       string            `json:"groupName"`
	Author          string            `json:"author"`
	Body            string            `json:"body"`
	Tags            []string          `json:"tags,omitempty"`
	Lang            string            `json:"lang,omitempty"`
	Translations    []PostTranslation `json:"translations,omitempty"`
	MentionPubkeys  []string          `json:"mentionPubkeys,omitempty"`
	Media           []MediaDescriptor `json:"media,omitempty"`
	Geohash         string            `json:"geohash,omitempty"`
	EventCoordinate string            `json:"eventCoordinate,omitempty"`
	QuoteID         string            `json:"quoteId,omitempty"`
	RepostOf        string            `json:"repostOf,omitempty"`
	ParentID        string            `json:"parentId,omitempty"`
	CreatedAt       int64             `json:"createdAt"`
	DeliveredAt     time.Time         `json:"deliveredAt"`
}

// canonicalHistoryString is the exact byte string a MembershipEntry's
// signature covers: every field in a fixed order with fixed separators.
// Order is load-bearing — both signer and verifier derive the same
// string, and any reordering silently breaks signatures, which is the
// failure the acceptance tests exercise.
func canonicalHistoryString(e MembershipEntry, circleID string) string {
	b, _ := json.Marshal(struct {
		CircleID string `json:"circleId"`
		Seq      int64  `json:"seq"`
		Actor    string `json:"actor"`
		Action   string `json:"action"`
		Target   string `json:"target,omitempty"`
		Role     string `json:"role,omitempty"`
		KeyEpoch int64  `json:"keyEpoch"`
		At       int64  `json:"at"`
	}{circleID, e.Seq, e.Actor, e.Action, e.Target, e.Role, e.KeyEpoch, e.At})
	return string(b)
}

// canonicalRosterString is the string a roster document's custodian
// signature covers (the founder or current admin's attestation that
// this exact history is the circle's).
func canonicalRosterString(d RosterDoc) string {
	b, _ := json.Marshal(struct {
		CircleID        string            `json:"circleId"`
		Name            string            `json:"name"`
		PublicMailbox   bool              `json:"publicMailbox"`
		Founder         string            `json:"founder"`
		Members         []RosterMember    `json:"members"`
		History         []MembershipEntry `json:"history"`
		MembershipEpoch int64             `json:"membershipEpoch"`
		KeyEpoch        int64             `json:"keyEpoch"`
		Seq             int64             `json:"seq"`
		UpdatedAt       int64             `json:"updatedAt"`
	}{d.CircleID, d.Name, d.PublicMailbox, d.Founder, d.Members, d.History, d.MembershipEpoch, d.KeyEpoch, d.Seq, d.UpdatedAt})
	return string(b)
}
