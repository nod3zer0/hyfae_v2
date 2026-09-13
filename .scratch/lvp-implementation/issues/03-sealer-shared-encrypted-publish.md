# 03: Sealer — shared encrypted publish

**What to build:** One reusable primitive for "encrypt this, gift-wrap it, publish it" — the sequence every module that needs private delivery (friendship, and later anything else) currently either has to reimplement or, worse, actually does reimplement inline today. Any module needing to send an encrypted message to a specific recipient calls this one primitive; it does not construct the encryption/gift-wrap/publish sequence itself.

**Blocked by:** 02 (needs a signer to encrypt and sign with)

**Status:** ready-for-agent

- [x] A module can send an encrypted message to a recipient's public key through one call, without itself touching encryption or gift-wrap construction.
- [x] The recipient can decrypt and read the message using their own signer.
- [x] Two different modules needing private delivery both go through this same primitive rather than each having their own copy of the sequence.
- [x] Sending an encrypted message end-to-end between two local identities is demonstrable without any module-specific code beyond calling the primitive.

## Done

Implemented as `backend/pkg/v3/messaging` (`Sealer`, `Publisher`/`PublisherFunc`) plus `Seal`/`WithPublisher`/`SetPublisher` wiring into `pkg/v3/module.Context` and `pkg/v3/engine`. Demonstrated end-to-end with two full engines (two local identities) exchanging a sealed message over a shared fake network, each side a real module going through `ctx.Seal` — sender via an `Operation`, receiver via a `Subscription`.

Code-reviewed; five findings fixed: `WithPublisher` now normalizes a typed-nil `Publisher` the same way `WithSigner` already did for `Signer` (generalized into one `normalizeNilable[T]` helper); `Seal` returns a clear `ErrNoPublisher` instead of panicking when built Open-only; added `SetPublisher` for symmetry with `SetSigner`; and — the most substantive fix — `Open`'s "which error means not-addressed-to-me" ambiguity was resolved structurally rather than papered over: NIP-59 gift wraps carry the recipient in a plaintext `p` tag, so a receiver's subscription filters on that tag before ever calling `Open`, making any `Open` error a genuine problem worth surfacing rather than an expected case to swallow (added a three-identity regression test proving a bystander's filter excludes a message never addressed to them, with zero `Open` calls attempted). ADR 0005 corrected to describe the actual `nostr.Event`-based shape shipped, rather than a `Note`/`Sender` shape that doesn't exist yet. Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), affected packages re-verified fresh under `-race`.
