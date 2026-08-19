package rendezvous

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type Service struct {
	db        *store.DB
	manager   *relay.Manager
	evaluator *Evaluator
}

func NewService(db *store.DB, mgr *relay.Manager) *Service {
	return &Service{db: db, manager: mgr}
}

func (s *Service) StartEvaluator(ctx context.Context, emitToUI func(typ, mod, op string, payload []byte)) {
	s.evaluator = NewEvaluator(s.db, s.manager, DefaultSelectionConfig(), emitToUI)
	s.evaluator.Start(ctx)

	// Relay bridging (bridge.go) needs both the manager and the evaluator's current
	// topic-relay selection, neither of which existed yet when RegisterSync registered
	// its subscription — wire them in now that both are available.
	bridger := getOrCreateBridger(s.db)
	bridger.SetManager(s.manager)
	bridger.SetEvaluator(s.evaluator)

	// Same "constructed early during RegisterWantlistSync, wired late" ordering as
	// the bridger, for the same reason: the manager doesn't exist until now.
	getOrCreateWantlistManager(s.db, emitToUI).SetManager(s.manager)
	getOrCreateFulfiller(s.db).SetManager(s.manager)
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "relay_list.publish":
		return s.relayListPublish(payload)
	case "relay_list.get":
		return s.relayListGet(payload)
	case "coverage.get":
		return s.coverageGet(payload)
	case "selection.get":
		return s.selectionGet(payload)
	case "selection.force":
		return s.selectionForce(payload)
	case "wantlist.broadcast":
		return s.wantlistBroadcast(payload)
	}
	return nil, fmt.Errorf("unknown rendezvous operation: %s", operation)
}

// wantlistBroadcast is the FFI entry point for the Flutter UI's three backfill
// triggers (thread-open, profile scroll-bottom, tag search) — see the plan's §2/§4.
// The manager may not be wired up yet this early in startup; BroadcastEvent/
// BroadcastAuthorRange/BroadcastTagRange no-op safely if so (same guard as bridge.go).
func (s *Service) wantlistBroadcast(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Type    string `json:"type"` // "event" | "author-range" | "tag-range" | "d-tag"
		EventID string `json:"eventId"`
		Author  string `json:"author"`
		Tag     string `json:"tag"`
		Since   int64  `json:"since"`
		Until   int64  `json:"until"`
		Mode    string `json:"mode"` // "full" | "refs" — author-range only
		DTag    string `json:"dTag"`
		Kind    int    `json:"kind"` // required for type=d-tag
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	w := getOrCreateWantlistManager(s.db, nil)

	switch WantType(req.Type) {
	case WantTypeEvent:
		if req.EventID == "" {
			return nil, fmt.Errorf("eventId is required for type=event")
		}
		w.BroadcastEvent(ctx, req.EventID)
	case WantTypeAuthorRange:
		if req.Author == "" {
			return nil, fmt.Errorf("author is required for type=author-range")
		}
		mode := req.Mode
		if mode == "" {
			mode = "full"
		}
		w.BroadcastAuthorRange(ctx, req.Author, req.Since, req.Until, mode)
	case WantTypeTagRange:
		if req.Tag == "" {
			return nil, fmt.Errorf("tag is required for type=tag-range")
		}
		w.BroadcastTagRange(ctx, req.Tag, req.Since, req.Until)
	case WantTypeDTag:
		if req.DTag == "" || req.Kind == 0 {
			return nil, fmt.Errorf("dTag and kind are required for type=d-tag")
		}
		w.BroadcastDTag(ctx, req.DTag, req.Author, req.Kind)
	default:
		return nil, fmt.Errorf("unknown wantlist type: %q", req.Type)
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) relayListPublish(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		ActivePriv string `json:"activePriv"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	_, privHex, err := nip19.Decode(req.ActivePriv)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: invalid private key: %w", err)
	}
	signer, err := identity.NewSigner(privHex.(string))
	if err != nil {
		return nil, fmt.Errorf("rendezvous: %w", err)
	}

	ctx := context.Background()
	if err := PublishRelayList(ctx, s.db, s.manager, signer); err != nil {
		return nil, err
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

func (s *Service) relayListGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Pubkey string `json:"pubkey"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()
	relays, err := s.db.Q.GetUserRelays(ctx, req.Pubkey)
	if err != nil {
		return nil, err
	}

	var items []map[string]interface{}
	for _, r := range relays {
		items = append(items, map[string]interface{}{
			"relayUrl": r.RelayUrl,
			"role":     r.Role,
		})
	}
	if items == nil {
		items = []map[string]interface{}{}
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func (s *Service) coverageGet(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	user, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, err
	}

	coverage, err := ComputeFollowCoverage(ctx, s.db, user.NostrPub)
	if err != nil {
		return nil, err
	}

	perRelay := make([]map[string]interface{}, 0)
	for _, rc := range coverage.PerRelay {
		perRelay = append(perRelay, map[string]interface{}{
			"relayUrl":      rc.RelayURL,
			"coveredCount":  len(rc.CoveredFollows),
			"uniqueCount":   len(rc.UniqueCovered),
		})
	}

	return json.Marshal(map[string]interface{}{
		"totalFollows":     coverage.TotalFollows,
		"reachableFollows": coverage.ReachableFollows,
		"coverageRatio":    coverage.CoverageRatio,
		"perRelay":         perRelay,
	})
}

func (s *Service) selectionGet(payload json.RawMessage) (json.RawMessage, error) {
	if s.evaluator == nil {
		return json.Marshal(map[string]interface{}{"status": "evaluator_not_started"})
	}

	sel := s.evaluator.GetCurrentSelection()
	if sel == nil {
		return json.Marshal(map[string]interface{}{"status": "no_selection_yet"})
	}

	return json.Marshal(map[string]interface{}{
		"inboxRelay":  sel.InboxRelay,
		"outboxRelay": sel.OutboxRelay,
		"topicRelays": sel.TopicRelays,
	})
}

func (s *Service) selectionForce(payload json.RawMessage) (json.RawMessage, error) {
	if s.evaluator == nil {
		return json.Marshal(map[string]interface{}{"status": "evaluator_not_started"})
	}

	s.evaluator.ForceEvaluate()
	return json.Marshal(map[string]interface{}{"success": true})
}
