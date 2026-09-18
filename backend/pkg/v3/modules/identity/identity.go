// Package identity exposes the running node's own public identity over
// the module contract (ticket 17 Phase B): the new engine provisions a
// signer internally (a mnemonic auto-generated and persisted per data
// directory at first boot — see cmd/hyfae_ffi's loadOrGenerateIdentity)
// and never accepts a private key over the wire, unlike the old engine's
// identity.generate/identity.restore. The one thing a frontend still
// needs — its own pubkey, to display or share — has nowhere else to come
// from, since a module reaches key material only through module.Context,
// never by reading storage directly.
package identity

import (
	"context"
	"fmt"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func init() {
	module.Register(&Identity{})
}

// Identity is the module. self is captured once, at Provision — nothing
// here is resolved on its own.
type Identity struct {
	pubkey string
	npub   string
}

func (*Identity) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "identity",
		New: func() module.Module { return &Identity{} },
	}
}

var (
	_ module.Provisioner = (*Identity)(nil)
	_ module.Validator   = (*Identity)(nil)
	_ module.Handler     = (*Identity)(nil)
)

func (i *Identity) Provision(ctx module.Context) error {
	i.pubkey = ""
	i.npub = ""
	if ctx.Identity == nil {
		return nil
	}
	i.pubkey = ctx.Identity.Pubkey()
	npub, err := nip19.EncodePublicKey(i.pubkey)
	if err != nil {
		return fmt.Errorf("identity: encode npub: %w", err)
	}
	i.npub = npub
	return nil
}

// Validate rejects a configuration with no identity before any operation
// could return an empty pubkey/npub silently.
func (i *Identity) Validate() error {
	if i.pubkey == "" {
		return fmt.Errorf("identity: no identity configured")
	}
	return nil
}

// WhoamiRequest takes no parameters — whoami always answers for the
// running node's own identity, never anyone else's.
type WhoamiRequest struct{}

// WhoamiResponse is the running node's own public identity.
type WhoamiResponse struct {
	Pubkey string `json:"pubkey"`
	Npub   string `json:"npub"`
}

func (i *Identity) Operations() []module.Operation {
	return []module.Operation{
		module.Op("whoami", i.handleWhoami),
	}
}

func (i *Identity) handleWhoami(context.Context, WhoamiRequest) (WhoamiResponse, error) {
	return WhoamiResponse{Pubkey: i.pubkey, Npub: i.npub}, nil
}
