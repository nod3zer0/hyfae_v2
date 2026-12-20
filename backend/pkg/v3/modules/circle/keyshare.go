package circle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	KindKeyRequestRumor  = 21019
	KindKeyResponseRumor = 21020
)

// KeyRequest asks other current members for one historical epoch key.
type KeyRequest struct {
	CircleID string `json:"circleId"`
	Epoch    int64  `json:"epoch"`
}

type KeyRequestResponse struct {
	Requested bool `json:"requested"`
}

type keyRequestDoc struct {
	RequestID string `json:"requestId"`
	CircleID  string `json:"circleId"`
	Epoch     int64  `json:"epoch"`
	Requester string `json:"requester"`
	At        int64  `json:"at"`
	Sig       string `json:"sig"`
}

type keyResponseDoc struct {
	RequestID string    `json:"requestId"`
	CircleID  string    `json:"circleId"`
	Epoch     int64     `json:"epoch"`
	Key       string    `json:"key"`
	Roster    RosterDoc `json:"roster"`
	RosterSig string    `json:"rosterSig"`
	Responder string    `json:"responder"`
	At        int64     `json:"at"`
	Sig       string    `json:"sig"`
}

func keyRequestMessage(d keyRequestDoc) string {
	raw, _ := json.Marshal(struct {
		RequestID string `json:"requestId"`
		CircleID  string `json:"circleId"`
		Epoch     int64  `json:"epoch"`
		Requester string `json:"requester"`
		At        int64  `json:"at"`
	}{d.RequestID, d.CircleID, d.Epoch, d.Requester, d.At})
	return string(raw)
}

func keyResponseMessage(d keyResponseDoc) string {
	raw, _ := json.Marshal(struct {
		RequestID string    `json:"requestId"`
		CircleID  string    `json:"circleId"`
		Epoch     int64     `json:"epoch"`
		Key       string    `json:"key"`
		Roster    RosterDoc `json:"roster"`
		RosterSig string    `json:"rosterSig"`
		Responder string    `json:"responder"`
		At        int64     `json:"at"`
	}{d.RequestID, d.CircleID, d.Epoch, d.Key, d.Roster, d.RosterSig, d.Responder, d.At})
	return string(raw)
}

// handleRequestKey asks all current members, including the requester's own
// other devices, for an epoch key. Keys never cross the JSON ABI.
func (c *Circle) handleRequestKey(ctx context.Context, req KeyRequest) (KeyRequestResponse, error) {
	if err := c.requestEpochKeys(ctx, req.CircleID, req.Epoch); err != nil {
		return KeyRequestResponse{}, err
	}
	return KeyRequestResponse{Requested: true}, nil
}

func (c *Circle) requestEpochKeys(ctx context.Context, circleID string, epoch int64) error {
	if epoch < 1 {
		return fmt.Errorf("circle: invalid key epoch %d", epoch)
	}
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return err
	}
	if !hasMember(doc.Members, c.self) {
		return fmt.Errorf("circle: only current members may request keys")
	}
	if _, err := c.keyForEpoch(ctx, circleID, epoch); err == nil {
		return nil // already held
	}
	requestKey := fmt.Sprintf("%s/%d", circleID, epoch)
	c.mu.Lock()
	if last, ok := c.keyRequests[requestKey]; ok && c.now().Sub(last) < time.Minute {
		c.mu.Unlock()
		return nil
	}
	if c.keyRequests == nil {
		c.keyRequests = map[string]time.Time{}
	}
	c.keyRequests[requestKey] = c.now()
	c.mu.Unlock()

	requestID, err := randomHex(16)
	if err != nil {
		return err
	}
	docReq := keyRequestDoc{
		RequestID: requestID, CircleID: circleID, Epoch: epoch,
		Requester: c.self, At: c.now().Unix(),
	}
	docReq.Sig, err = signBytes(c.signer, keyRequestMessage(docReq))
	if err != nil {
		return err
	}
	payload, err := json.Marshal(docReq)
	if err != nil {
		return err
	}
	for _, member := range rosterMembersKeyed(doc.Members) {
		if err := c.sealRumor(ctx, member, KindKeyRequestRumor, circleID, payload); err != nil {
			c.warn("circle: key request delivery failed", "circle", circleID, "member", member, "err", err)
		}
	}
	return nil
}

func (c *Circle) ingestKeyRequest(ctx module.Context, rumor nostr.Event) error {
	var req keyRequestDoc
	if err := json.Unmarshal([]byte(rumor.Content), &req); err != nil {
		return fmt.Errorf("circle: key request corrupt: %w", err)
	}
	if req.Requester == "" || req.Requester != rumor.PubKey || req.Epoch < 1 {
		return fmt.Errorf("circle: key request actor mismatch")
	}
	if err := verifySchnorrHex(req.Requester, keyRequestMessage(req), req.Sig); err != nil {
		return err
	}
	doc, rosterSig, err := c.loadRoster(ctx, req.CircleID)
	if err != nil || !hasMember(doc.Members, c.self) || !hasMember(doc.Members, req.Requester) || req.Epoch > doc.KeyEpoch {
		return nil
	}
	keyB64, err := c.keyForEpoch(ctx, req.CircleID, req.Epoch)
	if err != nil {
		return nil // another holder may answer
	}
	resp := keyResponseDoc{
		RequestID: req.RequestID, CircleID: req.CircleID, Epoch: req.Epoch,
		Key: keyB64, Roster: doc, RosterSig: rosterSig, Responder: c.self, At: c.now().Unix(),
	}
	resp.Sig, err = signBytes(c.signer, keyResponseMessage(resp))
	if err != nil {
		return err
	}
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	if err := c.sealRumor(ctx, req.Requester, KindKeyResponseRumor, req.CircleID, payload); err != nil {
		return err
	}
	return c.deliverEpochHistory(ctx, req)
}

func (c *Circle) ingestKeyResponse(ctx module.Context, rumor nostr.Event) error {
	var resp keyResponseDoc
	if err := json.Unmarshal([]byte(rumor.Content), &resp); err != nil {
		return fmt.Errorf("circle: key response corrupt: %w", err)
	}
	if resp.Responder == "" || resp.Responder != rumor.PubKey || resp.Epoch < 1 || resp.Key == "" {
		return fmt.Errorf("circle: key response actor mismatch")
	}
	if err := verifySchnorrHex(resp.Responder, keyResponseMessage(resp), resp.Sig); err != nil {
		return err
	}
	// The responder includes its current roster so a member that missed one or
	// more rotations can catch up authority and the missing key together.
	envelope, err := json.Marshal(rosterEnvelope{Doc: resp.Roster, RosterSig: resp.RosterSig, KeyEpoch: resp.Roster.KeyEpoch})
	if err != nil {
		return err
	}
	if err := c.ingestRoster(ctx, nostr.Event{Kind: KindRosterRumor, Content: string(envelope)}); err != nil {
		return err
	}
	doc, _, err := c.loadRoster(ctx, resp.CircleID)
	if err != nil {
		return err
	}
	if !hasMember(doc.Members, c.self) || !hasMember(doc.Members, resp.Responder) || resp.Epoch > doc.KeyEpoch {
		return fmt.Errorf("circle: key response is not authorized by the current roster")
	}
	raw, err := decodeKey(resp.Key)
	if err != nil {
		return err
	}
	if err := c.writeKeyLocal(ctx, resp.CircleID, resp.Epoch, resp.Key, raw); err != nil {
		return err
	}
	if resp.Epoch == doc.KeyEpoch {
		c.mu.Lock()
		c.keys[resp.CircleID] = keyCacheEntry{epoch: resp.Epoch, key: raw}
		c.mu.Unlock()
	}
	return c.retryPendingPosts(ctx, resp.CircleID)
}

// pendingBody stores verified signed ciphertext until its roster or epoch key
// arrives. It is local-only and contains no additional secrets.
type pendingBody struct {
	Rev    int64                      `json:"rev"`
	Events map[string]json.RawMessage `json:"events"`
}

func pendingDocID(circleID string) string { return circleID + "/pending" }

const maxPendingPosts = 256

func (c *Circle) storePendingPost(ctx context.Context, evt nostr.Event) error {
	if c.docs == nil {
		return nil
	}
	circleID, _, err := parsePostDTag(dTagFor(evt.Tags))
	if err != nil {
		return err
	}
	var body pendingBody
	rev := int64(1)
	row, err := c.docs.Get(ctx, RosterNamespace+circleID, pendingDocID(circleID))
	if err == nil {
		if err := json.Unmarshal([]byte(row.Body), &body); err != nil {
			return err
		}
		rev = row.Revision + 1
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if body.Events == nil {
		body.Events = map[string]json.RawMessage{}
	}
	if _, exists := body.Events[evt.ID]; exists {
		return nil
	}
	if len(body.Events) >= maxPendingPosts {
		return fmt.Errorf("circle: pending post cap reached for %s", circleID)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	body.Events[evt.ID] = raw
	body.Rev = rev
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{Namespace: RosterNamespace + circleID, ID: pendingDocID(circleID), Body: string(encoded), Revision: rev})
}

func (c *Circle) retryPendingPosts(ctx context.Context, circleID string) error {
	if c.docs == nil {
		return nil
	}
	row, err := c.docs.Get(ctx, RosterNamespace+circleID, pendingDocID(circleID))
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var body pendingBody
	if err := json.Unmarshal([]byte(row.Body), &body); err != nil {
		return err
	}
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return err
	}
	for id, raw := range body.Events {
		var evt nostr.Event
		if err := json.Unmarshal(raw, &evt); err != nil {
			delete(body.Events, id)
			continue
		}
		_, epoch, err := parsePostDTag(dTagFor(evt.Tags))
		if err != nil {
			delete(body.Events, id)
			continue
		}
		if doc.Visibility == visibilityPublic {
			if epoch > doc.KeyEpoch {
				continue
			}
		} else if _, err := c.keyForEpoch(ctx, circleID, epoch); err != nil {
			continue
		}
		if err := c.ingestCirclePost(ctx, evt, dTagFor(evt.Tags)); err != nil {
			c.warn("circle: pending post rejected after catch-up", "circle", circleID, "event", id, "err", err)
		}
		delete(body.Events, id)
	}
	if len(body.Events) == 0 {
		return c.docs.Delete(ctx, RosterNamespace+circleID, pendingDocID(circleID))
	}
	body.Rev = row.Revision + 1
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{Namespace: RosterNamespace + circleID, ID: pendingDocID(circleID), Body: string(encoded), Revision: body.Rev})
}

// signedPostsBody retains exact signed events so any current member can serve
// historical ciphertext to another member; plaintext alone is not enough.
type signedPostsBody struct {
	Rev    int64                      `json:"rev"`
	Events map[string]json.RawMessage `json:"events"`
}

func signedPostsDocID(circleID string) string { return circleID + "/signed-posts" }

func (c *Circle) storeSignedPostEvent(ctx context.Context, evt nostr.Event) error {
	if c.docs == nil {
		return nil
	}
	circleID, _, err := parsePostDTag(dTagFor(evt.Tags))
	if err != nil {
		return err
	}
	var body signedPostsBody
	rev := int64(1)
	row, err := c.docs.Get(ctx, RosterNamespace+circleID, signedPostsDocID(circleID))
	if err == nil {
		if err := json.Unmarshal([]byte(row.Body), &body); err != nil {
			return err
		}
		rev = row.Revision + 1
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if body.Events == nil {
		body.Events = map[string]json.RawMessage{}
	}
	if _, exists := body.Events[evt.ID]; exists {
		return nil
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	body.Events[evt.ID] = raw
	body.Rev = rev
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{Namespace: RosterNamespace + circleID, ID: signedPostsDocID(circleID), Body: string(encoded), Revision: rev})
}

// deliverEpochHistory forwards every held signed event from the requested
// epoch after its key response. Each event uses the ordinary verified delivery
// rumor, so the requester applies exactly the same decryption and storage path.
func (c *Circle) deliverEpochHistory(ctx context.Context, req keyRequestDoc) error {
	if c.docs == nil {
		return nil
	}
	row, err := c.docs.Get(ctx, RosterNamespace+req.CircleID, signedPostsDocID(req.CircleID))
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var body signedPostsBody
	if err := json.Unmarshal([]byte(row.Body), &body); err != nil {
		return err
	}
	events := make([]nostr.Event, 0, len(body.Events))
	for _, raw := range body.Events {
		var evt nostr.Event
		if err := json.Unmarshal(raw, &evt); err != nil {
			continue
		}
		circleID, epoch, err := parsePostDTag(dTagFor(evt.Tags))
		if err == nil && circleID == req.CircleID && epoch == req.Epoch {
			events = append(events, evt)
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].CreatedAt < events[j].CreatedAt })
	for _, evt := range events {
		if err := c.sealRumor(ctx, req.Requester, KindDeliveryRumor, req.CircleID, json.RawMessage(rawMust(evt))); err != nil {
			c.warn("circle: history delivery failed", "circle", req.CircleID, "event", evt.ID, "err", err)
		}
	}
	return nil
}

func rawMust(evt nostr.Event) []byte {
	raw, _ := json.Marshal(evt)
	return raw
}
