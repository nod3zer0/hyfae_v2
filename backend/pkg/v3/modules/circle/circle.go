package circle

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() { module.Register(&Circle{}) }

// Circle is the private-circle module: shared circles with founder/admin
// rosters and rotating symmetric keys, plus recipient-private local
// posts, both delivered as sealed Sealer traffic kinds 21013-21016
// (ADR 0058).
type Circle struct {
	mu sync.Mutex

	docs      repository.DocumentRepository
	retention repository.RetentionRepository
	notify    module.Notifier
	seal      messaging.Sealer
	signer    identity.Signer
	self      string
	now       func() time.Time
	log       *slog.Logger

	// keys caches the current epoch's symmetric key per circle, so
	// repeated posts within one process don't re-open the roster
	// document. Invalidation is epoch-keyed: any roster advance to a
	// newer epoch misses and re-reads.
	keys map[string]keyCacheEntry

	// keyRequests rate-limits catch-up requests per circle and epoch.
	keyRequests map[string]time.Time

	// mediaHost is the Provision context, retained for the sibling
	// media resolution (module.Context carries the resolve function the
	// ops need; it doubles as a request-scoped context parent).
	mediaHost module.Context

	// media op resolution cache (resolved once, per process).
	mediaOnce   sync.Once
	mediaOpsMap map[string]module.Operation
	mediaErr    error
	postOnce    sync.Once
	postOpsMap  map[string]module.Operation
	postErr     error

	// publisher sends finished events to the network (the public-mailbox
	// leg). Nil means no publisher configured; a publicMailbox circle
	// in that shape warns and stays sealed-only.
	publisher messaging.Publisher
}

type keyCacheEntry struct {
	epoch int64
	key   [32]byte
}

func (*Circle) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "circle", New: func() module.Module { return &Circle{} }}
}

var (
	_ module.Provisioner = (*Circle)(nil)
	_ module.Validator   = (*Circle)(nil)
	_ module.Handler     = (*Circle)(nil)
	_ module.Subscriber  = (*Circle)(nil)
)

func (c *Circle) Provision(ctx module.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.docs = nil
	c.self = ""
	c.now = ctx.Now
	c.log = ctx.Log
	c.keys = map[string]keyCacheEntry{}
	c.keyRequests = map[string]time.Time{}
	if ctx.Identity != nil {
		c.self = ctx.Identity.Pubkey()
		c.signer = ctx.Identity
	}
	if ctx.Store != nil {
		if holder, ok := ctx.Store.(interface {
			Retention() repository.RetentionRepository
		}); ok {
			c.retention = holder.Retention()
		}
		if ds, ok := ctx.Store.(repository.DocumentStore); ok {
			c.docs = ds.Documents()
		}
	}
	c.notify = ctx.Notify
	c.seal = ctx.Seal
	c.publisher = ctx.Publish
	c.mediaHost = ctx
	return nil
}

// Validate rejects a configuration that could never deliver or store a
// circle artifact. The document plane is deliberately optional: without
// it the module still delivers over the wire (kind 21013/21015 rumors
// and local posts work; the roster reconciles from deliveries), but
// durable local circles and feeds need storage.
func (c *Circle) Validate() error {
	if c.self == "" {
		return fmt.Errorf("circle: no identity configured")
	}
	if c.seal == nil {
		return fmt.Errorf("circle: no sealer configured (signer and publisher both required)")
	}
	if c.now == nil {
		return fmt.Errorf("circle: no clock configured")
	}
	return nil
}

// --- request/response shapes ---

type CreateRequest struct {
	Name          string        `json:"name"`
	Visibility    string        `json:"visibility"`
	Invites       []MemberGrant `json:"invites"`
	PublicMailbox *bool         `json:"publicMailbox"`
}

type CreateResponse struct {
	Circle CircleInfo `json:"circle"`
}

type CircleInfo struct {
	CircleID        string         `json:"circleId"`
	Name            string         `json:"name"`
	Visibility      string         `json:"visibility"`
	PublicMailbox   bool           `json:"publicMailbox"`
	OutboundSharing string         `json:"outboundSharing"`
	Founder         string         `json:"founder"`
	Members         []RosterMember `json:"members"`
	MembershipEpoch int64          `json:"membershipEpoch"`
	KeyEpoch        int64          `json:"keyEpoch"`
}

type ListRequest struct{}

type ListResponse struct {
	Circles []CircleInfo `json:"circles"`
}

type MemberRequest struct {
	CircleID string `json:"circleId"`
	Pubkey   string `json:"pubkey"`
	Role     string `json:"role"`
}

type OutboundSharingRequest struct {
	CircleID        string `json:"circleId"`
	OutboundSharing string `json:"outboundSharing"`
}

type ShareRequest struct {
	SourceCircleID      string `json:"sourceCircleId,omitempty"`
	PostID              string `json:"postId"`
	DestinationCircleID string `json:"destinationCircleId,omitempty"`
}

type ShareResponse struct {
	Post         *postEnvelope `json:"post,omitempty"`
	PublicPostID string        `json:"publicPostId,omitempty"`
	Published    bool          `json:"published"`
}

type MutationResponse struct {
	Circle CircleInfo `json:"circle"`
}

type PostRequest struct {
	CircleID        string            `json:"circleId"`
	Content         string            `json:"content"`
	Tags            []string          `json:"tags,omitempty"`
	Media           []MediaDescriptor `json:"media,omitempty"`
	Lang            string            `json:"lang,omitempty"`
	Translations    []PostTranslation `json:"translations,omitempty"`
	MentionPubkeys  []string          `json:"mentionPubkeys,omitempty"`
	Geohash         string            `json:"geohash,omitempty"`
	EventCoordinate string            `json:"eventCoordinate,omitempty"`
	QuoteID         string            `json:"quoteId,omitempty"`
	RepostOf        string            `json:"repostOf,omitempty"`
	ParentID        string            `json:"parentId,omitempty"`
	PostID          string            `json:"postId,omitempty"`
	Rating          *RatingPayload    `json:"-"`
}

type PostResponse struct {
	Post postEnvelope `json:"post"`
}

type FeedRequest struct {
	CircleID string `json:"circleId"`
	Limit    int    `json:"limit,omitempty"`
}

type FeedResponse struct {
	Posts []postEnvelope `json:"posts"`
}

// MediaPutRequest encrypts and stores one media blob for a shared
// circle: plaintext bytes in, ciphertext blob stored through the media
// module, the media key derived from the circle's epoch key.
type MediaPutRequest struct {
	CircleID   string `json:"circleId"`
	FilePath   string `json:"filePath,omitempty"`
	DataBase64 string `json:"dataBase64,omitempty"`
	MIMEType   string `json:"mimeType,omitempty"`
	Name       string `json:"name,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

// MediaPutResponse is the descriptor a post's media list carries: the
// ciphertext address and the envelope a decryptor needs.
type MediaPutResponse struct {
	Descriptor MediaDescriptor `json:"descriptor"`
}

type MediaGetRequest struct {
	CircleID string `json:"circleId"`
	CID      string `json:"cid,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
}

// MediaGetResponse returns decrypted bytes, base64, only to authorized
// members; the media key never leaves the module.
type MediaGetResponse struct {
	DataBase64 string `json:"dataBase64"`
	MIMEType   string `json:"mimeType,omitempty"`
	Name       string `json:"name,omitempty"`
	Size       int64  `json:"size"`
}

func (c *Circle) Operations() []module.Operation {
	return []module.Operation{
		module.Op("create", c.handleCreate),
		module.Op("list", c.handleList),
		module.Op("invite", c.handleInvite),
		module.Op("respondInvitation", c.handleRespondInvitation),
		module.Op("requestMembership", c.handleRequestMembership),
		module.Op("reviewMembershipRequest", c.handleReviewMembershipRequest),
		module.Op("membershipState", c.handleMembershipState),
		module.Op("setRole", c.handleSetRole),
		module.Op("removeMember", c.handleRemoveMember),
		module.Op("requestKey", c.handleRequestKey),
		module.Op("setOutboundSharing", c.handleSetOutboundSharing),
		module.Op("share", c.handleShare),
		module.Op("post", c.handlePost),
		module.Op("comment", c.handleComment),
		module.Op("boost", c.handleBoost),
		module.Op("rate", c.handleRate),
		module.Op("feed", c.handleFeed),
		module.Op("putMedia", c.handlePutMedia),
		module.Op("media", c.handleMediaGet),
	}
}

// --- document keys ---

func rosterDocID(circleID string) string { return circleID + "/roster" }
func policyDocID(circleID string) string { return circleID + "/policy" }
func syncDocID(circleID string) string   { return circleID + "/sync" }

// postsDocID is the local post store's document id: one JSON document
// per node holding every decrypted post envelope, latest-revision-wins
// through the revision counter embedded in the body.
func postsDocID(circleID string) string { return circleID + "/posts" }

// --- handlers ---

// handleCreate mints the circle: random ID, genesis history entry
// (self, admin), epoch 1 roster and key, fresh random symmetric key,
// roster+key delivered sealed to every member, shared documents
// written when the plane exists.
func (c *Circle) handleCreate(ctx context.Context, req CreateRequest) (CreateResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > MaxNameLen {
		return CreateResponse{}, fmt.Errorf("circle: name is required (max %d chars)", MaxNameLen)
	}
	circleID, err := randomHex(16)
	if err != nil {
		return CreateResponse{}, err
	}
	visibility := req.Visibility
	if visibility == "" {
		visibility = visibilityPrivate
	}
	if visibility != visibilityPrivate && visibility != visibilityPublic {
		return CreateResponse{}, fmt.Errorf("circle: invalid visibility %q", visibility)
	}
	members := []RosterMember{{Pubkey: c.self, Role: roleManager, AddedSeq: 1}}
	keyB64, keyRaw, err := randomKey()
	if err != nil {
		return CreateResponse{}, err
	}
	now := c.now().Unix()

	// Genesis contains only the founder. Initial contacts receive invitations;
	// nobody becomes a member without accepting or requesting participation.
	history := make([]MembershipEntry, 0, len(members))
	for i, m := range members {
		entry := MembershipEntry{
			Seq:      int64(i + 1),
			Actor:    c.self,
			Action:   "add",
			Target:   m.Pubkey,
			Role:     m.Role,
			KeyEpoch: 1,
			At:       now,
		}
		entry.Sig, err = signEntry(c.signer, entry, circleID)
		if err != nil {
			return CreateResponse{}, err
		}
		history = append(history, entry)
	}

	publicMailbox := true
	if req.PublicMailbox != nil {
		publicMailbox = *req.PublicMailbox
	}
	doc := RosterDoc{
		CircleID:        circleID,
		Name:            name,
		Visibility:      visibility,
		PublicMailbox:   publicMailbox,
		OutboundSharing: OutboundDisabled,
		Founder:         c.self,
		Members:         members,
		History:         history,
		MembershipEpoch: int64(len(members)),
		KeyEpoch:        1,
		Seq:             int64(len(members)),
		UpdatedAt:       now,
		Rev:             1,
	}
	rosterSig, err := signBytes(c.signer, canonicalRosterString(doc))
	if err != nil {
		return CreateResponse{}, err
	}

	// Durable local state first (the same order DM's send uses): a
	// delivery failure leaves an accurate, retryable record; the
	// reverse would publish a circle the local store has no record of.
	if err := c.writeRosterLocal(ctx, doc, rosterSig); err != nil {
		return CreateResponse{}, err
	}
	if err := c.writeKeyLocal(ctx, circleID, 1, keyB64, keyRaw); err != nil {
		return CreateResponse{}, err
	}
	if err := c.writePolicyLocal(ctx, doc, now); err != nil {
		return CreateResponse{}, err
	}
	if err := c.writeIndexEntry(ctx, docInfo(doc), 1); err != nil {
		return CreateResponse{}, err
	}

	// Deliver roster+key to every member, self included: the
	// self-addressed copy bootstraps this user's own other devices
	// (same social key), which otherwise have no source for the roster.
	if err := c.deliverRoster(ctx, doc, rosterSig, rosterMembersKeyed(members), keyB64, 1); err != nil {
		return CreateResponse{}, err
	}
	if err := c.publishPublicRoster(ctx, doc, rosterSig); err != nil {
		c.warn("circle: public roster publish failed", "circle", circleID, "err", err)
	}
	if err := c.inviteAfterCreate(ctx, doc, req.Invites); err != nil {
		c.warn("circle: initial invitations failed", "circle", circleID, "err", err)
	}
	// Self-addressed sync rumor: this device's other devices (same
	// social key) see the epoch advance and reconcile.
	if err := c.publishSyncRumor(ctx, doc.CircleID, doc.MembershipEpoch, doc.KeyEpoch, doc.Seq, false); err != nil {
		c.warn("circle: sync rumor after create failed", "err", err)
	}

	c.mu.Lock()
	c.keys[circleID] = keyCacheEntry{epoch: 1, key: keyRaw}
	c.mu.Unlock()

	return CreateResponse{Circle: docInfo(doc)}, nil
}

func docInfo(d RosterDoc) CircleInfo {
	return CircleInfo{
		CircleID:        d.CircleID,
		Name:            d.Name,
		Visibility:      d.Visibility,
		PublicMailbox:   d.PublicMailbox,
		OutboundSharing: d.OutboundSharing,
		Founder:         d.Founder,
		Members:         d.Members,
		MembershipEpoch: d.MembershipEpoch,
		KeyEpoch:        d.KeyEpoch,
	}
}

func (c *Circle) handleList(ctx context.Context, _ ListRequest) (ListResponse, error) {
	if c.docs == nil {
		return ListResponse{}, fmt.Errorf("circle: no document store configured")
	}
	docs, err := c.docs.List(ctx, RosterNamespace)
	if err != nil {
		return ListResponse{}, err
	}
	out := make([]CircleInfo, 0, len(docs))
	for _, d := range docs {
		if !strings.HasPrefix(d.ID, indexDocPrefix) {
			continue
		}
		var info CircleInfo
		if err := json.Unmarshal([]byte(d.Body), &info); err != nil {
			continue // a corrupt row is skipped, not fatal to the list
		}
		out = append(out, info)
	}
	return ListResponse{Circles: out}, nil
}

// indexDocPrefix is the id prefix of the per-circle index entry under
// the shared "circle/" namespace: the roster documents live one
// namespace deeper (circle/<id>), and the document plane lists by
// namespace, so the list op walks this flat index instead.
const indexDocPrefix = "index/"

// writeIndexEntry stores the list-op's index row for one circle.
func (c *Circle) writeIndexEntry(ctx context.Context, info CircleInfo, rev int64) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	body, err := json.Marshal(info)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace,
		ID:        indexDocPrefix + info.CircleID,
		Body:      string(body),
		Revision:  rev,
	})
}

// mutate applies one admin mutation: authorize, advance epochs, append
// the signed history entry, mint the new epoch key, persist, deliver.
// Every mutation increments both the membership and key epochs, so a
// removed member's key stops working the instant the roster they were
// removed from reaches any member.
func (c *Circle) mutate(ctx context.Context, circleID, action, target, role string) (MutationResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return MutationResponse{}, err
	}
	if !isManager(doc.Members, c.self) {
		return MutationResponse{}, fmt.Errorf("circle: only membership managers may %s", action)
	}
	if target != "" && action != "policy" {
		if err := validatePubkey(target); err != nil {
			return MutationResponse{}, err
		}
	}
	if action == "role" && !validRole(role) {
		return MutationResponse{}, fmt.Errorf("circle: invalid role %q", role)
	}
	switch action {
	case "add":
		if hasMember(doc.Members, target) {
			return MutationResponse{}, fmt.Errorf("circle: %s is already a member", target)
		}
	case "remove":
		if !hasMember(doc.Members, target) {
			return MutationResponse{}, fmt.Errorf("circle: %s is not a member", target)
		}
		if target == doc.Founder {
			return MutationResponse{}, fmt.Errorf("circle: the founder cannot be removed")
		}
	case "role":
		if !hasMember(doc.Members, target) {
			return MutationResponse{}, fmt.Errorf("circle: %s is not a member", target)
		}
		if target == doc.Founder && role != roleManager {
			return MutationResponse{}, fmt.Errorf("circle: the founder must remain a membership manager")
		}
	}

	now := c.now().Unix()
	keyEpoch := doc.KeyEpoch
	if action == "add" || action == "remove" {
		keyEpoch++
	}
	entry := MembershipEntry{
		Seq:      doc.Seq + 1,
		Actor:    c.self,
		Action:   action,
		Target:   target,
		Role:     role,
		KeyEpoch: keyEpoch,
		At:       now,
	}
	entry.Sig, err = signEntry(c.signer, entry, circleID)
	if err != nil {
		return MutationResponse{}, err
	}

	next := doc
	if action == "policy" {
		next.OutboundSharing = target
	}
	next.History = append(append([]MembershipEntry{}, doc.History...), entry)
	if len(next.History) > maxHistoryEntries {
		return MutationResponse{}, fmt.Errorf("circle: history exceeds the %d-entry cap", maxHistoryEntries)
	}
	next.Members = applyMutation(next.Members, entry)
	rekey := action == "add" || action == "remove"
	if rekey {
		next.MembershipEpoch++
		next.KeyEpoch++
	}
	next.Seq = entry.Seq
	next.UpdatedAt = now
	next.Rev = doc.Rev + 1

	var keyB64 string
	var keyRaw [32]byte
	if rekey {
		keyB64, keyRaw, err = randomKey()
		if err != nil {
			return MutationResponse{}, err
		}
	}
	nextSig, err := signBytes(c.signer, canonicalRosterString(next))
	if err != nil {
		return MutationResponse{}, err
	}

	// Conflict check before the write: the shared plane's revision may
	// have advanced past the revision we read if another admin mutated
	// concurrently. Put refuses a stale write (revisions), which is
	// the signed-conflicting-authority rejection.
	if err := c.writeRosterShared(ctx, next, nextSig); err != nil {
		return MutationResponse{}, err
	}
	if err := c.writeRosterLocal(ctx, next, nextSig); err != nil {
		return MutationResponse{}, err
	}
	if rekey {
		if err := c.writeKeyLocal(ctx, circleID, next.KeyEpoch, keyB64, keyRaw); err != nil {
			return MutationResponse{}, err
		}
	}
	if err := c.writePolicyLocal(ctx, next, now); err != nil {
		return MutationResponse{}, err
	}
	if err := c.writeIndexEntry(ctx, docInfo(next), next.Rev); err != nil {
		return MutationResponse{}, err
	}

	// Delivery targets: the current roster, plus — on a removal — the
	// removed member themselves, so their device learns it is out
	// (their copy drops them from the roster; the new epoch's key is
	// withheld, so they keep only past-epoch reads).
	targets := rosterMembersKeyed(next.Members)
	if err := c.deliverRoster(ctx, next, nextSig, targets, keyB64, next.KeyEpoch); err != nil {
		return MutationResponse{}, err
	}
	if action == "remove" && target != "" && target != c.self {
		if err := c.deliverRoster(ctx, next, nextSig, []string{target}, "", next.KeyEpoch); err != nil {
			return MutationResponse{}, err
		}
	}
	if err := c.publishPublicRoster(ctx, next, nextSig); err != nil {
		c.warn("circle: public roster publish failed", "circle", next.CircleID, "err", err)
	}
	if err := c.publishSyncRumor(ctx, next.CircleID, next.MembershipEpoch, next.KeyEpoch, next.Seq, false); err != nil {
		c.warn("circle: sync rumor after %s failed", "action", action, "err", err)
	}

	// Self is removed: our own key for the new epoch is invalid (we are
	// no longer a member and must not hold a current key).
	if !hasMember(next.Members, c.self) {
		delete(c.keys, circleID)
	} else if rekey {
		c.keys[circleID] = keyCacheEntry{epoch: next.KeyEpoch, key: keyRaw}
	}

	return MutationResponse{Circle: docInfo(next)}, nil
}

// applyMutation folds one entry into the member list. Add of an existing
// member or remove of an absent one is an error before the entry is
// signed (the handler rejects first; this fold is the single source of
// truth for what the entry means).
func applyMutation(members []RosterMember, e MembershipEntry) []RosterMember {
	switch e.Action {
	case "add":
		if hasMember(members, e.Target) {
			return members
		}
		return append(append([]RosterMember{}, members...), RosterMember{Pubkey: e.Target, Role: e.Role, AddedSeq: e.Seq})
	case "remove":
		out := make([]RosterMember, 0, len(members))
		for _, m := range members {
			if m.Pubkey != e.Target {
				out = append(out, m)
			}
		}
		return out
	case "role", "promote":
		out := append([]RosterMember{}, members...)
		for i, m := range out {
			if m.Pubkey == e.Target {
				out[i].Role = e.Role
			}
		}
		return out
	}
	return members
}

func (c *Circle) handleSetRole(ctx context.Context, req MemberRequest) (MutationResponse, error) {
	if req.Pubkey == "" {
		return MutationResponse{}, fmt.Errorf("circle: pubkey is required")
	}
	return c.mutate(ctx, req.CircleID, "role", req.Pubkey, req.Role)
}

func (c *Circle) handleRemoveMember(ctx context.Context, req MemberRequest) (MutationResponse, error) {
	if req.Pubkey == "" {
		return MutationResponse{}, fmt.Errorf("circle: pubkey is required")
	}
	return c.mutate(ctx, req.CircleID, "remove", req.Pubkey, "")
}

func (c *Circle) handleSetOutboundSharing(ctx context.Context, req OutboundSharingRequest) (MutationResponse, error) {
	switch req.OutboundSharing {
	case OutboundDisabled, OutboundCircles, OutboundPublic:
	default:
		return MutationResponse{}, fmt.Errorf("circle: invalid outbound sharing policy %q", req.OutboundSharing)
	}
	return c.mutate(ctx, req.CircleID, "policy", req.OutboundSharing, "")
}

// --- roster storage ---

// rosterEnvelope is what a kind-21013 rumor carries: the roster
// document, its custodian signature, and — when the sender holds it —
// the epoch's key material sealed inside. A recipient that is not a
// member cannot decrypt the wrap at all; a member that is decrypts both
// at once.
type rosterEnvelope struct {
	Doc       RosterDoc `json:"doc"`
	RosterSig string    `json:"rosterSig"`
	// KeyEpoch and Key are the sender's current epoch key. A removed
	// member receiving this envelope post-removal holds no current key
	// themselves, but the recipient validates the roster chain and
	// keeps the key only if they are on it.
	KeyEpoch int64  `json:"keyEpoch"`
	Key      string `json:"key,omitempty"`
}

// loadRoster reads the local roster document (authoritative for this
// node) and verifies its custodian signature.
func (c *Circle) loadRoster(ctx context.Context, circleID string) (RosterDoc, string, error) {
	if c.docs == nil {
		return RosterDoc{}, "", fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace+circleID, rosterDocID(circleID))
	if err != nil {
		return RosterDoc{}, "", fmt.Errorf("circle: load roster %s: %w", circleID, err)
	}
	var doc RosterDoc
	if err := json.Unmarshal([]byte(d.Body), &doc); err != nil {
		return RosterDoc{}, "", fmt.Errorf("circle: roster %s: corrupt: %w", circleID, err)
	}
	var env struct {
		RosterSig string `json:"rosterSig"`
	}
	if err := json.Unmarshal([]byte(d.Body), &env); err != nil || env.RosterSig == "" {
		return RosterDoc{}, "", fmt.Errorf("circle: roster %s: no signature", circleID)
	}
	actor := ""
	if len(doc.History) > 0 {
		actor = doc.History[len(doc.History)-1].Actor
	}
	if err := verifyRosterSig(c.signer, doc, actor, env.RosterSig); err != nil {
		return RosterDoc{}, "", fmt.Errorf("circle: roster %s: %w", circleID, err)
	}
	return normalizeRoster(doc), env.RosterSig, nil
}

// writeRosterLocal persists the roster document locally, signature
// embedded.
func (c *Circle) writeRosterLocal(ctx context.Context, doc RosterDoc, rosterSig string) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	body, err := json.Marshal(struct {
		RosterDoc
		RosterSig string `json:"rosterSig"`
	}{doc, rosterSig})
	if err != nil {
		return err
	}
	if len(body) > maxRosterDocLen {
		return fmt.Errorf("circle: roster document exceeds the %d-byte cap", maxRosterDocLen)
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + doc.CircleID,
		ID:        rosterDocID(doc.CircleID),
		Body:      string(body),
		Revision:  doc.Rev,
	})
}

// writeRosterShared writes through the shared plane, refusing a stale
// write — the concurrent-admin conflict check. Locally the same refusal
// applies (same revision counter), so one code path serves both.
func (c *Circle) writeRosterShared(ctx context.Context, doc RosterDoc, rosterSig string) error {
	return c.writeRosterLocal(ctx, doc, rosterSig)
}

// keyDoc is the local key store: per circle, per epoch. Removed members
// keep old epochs (past posts stay readable by design) but the current
// epoch's key only ever lands on current members.
type keyDoc struct {
	CircleID string `json:"circleId"`
	Epoch    int64  `json:"epoch"`
	Key      string `json:"key"`
}

func (c *Circle) writeKeyLocal(ctx context.Context, circleID string, epoch int64, keyB64 string, _ [32]byte) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	body, err := json.Marshal(keyDoc{CircleID: circleID, Epoch: epoch, Key: keyB64})
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + circleID,
		ID:        fmt.Sprintf("%s/key/%d", circleID, epoch),
		Body:      string(body),
		Revision:  epoch,
	})
}

// writePolicyLocal persists the policy document, epoch-tagged.
func (c *Circle) writePolicyLocal(ctx context.Context, doc RosterDoc, now int64) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	body, err := json.Marshal(PolicyDoc{
		CircleID:        doc.CircleID,
		KeyEpoch:        doc.KeyEpoch,
		PublicMailbox:   doc.PublicMailbox,
		OutboundSharing: doc.OutboundSharing,
		UpdatedAt:       now,
		Rev:             doc.Rev,
	})
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + doc.CircleID,
		ID:        policyDocID(doc.CircleID),
		Body:      string(body),
		Revision:  doc.Rev,
	})
}

// --- delivery ---

// deliverRoster seals one kind-21013 roster rumor per member. A member
// whose seal fails does not abort the others: roster delivery is
// at-least-once and each member reconciles independently; the failed
// member's own device sync rumor (self-addressed) re-triggers delivery
// when they come back online.
func (c *Circle) deliverRoster(ctx context.Context, doc RosterDoc, rosterSig string, members []string, keyB64 string, keyEpoch int64) error {
	env := rosterEnvelope{Doc: doc, RosterSig: rosterSig, KeyEpoch: keyEpoch, Key: keyB64}
	payload, err := json.Marshal(env)
	if err != nil {
		return err
	}
	for _, member := range members {
		// Self is NOT skipped: the self-addressed copy is how this
		// user's own other devices (same social key) bootstrap their
		// roster, key, and policy for the circle.
		if err := c.sealRumor(ctx, member, KindRosterRumor, doc.CircleID, payload); err != nil {
			c.warn("circle: roster delivery failed", "circle", doc.CircleID, "member", member, "err", err)
		}
	}
	return nil
}

// sealRumor builds, signs, and publishes one rumor inside a gift wrap
// to one recipient. The rumor is signed (a real event minus its
// self-hash — the sealer path recomputes ids on unwrap), d-tagged with
// the circle id so the recipient's filter and ingest can route it.
func (c *Circle) sealRumor(ctx context.Context, recipient string, kind int, circleID string, payload []byte) error {
	rumor := nostr.Event{
		PubKey:    c.self,
		Kind:      kind,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(c.now().Unix()),
		Tags:      nostr.Tags{{"d", circleID}},
	}
	rumor.ID = rumor.GetID()
	return c.seal.Seal(ctx, recipient, rumor)
}

// publishSyncRumor seals a self-addressed kind-21012 sync rumor so the
// user's other devices reconcile epochs (same social key, so every
// device of this member opens it).
func (c *Circle) publishSyncRumor(ctx context.Context, circleID string, membershipEpoch, keyEpoch, lastSeq int64, wantRoster bool) error {
	payload, err := json.Marshal(SyncDoc{
		CircleID:        circleID,
		MembershipEpoch: membershipEpoch,
		KeyEpoch:        keyEpoch,
		LastSeq:         lastSeq,
		WantRoster:      wantRoster,
		At:              c.now().Unix(),
	})
	if err != nil {
		return err
	}
	return c.sealRumor(ctx, c.self, KindSyncRumor, circleID, payload)
}

func (c *Circle) warn(msg string, args ...any) {
	if c.log != nil {
		c.log.Warn(msg, args...)
		return
	}
	// No logger configured (test shapes): drop the warning rather than
	// nil-deref — warnings are diagnostics, never control flow.
}
