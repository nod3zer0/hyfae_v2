package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

// fakeNetwork stands in for real relays (a later ticket's job): Publish
// broadcasts to every engine registered with it, exactly like a shared
// relay would, so subscriptions filter locally instead of the network
// doing any addressing.
type fakeNetwork struct {
	mu      sync.Mutex
	engines []*engine.Engine
}

func (n *fakeNetwork) register(e *engine.Engine) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.engines = append(n.engines, e)
}

func (n *fakeNetwork) Publish(_ context.Context, evt nostr.Event) error {
	n.mu.Lock()
	engines := append([]*engine.Engine{}, n.engines...)
	n.mu.Unlock()
	for _, e := range engines {
		e.DeliverEvent(&evt)
	}
	return nil
}

// receiverModule scopes its subscription to gift wraps naming its own
// pubkey in the plaintext "p" tag NIP-59 always sets — the structural,
// pre-decryption way to know a gift wrap is addressed to you, rather than
// relying on Open failing to mean "not for me" (which is indistinguishable
// from a genuinely corrupt event; see Sealer.Open's doc comment). Once
// scoped this way, any error Open does return is a real problem and is
// logged, not swallowed.
type receiverModule struct {
	mu         sync.Mutex
	received   []string
	openErrors int
}

func (m *receiverModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "receiver", New: func() module.Module { return m }}
}

func (m *receiverModule) Subscriptions() []module.Subscription {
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
					m.mu.Lock()
					m.openErrors++
					m.mu.Unlock()
					ctx.Log.Error("failed to open a gift wrap addressed to us", "error", err)
					return err
				}
				m.mu.Lock()
				m.received = append(m.received, rumor.Content)
				m.mu.Unlock()
				return nil
			},
		},
	}
}

func (m *receiverModule) all() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.received))
	copy(out, m.received)
	return out
}

func (m *receiverModule) openErrorCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.openErrors
}

// senderModule sends through ctx.Seal, captured once at Provision — the
// same primitive receiverModule reads through in its Subscription Handle.
// Neither module contains any encryption code of its own.
type senderModule struct {
	seal messaging.Sealer
}

func (m *senderModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "sender", New: func() module.Module { return m }}
}

func (m *senderModule) Provision(ctx module.Context) error {
	m.seal = ctx.Seal
	return nil
}

type sendRequest struct {
	RecipientPub string `json:"recipientPub"`
	Message      string `json:"message"`
}

type sendResponse struct{}

func (m *senderModule) Operations() []module.Operation {
	return []module.Operation{
		module.Op("send", func(ctx context.Context, req sendRequest) (sendResponse, error) {
			err := m.seal.Seal(ctx, req.RecipientPub, nostr.Event{Kind: 1, Content: req.Message})
			return sendResponse{}, err
		}),
	}
}

func TestEngine_SealedMessageDeliveredEndToEndBetweenTwoIdentities(t *testing.T) {
	alice, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	bob, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	net := &fakeNetwork{}

	sender := &senderModule{}
	aliceEngine, err := engine.New(map[string]module.ModuleInfo{
		"sender": sender.HyfaeModule(),
	}, engine.WithSigner(alice.Signer), engine.WithPublisher(net))
	if err != nil {
		t.Fatalf("engine.New(alice): %v", err)
	}
	t.Cleanup(func() { aliceEngine.Shutdown(t.Context()) })
	net.register(aliceEngine)

	bobReceiver := &receiverModule{}
	bobEngine, err := engine.New(map[string]module.ModuleInfo{
		"receiver": bobReceiver.HyfaeModule(),
	}, engine.WithSigner(bob.Signer), engine.WithPublisher(net))
	if err != nil {
		t.Fatalf("engine.New(bob): %v", err)
	}
	t.Cleanup(func() { bobEngine.Shutdown(t.Context()) })
	net.register(bobEngine)

	_, err = aliceEngine.Handle(context.Background(), "sender", "send", mustJSON(t, sendRequest{
		RecipientPub: bob.Signer.Pubkey(),
		Message:      "hey bob",
	}))
	if err != nil {
		t.Fatalf("Handle(send): %v", err)
	}

	// fakeNetwork.Publish delivers synchronously (no transport latency to
	// wait out here — that's a real relay's concern, not this test's), so
	// bob has already processed the message by the time Seal returns.
	if got := bobReceiver.all(); len(got) != 1 || got[0] != "hey bob" {
		t.Fatalf("bob's received messages = %v, want exactly [%q]", got, "hey bob")
	}
	if got := bobReceiver.openErrorCount(); got != 0 {
		t.Fatalf("bob's Open error count = %d, want 0", got)
	}
}

func TestEngine_BystanderNeverAttemptsToOpenAMessageAddressedToSomeoneElse(t *testing.T) {
	alice, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	bob, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	carol, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	net := &fakeNetwork{}

	sender := &senderModule{}
	aliceEngine, err := engine.New(map[string]module.ModuleInfo{
		"sender": sender.HyfaeModule(),
	}, engine.WithSigner(alice.Signer), engine.WithPublisher(net))
	if err != nil {
		t.Fatalf("engine.New(alice): %v", err)
	}
	t.Cleanup(func() { aliceEngine.Shutdown(t.Context()) })
	net.register(aliceEngine)

	bobReceiver := &receiverModule{}
	bobEngine, err := engine.New(map[string]module.ModuleInfo{
		"receiver": bobReceiver.HyfaeModule(),
	}, engine.WithSigner(bob.Signer), engine.WithPublisher(net))
	if err != nil {
		t.Fatalf("engine.New(bob): %v", err)
	}
	t.Cleanup(func() { bobEngine.Shutdown(t.Context()) })
	net.register(bobEngine)

	// Carol is on the same network and subscribes the same way bob does,
	// but the message is addressed to bob, not her.
	carolReceiver := &receiverModule{}
	carolEngine, err := engine.New(map[string]module.ModuleInfo{
		"receiver": carolReceiver.HyfaeModule(),
	}, engine.WithSigner(carol.Signer), engine.WithPublisher(net))
	if err != nil {
		t.Fatalf("engine.New(carol): %v", err)
	}
	t.Cleanup(func() { carolEngine.Shutdown(t.Context()) })
	net.register(carolEngine)

	_, err = aliceEngine.Handle(context.Background(), "sender", "send", mustJSON(t, sendRequest{
		RecipientPub: bob.Signer.Pubkey(),
		Message:      "hey bob",
	}))
	if err != nil {
		t.Fatalf("Handle(send): %v", err)
	}

	if got := bobReceiver.all(); len(got) != 1 {
		t.Fatalf("bob's received messages = %v, want exactly one", got)
	}
	// The point of the fix: carol's Filter excludes the event by its
	// plaintext "p" tag before Open is ever called, so she has neither a
	// received message nor a spurious Open error.
	if got := carolReceiver.all(); len(got) != 0 {
		t.Fatalf("carol received %v, want nothing — the message was not addressed to her", got)
	}
	if got := carolReceiver.openErrorCount(); got != 0 {
		t.Fatalf("carol's Open error count = %d, want 0 — her subscription filter should have excluded the event entirely, never calling Open on it", got)
	}
}

func TestSealer_SealReturnsAClearErrorRatherThanPanickingWithNoPublisher(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	openOnly := messaging.NewSealer(id.Signer, nil)
	err = openOnly.Seal(context.Background(), id.Signer.Pubkey(), nostr.Event{Kind: 1})
	if !errors.Is(err, messaging.ErrNoPublisher) {
		t.Fatalf("error = %v, want it to wrap messaging.ErrNoPublisher", err)
	}
}
