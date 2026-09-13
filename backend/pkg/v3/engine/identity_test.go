package engine_test

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// signingModule proves a module gets a working signer through
// module.Context rather than reaching into key storage itself. It has no
// storage import at all — Provision is its only source of Identity.
type signingModule struct {
	pubkeySeenAtProvision string
	signedEventPubkey     string
}

func (m *signingModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "signing", New: func() module.Module { return m }}
}

func (m *signingModule) Provision(ctx module.Context) error {
	m.pubkeySeenAtProvision = ctx.Identity.Pubkey()

	evt := &nostr.Event{Kind: 1, PubKey: ctx.Identity.Pubkey(), CreatedAt: nostr.Now(), Content: "hi"}
	if err := ctx.Identity.Sign(evt); err != nil {
		return err
	}
	ok, err := evt.CheckSignature()
	if err != nil {
		return err
	}
	if !ok {
		m.signedEventPubkey = "signature did not verify"
		return nil
	}
	m.signedEventPubkey = evt.PubKey
	return nil
}

func TestEngine_ModuleReceivesTheConfiguredSignerThroughContext(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	m := &signingModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"signing": m.HyfaeModule(),
	}, engine.WithSigner(id.Signer))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(t.Context()) })

	if m.pubkeySeenAtProvision != id.Signer.Pubkey() {
		t.Fatalf("module saw pubkey %q via Context, want %q", m.pubkeySeenAtProvision, id.Signer.Pubkey())
	}
	if m.signedEventPubkey != id.Signer.Pubkey() {
		t.Fatalf("module signed an event that did not verify (got %q)", m.signedEventPubkey)
	}
}

func TestEngine_WithoutWithSignerContextIdentityIsNil(t *testing.T) {
	e, err := engine.New(map[string]module.ModuleInfo{
		"echo": echoModule{}.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(t.Context()) })
	// No assertion beyond "boot didn't panic" — an engine with no signer
	// configured (e.g. before an identity exists yet) must still be
	// constructible; modules that need signing are responsible for
	// checking ctx.Identity != nil themselves.
}

// nilCheckModule records whether ctx.Identity == nil at Provision, rather
// than assuming it's set — this is exactly the check WithSigner's contract
// promises will work regardless of which concrete Signer type produced
// the nil.
type nilCheckModule struct {
	identityWasNil bool
}

func (m *nilCheckModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "nilcheck", New: func() module.Module { return m }}
}

func (m *nilCheckModule) Provision(ctx module.Context) error {
	m.identityWasNil = ctx.Identity == nil
	return nil
}

func TestEngine_WithSignerNormalizesATypedNilPointerToATrueNilInterface(t *testing.T) {
	// A zero-value Identity (e.g. one not yet populated by a generate/
	// restore call) has a nil *LocalSigner — a real path to exactly this
	// typed-nil, not a contrived one.
	var zeroValue identity.Identity

	m := &nilCheckModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"nilcheck": m.HyfaeModule(),
	}, engine.WithSigner(zeroValue.Signer))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(t.Context()) })

	if !m.identityWasNil {
		t.Fatal("ctx.Identity == nil was false for a typed-nil *LocalSigner — the nil-check contract WithSigner documents is broken")
	}
}

func TestEngine_SetSignerThenRestartUpdatesWhatAModuleSees(t *testing.T) {
	first, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	second, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	m := &signingModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"signing": m.HyfaeModule(),
	}, engine.WithSigner(first.Signer))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(t.Context()) })

	if m.pubkeySeenAtProvision != first.Signer.Pubkey() {
		t.Fatalf("initial pubkey = %q, want %q", m.pubkeySeenAtProvision, first.Signer.Pubkey())
	}

	// This is what an identity restore does: install the new signer, then
	// restart every module that needs to see it.
	e.SetSigner(second.Signer)
	if err := e.Restart(t.Context(), "signing"); err != nil {
		t.Fatalf("Restart: %v", err)
	}

	if m.pubkeySeenAtProvision != second.Signer.Pubkey() {
		t.Fatalf("after SetSigner+Restart, module saw pubkey %q, want %q — Restart's own doc comment promises this is what an identity restore triggers", m.pubkeySeenAtProvision, second.Signer.Pubkey())
	}
}
