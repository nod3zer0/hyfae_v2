package rendezvous

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type Evaluator struct {
	db       *store.DB
	manager  *relay.Manager
	cfg      SelectionConfig
	emitToUI func(typ, mod, op string, payload []byte)

	mu        sync.Mutex
	current   *RelaySelection
	forceCh   chan struct{}
}

func NewEvaluator(db *store.DB, mgr *relay.Manager, cfg SelectionConfig, emitToUI func(typ, mod, op string, payload []byte)) *Evaluator {
	return &Evaluator{
		db:       db,
		manager:  mgr,
		cfg:      cfg,
		emitToUI: emitToUI,
		forceCh:  make(chan struct{}, 1),
	}
}

func (e *Evaluator) Start(ctx context.Context) {
	go e.loop(ctx)
}

func (e *Evaluator) ForceEvaluate() {
	select {
	case e.forceCh <- struct{}{}:
	default:
	}
}

func (e *Evaluator) GetCurrentSelection() *RelaySelection {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.current
}

func (e *Evaluator) loop(ctx context.Context) {
	// Initial delay to let subscriptions settle
	select {
	case <-time.After(10 * time.Second):
	case <-ctx.Done():
		return
	}

	e.evaluate(ctx)

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.evaluate(ctx)
		case <-e.forceCh:
			e.evaluate(ctx)
		}
	}
}

func (e *Evaluator) evaluate(ctx context.Context) {
	e.mu.Lock()
	current := e.current
	e.mu.Unlock()

	var selection *RelaySelection
	var err error

	if current == nil {
		selection, err = SelectRelays(ctx, e.db, e.manager, e.cfg)
	} else {
		selection, err = IncrementalReselect(ctx, e.db, e.manager, current, e.cfg)
	}

	if err != nil {
		log.Printf("[rendezvous] Evaluation failed: %v", err)
		return
	}

	e.mu.Lock()
	e.current = selection
	e.mu.Unlock()

	if e.emitToUI != nil && selection.Coverage != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"totalFollows":     selection.Coverage.TotalFollows,
			"reachableFollows": selection.Coverage.ReachableFollows,
			"coverageRatio":    selection.Coverage.CoverageRatio,
			"topicRelays":      selection.TopicRelays,
		})
		e.emitToUI("push", "rendezvous", "coverage.update", payload)
	}

	log.Printf("[rendezvous] Evaluation complete: %d topic relays", len(selection.TopicRelays))
}
