# NIP-07 extension identity (nos2x) for the browser tier

Status: in progress (2026-10-14)

User asks: "how hard would it be to add support for nos2x plugin for
wasm version?" then (after the DM-limit discussion) "yes, and start
implementing the fix and the nos2x support."

Two parts:

1. **ADR 0027 / the port fix** — `identity.Signer`'s `ConversationKey`
   asked for key material instead of the encrypt/decrypt capability,
   which made the port's own doc-comment promise (a substitutable
   RemoteSigner) impossible and would have forced "no DMs" on extension
   users. The port becomes `Encrypt/Decrypt(otherPub, text)`;
   LocalSigner derives the key internally. Backend-only, mechanical.

2. **nos2x support** — a browser-tier identity mode where the engine
   signs and encrypts through `window.nostr` (NIP-07) instead of a
   locally held key. Architecture:

   - The bridge (hyfae_bridge.js) resolves `window.nostr.getPublicKey()`
     before init when extension mode is requested (a setting, persisted
     in IndexedDB next to the mnemonic key). The pubkey rides the init
     message; the worker passes it in the engine config
     (`identityMode: "extension"`, `pubkey: "..."`).
   - The Go wasm build constructs an `extensionSigner` (behind
     `go:build js`) with the cached pubkey. Its Sign/Encrypt/Decrypt
     block on a channel that a `js.FuncOf` callback resolves: the wasm
     module posts a sign request onto a JS global the worker forwards to
     the main thread, which calls `window.nostr`, and the reply comes
     back through another JS global → the goroutine wakes. (The engine
     already runs requests off the JS thread via EnqueueRequest, so
     blocking goroutines are safe — this is exactly the design point
     of the worker tier.)
   - Native builds are untouched: `identity_other.go` compiles the same
     `identityFor` seam, and `Identity.Signer` widens from
     `*LocalSigner` to the interface so the js build can return the
     extension signer. The typed-nil normalization
     (`normalizeNilable`) already handles interface-typed nils.

## Tickets

- `issues/01-signer-port-capability.md` — the ADR 0027 port fix
  (Encrypt/Decrypt on the interface, LocalSigner internal key
  derivation, sealer call-site updates, test updates).
- `issues/02-nip07-extension-identity.md` — extensionSigner, worker/
  bridge protocol, init config, Dart settings toggle.
