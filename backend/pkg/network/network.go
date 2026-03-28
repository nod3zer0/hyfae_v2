package network

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type Service struct {
	db *store.DB
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "graph.get":
		return s.graphGet(payload)
	case "add_friend":
		return s.addFriend(payload)
	case "remove_friend":
		return s.removeFriend(payload)
	}
	return nil, fmt.Errorf("unknown network operation: %s", operation)
}

func (s *Service) graphGet(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()

	var activePub string
	usr, err := s.db.Q.GetUser(ctx)
	if err == nil {
		activePub = usr.NostrPub
	}

	dbNodes, _ := s.db.Q.GetGraphNodes(ctx)
	dbEdges, _ := s.db.Q.GetGraphEdges(ctx)

	var nodes []map[string]interface{}
	for _, n := range dbNodes {
		kind := "extended"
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
			"trusted": kind == "friend" || kind == "self",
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

	return json.Marshal(map[string]interface{}{
		"nodes": nodes,
		"edges": edges,
	})
}

func (s *Service) addFriend(payload json.RawMessage) (json.RawMessage, error) {
	log.Printf("[network] Initiating add_friend protocol...")
	var req struct {
		Npub       string `json:"npub"`
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid add_friend payload: %w", err)
	}

	// Decode Nsec to hex
	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("network: invalid private key: %w", err)
	}
	activePrivKeyStr := privHex.(string)
	
	// Derive active unencrypted pubkey
	activePubKeyStr, err := nostr.GetPublicKey(activePrivKeyStr)
	if err != nil {
		return nil, fmt.Errorf("network: could not derive local pubkey: %w", err)
	}

	// Decode target Npub to hex
	_, pubHex, err := nip19.Decode(req.Npub)
	if err != nil {
		return nil, fmt.Errorf("network: invalid npub: %w", err)
	}
	targetPubKeyStr := pubHex.(string)

	log.Printf("[network] Decoded Local PubKey: %s", activePubKeyStr)
	log.Printf("[network] Decoded Target PubKey: %s", targetPubKeyStr)

	ctx := context.Background()

	// Ensure active user exists and target node exists in DB
	_ = s.db.Q.InsertNode(ctx, activePubKeyStr)
	_ = s.db.Q.InsertNode(ctx, targetPubKeyStr)

	// Create relationship
	err = s.db.Q.InsertRelationship(ctx, dbgen.InsertRelationshipParams{
		FromPub: activePubKeyStr,
		ToPub:   targetPubKeyStr,
		Kind:    "friend",
	})
	if err != nil {
		return nil, fmt.Errorf("network: db relationship insert failed: %w", err)
	}

	// Fetch all friends
	friends, err := s.db.Q.GetFriends(ctx, activePubKeyStr)
	if err != nil {
		return nil, fmt.Errorf("network: db fetch friends failed: %w", err)
	}
	log.Printf("[network] Successfully retrieved %d friend records from database for node %s", len(friends), activePubKeyStr)

	// Build NIP-02 Contact List Event
	evt := &nostr.Event{
		PubKey:    activePubKeyStr,
		CreatedAt: nostr.Now(),
		Kind:      3,
		Tags:      nostr.Tags{},
		Content:   "", // Relays typically expected empty or JSON relay format
	}

	for _, f := range friends {
		evt.Tags = append(evt.Tags, nostr.Tag{"p", f})
	}

	if err := evt.Sign(activePrivKeyStr); err != nil {
		return nil, fmt.Errorf("network: failed to sign contact list event: %w", err)
	}
	log.Printf("[network] Generated NIP-02 Kind 3 Contact List Event (ID: %s) containing %d p-tags.", evt.ID, len(friends))

	// Broadcast universally
	if relay.GlobalPool != nil {
		relays, _ := s.db.Q.GetRelays(ctx)
		var urls []string
		for _, r := range relays {
			urls = append(urls, r.Url)
		}
		if len(urls) > 0 {
			relay.GlobalPool.PublishMany(ctx, urls, *evt)
		}
	}

	// Serialize result
	// Emitting the newly generated nostr event so the frontend or relay syncer can broadcast it
	return json.Marshal(map[string]interface{}{
		"status": "success",
		"event":  evt,
	})
}

func (s *Service) removeFriend(payload json.RawMessage) (json.RawMessage, error) {
	log.Printf("[network] Initiating remove_friend protocol...")
	var req struct {
		Npub       string `json:"npub"`
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("network: invalid remove_friend payload: %w", err)
	}

	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("network: invalid private key: %w", err)
	}
	activePrivKeyStr := privHex.(string)

	activePubKeyStr, err := nostr.GetPublicKey(activePrivKeyStr)
	if err != nil {
		return nil, fmt.Errorf("network: could not derive local pubkey: %w", err)
	}

	targetPubKeyStr := req.Npub
	if _, pubHex, err := nip19.Decode(req.Npub); err == nil {
		targetPubKeyStr = pubHex.(string)
	}

	ctx := context.Background()

	err = s.db.Q.DeleteRelationship(ctx, dbgen.DeleteRelationshipParams{
		FromPub: activePubKeyStr,
		ToPub:   targetPubKeyStr,
		Kind:    "friend",
	})
	if err != nil {
		return nil, fmt.Errorf("network: db relationship delete failed: %w", err)
	}

	friends, err := s.db.Q.GetFriends(ctx, activePubKeyStr)
	if err != nil {
		return nil, fmt.Errorf("network: db fetch friends failed: %w", err)
	}
	log.Printf("[network] Removed. %d friend records remain.", len(friends))

	evt := &nostr.Event{
		PubKey:    activePubKeyStr,
		CreatedAt: nostr.Now(),
		Kind:      3,
		Tags:      nostr.Tags{},
		Content:   "",
	}

	for _, f := range friends {
		evt.Tags = append(evt.Tags, nostr.Tag{"p", f})
	}

	if err := evt.Sign(activePrivKeyStr); err != nil {
		return nil, fmt.Errorf("network: failed to sign contact list event: %w", err)
	}

	if relay.GlobalPool != nil {
		relays, _ := s.db.Q.GetRelays(ctx)
		var urls []string
		for _, r := range relays {
			urls = append(urls, r.Url)
		}
		if len(urls) > 0 {
			relay.GlobalPool.PublishMany(ctx, urls, *evt)
		}
	}

	return json.Marshal(map[string]interface{}{
		"status": "success",
		"event":  evt,
	})
}

