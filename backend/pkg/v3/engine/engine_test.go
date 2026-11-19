package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// kindsModule is a one-subscription module parameterized by kind, so a
// test can declare several subscriptions cheaply.
type kindsModule struct{ kind int }

func (k kindsModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "kinds", New: func() module.Module { return k }}
}

func (k kindsModule) Subscriptions() []module.Subscription {
	return []module.Subscription{{
		Name:   "sub",
		Filter: func(module.Context) nostr.Filter { return nostr.Filter{Kinds: []int{k.kind}} },
		Handle: func(module.Context, *nostr.Event) error { return nil },
	}}
}

type taggedKindModule struct {
	kind int
	tags nostr.TagMap
}

func (m taggedKindModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "tagged", New: func() module.Module { return m }}
}

func (m taggedKindModule) Subscriptions() []module.Subscription {
	return []module.Subscription{{
		Name: "tagged",
		Filter: func(module.Context) nostr.Filter {
			return nostr.Filter{Kinds: []int{m.kind}, Tags: m.tags}
		},
		Handle: func(module.Context, *nostr.Event) error { return nil },
	}}
}

// handlerOnlyModule exposes operations but no subscriptions — the
// SubscriptionFilters-nil contract's other side.
type handlerOnlyModule struct{}

func (handlerOnlyModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "handleronly", New: func() module.Module { return handlerOnlyModule{} }}
}

func (handlerOnlyModule) Operations() []module.Operation {
	return []module.Operation{module.Op("noop", func(_ context.Context, _ struct{}) (struct{}, error) {
		return struct{}{}, nil
	})}
}

// echoModule is the smallest possible module: one operation, nothing else.
type echoModule struct{}

func (echoModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "echo", New: func() module.Module { return echoModule{} }}
}

func (echoModule) Operations() []module.Operation {
	return []module.Operation{
		module.Op("ping", func(_ context.Context, req struct {
			Message string `json:"message"`
		}) (struct {
			Message string `json:"message"`
		}, error) {
			return req, nil
		}),
	}
}

func TestEngine_DispatchesOperationToCorrectModuleAndHandler(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{
		"echo": echoModule{}.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	out, err := e.Handle(context.Background(), "echo", "ping", json.RawMessage(`{"message":"hi"}`))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if string(out) != `{"message":"hi"}` {
		t.Fatalf("Handle output = %s, want %s", out, `{"message":"hi"}`)
	}
}

func TestEngine_UnknownModuleIsAnError(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	_, err = e.Handle(context.Background(), "nope", "ping", nil)
	if err == nil {
		t.Fatal("expected an error for an unknown module")
	}
}

func TestEngine_UnknownOperationIsAnError(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{
		"echo": echoModule{}.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	_, err = e.Handle(context.Background(), "echo", "nope", nil)
	if err == nil {
		t.Fatal("expected an error for an unknown operation")
	}
}

// noOpsModule exists purely to prove Handle distinguishes "this module
// doesn't exist" from "this module exists but has no operations" — the
// two used to produce the identical, misleading error.
type noOpsModule struct{}

func (noOpsModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "no-ops", New: func() module.Module { return noOpsModule{} }}
}

func TestEngine_ModuleWithNoOperationsGetsADistinctError(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{
		"no-ops": noOpsModule{}.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	_, existsErr := e.Handle(context.Background(), "no-ops", "anything", nil)
	_, missingErr := e.Handle(context.Background(), "truly-absent", "anything", nil)
	if existsErr == nil || missingErr == nil {
		t.Fatal("expected both calls to error")
	}
	if existsErr.Error() == missingErr.Error() {
		t.Fatalf("a module with no operations and a genuinely unknown module produced the same error: %v", existsErr)
	}
}

// addingAModuleDoesNotRequireEngineChanges is not a runtime test so much as
// a structural proof: fullModule below is declared entirely in this test
// file and engine.New accepts it through the same generic map any other
// module uses. No engine-package code changes to support it.
type fullModule struct {
	provisioned int32
	validated   int32
	cleaned     int32
	events      int32
}

func (m *fullModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "full", New: func() module.Module { return m }}
}

func (m *fullModule) Provision(module.Context) error {
	atomic.AddInt32(&m.provisioned, 1)
	return nil
}

func (m *fullModule) Validate() error {
	atomic.AddInt32(&m.validated, 1)
	return nil
}

func (m *fullModule) Cleanup() error {
	atomic.AddInt32(&m.cleaned, 1)
	return nil
}

func (m *fullModule) Operations() []module.Operation {
	return []module.Operation{
		module.Op("noop", func(_ context.Context, _ struct{}) (struct{}, error) {
			return struct{}{}, nil
		}),
	}
}

func (m *fullModule) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "sub",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{1}}
			},
			// Handle receives the module.Context the engine already built
			// for Filter — no need to hand-roll storing ctx.Notify from
			// Provision just to use it here.
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				atomic.AddInt32(&m.events, 1)
				return ctx.Notify.Notify(ctx, module.Notification{
					Type:    "demo.event",
					For:     evt.PubKey,
					Payload: evt.Content,
				})
			},
		},
	}
}

func TestEngine_FullLifecycle_ProvisionValidateCollectConnect(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	if atomic.LoadInt32(&m.provisioned) != 1 {
		t.Fatalf("provisioned = %d, want 1", m.provisioned)
	}
	if atomic.LoadInt32(&m.validated) != 1 {
		t.Fatalf("validated = %d, want 1", m.validated)
	}

	_, err = e.Handle(context.Background(), "full", "noop", nil)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

func TestEngine_SubscriptionFiresOnMatchingEventAndNotifies(t *testing.T) {
	m := &fullModule{}
	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	}, engine.WithNotifier(notifier))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "abc", Content: "hello"})

	if got := atomic.LoadInt32(&m.events); got != 1 {
		t.Fatalf("subscription handler invocations = %d, want 1", got)
	}
	notifs := notifier.All()
	if len(notifs) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifs))
	}
	if notifs[0].Module != "full" {
		t.Fatalf("notification.Module = %q, want %q (host must fill this in)", notifs[0].Module, "full")
	}
	if notifs[0].For != "abc" {
		t.Fatalf("notification.For = %q, want %q", notifs[0].For, "abc")
	}
}

// TestEngine_OversizedEventDroppedAtTheSeam proves the ingest size cap
// (the sweep's security H3, ticket 01): an event whose serialized form
// exceeds maxIngestEventSize never reaches a module handler — emission
// budgets count events, never bytes, so the byte bound has to stand at
// the seam itself.
func TestEngine_OversizedEventDroppedAtTheSeam(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	// 256 KiB — engine's maxIngestEventSize; the literal keeps this
	// external test file honest about the bound the seam enforces.
	const cap = 256 << 10
	bulk := strings.Repeat("x", cap)
	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "abc", Content: bulk})
	if got := atomic.LoadInt32(&m.events); got != 0 {
		t.Fatalf("oversized event reached handlers %d time(s), want 0", got)
	}
	// Just under the cap passes: the bound is on serialized size, not a
	// blanket refusal of large content.
	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "abc", Content: strings.Repeat("y", cap/2)})
	if got := atomic.LoadInt32(&m.events); got != 1 {
		t.Fatalf("under-cap event handler invocations = %d, want 1", got)
	}
}

// TestEngine_DeliverWireEventRejectsUnverified proves the wire seam's
// signature gate (the sweep's security M6, ticket 06): an event whose
// id hash or signature does not check is refused before dispatch, so a
// transport that forgot its own verification fails closed here.
func TestEngine_DeliverWireEventRejectsUnverified(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	if e.DeliverWireEvent(&nostr.Event{Kind: 1, PubKey: "abc", Content: "hello"}) {
		t.Fatalf("DeliverWireEvent accepted an unsigned event")
	}
	if got := atomic.LoadInt32(&m.events); got != 0 {
		t.Fatalf("unverified event reached handlers %d time(s), want 0", got)
	}
	// A genuinely signed event passes.
	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	signed := nostr.Event{Kind: 1, PubKey: pub, Content: "hello", CreatedAt: nostr.Now()}
	if err := signed.Sign(priv); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if !e.DeliverWireEvent(&signed) {
		t.Fatalf("DeliverWireEvent rejected a properly signed event")
	}
	if got := atomic.LoadInt32(&m.events); got != 1 {
		t.Fatalf("signed event handler invocations = %d, want 1", got)
	}
}

// TestEngine_SubscriptionFiltersUnionsKindsSortedDeduped proves the wire
// half of push delivery's inbound leg (ticket 32): a transport standing up
// one subscription to feed DeliverEvent asks the engine for the kinds it
// needs, and gets every installed subscription's kinds — unioned, sorted,
// deduplicated — regardless of which module declared them.
func TestEngine_SubscriptionFiltersUnionsKindsSortedDeduped(t *testing.T) {
	m := &fullModule{}
	other := &kindsModule{kind: 7} // distinct kind, plus a duplicate of fullModule's via the third below
	e, err := engine.New(map[string]module.ModuleInfo{
		"full":     m.HyfaeModule(),                       // kind 1
		"other":    other.HyfaeModule(),                   // kind 7
		"dup-kind": (&kindsModule{kind: 1}).HyfaeModule(), // duplicates fullModule's kind 1, on purpose
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	if got := e.SubscriptionFilters(); !slices.Equal(got, []int{1, 7}) {
		t.Fatalf("SubscriptionFilters() = %v, want [1 7] (unioned, sorted, deduplicated)", got)
	}
}

func TestEngine_SubscriptionTagFiltersKeepUntaggedConsumerBroad(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{
		"tagged": taggedKindModule{kind: 1985, tags: nostr.TagMap{"L": {"ugc"}}}.HyfaeModule(),
		"broad":  kindsModule{kind: 1985}.HyfaeModule(),
		"other":  taggedKindModule{kind: 8803, tags: nostr.TagMap{"d": {"trust"}}}.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	got := e.SubscriptionTagFilters()
	if len(got[1985]) != 1 || len(got[1985][0]) != 0 {
		t.Fatalf("kind 1985 alternatives = %v, want one broad request because an untagged consumer exists", got[1985])
	}
	if len(got[8803]) != 1 || !slices.Equal(got[8803][0]["d"], []string{"trust"}) {
		t.Fatalf("kind 8803 alternatives = %v, want the declared d constraint", got[8803])
	}
}

// TestEngine_SubscriptionFiltersWithNoKindSubscriptionsIsNil pins the
// contract the FFI root relies on: nil (not an empty non-nil slice — the
// distinction is len, but the zero value communicates "nothing to
// subscribe to" to a caller deciding whether to stand up a pump at all).
func TestEngine_SubscriptionFiltersWithNoKindSubscriptionsIsNil(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{
		"handler": (&handlerOnlyModule{}).HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	if got := e.SubscriptionFilters(); got != nil {
		t.Fatalf("SubscriptionFilters() = %v, want nil for a module with no subscriptions", got)
	}
}

func TestEngine_NonMatchingEventDoesNotFireSubscription(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	e.DeliverEvent(&nostr.Event{Kind: 9999, PubKey: "abc"})

	if got := atomic.LoadInt32(&m.events); got != 0 {
		t.Fatalf("subscription handler invocations = %d, want 0 for a non-matching kind", got)
	}
}

func TestEngine_RestartDoesNotDuplicateSubscriptions(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	// Simulate what an identity restore does: re-run provisioning and
	// re-collect this module's subscriptions, more than once.
	if err := e.Restart(context.Background(), "full"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if err := e.Restart(context.Background(), "full"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if err := e.Restart(context.Background(), "full"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	// Restart must re-validate, not just re-provision.
	if got := atomic.LoadInt32(&m.validated); got != 4 { // 1 at boot + 3 restarts
		t.Fatalf("validated = %d, want 4 (once at boot, once per restart)", got)
	}

	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "abc"})

	if got := atomic.LoadInt32(&m.events); got != 1 {
		t.Fatalf("subscription handler invocations after 3 restarts = %d, want exactly 1 (no duplicates)", got)
	}
}

// rejectingModule fails Validate, so it must never see a Worker start —
// not just for itself, but for any sibling module in the same boot.
type rejectingModule struct{}

func (rejectingModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "rejecting", New: func() module.Module { return rejectingModule{} }}
}

func (rejectingModule) Validate() error { return fmt.Errorf("intentionally rejected") }

type workerModule struct {
	started int32
}

func (w *workerModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "worker-sibling", New: func() module.Module { return w }}
}

func (w *workerModule) Run(ctx context.Context) error {
	atomic.AddInt32(&w.started, 1)
	<-ctx.Done()
	return ctx.Err()
}

func TestEngine_ValidateFailureAbortsBeforeAnySiblingWorkerStarts(t *testing.T) {
	w := &workerModule{}
	_, err := engine.New(map[string]module.ModuleInfo{
		"worker-sibling": w.HyfaeModule(),
		"rejecting":      rejectingModule{}.HyfaeModule(),
	})
	if err == nil {
		t.Fatal("expected engine.New to fail boot")
	}

	// Give a wrongly-started worker a moment to increment, if it were
	// going to.
	time.Sleep(20 * time.Millisecond)
	if got := atomic.LoadInt32(&w.started); got != 0 {
		t.Fatalf("sibling worker started = %d times, want 0 — Validate failing for one module must abort before any module's Run begins", got)
	}
}

// resolvingModule looks up a sibling by ID during its own Provision — the
// pattern Context.Module's own documentation endorses. Before the fix,
// this failed under map iteration order roughly 95% of the time, because
// modules were provisioned in the same pass they were constructed.
type resolvingModule struct {
	targetID string
	resolved int32
}

func (r *resolvingModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "resolver", New: func() module.Module { return r }}
}

func (r *resolvingModule) Provision(ctx module.Context) error {
	if _, err := ctx.Module(r.targetID); err != nil {
		return fmt.Errorf("resolve sibling: %w", err)
	}
	atomic.AddInt32(&r.resolved, 1)
	return nil
}

type siblingModule struct{}

func (siblingModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "sibling", New: func() module.Module { return siblingModule{} }}
}

func TestEngine_SiblingResolutionDuringProvisionIsOrderIndependent(t *testing.T) {
	for i := 0; i < 20; i++ {
		r := &resolvingModule{targetID: "sibling"}
		_, err := engine.New(map[string]module.ModuleInfo{
			"resolver": r.HyfaeModule(),
			"sibling":  siblingModule{}.HyfaeModule(),
		})
		if err != nil {
			t.Fatalf("run %d: engine.New: %v", i, err)
		}
		if atomic.LoadInt32(&r.resolved) != 1 {
			t.Fatalf("run %d: sibling was not resolved during Provision", i)
		}
	}
}

func TestEngine_ShutdownStopsFurtherDelivery(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "abc"})
	if got := atomic.LoadInt32(&m.events); got != 1 {
		t.Fatalf("before shutdown: invocations = %d, want 1", got)
	}

	if err := e.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	e.DeliverEvent(&nostr.Event{Kind: 1, PubKey: "abc"})
	if got := atomic.LoadInt32(&m.events); got != 1 {
		t.Fatalf("after shutdown: invocations = %d, want still 1 (no further delivery)", got)
	}

	if got := atomic.LoadInt32(&m.cleaned); got != 1 {
		t.Fatalf("cleaned = %d, want 1", got)
	}
}

func TestEngine_ShutdownIsIdempotentAndAlwaysCompletesCleanup(t *testing.T) {
	m := &fullModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"full": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	// A Shutdown call with an already-expired context must still start
	// the shutdown work and let a later call observe its completion,
	// rather than latching "done" without ever running Cleanup.
	expired, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if err := e.Shutdown(expired); err == nil {
		t.Fatal("expected the expired-context call to return an error")
	}

	if err := e.Shutdown(context.Background()); err != nil {
		t.Fatalf("second Shutdown call: %v", err)
	}
	if got := atomic.LoadInt32(&m.cleaned); got != 1 {
		t.Fatalf("cleaned = %d, want 1 — Cleanup must still run even though the first Shutdown call's context expired first", got)
	}
}

type erroringWorker struct {
	ran chan struct{}
}

func (w *erroringWorker) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "worker", New: func() module.Module { return w }}
}

func (w *erroringWorker) Run(ctx context.Context) error {
	close(w.ran)
	<-ctx.Done()
	return ctx.Err()
}

func TestEngine_WorkerRunsAndStopsOnShutdown(t *testing.T) {
	w := &erroringWorker{ran: make(chan struct{})}
	e, err := engine.New(map[string]module.ModuleInfo{
		"worker": w.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	select {
	case <-w.ran:
	case <-time.After(time.Second):
		t.Fatal("worker never started")
	}

	done := make(chan struct{})
	go func() {
		e.Shutdown(context.Background())
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Shutdown did not return promptly after the worker's context was cancelled")
	}
}
