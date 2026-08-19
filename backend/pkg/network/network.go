package network

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type Service struct {
	db *store.DB

	mu  sync.RWMutex
	mgr *relay.Manager
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

// SetManager wires the live relay Manager into the service once it's
// available (relay startup happens asynchronously after the service is
// registered with the router).
func (s *Service) SetManager(m *relay.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func (s *Service) manager() *relay.Manager {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mgr
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "graph.get":
		return s.graphGet(payload)
	case "follow":
		return s.addFollow(payload)
	case "unfollow":
		return s.removeFollow(payload)
	case "trust.evaluate":
		return s.trustEvaluate(payload)
	case "trust.get":
		return s.trustGet(payload)
	case "trust.get_all":
		return s.trustGetAll(payload)
	case "trust.bulk_get":
		return s.trustBulkGet(payload)
	case "trust.get_profile":
		return s.trustGetProfile(payload)
	case "trust.get_my_evaluations":
		return s.trustGetMyEvaluations(payload)
	}
	return nil, fmt.Errorf("unknown network operation: %s", operation)
}

func (s *Service) graphGet(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	log.Printf("[network] graphGet: fetching network graph...")

	var activePub string
	usr, err := s.db.Q.GetUser(ctx)
	if err == nil {
		activePub = usr.NostrPub
	} else {
		log.Printf("[network] graphGet: WARNING GetUser failed: %v", err)
	}

	dbNodes, _ := s.db.Q.GetGraphNodes(ctx)
	dbEdges, _ := s.db.Q.GetGraphEdges(ctx)
	log.Printf("[network] graphGet: activePub=%s nodes=%d edges=%d", activePub, len(dbNodes), len(dbEdges))
	for _, e := range dbEdges {
		log.Printf("[network] graphGet:   edge %s -> %s kind=%s", e.FromPub[:8], e.ToPub[:8], e.Kind)
	}

	var nodes []map[string]interface{}
	for _, n := range dbNodes {
		kind := "know"
		label := n.Nickname
		if label == "" {
			label = n.NostrPub[:8] // fallback to short pubkey
		}
		
		if n.NostrPub == activePub {
			kind = "self"
			label = "You"
		} else {
			// Assign direct friendship edge classification (friend, relay) if applicable
			for _, e := range dbEdges {
				if e.FromPub == activePub && e.ToPub == n.NostrPub {
					kind = e.Kind
					break
				}
			}
		}

		nodes = append(nodes, map[string]interface{}{
			"id":      n.NostrPub,
			"kind":    kind,
			"label":   label,
			"sub":     "nostr node",
			"trusted": kind == "follow" || kind == "friend" || kind == "self",
		})
	}

	// Always ensure self is attached to the view root if not populated natively by node fetch logic
	if activePub != "" {
		found := false
		for _, n := range nodes {
			if n["id"] == activePub {
				found = true
				break
			}
		}
		if !found {
			nodes = append(nodes, map[string]interface{}{
				"id": activePub, "kind": "self", "label": "You", "sub": "local node", "trusted": true,
			})
		}
	} else if len(nodes) == 0 {
		// Fallback empty local node struct prior to login phase 
		nodes = append(nodes, map[string]interface{}{
			"id": "0", "kind": "self", "label": "You", "sub": "local node", "trusted": true,
		})
	}

	var edges []map[string]interface{}
	for _, e := range dbEdges {
		edges = append(edges, map[string]interface{}{
			"a":    e.FromPub,
			"b":    e.ToPub,
			"kind": e.Kind,
		})
	}

	// Dynamic Relay edges!
	relays, _ := s.db.Q.GetRelays(ctx)
	for _, r := range relays {
		// Use URL as unique node ID natively
		urlStr := r.Url
		nodes = append(nodes, map[string]interface{}{
			"id":      urlStr,
			"kind":    "relay",
			"label":   urlStr,
			"sub":     "network relay",
			"trusted": true,
		})
		if activePub != "" {
			edges = append(edges, map[string]interface{}{
				"a":    activePub,
				"b":    urlStr,
				"kind": "relay_conn",
			})
		}
	}

	if nodes == nil {
		nodes = []map[string]interface{}{}
	}
	if edges == nil {
		edges = []map[string]interface{}{}
	}

	log.Printf("[network] graphGet: returning %d nodes, %d edges", len(nodes), len(edges))
	return json.Marshal(map[string]interface{}{
		"nodes": nodes,
		"edges": edges,
	})
}

func (s *Service) addFollow(payload json.RawMessage) (json.RawMessage, error) {
	log.Printf("[network] Initiating follow protocol...")
	var req struct {
		Npub       string `json:"npub"`
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid follow payload: %w", err)
	}

	// Decode Nsec to hex
	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("network: invalid private key: %w", err)
	}
	signer, err := identity.NewSigner(privHex.(string))
	if err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	activePubKeyStr := signer.Pubkey()

	// Decode target — accept both npub and raw hex
	targetPubKeyStr := req.Npub
	if _, pubHex, err := nip19.Decode(req.Npub); err == nil {
		targetPubKeyStr = pubHex.(string)
	}

	ctx := context.Background()

	// Check if derived pubkey matches stored user pubkey
	storedUser, _ := s.db.Q.GetUser(ctx)
	if storedUser.NostrPub != "" && storedUser.NostrPub != activePubKeyStr {
		log.Printf("[network] WARNING: pubkey mismatch! stored=%s derived=%s", storedUser.NostrPub, activePubKeyStr)
	}
	log.Printf("[network] addFollow: derivedPub=%s targetPub=%s", activePubKeyStr, targetPubKeyStr)

	// Ensure active user exists and target node exists in DB
	if err := s.db.Q.InsertNode(ctx, activePubKeyStr); err != nil {
		log.Printf("[network] WARNING: InsertNode failed for active user %s: %v", activePubKeyStr[:8], err)
	}
	if err := s.db.Q.InsertNode(ctx, targetPubKeyStr); err != nil {
		log.Printf("[network] WARNING: InsertNode failed for target %s: %v", targetPubKeyStr[:8], err)
	}

	// Create relationship
	err = s.db.Q.InsertRelationship(ctx, dbgen.InsertRelationshipParams{
		FromPub: activePubKeyStr,
		ToPub:   targetPubKeyStr,
		Kind:    "follow",
	})
	if err != nil {
		return nil, fmt.Errorf("network: db relationship insert failed: %w", err)
	}

	follows, err := s.db.Q.GetFollows(ctx, activePubKeyStr)
	if err != nil {
		return nil, fmt.Errorf("network: db fetch follows failed: %w", err)
	}
	log.Printf("[network] Successfully retrieved %d follow records from database for node %s", len(follows), activePubKeyStr)

	// Build NIP-02 Contact List Event with relay hints (NIP-65)
	evt := &nostr.Event{
		PubKey:    activePubKeyStr,
		CreatedAt: nostr.Now(),
		Kind:      3,
		Tags:      nostr.Tags{},
		Content:   "",
	}

	for _, f := range follows {
		outboxRelays, _ := s.db.Q.GetUserOutboxRelays(ctx, f)
		relayHint := ""
		if len(outboxRelays) > 0 {
			relayHint = outboxRelays[0]
		}
		evt.Tags = append(evt.Tags, nostr.Tag{"p", f, relayHint})
	}

	if err := signer.Sign(evt); err != nil {
		return nil, fmt.Errorf("network: failed to sign contact list event: %w", err)
	}
	log.Printf("[network] Generated NIP-02 Kind 3 Contact List Event (ID: %s) containing %d p-tags.", evt.ID, len(follows))

	mgr := s.manager()
	if mgr == nil {
		log.Printf("[network] WARNING: relay manager not ready, cannot publish contact list event")
	} else {
		relays, err := s.db.Q.GetRelays(ctx)
		if err != nil {
			log.Printf("[network] WARNING: Failed to fetch relays: %v", err)
		} else if len(relays) == 0 {
			log.Printf("[network] WARNING: No relays configured, contact list event not published")
		} else {
			var urls []string
			for _, r := range relays {
				urls = append(urls, r.Url)
			}
			log.Printf("[network] Publishing contact list to %d relays: %v", len(urls), urls)
			resultsCh := mgr.Pool().PublishMany(ctx, urls, *evt)
			go func() {
				for result := range resultsCh {
					if result.Error != nil {
						log.Printf("[network] Relay %s FAILED to publish contact list: %v", result.RelayURL, result.Error)
					} else {
						log.Printf("[network] Relay %s SUCCESS: contact list published", result.RelayURL)
					}
				}
			}()
		}
	}

	return json.Marshal(map[string]interface{}{
		"status": "success",
		"event":  evt,
	})
}

func (s *Service) removeFollow(payload json.RawMessage) (json.RawMessage, error) {
	log.Printf("[network] Initiating unfollow protocol...")
	var req struct {
		Npub       string `json:"npub"`
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid unfollow payload: %w", err)
	}

	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("network: invalid private key: %w", err)
	}
	signer, err := identity.NewSigner(privHex.(string))
	if err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	activePubKeyStr := signer.Pubkey()

	targetPubKeyStr := req.Npub
	if _, pubHex, err := nip19.Decode(req.Npub); err == nil {
		targetPubKeyStr = pubHex.(string)
	}

	ctx := context.Background()

	err = s.db.Q.DeleteRelationship(ctx, dbgen.DeleteRelationshipParams{
		FromPub: activePubKeyStr,
		ToPub:   targetPubKeyStr,
		Kind:    "follow",
	})
	if err != nil {
		return nil, fmt.Errorf("network: db relationship delete failed: %w", err)
	}

	follows, err := s.db.Q.GetFollows(ctx, activePubKeyStr)
	if err != nil {
		return nil, fmt.Errorf("network: db fetch follows failed: %w", err)
	}
	log.Printf("[network] Removed. %d follow records remain.", len(follows))

	evt := &nostr.Event{
		PubKey:    activePubKeyStr,
		CreatedAt: nostr.Now(),
		Kind:      3,
		Tags:      nostr.Tags{},
		Content:   "",
	}

	for _, f := range follows {
		outboxRelays, _ := s.db.Q.GetUserOutboxRelays(ctx, f)
		relayHint := ""
		if len(outboxRelays) > 0 {
			relayHint = outboxRelays[0]
		}
		evt.Tags = append(evt.Tags, nostr.Tag{"p", f, relayHint})
	}

	if err := signer.Sign(evt); err != nil {
		return nil, fmt.Errorf("network: failed to sign contact list event: %w", err)
	}

	mgr := s.manager()
	if mgr == nil {
		log.Printf("[network] WARNING: relay manager not ready, cannot publish contact list event")
	} else {
		relays, err := s.db.Q.GetRelays(ctx)
		if err != nil {
			log.Printf("[network] WARNING: Failed to fetch relays: %v", err)
		} else if len(relays) == 0 {
			log.Printf("[network] WARNING: No relays configured, contact list event not published")
		} else {
			var urls []string
			for _, r := range relays {
				urls = append(urls, r.Url)
			}
			log.Printf("[network] Publishing updated contact list to %d relays: %v", len(urls), urls)
			resultsCh := mgr.Pool().PublishMany(ctx, urls, *evt)
			go func() {
				for result := range resultsCh {
					if result.Error != nil {
						log.Printf("[network] Relay %s FAILED to publish contact list: %v", result.RelayURL, result.Error)
					} else {
						log.Printf("[network] Relay %s SUCCESS: contact list published", result.RelayURL)
					}
				}
			}()
		}
	}

	return json.Marshal(map[string]interface{}{
		"status": "success",
		"event":  evt,
	})
}

// trustEvaluate sets or updates a tag-specific trust evaluation for an author.
// Payload: {subjectPub, tag, weight (0-1), agreement (-1..1, optional), source (manual|compass), note?}
// weight is the "quality" axis and agreement is the "agree/disagree" axis of the compass —
// kept deliberately independent (see CalculateOverallWoT) since agreeing with a claim and
// trusting its author's quality are different judgments.
func (s *Service) trustEvaluate(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SubjectPub string   `json:"subjectPub"`
		Tag        string   `json:"tag"`
		Weight     float64  `json:"weight"`
		Agreement  *float64 `json:"agreement,omitempty"`
		Source     string   `json:"source"`
		Note       string   `json:"note,omitempty"`
		ActivePriv string   `json:"activePriv,omitempty"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid trust.evaluate payload: %w", err)
	}

	// Validate weight range
	if req.Weight < 0.0 || req.Weight > 1.0 {
		return nil, fmt.Errorf("network: weight must be between 0.0 and 1.0")
	}
	if req.Agreement != nil && (*req.Agreement < -1.0 || *req.Agreement > 1.0) {
		return nil, fmt.Errorf("network: agreement must be between -1.0 and 1.0")
	}

	if req.Source == "" {
		req.Source = "slider"
	}

	// Decode npub if needed
	subjectPub := req.SubjectPub
	if _, hex, err := nip19.Decode(req.SubjectPub); err == nil {
		subjectPub = hex.(string)
	}

	ctx := context.Background()

	// Ensure subject node exists
	_ = s.db.Q.InsertNode(ctx, subjectPub)

	// Upsert the trust evaluation
	id := uuid.New().String()
	var agreement sql.NullFloat64
	if req.Agreement != nil {
		agreement = sql.NullFloat64{Float64: *req.Agreement, Valid: true}
	}
	err := s.db.Q.UpsertTrustEvaluation(ctx, dbgen.UpsertTrustEvaluationParams{
		ID:         id,
		SubjectPub: subjectPub,
		Tag:        req.Tag,
		Weight:     req.Weight,
		Agreement:  agreement,
		Source:     req.Source,
		Note:       sql.NullString{String: req.Note, Valid: req.Note != ""},
	})
	if err != nil {
		return nil, fmt.Errorf("network: failed to upsert trust evaluation: %w", err)
	}

	log.Printf("[network] Trust evaluation: %s on tag '%s' = %.2f (source: %s)", subjectPub[:8], req.Tag, req.Weight, req.Source)

	// Broadcast the update to friends over gift-wrapped DMs. ActivePriv is optional
	// here (older/other callers of trust.evaluate don't send it) — when absent we
	// just skip the friend broadcast rather than failing the evaluation itself.
	if req.ActivePriv != "" {
		if _, privHex, err := nip19.Decode(req.ActivePriv); err == nil {
			if signer, err := identity.NewSigner(privHex.(string)); err == nil {
				if err := friendship.ShareTrustUpdate(ctx, s.db, s.manager(), signer, subjectPub, req.Tag, req.Weight); err != nil {
					log.Printf("[network] Failed to share trust update with friends: %v", err)
				}
			} else {
				log.Printf("[network] Cannot share trust update, invalid private key: %v", err)
			}
		} else {
			log.Printf("[network] Cannot share trust update, invalid private key: %v", err)
		}
	}

	// Also publish as a Kind 7 reaction event (NIP-25) for Nostr compatibility
	// This allows other clients to see the trust evaluation as a reaction
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		log.Printf("[network] Cannot publish trust reaction: no user: %v", err)
		return json.Marshal(map[string]interface{}{
			"success": true,
			"subject": subjectPub,
			"tag":     req.Tag,
			"weight":  req.Weight,
		})
	}

	// Convert trust weight (0-1) to emoji reaction content
	// Map to scale: 0.0-0.2="👎", 0.2-0.4="😐", 0.4-0.6="👍", 0.6-0.8="❤️", 0.8-1.0="⭐"
	var reactionContent string
	switch {
	case req.Weight < 0.2:
		reactionContent = "👎" // Low trust
	case req.Weight < 0.4:
		reactionContent = "😐" // Neutral-low
	case req.Weight < 0.6:
		reactionContent = "👍" // Neutral-high
	case req.Weight < 0.8:
		reactionContent = "❤️" // High trust
	default:
		reactionContent = "⭐" // Very high trust
	}

	// Find the most recent post by the subject to react to
	posts, err := s.db.Q.GetPostsByAuthor(ctx, dbgen.GetPostsByAuthorParams{
		AuthorPub: subjectPub,
		Limit:     1,
	})

	if err != nil || len(posts) == 0 {
		// Subject has no posts yet - can't publish reaction without a target
		// This is normal for new users or non-pubkey subjects like "hyfae:me"
		log.Printf("[network] No posts found for subject %s, skipping reaction publish", subjectPub)
		return json.Marshal(map[string]interface{}{
			"success": true,
			"subject": subjectPub,
			"tag":     req.Tag,
			"weight":  req.Weight,
		})
	}

	targetPost := posts[0]

	// Create Kind 7 reaction event
	tags := nostr.Tags{
		{"e", targetPost.EventID},                         // Target post
		{"p", subjectPub},                                 // Target person
		{"k", "1"},                                        // Kind of target (note)
		{"trust-weight", fmt.Sprintf("%.2f", req.Weight)}, // Custom tag for full precision
		{"tag", req.Tag},                                  // Trust tag context
	}
	if req.Agreement != nil {
		// No consumer reads this yet — published now so a future "share trust with
		// friend circles" feature doesn't need another migration of already-published
		// reactions. Deliberately not folded into trust-weight (see CalculateOverallWoT).
		tags = append(tags, nostr.Tag{"trust-agreement", fmt.Sprintf("%.2f", *req.Agreement)})
	}
	evt := nostr.Event{
		PubKey:    me.NostrPub,
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Kind:      7, // Reaction
		Tags:      tags,
		Content:   reactionContent,
	}

	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[network] Failed to sign trust reaction: %v", err)
		return json.Marshal(map[string]interface{}{
			"success": true,
			"subject": subjectPub,
			"tag":     req.Tag,
			"weight":  req.Weight,
		})
	}

	// Publish to all relays
	relay.PublishToRelays(ctx, s.manager(), &evt)
	log.Printf("[network] Published trust reaction: %s → %s (weight=%.2f, emoji=%s)",
		me.NostrPub[:8], subjectPub[:8], req.Weight, reactionContent)

	return json.Marshal(map[string]interface{}{
		"success": true,
		"subject": subjectPub,
		"tag":     req.Tag,
		"weight":  req.Weight,
	})
}

// trustGet retrieves the trust score for a specific author+tag combination.
// Payload: {subjectPub, tag}
func (s *Service) trustGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SubjectPub string `json:"subjectPub"`
		Tag        string `json:"tag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid trust.get payload: %w", err)
	}

	subjectPub := req.SubjectPub
	if _, hex, err := nip19.Decode(req.SubjectPub); err == nil {
		subjectPub = hex.(string)
	}

	ctx := context.Background()
	eval, err := s.db.Q.GetTrustEvaluation(ctx, dbgen.GetTrustEvaluationParams{
		SubjectPub: subjectPub,
		Tag:        req.Tag,
	})
	if err != nil {
		// No evaluation found - return neutral score
		return json.Marshal(map[string]interface{}{
			"subject": subjectPub,
			"tag":     req.Tag,
			"weight":  0.5, // Neutral
			"score":   2.5, // Neutral WoT score (0-5 scale)
		})
	}

	return json.Marshal(map[string]interface{}{
		"subject": subjectPub,
		"tag":     eval.Tag,
		"weight":  eval.Weight,
		"score":   eval.Weight * 5.0,
		"source":  eval.Source,
	})
}

// trustGetAll retrieves all trust evaluations for a specific author.
// Payload: {subjectPub}
func (s *Service) trustGetAll(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SubjectPub string `json:"subjectPub"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid trust.get_all payload: %w", err)
	}

	subjectPub := req.SubjectPub
	if _, hex, err := nip19.Decode(req.SubjectPub); err == nil {
		subjectPub = hex.(string)
	}

	ctx := context.Background()
	evals, err := s.db.Q.GetTrustEvaluationsBySubject(ctx, subjectPub)
	if err != nil {
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}

	items := make([]map[string]interface{}, len(evals))
	for i, e := range evals {
		items[i] = map[string]interface{}{
			"tag":    e.Tag,
			"weight": e.Weight,
			"score":  e.Weight * 5.0,
			"source": e.Source,
		}
	}

	return json.Marshal(map[string]interface{}{
		"subject": subjectPub,
		"items":   items,
	})
}

// trustBulkGet retrieves trust scores for multiple author+tag combinations in one query.
// Used by feed rendering to avoid N individual queries.
// Payload: {evaluations: [{subjectPub, tag}, ...]}
func (s *Service) trustBulkGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Evaluations []struct {
			SubjectPub string `json:"subjectPub"`
			Tag        string `json:"tag"`
		} `json:"evaluations"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid trust.bulk_get payload: %w", err)
	}

	if len(req.Evaluations) == 0 {
		return json.Marshal(map[string]interface{}{"results": []interface{}{}})
	}

	ctx := context.Background()
	results := make([]map[string]interface{}, len(req.Evaluations))

	for i, ev := range req.Evaluations {
		subjectPub := ev.SubjectPub
		if _, hex, err := nip19.Decode(ev.SubjectPub); err == nil {
			subjectPub = hex.(string)
		}

		// Try exact tag match first
		eval, err := s.db.Q.GetTrustEvaluation(ctx, dbgen.GetTrustEvaluationParams{
			SubjectPub: subjectPub,
			Tag:        ev.Tag,
		})

		var weight float64
		if err == nil {
			weight = eval.Weight
		} else {
			// Fallback to parent tag
			weight = s.calculateWoTScoreRecursive(ctx, subjectPub, getParentTag(ev.Tag))
		}

		results[i] = map[string]interface{}{
			"subject": subjectPub,
			"tag":     ev.Tag,
			"weight":  weight,
			"score":   weight * 5.0,
		}
	}

	return json.Marshal(map[string]interface{}{"results": results})
}

// calculateWoTScoreRecursive computes WoT score with tag hierarchy fallback.
func (s *Service) calculateWoTScoreRecursive(ctx context.Context, subjectPub, tag string) float64 {
	if tag == "" {
		return 0.5 // Neutral default when no parent tags exist
	}

	eval, err := s.db.Q.GetTrustEvaluation(ctx, dbgen.GetTrustEvaluationParams{
		SubjectPub: subjectPub,
		Tag:        tag,
	})
	if err == nil {
		return eval.Weight
	}

	// Recurse to parent tag
	return s.calculateWoTScoreRecursive(ctx, subjectPub, getParentTag(tag))
}

// getParentTag extracts the parent tag from a hierarchical tag.
// e.g., "tech/programming/dart" → "tech/programming"
func getParentTag(tag string) string {
	idx := strings.LastIndex(tag, "/")
	if idx == -1 {
		return "" // Root level, no parent
	}
	return tag[:idx]
}

// CalculateWoTScore computes a 0.0-5.0 WoT score for an author on a specific tag.
// This is the public API used by other modules (twitter, reddit) to get WoT scores.
func (s *Service) CalculateWoTScore(ctx context.Context, authorPub, tag string) float64 {
	weight := s.calculateWoTScoreRecursive(ctx, authorPub, tag)
	return weight * 5.0
}

// CalculateOverallWoT averages trust scores across all tags for an author.
// Deliberately uses only Weight (the quality axis), never Agreement: whether readers
// agree with someone's claims must not blend into how much the network trusts their
// quality — that decoupling is the entire point of splitting the two axes.
func (s *Service) CalculateOverallWoT(ctx context.Context, authorPub string) float64 {
	evals, err := s.db.Q.GetTrustEvaluationsBySubject(ctx, authorPub)
	if err != nil || len(evals) == 0 {
		return 2.5 // Neutral default
	}

	var sum float64
	for _, e := range evals {
		sum += e.Weight
	}
	return (sum / float64(len(evals))) * 5.0
}

// trustGetProfile returns all trust evaluations for an author with their overall WoT score.
// Payload: {subjectPub}
func (s *Service) trustGetProfile(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		SubjectPub string `json:"subjectPub"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid trust.get_profile payload: %w", err)
	}

	subjectPub := req.SubjectPub
	if _, hex, err := nip19.Decode(req.SubjectPub); err == nil {
		subjectPub = hex.(string)
	}

	ctx := context.Background()
	evals, err := s.db.Q.GetTrustEvaluationsBySubject(ctx, subjectPub)
	if err != nil {
		return json.Marshal(map[string]interface{}{
			"subject":      subjectPub,
			"overallScore": 2.5,
			"tags":         []interface{}{},
		})
	}

	// Build tag breakdown
	tags := make([]map[string]interface{}, len(evals))
	for i, e := range evals {
		tags[i] = map[string]interface{}{
			"tag":    e.Tag,
			"weight": e.Weight,
			"score":  e.Weight * 5.0,
			"source": e.Source,
			"note":   e.Note.String,
		}
	}

	overallScore := s.CalculateOverallWoT(ctx, subjectPub)

	return json.Marshal(map[string]interface{}{
		"subject":      subjectPub,
		"overallScore": overallScore,
		"tags":         tags,
	})
}

// trustGetMyEvaluations returns all trust evaluations made by the current user.
// Payload: {} (empty)
func (s *Service) trustGetMyEvaluations(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()

	// Get all trust evaluations with optional post context
	evals, err := s.db.Q.GetMyTrustEvaluations(ctx)
	if err != nil {
		return json.Marshal(map[string]interface{}{"items": []interface{}{}})
	}

	items := make([]map[string]interface{}, len(evals))
	for i, e := range evals {
		items[i] = map[string]interface{}{
			"subjectPub":     e.SubjectPub,
			"tag":            e.Tag,
			"weight":         e.Weight,
			"score":          e.Weight * 5.0,
			"source":         e.Source,
			"note":           e.Note.String,
			"postContent":    e.PostContent.String,
			"postAuthorPub":  e.PostAuthorPub.String,
			"postCreatedAt":  e.PostCreatedAt.Int64,
			"evaluatedAt":    e.UpdatedAt,
		}
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// RegisterSync registers a Kind 3 subscription to ingest contact lists from friends.
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry) {
	user, err := db.Q.GetUser(ctx)
	if err != nil {
		log.Println("[network] No local user, skipping Kind 3 subscription")
		return
	}
	if !registry.MarkRegistered("network") {
		return
	}

	follows, err := db.Q.GetFollows(ctx, user.NostrPub)
	if err != nil || len(follows) == 0 {
		log.Println("[network] No follows, skipping Kind 3 subscription")
		return
	}

	registry.Register(relay.Subscription{
		Name: "network-contacts",
		Filters: nostr.Filters{
			{
				Kinds:   []int{3},
				Authors: follows,
			},
		},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			ingestContactList(ctx, db, user.NostrPub, ev)
		},
	})

	log.Printf("[network] Registered Kind 3 subscription for %d contacts", len(follows))
}

func ingestContactList(ctx context.Context, db *store.DB, localPub string, ev *nostr.Event) {
	if ev.Kind != 3 {
		return
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 || tag[0] != "p" {
			continue
		}
		contactPub := tag[1]
		if contactPub == localPub || contactPub == ev.PubKey {
			continue
		}

		_ = db.Q.InsertNode(ctx, contactPub)
		_ = db.Q.InsertRelationship(ctx, dbgen.InsertRelationshipParams{
			FromPub: ev.PubKey,
			ToPub:   contactPub,
			Kind:    "know",
		})
	}

	log.Printf("[network] Ingested Kind 3 contact list from %s (%d contacts)", ev.PubKey[:8], len(ev.Tags))
}

