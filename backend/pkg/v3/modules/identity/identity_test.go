package identity_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr/nip19"

	v3identity "nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/identity"
)

func TestIdentityModule_WhoamiReturnsPubkeyAndNpub(t *testing.T) {
	info, ok := module.Registered()["identity"]
	if !ok {
		t.Fatal(`"identity" module was not registered`)
	}

	id, err := v3identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	mod := info.New()
	if err := mod.(module.Provisioner).Provision(module.Context{Identity: id.Signer}); err != nil {
		t.Fatalf("Provision: %v", err)
	}

	handler := mod.(module.Handler)
	var op module.Operation
	for _, o := range handler.Operations() {
		if o.Name == "whoami" {
			op = o
		}
	}
	if op.Invoke == nil {
		t.Fatal(`"whoami" operation not found`)
	}

	out, err := op.Invoke(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}

	var resp struct {
		Pubkey string `json:"pubkey"`
		Npub   string `json:"npub"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if resp.Pubkey != id.Signer.Pubkey() {
		t.Fatalf("pubkey = %q, want %q", resp.Pubkey, id.Signer.Pubkey())
	}
	wantNpub, err := nip19.EncodePublicKey(id.Signer.Pubkey())
	if err != nil {
		t.Fatalf("EncodePublicKey: %v", err)
	}
	if resp.Npub != wantNpub {
		t.Fatalf("npub = %q, want %q", resp.Npub, wantNpub)
	}
}

func TestIdentityModule_ValidateRejectsNoIdentity(t *testing.T) {
	info, ok := module.Registered()["identity"]
	if !ok {
		t.Fatal(`"identity" module was not registered`)
	}

	mod := info.New()
	if err := mod.(module.Provisioner).Provision(module.Context{}); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if err := mod.(module.Validator).Validate(); err == nil {
		t.Fatal("Validate did not reject a nil identity")
	}
}

func TestIdentityModule_ReprovisionWithNilIdentityClearsThePrevious(t *testing.T) {
	info, ok := module.Registered()["identity"]
	if !ok {
		t.Fatal(`"identity" module was not registered`)
	}

	id, err := v3identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	mod := info.New()
	provisioner := mod.(module.Provisioner)
	if err := provisioner.Provision(module.Context{Identity: id.Signer}); err != nil {
		t.Fatalf("Provision: %v", err)
	}

	// A signer removed/swapped (e.g. Engine.Restart re-provisioning every
	// module) must not leave the previous identity's pubkey/npub behind —
	// Validate should reject this exactly as it would a module that was
	// never provisioned at all.
	if err := provisioner.Provision(module.Context{}); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if err := mod.(module.Validator).Validate(); err == nil {
		t.Fatal("Validate did not reject a re-provision with a nil identity — stale pubkey/npub from the first Provision leaked through")
	}
}
