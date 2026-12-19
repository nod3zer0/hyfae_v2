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
	"time"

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
	circleID := req.CircleID
	key, epoch, err := c.currentKey(ctx, circleID)
	c.mu.Unlock()
	if err != nil {
		return PostResponse{}, err
	}
	for _, m := range req.Media {
		c.recordMediaSidecar(ctx, circleID, m)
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
	content, err := encryptPost(key, payload)
	if err != nil {
		return PostResponse{}, err
	}
	random, err := randomHex(8)
	if err != nil {
		return PostResponse{}, err
	}

	now := c.now().Unix()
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

	// Deliver the whole signed event, encrypted per member, through
	// kind 21015 rumors. Recipients verify the roster, the signature,
	// the epoch, and decrypt.
	delivery, err := json.Marshal(evt)
	if err != nil {
		return PostResponse{}, err
	}
	doc, _, loadErr := c.loadRoster(ctx, circleID)
	if loadErr != nil {
		return PostResponse{}, loadErr
	}
	if !hasMember(doc.Members, c.self) {
		return PostResponse{}, fmt.Errorf("circle: not a member of %s", circleID)
	}
	for _, member := range rosterMembersKeyed(doc.Members) {
		// Self is not skipped: the sender's own other devices (same
		// social key) must receive the delivery, or a post composed on
		// one device would never appear on the rest.
		if err := c.sealRumor(ctx, member, KindDeliveryRumor, circleID, delivery); err != nil {
			c.warn("circle: post delivery failed", "circle", circleID, "member", member, "err", err)
		}
	}

	// Self-addressed roster re-delivery: the sender's own other devices
	// share the social key, so a device that has never seen this circle
	// bootstraps its roster, key, and policy from this sealed rumor.
	if rosterSig, sigErr := c.rosterSignature(ctx, circleID); sigErr == nil {
		keyB64, keyErr := c.keyForEpoch(ctx, circleID, epoch)
		if keyErr == nil {
			if err := c.deliverRoster(ctx, doc, rosterSig, []string{c.self}, keyB64, epoch); err != nil {
				c.warn("circle: self roster re-delivery failed", "circle", circleID, "err", err)
			}
		}
	}

	// Public mailbox: the encrypted signed event itself goes to relays
	// — ciphertext only, decryptable by epoch-key holders. False means
	// no public relay publication, byte-for-byte.
	if doc.PublicMailbox {
		if err := c.publishEvent(ctx, evt); err != nil {
			c.warn("circle: public mailbox publish failed", "circle", circleID, "err", err)
		}
	}

	return PostResponse{Post: envelope}, nil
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
	if !hasMember(doc.Members, c.self) {
		return FeedResponse{}, fmt.Errorf("circle: not a member of %s", req.CircleID)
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
	sort.Slice(posts, func(i, j int) bool { return posts[i].CreatedAt < posts[j].CreatedAt })
	if req.Limit > 0 && len(posts) > req.Limit {
		posts = posts[len(posts)-req.Limit:]
	}
	return FeedResponse{Posts: posts}, nil
}

// --- local posts ---

// handlePublishLocal delivers a recipient-private local post: per-post
// key, per-recipient sealed deliveries, media encrypted under
// per-media keys carried inside the encrypted payload. No shared roster,
// no common feed, no recipient list in any payload.
func (c *Circle) handlePublishLocal(ctx context.Context, req LocalPublishRequest) (LocalPublishResponse, error) {
	groupID := strings.TrimSpace(req.GroupID)
	if groupID == "" {
		return LocalPublishResponse{}, fmt.Errorf("circle: groupId is required")
	}
	if len(groupID) > 200 {
		return LocalPublishResponse{}, fmt.Errorf("circle: groupId exceeds the cap")
	}
	groupName := strings.TrimSpace(req.GroupName)
	if len(groupName) > MaxNameLen {
		return LocalPublishResponse{}, fmt.Errorf("circle: groupName exceeds the %d-char cap", MaxNameLen)
	}
	if len(req.Content) > MaxPostContentLen {
		return LocalPublishResponse{}, fmt.Errorf("circle: content exceeds the %d-byte cap", MaxPostContentLen)
	}
	if err := validateRichMetadata(PostRequest{
		Content: req.Content, Lang: req.Lang, Translations: req.Translations, MentionPubkeys: req.MentionPubkeys,
		Geohash: req.Geohash, EventCoordinate: req.EventCoordinate,
		QuoteID: req.QuoteID, RepostOf: req.RepostOf,
	}); err != nil {
		return LocalPublishResponse{}, err
	}
	if strings.TrimSpace(req.Content) == "" && req.RepostOf == "" {
		return LocalPublishResponse{}, fmt.Errorf("circle: content is required")
	}
	tags, err := normalizeTags(req.Tags)
	if err != nil {
		return LocalPublishResponse{}, err
	}
	if len(req.Recipients) == 0 {
		return LocalPublishResponse{}, fmt.Errorf("circle: recipients is required")
	}
	if len(req.Recipients) > maxRecipients {
		return LocalPublishResponse{}, fmt.Errorf("circle: %d recipients exceeds the %d cap", len(req.Recipients), maxRecipients)
	}
	seen := map[string]struct{}{}
	recipients := make([]string, 0, len(req.Recipients))
	for _, pk := range req.Recipients {
		if err := validatePubkey(pk); err != nil {
			return LocalPublishResponse{}, err
		}
		if _, dup := seen[pk]; dup {
			continue
		}
		seen[pk] = struct{}{}
		recipients = append(recipients, pk)
	}

	// Media: encrypt each attachment under its own random per-media
	// key, store the ciphertext blob through the media module, and put
	// the key inside the encrypted payload — never on the wire in the
	// clear, never in a descriptor a bystander sees.
	media := make([]MediaDescriptor, 0, len(req.Media))
	for i, in := range req.Media {
		desc, err := c.putLocalMedia(ctx, groupID, in)
		if err != nil {
			return LocalPublishResponse{}, fmt.Errorf("circle: media %d: %w", i, err)
		}
		media = append(media, desc)
	}

	postKeyB64, postKeyRaw, err := randomKey()
	if err != nil {
		return LocalPublishResponse{}, err
	}
	payload, err := json.Marshal(LocalPostPayload{
		Body: req.Content, Tags: tags, Media: media, GroupName: groupName,
		Lang: req.Lang, Translations: req.Translations, MentionPubkeys: req.MentionPubkeys,
		Geohash: req.Geohash, EventCoordinate: req.EventCoordinate,
		QuoteID: req.QuoteID, RepostOf: req.RepostOf,
	})
	if err != nil {
		return LocalPublishResponse{}, err
	}
	if len(payload) > maxPostPayloadLen {
		return LocalPublishResponse{}, fmt.Errorf("circle: post payload exceeds the %d-byte cap", maxPostPayloadLen)
	}
	content, err := encryptPost(postKeyRaw, payload)
	if err != nil {
		return LocalPublishResponse{}, err
	}

	now := c.now().Unix()
	// The per-post group id scopes the private feed without implying a
	// shared roster: every delivery carries the same label, no
	// recipient can infer the others from it.
	perPostGroup := groupID
	rumor := nostr.Event{
		PubKey:    c.self,
		Kind:      KindPost, // rumor kind inside the wrap; content is ciphertext under the per-post key
		Content:   content,
		CreatedAt: nostr.Timestamp(now),
		Tags: nostr.Tags{
			{"d", perPostGroup},
			{"h", "circle-local"},
			{"key", postKeyB64}, // inside the sealed gift wrap only: never public, per-post
		},
	}
	rumor.ID = rumor.GetID()
	delivery, err := json.Marshal(rumor)
	if err != nil {
		return LocalPublishResponse{}, err
	}

	envelope := postEnvelope{
		ID:        rumor.ID,
		GroupID:   groupID,
		GroupName: groupName,
		Local:     true,
		Author:    c.self,
		Body:      req.Content,
		Tags:      tags,
		Media:     media,
		CreatedAt: now,
		EventID:   rumor.ID,
		Lang:      req.Lang, Translations: req.Translations, MentionPubkeys: req.MentionPubkeys,
		Geohash: req.Geohash, EventCoordinate: req.EventCoordinate,
		QuoteID: req.QuoteID, RepostOf: req.RepostOf,
	}
	if err := c.storeLocalPost(ctx, envelope); err != nil {
		return LocalPublishResponse{}, err
	}

	for _, recipient := range recipients {
		if err := c.sealRumor(ctx, recipient, KindDeliveryRumor, groupID, delivery); err != nil {
			c.warn("circle: local post delivery failed", "group", groupID, "member", recipient, "err", err)
		}
	}
	// Self-delivery: the sender's own devices receive the same sealed
	// delivery (same social key), so the private feed is uniform
	// across devices.
	if err := c.sealRumor(ctx, c.self, KindDeliveryRumor, groupID, delivery); err != nil {
		c.warn("circle: local post self-delivery failed", "group", groupID, "err", err)
	}

	return LocalPublishResponse{Post: envelope}, nil
}

// handleLocalFeed returns the delivered local posts, newest first,
// optionally scoped to one group. No recipient list is returned because
// none was ever recorded.
func (c *Circle) handleLocalFeed(ctx context.Context, req LocalFeedRequest) (LocalFeedResponse, error) {
	if c.docs == nil {
		return LocalFeedResponse{}, fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace, localDocID())
	if errors.Is(err, repository.ErrNotFound) {
		return LocalFeedResponse{Posts: []localEnvelope{}}, nil
	}
	if err != nil {
		return LocalFeedResponse{}, err
	}
	var body struct {
		Posts []deliveredLocal `json:"posts"`
	}
	if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
		return LocalFeedResponse{}, fmt.Errorf("circle: local posts document corrupt: %w", err)
	}
	posts := make([]localEnvelope, 0, len(body.Posts))
	for _, dp := range body.Posts {
		if req.GroupID != "" && dp.Post.GroupID != req.GroupID {
			continue
		}
		posts = append(posts, localEnvelope{
			ID:          dp.Post.ID,
			GroupID:     dp.Post.GroupID,
			GroupName:   dp.Post.GroupName,
			Author:      dp.Post.Author,
			Body:        dp.Post.Body,
			Tags:        dp.Post.Tags,
			Media:       dp.Post.Media,
			CreatedAt:   dp.Post.CreatedAt,
			DeliveredAt: dp.DeliveredAt,
			Lang:        dp.Post.Lang, Translations: dp.Post.Translations, MentionPubkeys: dp.Post.MentionPubkeys,
			Geohash: dp.Post.Geohash, EventCoordinate: dp.Post.EventCoordinate,
			QuoteID: dp.Post.QuoteID, RepostOf: dp.Post.RepostOf,
			ParentID: dp.Post.ParentID,
		})
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].CreatedAt < posts[j].CreatedAt })
	if req.Limit > 0 && len(posts) > req.Limit {
		posts = posts[len(posts)-req.Limit:]
	}
	return LocalFeedResponse{Posts: posts}, nil
}

// deliveredLocal is one local post delivery as stored: the envelope plus
// when this node received it. Deliveries collapse on the post id; no
// recipient list is recorded anywhere.
type deliveredLocal struct {
	Post        postEnvelope `json:"post"`
	DeliveredAt time.Time    `json:"deliveredAt"`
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
				}
				return nil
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
			role := entry.Role
			if role != admin && role != member {
				role = member
			}
			members = append(members, RosterMember{Pubkey: entry.Target, Role: role, AddedSeq: entry.Seq})
			membershipEpoch++
		case "remove":
			if !hasMember(members, entry.Target) {
				return fmt.Errorf("circle: roster %s: remove of absent member at seq %d", doc.CircleID, entry.Seq)
			}
			members = dropMember(members, entry.Target)
			membershipEpoch++
		case "promote":
			members = promoteMember(members, entry.Target, entry.Role)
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
	// The last entry's actor signed the roster document.
	last := doc.History[len(doc.History)-1]
	if err := verifyRosterSig(c.signer, doc, last.Actor, env.RosterSig); err != nil {
		return fmt.Errorf("circle: roster %s: %w", doc.CircleID, err)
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
	return nil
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
	// The gift wrap's seal already authenticates the sender (GiftUnwrap
	// verified the seal's signature and restored rumor.PubKey from it).
	// A shared-circle post is additionally a signed kind-21014 event —
	// its own schnorr signature is checked, because a publicMailbox
	// copy may circulate outside any wrap. A local post is NOT a signed
	// event (it is a per-post-key payload whose integrity is the AEAD's
	// and whose sender is the seal) — signature checks do not apply.
	isLocal := hasTag(evt.Tags, "h", "circle-local")
	if !isLocal {
		if err := verifyEvent(&evt); err != nil {
			return err
		}
	}
	group := dTagFor(evt.Tags)
	if isLocal {
		return c.ingestLocalPost(ctx, evt, group)
	}
	return c.ingestCirclePost(ctx, evt, group)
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
		// A circle we hold no roster for: we cannot authorize the
		// author, so we cannot store the post. Sync will deliver the
		// roster eventually.
		return nil
	}
	// Current roster only: an author removed before this post's epoch
	// is unauthorized by construction.
	if !hasMember(doc.Members, evt.PubKey) {
		return fmt.Errorf("circle: post author %s is not a current member of %s", evt.PubKey, circleID)
	}
	// Epoch gating: strictly current. An old-epoch post arriving after
	// a rekey is stale — the sender had the pre-removal key, and
	// post-removal messages must never decrypt on current members'
	// devices.
	if epoch != doc.KeyEpoch {
		return fmt.Errorf("circle: post epoch %d is not current (%d)", epoch, doc.KeyEpoch)
	}
	key, _, err := c.currentKey(ctx, circleID)
	if err != nil {
		return err
	}
	plaintext, err := decryptPost(key, evt.Content)
	if err != nil {
		return err
	}
	if len(plaintext) > maxPostPayloadLen {
		return fmt.Errorf("circle: post payload exceeds the cap")
	}
	var payload PostPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return fmt.Errorf("circle: post payload corrupt: %w", err)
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
	return c.storeDecryptedPost(ctx, circleID, envelope)
}

// storeLocalPost stores one sender- or recipient-side local delivery in the
// same namespace and {post, deliveredAt} shape localFeed reads.
func (c *Circle) storeLocalPost(ctx context.Context, envelope postEnvelope) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace, localDocID())
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	var body struct {
		Rev   int64            `json:"rev"`
		Posts []deliveredLocal `json:"posts"`
	}
	rev := int64(1)
	if err == nil {
		if err := json.Unmarshal([]byte(d.Body), &body); err != nil {
			return fmt.Errorf("circle: local posts document corrupt: %w", err)
		}
		rev = d.Revision + 1
	}
	for _, existing := range body.Posts {
		if existing.Post.ID == envelope.ID {
			return nil
		}
	}
	for _, m := range envelope.Media {
		c.recordLocalMediaDescriptor(ctx, envelope.GroupID, m)
	}
	body.Posts = append(body.Posts, deliveredLocal{Post: envelope, DeliveredAt: c.now()})
	body.Rev = rev
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace,
		ID:        localDocID(),
		Body:      string(raw),
		Revision:  rev,
	})
}

// ingestLocalPost stores a delivered local post: decrypt with the
// per-post key carried inside the sealed wrap, verify, store keyed by
// the per-post group. No roster, no circle epoch, no recipient list.
func (c *Circle) ingestLocalPost(ctx context.Context, evt nostr.Event, group string) error {
	if group == "" {
		return fmt.Errorf("circle: local post: missing group d tag")
	}
	keyB64 := tagValue(evt.Tags, "key")
	if keyB64 == "" {
		return fmt.Errorf("circle: local post: missing per-post key")
	}
	postKey, err := decodeKey(keyB64)
	if err != nil {
		return err
	}
	plaintext, err := decryptPost(postKey, evt.Content)
	if err != nil {
		return err
	}
	if len(plaintext) > maxPostPayloadLen {
		return fmt.Errorf("circle: post payload exceeds the cap")
	}
	var payload LocalPostPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return fmt.Errorf("circle: post payload corrupt: %w", err)
	}
	envelope := postEnvelope{
		ID:        evt.ID,
		GroupID:   group,
		GroupName: payload.GroupName,
		Author:    evt.PubKey,
		Body:      payload.Body,
		Tags:      payload.Tags,
		Media:     payload.Media,
		CreatedAt: int64(evt.CreatedAt),
		EventID:   evt.ID,
		Lang:      payload.Lang, Translations: payload.Translations, MentionPubkeys: payload.MentionPubkeys,
		Geohash: payload.Geohash, EventCoordinate: payload.EventCoordinate,
		QuoteID: payload.QuoteID, RepostOf: payload.RepostOf,
		ParentID: payload.ParentID,
	}
	return c.storeLocalPost(ctx, envelope)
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
		if m.Pubkey == target && (role == admin || role == member) {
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
