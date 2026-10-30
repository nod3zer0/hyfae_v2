# The Signer port asks for capabilities, not key material

Date: 2026-10-14
Status: accepted (amends ADR 0004)

## Context

ADR 0004 shaped `identity.Signer` as the port for "everything that needs a
signature," with `LocalSigner` shipping and a remote signer deferred. The
port as originally written:

```go
type Signer interface {
    Pubkey() string
    Sign(evt *nostr.Event) error
    ConversationKey(otherPub string) ([32]byte, error)
}
```

The `ConversationKey` method asks for **key material**: the raw nip44
conversation key derived from the private key. For `LocalSigner` — the only
implementation — that is indistinguishable from asking for the *capability*
("encrypt/decrypt a message with this peer"), because the sealer
immediately feeds the key into `nip44.Encrypt/Decrypt`. But the port's own
doc comment promises that "a future RemoteSigner (delegating to another
device, NIP-46-style) can be substituted without changing how a module
asks to sign something" — and no remote signer can satisfy
`ConversationKey`. NIP-07 (`window.nostr`, nos2x and friends) deliberately
never exposes key material; it offers signing and, optionally,
`nip44.encrypt/decrypt` as operations. NIP-46 is the same: it relays
sign/encrypt/decrypt *requests*, never keys.

The port named in its own doc comment is impossible under its own
contract. The flaw was surfaced when scoping NIP-07 (nos2x) support for
the browser tier: DMs and friendship requests (the gift-wrapped paths,
ADR 0025) would have been impossible under the old shape, and the obvious
"skip DMs for extension users" workaround would have degraded the product
to paper over a port bug.

## Decision

The port asks for what callers actually need — the capability, not the
key material:

```go
type Signer interface {
    Pubkey() string
    Sign(evt *nostr.Event) error
    Encrypt(otherPub, plaintext string) (string, error)
    Decrypt(otherPub, ciphertext string) (string, error)
}
```

`LocalSigner` implements Encrypt/Decrypt by deriving the conversation key
internally (`ConversationKey` becomes an unexported helper; the v1
`pkg/identity.Signer` — a separate, legacy tier — is untouched). The legacy
tier this sentence keeps untouched was later deleted with the whole pre-v3
tree ([ADR 0040](0040-the-pre-v3-tree-is-retired.md)); the port this ADR
defines is now the only `Signer` in the codebase. The
sealer's two call sites change shape but not behavior: the ciphertext
strings on the wire are identical nip44 either way, so no event format,
no stored data, and no relay-visible contract changes.

This is the port shape every remote-signing mechanism can implement:
NIP-07's optional `window.nostr.nip44.encrypt/decrypt` methods map
one-to-one, and a future NIP-46 signer relays the same two operations.

### Consequence recorded for extension identities

NIP-07's encrypt/decrypt is async and per-message, so an
extension-identity user's DM read path pays one worker→main-thread round
trip per gift-wrap unwrap (the engine lives in the Worker; the extension
lives on the main thread). Acceptable for chat volumes; recorded here so
nobody rediscovers it as a bug.

## Consequences for nos2x support (the ticket this ADR unblocks)

- A browser-tier user may run the engine under an extension identity:
  `window.nostr.getPublicKey()` is resolved by the bridge *before* init,
  the pubkey rides the init config, and every Sign is an async
  worker→main-thread round trip.
- The capability port means DMs and friendship requests work identically
  under the extension identity — the original "oversight" is fully
  closed, not worked around.
