package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	v3engine "nod3zer0/hyfae-v2/backend/pkg/v3/engine"
)

type cancellationHarness struct {
	queue  chan *requestState
	events chan []byte
}

func newCancellationHarness(t *testing.T) cancellationHarness {
	t.Helper()
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("foreground counter precondition = %d, want 0", got)
	}

	lifecycleMu.Lock()
	oldEngine := eng
	oldQueue := reqQueue
	eng = &v3engine.Engine{}
	reqQueue = make(chan *requestState, 100)
	lifecycleMu.Unlock()

	requestRegistryMu.Lock()
	oldRegistry := requestRegistry
	requestRegistry = make(map[int]*requestState)
	requestRegistryMu.Unlock()

	oldSink := eventSink
	oldHandle := callEngineHandle
	h := cancellationHarness{queue: reqQueue, events: make(chan []byte, 16)}
	eventSink = func(b []byte) { h.events <- b }
	t.Cleanup(func() {
		cancelOutstandingRequests()
		foregroundOps.Store(0)
		callEngineHandle = oldHandle
		eventSink = oldSink
		lifecycleMu.Lock()
		eng = oldEngine
		reqQueue = oldQueue
		lifecycleMu.Unlock()
		requestRegistryMu.Lock()
		requestRegistry = oldRegistry
		requestRegistryMu.Unlock()
	})
	return h
}

func enqueueCancellationTestRequest(t *testing.T, h cancellationHarness, id int, requestType string) *requestState {
	t.Helper()
	raw := EngineRequest{RequestID: id, Module: "test", Operation: "wait", Type: requestType}
	if !EnqueueRequest(string(mustMarshalCancellationRequest(t, raw))) {
		t.Fatal("request was not accepted")
	}
	select {
	case state := <-h.queue:
		return state
	default:
		t.Fatal("accepted request was not queued")
		return nil
	}
}

func mustMarshalCancellationRequest(t *testing.T, req EngineRequest) []byte {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return raw
}

func outstandingRequestCount() int {
	requestRegistryMu.Lock()
	defer requestRegistryMu.Unlock()
	return len(requestRegistry)
}

func assertNoCancellationEvent(t *testing.T, events chan []byte) {
	t.Helper()
	select {
	case event := <-events:
		t.Fatalf("cancelled request emitted %s", event)
	default:
	}
}

func TestCancelQueuedRequestDoesNotExecute(t *testing.T) {
	h := newCancellationHarness(t)
	var calls atomic.Int64
	callEngineHandle = func(context.Context, *v3engine.Engine, string, string, []byte) ([]byte, error) {
		calls.Add(1)
		return []byte(`{"ok":true}`), nil
	}
	state := enqueueCancellationTestRequest(t, h, 101, "query")
	CancelRequest(state.request.RequestID)
	CancelRequest(state.request.RequestID) // duplicate cancellation is a no-op
	handleRequest(state)

	if got := calls.Load(); got != 0 {
		t.Fatalf("cancelled queued request executed %d times", got)
	}
	assertNoCancellationEvent(t, h.events)
	if got := outstandingRequestCount(); got != 0 {
		t.Fatalf("request registry retained %d completed entries", got)
	}
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("foreground counter = %d after cancelled queued request", got)
	}
}

func TestCancelExecutingRequestPropagatesContextAndSuppressesAnswer(t *testing.T) {
	tests := []struct {
		name        string
		requestType string
		payload     []byte
		err         error
	}{
		{name: "result", requestType: "query", payload: []byte(`{"late":true}`)},
		{name: "ack", requestType: "command"},
		{name: "error", requestType: "query", err: errors.New("late failure")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newCancellationHarness(t)
			started := make(chan context.Context, 1)
			callEngineHandle = func(ctx context.Context, _ *v3engine.Engine, _, _ string, _ []byte) ([]byte, error) {
				started <- ctx
				<-ctx.Done()
				return test.payload, test.err
			}
			state := enqueueCancellationTestRequest(t, h, 102, test.requestType)
			done := make(chan struct{})
			go func() {
				defer close(done)
				handleRequest(state)
			}()
			ctx := <-started
			CancelRequest(state.request.RequestID)
			CancelRequest(state.request.RequestID)
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("executing request did not observe cancellation")
			}
			if !errors.Is(ctx.Err(), context.Canceled) {
				t.Fatalf("Engine.Handle context error = %v, want context.Canceled", ctx.Err())
			}
			assertNoCancellationEvent(t, h.events)
			if got := outstandingRequestCount(); got != 0 {
				t.Fatalf("request registry retained %d completed entries", got)
			}
			if got := foregroundOps.Load(); got != 0 {
				t.Fatalf("foreground counter = %d after execution", got)
			}
		})
	}
}

func TestCancelAdmissionWaitDoesNotTakeSlot(t *testing.T) {
	h := newCancellationHarness(t)
	var calls atomic.Int64
	callEngineHandle = func(context.Context, *v3engine.Engine, string, string, []byte) ([]byte, error) {
		calls.Add(1)
		return nil, nil
	}
	state := enqueueCancellationTestRequest(t, h, 103, "query")
	foregroundOps.Add(foregroundConcurrentCap)
	started := make(chan struct{})
	admitted := make(chan bool, 1)
	go func() {
		close(started)
		admitted <- admitForeground(state.ctx, time.Hour)
	}()
	<-started
	CancelRequest(state.request.RequestID)
	select {
	case ok := <-admitted:
		if ok {
			foregroundOps.Add(-1)
			t.Fatal("cancelled waiter took a foreground slot")
		}
	case <-time.After(time.Second):
		t.Fatal("admission wait did not observe cancellation")
	}
	if got := foregroundOps.Load(); got != foregroundConcurrentCap {
		t.Fatalf("cancelled waiter changed saturated counter to %d", got)
	}
	foregroundOps.Add(-foregroundConcurrentCap)
	handleRequest(state)
	if got := calls.Load(); got != 0 {
		t.Fatalf("cancelled waiter executed %d times", got)
	}
	assertNoCancellationEvent(t, h.events)
	if got := outstandingRequestCount(); got != 0 {
		t.Fatalf("request registry retained %d entries", got)
	}
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("foreground counter = %d after waiter cleanup", got)
	}
}

func enqueueIntentRequest(t *testing.T, h cancellationHarness, id int, requestType, intent string) *requestState {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"_intent": intent})
	if err != nil {
		t.Fatalf("marshal intent: %v", err)
	}
	raw := EngineRequest{RequestID: id, Module: "test", Operation: "wait", Type: requestType, Payload: payload}
	if !EnqueueRequest(string(mustMarshalCancellationRequest(t, raw))) {
		t.Fatal("request was not accepted")
	}
	select {
	case state := <-h.queue:
		return state
	default:
		t.Fatal("accepted request was not queued")
		return nil
	}
}

func TestIntentSupersedesOnlyMatchingQueries(t *testing.T) {
	h := newCancellationHarness(t)
	var calls atomic.Int64
	callEngineHandle = func(context.Context, *v3engine.Engine, string, string, []byte) ([]byte, error) {
		calls.Add(1)
		return []byte(`{"ok":true}`), nil
	}
	first := enqueueIntentRequest(t, h, 201, "query", "feed:games")
	second := enqueueIntentRequest(t, h, 202, "query", "feed:games")
	if first.ctx.Err() == nil {
		t.Fatal("older matching read was not superseded")
	}
	if second.ctx.Err() != nil {
		t.Fatal("newest read was cancelled by its own supersession")
	}
	handleRequest(first)
	if got := calls.Load(); got != 0 {
		t.Fatalf("superseded read executed %d times", got)
	}
	assertNoCancellationEvent(t, h.events)
	handleRequest(second)
	if got := calls.Load(); got != 1 {
		t.Fatalf("newest read executed %d times, want 1", got)
	}
}

func TestIntentDoesNotCancelOtherScopesOrCommands(t *testing.T) {
	h := newCancellationHarness(t)
	games := enqueueIntentRequest(t, h, 203, "query", "feed:games")
	news := enqueueIntentRequest(t, h, 204, "query", "feed:news")
	write := enqueueIntentRequest(t, h, 205, "command", "feed:games")
	if games.ctx.Err() != nil || news.ctx.Err() != nil || write.ctx.Err() != nil {
		t.Fatalf("unrelated scope or command was cancelled: games=%v news=%v write=%v", games.ctx.Err(), news.ctx.Err(), write.ctx.Err())
	}
}

func TestCancelUnknownRequestIsNoOp(t *testing.T) {
	h := newCancellationHarness(t)
	CancelRequest(404)
	if got := outstandingRequestCount(); got != 0 {
		t.Fatalf("unknown cancellation created %d registry entries", got)
	}
	state := enqueueCancellationTestRequest(t, h, 404, "query")
	if state.ctx.Err() != nil {
		t.Fatal("unknown cancellation poisoned a later request with the same ID")
	}
	CancelRequest(state.request.RequestID)
	handleRequest(state)
}

func TestShutdownCancelsOutstandingRequests(t *testing.T) {
	loop := startEventLoop
	startEventLoop = func(chan *requestState, chan struct{}) {}
	defer func() { startEventLoop = loop }()
	_, _ = setupTestEngine(t)
	defer ShutdownEngine()
	if !EnqueueRequest(`{"requestId":991,"module":"identity","operation":"whoami","type":"query"}`) {
		t.Fatal("request was not accepted")
	}
	requestRegistryMu.Lock()
	state := requestRegistry[991]
	requestRegistryMu.Unlock()
	if state == nil {
		t.Fatal("accepted request was not registered")
	}
	ShutdownEngine()
	if !errors.Is(state.ctx.Err(), context.Canceled) {
		t.Fatalf("shutdown left request context at %v", state.ctx.Err())
	}
	if got := outstandingRequestCount(); got != 0 {
		t.Fatalf("shutdown retained %d request registry entries", got)
	}
}
