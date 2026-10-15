# 01: Signer port asks for capabilities, not key material

Status: claimed (2026-10-14)
Type: task
ADR: 0027
Landed: same jj change as ticket 02 (the port fix is ticket 02's
dependency; both verified together).

## What

`identity.Signer.ConversationKey(otherPub) ([32]byte, error)` asks for
the raw nip44 conversation key — private-key-derived material no remote
signer (NIP-07, NIP-46) can ever provide. Replace with:

```go
Encrypt(otherPub, plaintext string) (string, error)
Decrypt(otherPub, ciphertext string) (string, error)
```

LocalSigner derives the key internally (ConversationKey becomes
unexported). The sealer's two call sites (messaging/sealer.go Seal and
Open) switch to the capability methods. The v1 tier (`pkg/identity`,
`pkg/messaging`, `pkg/friendship`, `pkg/contact`) is a separate legacy
package and stays untouched.

## Acceptance

- go build ./... green (v3 tree + ffi).
- Existing sealer tests (messaging, engine) green unchanged in
  behavior — they exercise Sign/Seal/Open through the port, so they
  prove the refactor is behavior-neutral.
- signer_test.go: the symmetric-conversation-key test becomes a
  symmetric-encrypt/decrypt round-trip test through the new methods.
