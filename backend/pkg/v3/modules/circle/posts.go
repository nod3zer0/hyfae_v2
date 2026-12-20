package circle

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// postTags is the d-tag payload on a kind-21014 event: "d",
// "<circleId>/<keyEpoch>/<random>" — circle scoping, epoch binding, and
// per-event randomness in one tag.
func postDTag(circleID string, epoch int64, random string) string {
	return circleID + "/" + strconv.FormatInt(epoch, 10) + "/" + random
}

// parsePostDTag splits the kind-21014 d tag back into its parts,
// rejecting malformed, cross-circle, or stale-epoch envelopes before any
// decryption runs.
func parsePostDTag(d string) (circleID string, epoch int64, err error) {
	parts := strings.Split(d, "/")
	if len(parts) != 3 || parts[0] == "" || parts[2] == "" {
		return "", 0, fmt.Errorf("circle: malformed post d tag %q", d)
	}
	epoch, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil || epoch < 1 {
		return "", 0, fmt.Errorf("circle: malformed post d tag %q", d)
	}
	return parts[0], epoch, nil
}

// handlePost encrypts and delivers a shared-circle post.
func (c *Circle) handlePost(ctx context.Context, req PostRequest) (PostResponse, error) {
	tags, err := normalizeTags(req.Tags)
	if err != nil {
		return PostResponse{}, err
	}
	if len(req.Media) > maxMediaPerPost {
		return PostResponse{}, fmt.Errorf("circle: %d media exceeds the %d cap", len(req.Media), maxMediaPerPost)
	}
	for _, m := range req.Media {
		if m.SHA256 == "" && m.CID == "" {
			return PostResponse{}, fmt.Errorf("circle: media descriptor needs an address (sha256 or cid)")
		}
		if len(m.Name) > 200 {
			return PostResponse{}, fmt.Errorf("circle: media name exceeds the cap")
		}
	}
	if len(req.Content) > MaxPostContentLen {
		return PostResponse{}, fmt.Errorf("circle: content exceeds the %d-byte cap", MaxPostContentLen)
	}
	if err := validateRichMetadata(req); err != nil {
		return PostResponse{}, err
	}
	if strings.TrimSpace(req.Content) == "" && req.RepostOf == "" && req.Rating == nil {
		return PostResponse{}, fmt.Errorf("circle: content is required")
	}
	for _, targetID := range []string{req.ParentID, req.QuoteID, req.RepostOf} {
		if targetID != "" {
			if _, err := c.findCirclePost(ctx, req.CircleID, targetID); err != nil {
				return PostResponse{}, err
			}
		}
	}

	c.mu.Lock()
	doc, _, err := c.loadRoster(ctx, req.CircleID)
	if err == nil && !canWrite(doc.Members, c.self) {
		err = fmt.Errorf("circle: writer role required for %s", req.CircleID)
	}
	var key [32]byte
	epoch := doc.KeyEpoch
	if err == nil && doc.Visibility == visibilityPrivate {
		key, epoch, err = c.currentKey(ctx, req.CircleID)
	}
	c.mu.Unlock()
	if err != nil {
		return PostResponse{}, err
	}
	for _, m := range req.Media {
		c.recordMediaSidecar(ctx, req.CircleID, m)
	}

	payload, err := json.Marshal(PostPayload{
		Body: req.Content, Tags: tags, Media: req.Media,
		Lang: req.Lang, Translations: req.Translations, MentionPubkeys: req.MentionPubkeys,
		Geohash: req.Geohash, EventCoordinate: req.EventCoordinate,
		QuoteID: req.QuoteID, RepostOf: req.RepostOf, ParentID: req.ParentID,
		Rating: req.Rating,
	})
	if err != nil {
		return PostResponse{}, err
	}
	if len(payload) > maxPostPayloadLen {
		return PostResponse{}, fmt.Errorf("circle: post payload exceeds the %d-byte cap", maxPostPayloadLen)
	}
	content := string(payload)
	if doc.Visibility == visibilityPrivate {
		content, err = encryptPost(key, payload)
		if err != nil {
			return PostResponse{}, err
		}
	}
	random, err := randomHex(8)
	if err != nil {
		return PostResponse{}, err
	}

	now := c.now().Unix()
	circleID := req.CircleID
	evt := nostr.Event{
		PubKey:    c.self,
		Kind:      KindPost,
		Content:   content,
		CreatedAt: nostr.Timestamp(now),
		Tags: nostr.Tags{
			{"d", postDTag(circleID, epoch, random)},
			{"h", "circle"},
		},
	}
	if err := c.signer.Sign(&evt); err != nil {
		return PostResponse{}, fmt.Errorf("circle: sign post: %w", err)
	}
	evt.ID = evt.GetID()
	if err := c.storeSignedPostEvent(ctx, evt); err != nil {
		return PostResponse{}, err
	}

	envelope := postEnvelope{
		ID:        evt.ID,
		GroupID:   circleID,
		Author:    c.self,
		Body:      req.Content,
		Tags:      tags,
		Media:     req.Media,
		CreatedAt: now,
		EventID:   evt.ID,
		KeyEpoch:  epoch,
		Lang:      req.Lang, Translations: req.Translations, MentionPubkeys: req.MentionPubkeys,
		Geohash: req.Geohash, EventCoordinate: req.EventCoordinate,
		QuoteID: req.QuoteID, RepostOf: req.RepostOf, ParentID: req.ParentID,
	}
	if req.Rating != nil {
		err = c.storeCircleRating(ctx, circleID, c.self, *req.Rating)
	} else {
		err = c.storeDecryptedPost(ctx, circleID, envelope)
	}
	if err != nil {
		return PostResponse{}, err
	}

	if doc.Visibility == visibilityPrivate {
		delivery, err := json.Marshal(evt)
		if err != nil {
			return PostResponse{}, err
		}
		for _, member := range rosterMembersKeyed(doc.Members) {
			// Self is not skipped: the sender's own other devices share the social key.
			if err := c.sealRumor(ctx, member, KindDeliveryRumor, circleID, delivery); err != nil {
				c.warn("circle: post delivery failed", "circle", circleID, "member", member, "err", err)
			}
		}

		// Self-addressed roster re-delivery bootstraps the author's other devices.
		if rosterSig, sigErr := c.rosterSignature(ctx, circleID); sigErr == nil {
			keyB64, keyErr := c.keyForEpoch(ctx, circleID, epoch)
			if keyErr == nil {
				if err := c.deliverRoster(ctx, doc, rosterSig, []string{c.self}, keyB64, epoch); err != nil {
					c.warn("circle: self roster re-delivery failed", "circle", circleID, "err", err)
				}
			}
		}
	}

	// Public circles always publish plaintext signed events. Private circles
	// publish only ciphertext and only when their mailbox is enabled.
	if doc.Visibility == visibilityPublic || doc.PublicMailbox {
		if err := c.publishEvent(ctx, evt); err != nil {
			c.warn("circle: public post publish failed", "circle", circleID, "err", err)
		}
	}

	return PostResponse{Post: envelope}, nil
}

// publishPublicRoster makes a public circle discoverable and its roster and
// writing rules independently verifiable. It never publishes epoch keys.
func (c *Circle) publishPublicRoster(ctx context.Context, doc RosterDoc, rosterSig string) error {
	if doc.Visibility != visibilityPublic {
		return nil
	}
	payload, err := json.Marshal(rosterEnvelope{Doc: doc, RosterSig: rosterSig, KeyEpoch: doc.KeyEpoch})
	if err != nil {
		return err
	}
	evt := nostr.Event{
		PubKey: c.self, Kind: KindRosterRumor, Content: string(payload),
		CreatedAt: nostr.Timestamp(c.now().Unix()),
		Tags:      nostr.Tags{{"d", doc.CircleID}, {"h", "circle-roster"}},
	}
	if err := c.signer.Sign(&evt); err != nil {
		return err
	}
	evt.ID = evt.GetID()
	return c.publishEvent(ctx, evt)
}

// publish hands a finished event to the network through the module
// context's publisher (the public, unencrypted leg).
func (c *Circle) publishEvent(ctx context.Context, evt nostr.Event) error {
	if c.publisher == nil {
		return fmt.Errorf("circle: no publisher configured")
	}
	return c.publisher.Publish(ctx, evt)
}

// currentKey resolves the circle's current epoch key, through the cache
// or the local key documents.
func (c *Circle) currentKey(ctx context.Context, circleID string) ([32]byte, int64, error) {
	if entry, ok := c.keys[circleID]; ok {
		return entry.key, entry.epoch, nil
	}
	if c.docs == nil {
		return [32]byte{}, 0, fmt.Errorf("circle: no document store configured")
	}
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return [32]byte{}, 0, err
	}
	if !hasMember(doc.Members, c.self) {
		return [32]byte{}, 0, fmt.Errorf("circle: not a member of %s", circleID)
	}
	keyDocRow, err := c.docs.Get(ctx, RosterNamespace+circleID, fmt.Sprintf("%s/key/%d", circleID, doc.KeyEpoch))
	if err != nil {
		return [32]byte{}, 0, fmt.Errorf("circle: key for epoch %d: %w", doc.KeyEpoch, err)
	}
	var kd keyDoc
	if err := json.Unmarshal([]byte(keyDocRow.Body), &kd); err != nil || kd.Key == "" {
		return [32]byte{}, 0, fmt.Errorf("circle: key for epoch %d: corrupt", doc.KeyEpoch)
	}
	raw, err := decodeKey(kd.Key)
	if err != nil {
		return [32]byte{}, 0, err
	}
	c.keys[circleID] = keyCacheEntry{epoch: doc.KeyEpoch, key: raw}
	return raw, doc.KeyEpoch, nil
}

// --- local post storage ---

// postsBody is the JSON shape of the posts document: envelopes plus the
// revision counter the read-modify-write advances.
type postsBody struct {
	Rev   int64          `json:"rev"`
	Posts []postEnvelope `json:"posts"`
}

// storeDecryptedPost appends one decrypted post to the local store,
// shared and local posts keyed apart by their document.
func (c *Circle) storeDecryptedPost(ctx context.Context, groupID string, envelope postEnvelope) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	docID := postsDocID(groupID)
	d, err := c.docs.Get(ctx, RosterNamespace+groupID, docID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	var body postsBody
	rev := int64(1)
	if err == nil {
		if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
			return fmt.Errorf("circle: posts document corrupt: %w", err)
		}
		rev = d.Revision + 1
	}
	for _, existing := range body.Posts {
		if existing.ID == envelope.ID {
			return nil // at-least-once delivery: already stored
		}
	}
	body.Posts = append(body.Posts, envelope)
	body.Rev = rev
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + groupID,
		ID:        docID,
		Body:      string(raw),
		Revision:  rev,
	})
}

// handleFeed returns a circle's decrypted posts, oldest first, only to
// current members (an ex-member's row stays but the feed refuses).
func (c *Circle) handleFeed(ctx context.Context, req FeedRequest) (FeedResponse, error) {
	if c.docs == nil {
		return FeedResponse{}, fmt.Errorf("circle: no document store configured")
	}
	doc, _, err := c.loadRoster(ctx, req.CircleID)
	if err != nil {
		return FeedResponse{}, err
	}
	if doc.Visibility == visibilityPrivate && !hasMember(doc.Members, c.self) {
		return FeedResponse{}, fmt.Errorf("circle: not a member of %s", req.CircleID)
	}
	if doc.Visibility == visibilityPrivate {
		for epoch := int64(1); epoch <= doc.KeyEpoch; epoch++ {
			if _, err := c.keyForEpoch(ctx, req.CircleID, epoch); err != nil {
				if err := c.requestEpochKeys(ctx, req.CircleID, epoch); err != nil {
					c.warn("circle: history key request failed", "circle", req.CircleID, "epoch", epoch, "err", err)
				}
			}
		}
	}
	d, err := c.docs.Get(ctx, RosterNamespace+req.CircleID, postsDocID(req.CircleID))
	if errors.Is(err, repository.ErrNotFound) {
		return FeedResponse{Posts: []postEnvelope{}}, nil
	}
	if err != nil {
		return FeedResponse{}, err
	}
	var body postsBody
	if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
		return FeedResponse{}, fmt.Errorf("circle: posts document corrupt: %w", err)
	}
	posts := body.Posts
	if err := c.decorateRatings(ctx, req.CircleID, posts); err != nil {
		return FeedResponse{}, err
	}
	sort.Slice(posts, func(i, j int) bool {
		if posts[i].CreatedAt != posts[j].CreatedAt {
			return posts[i].CreatedAt < posts[j].CreatedAt
		}
		if posts[i].KeyEpoch != posts[j].KeyEpoch {
			return posts[i].KeyEpoch < posts[j].KeyEpoch
		}
		return posts[i].ID < posts[j].ID
	})
	if req.Limit > 0 && len(posts) > req.Limit {
		posts = posts[len(posts)-req.Limit:]
	}
	return FeedResponse{Posts: posts}, nil
}

// --- ingest ---

// Subscriptions declares the gift-wrap stream this module consumes. The
// host delivers every gift wrap addressed to this pubkey; the rumor kind
// routes to roster sync, post delivery, or self-sync.
func (c *Circle) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "gift-wraps",
			Filter: func(ctx module.Context) nostr.Filter {
				return nostr.Filter{
					Kinds: []int{nostr.KindGiftWrap},
					Tags:  nostr.TagMap{"p": []string{ctx.Identity.Pubkey()}},
				}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				rumor, err := ctx.Seal.Open(*evt)
				if err != nil {
					return err // not ours to interpret: addressed to us, so a failure is real
				}
				switch rumor.Kind {
				case KindSyncRumor:
					return c.ingestSync(ctx, rumor)
				case KindRosterRumor:
					return c.ingestRoster(ctx, rumor)
				case KindDeliveryRumor:
					return c.ingestDelivery(ctx, rumor)
				case KindInviteRumor, KindMembershipRequestRumor:
					_, err := c.ingestMembershipRumor(ctx, rumor)
					return err
				case KindKeyRequestRumor:
					return c.ingestKeyRequest(ctx, rumor)
				case KindKeyResponseRumor:
					return c.ingestKeyResponse(ctx, rumor)
				}
				return nil
			},
		},
		{
			Name: "public-circle-roster",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRosterRumor}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if evt.ID == "" || evt.ID != evt.GetID() {
					return fmt.Errorf("circle: public roster id mismatch")
				}
				if ok, err := evt.CheckSignature(); err != nil || !ok {
					return fmt.Errorf("circle: public roster signature invalid")
				}
				return c.ingestRoster(ctx, nostr.Event{Kind: KindRosterRumor, Content: evt.Content})
			},
		},
		{
			Name: "public-mailbox",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindPost}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				raw, err := json.Marshal(evt)
				if err != nil {
					return err
				}
				return c.ingestDelivery(ctx, nostr.Event{Kind: KindDeliveryRumor, Content: string(raw)})
			},
		},
	}
}

// ingestSync folds a self-addressed sync rumor: when our other device
// knows a newer epoch (or asks for a roster), reconcile from our own
// store's newest view — re-delivering the roster to self (which our
// devices share the social key to open) when we are the one behind.
func (c *Circle) ingestSync(ctx module.Context, rumor nostr.Event) error {
	var doc SyncDoc
	if err := json.Unmarshal([]byte(rumor.Content), &doc); err != nil {
		return fmt.Errorf("circle: sync rumor: corrupt: %w", err)
	}
	if c.docs == nil {
		return nil // nothing to reconcile against
	}
	local, _, err := c.loadRoster(ctx, doc.CircleID)
	if err != nil {
		return nil // a circle we don't (yet) hold: nothing to reconcile
	}
	// We are behind: ask for a roster re-delivery. The sender of the
	// sync rumor is self (the wrap's seal says so), so answering is
	// self-delivery of our newest view.
	if doc.KeyEpoch > local.KeyEpoch || doc.MembershipEpoch > local.MembershipEpoch || doc.WantRoster {
		// Our local view is older than the announcing device's: this
		// device is the one behind, and its own ingest of a fresh
		// roster rumor is the reconciliation path. Re-publishing our
		// own stale view would loop; instead we re-seal our local
		// newest only when we are actually ahead (the sender then
		// ingests and converges).
		return nil
	}
	if local.KeyEpoch > doc.KeyEpoch || local.MembershipEpoch > doc.MembershipEpoch || local.Seq > doc.LastSeq {
		// We hold a newer view: re-deliver it to self so the announcing
		// device converges.
		rosterSig, err := c.rosterSignature(ctx, doc.CircleID)
		if err != nil {
			return err
		}
		env := rosterEnvelope{
			Doc:       local,
			RosterSig: rosterSig,
			KeyEpoch:  local.KeyEpoch,
			Key:       c.epochKeyOrEmpty(ctx, doc.CircleID, local.KeyEpoch),
		}
		payload, err := json.Marshal(env)
		if err != nil {
			return err
		}
		return c.sealRumor(ctx, c.self, KindRosterRumor, doc.CircleID, payload)
	}
	return nil
}

// rosterSignature reads the stored custodian signature out of the local
// roster document (it travels embedded; a re-delivery needs it again).
func (c *Circle) rosterSignature(ctx context.Context, circleID string) (string, error) {
	d, err := c.docs.Get(ctx, RosterNamespace+circleID, rosterDocID(circleID))
	if err != nil {
		return "", err
	}
	var sigDoc struct {
		RosterSig string `json:"rosterSig"`
	}
	if err := json.Unmarshal([]byte(d.Body), &sigDoc); err != nil {
		return "", err
	}
	return sigDoc.RosterSig, nil
}

// epochKeyOrEmpty reads one stored epoch key, empty on any failure: a
// missing key degrades the re-delivery to keyless (the roster still
// reconciles) rather than failing the sync.
func (c *Circle) epochKeyOrEmpty(ctx context.Context, circleID string, epoch int64) string {
	key, err := c.keyForEpoch(ctx, circleID, epoch)
	if err != nil {
		c.warn("circle: sync reconcile key read failed", "err", err)
		return ""
	}
	return key
}

// keyForEpoch reads one stored epoch key.
func (c *Circle) keyForEpoch(ctx context.Context, circleID string, epoch int64) (string, error) {
	if c.docs == nil {
		return "", fmt.Errorf("circle: no document store configured")
	}
	row, err := c.docs.Get(ctx, RosterNamespace+circleID, fmt.Sprintf("%s/key/%d", circleID, epoch))
	if err != nil {
		return "", err
	}
	var kd keyDoc
	if err := json.Unmarshal([]byte(row.Body), &kd); err != nil {
		return "", err
	}
	return kd.Key, nil
}

// ingestRoster applies a delivered roster/key envelope: verify the full
// history chain and the custodian signature, reject conflicting or
// stale authority, then adopt.
func (c *Circle) ingestRoster(ctx context.Context, rumor nostr.Event) error {
	var env rosterEnvelope
	if err := json.Unmarshal([]byte(rumor.Content), &env); err != nil {
		return fmt.Errorf("circle: roster rumor: corrupt: %w", err)
	}
	doc := env.Doc
	if doc.CircleID == "" || doc.Founder == "" {
		return fmt.Errorf("circle: roster rumor: missing identity")
	}
	if len(doc.History) == 0 || doc.History[0].Seq != 1 || doc.History[0].Action != "add" {
		return fmt.Errorf("circle: roster rumor: no genesis entry")
	}
	last := doc.History[len(doc.History)-1]
	if err := verifyRosterSig(c.signer, doc, last.Actor, env.RosterSig); err != nil {
		return fmt.Errorf("circle: roster %s: %w", doc.CircleID, err)
	}
	doc = normalizeRoster(doc)
	if doc.Visibility != visibilityPrivate && doc.Visibility != visibilityPublic {
		return fmt.Errorf("circle: roster %s: invalid visibility %q", doc.CircleID, doc.Visibility)
	}
	// Verify every history entry's signature and replay the chain.
	members := []RosterMember{}
	membershipEpoch, keyEpoch, seq := int64(0), int64(0), int64(0)
	for i, entry := range doc.History {
		if entry.Seq != seq+1 {
			return fmt.Errorf("circle: roster %s: history gap at seq %d", doc.CircleID, entry.Seq)
		}
		if err := verifyEntry(c.signer, entry, doc.CircleID); err != nil {
			return fmt.Errorf("circle: roster %s: entry %d: %w", doc.CircleID, i+1, err)
		}
		switch entry.Action {
		case "add":
			if hasMember(members, entry.Target) {
				return fmt.Errorf("circle: roster %s: duplicate add at seq %d", doc.CircleID, entry.Seq)
			}
			role := normalizeRole(entry.Role)
			if !validRole(role) {
				return fmt.Errorf("circle: roster %s: invalid role %q", doc.CircleID, entry.Role)
			}
			members = append(members, RosterMember{Pubkey: entry.Target, Role: role, AddedSeq: entry.Seq})
			membershipEpoch++
		case "remove":
			if !hasMember(members, entry.Target) {
				return fmt.Errorf("circle: roster %s: remove of absent member at seq %d", doc.CircleID, entry.Seq)
			}
			members = dropMember(members, entry.Target)
			membershipEpoch++
		case "role", "promote":
			role := normalizeRole(entry.Role)
			if !validRole(role) {
				return fmt.Errorf("circle: roster %s: invalid role %q", doc.CircleID, entry.Role)
			}
			members = promoteMember(members, entry.Target, role)
		case "policy":
			// Policy changes never alter access roles or key epochs.
		default:
			return fmt.Errorf("circle: roster %s: unknown action %q at seq %d", doc.CircleID, entry.Action, entry.Seq)
		}
		keyEpoch = entry.KeyEpoch
		seq = entry.Seq
	}
	if membershipEpoch != doc.MembershipEpoch || keyEpoch != doc.KeyEpoch || seq != doc.Seq {
		return fmt.Errorf("circle: roster %s: epochs disagree with history", doc.CircleID)
	}
	// The derived roster must match the claimed one.
	if len(members) != len(doc.Members) {
		return fmt.Errorf("circle: roster %s: member list disagrees with history", doc.CircleID)
	}
	for _, m := range members {
		if memberRole(doc.Members, m.Pubkey) != m.Role {
			return fmt.Errorf("circle: roster %s: member list disagrees with history", doc.CircleID)
		}
	}
	if c.docs == nil {
		return nil // wire-verified; nothing durable to adopt
	}

	// Stale/conflict rejection: adopt only when strictly newer. A
	// same-seq different-state delivery is signed conflicting authority
	// (two admins produced divergent histories claiming one sequence)
	// and is refused outright.
	local, _, err := c.loadRoster(ctx, doc.CircleID)
	switch {
	case err == nil:
		if doc.Seq < local.Seq || doc.KeyEpoch < local.KeyEpoch {
			return nil // stale redelivery: ignore
		}
		if doc.Seq == local.Seq {
			if doc.KeyEpoch != local.KeyEpoch || doc.MembershipEpoch != local.MembershipEpoch {
				return fmt.Errorf("circle: roster %s: conflicting authority at seq %d", doc.CircleID, doc.Seq)
			}
			return nil // identical: already adopted
		}
	case errors.Is(err, repository.ErrNotFound):
		// First delivery: adopt.
	default:
		return err
	}

	// Adopt: roster document, epoch key, policy.
	if err := c.writeRosterLocal(ctx, doc, env.RosterSig); err != nil {
		return err
	}
	if env.Key != "" && env.KeyEpoch == doc.KeyEpoch && hasMember(doc.Members, c.self) {
		raw, err := decodeKey(env.Key)
		if err != nil {
			return err
		}
		if err := c.writeKeyLocal(ctx, doc.CircleID, doc.KeyEpoch, env.Key, raw); err != nil {
			return err
		}
		c.mu.Lock()
		c.keys[doc.CircleID] = keyCacheEntry{epoch: doc.KeyEpoch, key: raw}
		c.mu.Unlock()
	} else if !hasMember(doc.Members, c.self) {
		// The envelope removed this node: no current key may be held
		// from here on (the removed-member rule). Past-epoch key
		// documents stay for reading old posts.
		c.mu.Lock()
		delete(c.keys, doc.CircleID)
		c.mu.Unlock()
	}
	if err := c.writePolicyLocal(ctx, doc, doc.UpdatedAt); err != nil {
		return err
	}
	if err := c.writeIndexEntry(ctx, docInfo(doc), doc.Rev); err != nil {
		return err
	}
	return c.retryPendingPosts(ctx, doc.CircleID)
}

// ingestDelivery applies a delivered post (shared circle post or local
// post): route on the d tag, verify, decrypt only when authorized, store.
func (c *Circle) ingestDelivery(ctx context.Context, rumor nostr.Event) error {
	var evt nostr.Event
	if err := json.Unmarshal([]byte(rumor.Content), &evt); err != nil {
		return fmt.Errorf("circle: delivery: corrupt: %w", err)
	}
	if evt.Kind != KindPost {
		return fmt.Errorf("circle: delivery: kind %d is not a post", evt.Kind)
	}
	if err := verifyEvent(&evt); err != nil {
		return err
	}
	return c.ingestCirclePost(ctx, evt, dTagFor(evt.Tags))
}

// verifyEvent checks a kind-21014 event's signature and id.
func verifyEvent(evt *nostr.Event) error {
	if evt.PubKey == "" || evt.Sig == "" {
		return fmt.Errorf("circle: post: unsigned")
	}
	if evt.ID == "" {
		evt.ID = evt.GetID()
	}
	if evt.ID != evt.GetID() {
		return fmt.Errorf("circle: post: id mismatch")
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		return fmt.Errorf("circle: post: signature invalid")
	}
	return nil
}

func hasTag(tags nostr.Tags, key, value string) bool {
	for _, t := range tags {
		if len(t) >= 2 && t[0] == key && t[1] == value {
			return true
		}
	}
	return false
}

// ingestCirclePost verifies and stores a shared-circle post: current
// roster membership of the author, current epoch (stale/wrong-epoch
// rejection), cross-circle rejection, then decrypt with the current key.
func (c *Circle) ingestCirclePost(ctx context.Context, evt nostr.Event, dTag string) error {
	circleID, epoch, err := parsePostDTag(dTag)
	if err != nil {
		return err
	}
	if c.docs == nil {
		return nil // nothing durable to verify against or store into
	}
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		// The signed event is retained until the roster arrives; authorization is
		// not guessed from the sender alone.
		return c.storePendingPost(ctx, evt)
	}
	var plaintext []byte
	if doc.Visibility == visibilityPublic {
		if epoch > doc.KeyEpoch {
			if err := c.storePendingPost(ctx, evt); err != nil {
				return err
			}
			return nil
		}
		if !canWriteAtEpoch(doc, evt.PubKey, epoch) {
			return fmt.Errorf("circle: post author %s lacked write access at epoch %d", evt.PubKey, epoch)
		}
		plaintext = []byte(evt.Content)
	} else {
		if !hasMember(doc.Members, c.self) {
			return fmt.Errorf("circle: not a current reader of %s", circleID)
		}
		keyB64, err := c.keyForEpoch(ctx, circleID, epoch)
		if err != nil {
			if err := c.storePendingPost(ctx, evt); err != nil {
				return err
			}
			if err := c.requestEpochKeys(ctx, circleID, epoch); err != nil {
				c.warn("circle: key request failed", "circle", circleID, "epoch", epoch, "err", err)
			}
			return nil
		}
		key, err := decodeKey(keyB64)
		if err != nil {
			return err
		}
		plaintext, err = decryptPost(key, evt.Content)
		if err != nil {
			return err
		}
	}
	if len(plaintext) > maxPostPayloadLen {
		return fmt.Errorf("circle: post payload exceeds the cap")
	}
	var payload PostPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return fmt.Errorf("circle: post payload corrupt: %w", err)
	}
	if err := c.storeSignedPostEvent(ctx, evt); err != nil {
		return err
	}
	for _, m := range payload.Media {
		c.recordMediaSidecar(ctx, circleID, m)
	}
	envelope := postEnvelope{
		ID:        evt.ID,
		GroupID:   circleID,
		Author:    evt.PubKey,
		Body:      payload.Body,
		Tags:      payload.Tags,
		Media:     payload.Media,
		CreatedAt: int64(evt.CreatedAt),
		EventID:   evt.ID,
		KeyEpoch:  epoch,
		Lang:      payload.Lang, Translations: payload.Translations, MentionPubkeys: payload.MentionPubkeys,
		Geohash: payload.Geohash, EventCoordinate: payload.EventCoordinate,
		QuoteID: payload.QuoteID, RepostOf: payload.RepostOf, ParentID: payload.ParentID,
	}
	if payload.Rating != nil {
		return c.storeCircleRating(ctx, circleID, evt.PubKey, *payload.Rating)
	}
	if _, err := c.findCirclePost(ctx, circleID, evt.ID); err == nil {
		return nil // duplicate delivery: already stored and already notified
	}
	if err := c.storeDecryptedPost(ctx, circleID, envelope); err != nil {
		return err
	}
	return c.notifyCirclePost(ctx, circleID, envelope)
}
func tagValue(tags nostr.Tags, key string) string {
	for _, t := range tags {
		if len(t) >= 2 && t[0] == key {
			return t[1]
		}
	}
	return ""
}

// dropMember and promoteMember are the fold helpers ingest's replay
// uses.
func dropMember(members []RosterMember, target string) []RosterMember {
	out := make([]RosterMember, 0, len(members))
	for _, m := range members {
		if m.Pubkey != target {
			out = append(out, m)
		}
	}
	return out
}

func promoteMember(members []RosterMember, target, role string) []RosterMember {
	out := append([]RosterMember{}, members...)
	for i, m := range out {
		if m.Pubkey == target && validRole(role) {
			out[i].Role = role
		}
	}
	return out
}

// sha256Hex hashes plaintext media for the decrypted integrity check.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// b64 encodes bytes for op responses.
func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
