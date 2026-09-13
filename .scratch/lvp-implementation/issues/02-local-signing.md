# 02: Local signing

**What to build:** A signing port with one implementation for this effort — a local signer that holds a device's private key directly and can sign and verify events on request. Any module that needs to publish a signed event goes through this port rather than handling key material itself. Identity generation/bootstrap (creating a new keypair, or restoring one) produces a signer a module can be handed.

Remote signing (delegating to another device) is explicitly not built here — the port should be shaped so it could be added later without changing callers, but no second implementation is required for this ticket.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] A new identity can be generated, producing a usable local signer.
- [x] An existing identity can be restored (from whatever recovery material the identity system already supports) and produces a signer bound to the same public key as before.
- [x] A module is handed a signer through the module contract (ticket 01) rather than reaching into key storage directly.
- [x] An event signed by the local signer verifies correctly against its own public key.
- [x] The signing port's shape does not hardcode "the key is always local" into its callers — a second implementation could be added later without changing how a module asks to sign something.

## Done

Implemented as `backend/pkg/v3/identity` (`Signer` port, `LocalSigner`, `Generate`/`RestoreMnemonic`/`RestoreKey` — stateless, no persistence, ported crypto math from the old `pkg/identity` without its DB coupling) plus `Identity`/`WithSigner` wiring into `pkg/v3/module.Context` and `pkg/v3/engine`. Code-reviewed; three findings fixed: dead/misleading validation code removed, `Engine.SetSigner` added so `Restart` can actually deliver a new identity (it previously couldn't, contradicting its own doc comment), and typed-nil signers (e.g. a zero-value `Identity`'s nil `*LocalSigner`) are now normalized to a true nil so `ctx.Identity != nil` checks are reliable. Fixing the second review finding surfaced a self-deadlock in `collect()` (write lock held while calling `contextFor`, which now also locks) — caught before shipping, fixed by computing the context before taking the lock. Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), engine/module/identity packages re-verified under `-race` with a forced cache bust.
