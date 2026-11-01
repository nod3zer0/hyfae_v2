# 02: NIP-07 extension identity (nos2x) for the browser tier

Status: claimed (2026-10-14)
Type: task
Depends on: 01
Landed: done — see the Comments section.

## What

A browser-tier identity mode where the engine's signer bridges to
`window.nostr` (NIP-07; nos2x implements getPublicKey, signEvent, and
the optional nip44 encrypt/decrypt — verified against the nos2x README
and NIP-07).

## Plan

### Go side (all behind `go:build js`, in cmd/hyfae_ffi)

1. `extensionSigner` — implements identity.Signer with the pubkey the
   init config carries. Sign/Encrypt/Decrypt call into a JS bridge
   helper that returns a Promise; the Go side converts it to a blocking
   channel wait (`js.FuncOf` + a `chan []js.Value`, the standard
   syscall/js async pattern). The JS helper lives in the worker
   bootstrap (hyfae_worker.js): it posts a request to the main thread
   and resolves when the reply arrives.
2. Worker↔main-thread protocol: `{t:"nip07req", id, op, params}` /
   `{t:"nip07res", id, ok, result|error}`. The bridge (hyfae_bridge.js)
   owns the main-thread side: `window.nostr.signEvent(event)`,
   `window.nostr.nip44.encrypt(pub, text)`,
   `window.nostr.nip44.decrypt(pub, text)`.
3. `engineConfigSpec` gains `IdentityMode string` ("local" default,
   "extension") and `Pubkey string`. `identityFor` on js returns the
   extensionSigner when mode is extension (pubkey required); otherwise
   the existing mnemonic path. Native `identity_other.go` ignores both
   fields (documented).
4. `Identity.Signer` widens from `*LocalSigner` to `identity.Signer`
   (the interface) — engine wiring is already interface-typed
   (`WithSigner`, `Context.Identity`), so only the Identity struct
   field and its construction sites change. `RestoreMnemonic`/
   `RestoreKey` still return LocalSigner-backed identities; the js
   extension path constructs an `Identity` with the extension signer
   and no mnemonic.

### JS side

5. hyfae_bridge.js: before init, when extension mode is requested
   (read from IndexedDB `identityMode` key), await
   `window.nostr.getPublicKey()`; failure surfaces as a loud init error
   (the app falls back to local identity only if the user switches the
   setting back). Pass `identityMode` + `pubkey` in the init message.
6. hyfae_worker.js: forward the config; install the nip07 request
   handler (posts to main thread, matches replies by id, resolves the
   wasm-side promise).

### Dart side

7. Settings toggle (web-only, kIsWeb-guarded): "Use browser extension
   identity (NIP-07)". Persisted in the same IndexedDB kv store (key
   `identityMode`) via a small seam mirroring the mnemonic's. Toggling
   requires an engine restart — the toggle writes the setting, shows a
   "restart the app to apply" snackbar (the identity is boot-time
   state; hot-swapping a signer mid-session would leave events signed
   by two identities).
   **Superseded 2026-11-02 by auth-login ticket 03 — see Comments.**
8. The settings toggle shows the extension's presence
   (`window.nostr` defined) — when absent, disabled with an
   explanatory subtitle.
   **Superseded: the account gate now asks, and offers nothing when
    `window.nostr` is absent.**

## Open questions (defaults chosen)

- Where does the extension-mode setting surface? Default: the existing
  settings screen, next to the storage/identity concerns. NOT a
  first-boot chooser — the local identity remains the default; the
  extension is opt-in.
- Should the local mnemonic be retained when extension mode is on?
  Default: yes, untouched in IndexedDB — switching back must restore the
  same local identity, and deleting it would be a destructive surprise.

## Comments

2026-10-14: implemented as specced, one deviation worth recording. The
extensionSigner's Go↔JS bridge ended up as two JS globals
(hyfaeNip07Bridge.request/settleRequest, installed by the wasm module
at startup) plus one worker-side forwarding function
(hyfaeNip07Out) that postMessages {t:"nip07req"} to the main thread;
the worker routes {t:"nip07res"} back through settleRequest. The Go
side parks the calling goroutine on a channel behind the Promise —
safe because engine requests already run off the JS thread
(EnqueueRequest). Verified: full backend tree green serially, wasm
tier builds with nop2p, 337 frontend tests green, analyze at the
8-info baseline. NOT yet verified: a live nos2x round trip in a real
browser (no extension in the test environment) — the next
`flutter run -d chrome` sitting with nos2x installed should drive
one post, one DM, and one rating through the extension as the
acceptance pass. The bridge's init failure when the mode is extension
but window.nostr is absent is loud by design (no silent local-key
fallback: the user chose the extension key, signing with a different
one would be worse than an error).

2026-11-02, auth-login ticket 03: items 7 and 8 are gone, and the open
question they answered is answered the other way round. The extension is
now chosen on the account gate, beside create/restore/import, as the
owner's report asked ("the key saved there IS the account - its not
additional login to some other account"): the gate sends
`BootRequest.extensionAccount`, the bridge's `init` takes it as
`useExtension` and resolves `getPublicKey()` before hy_init exactly as
item 5 always did. Two consequences worth stating because they are the
reason for the move rather than side effects of it. (a) The stored
`identityMode` key stopped being a control and became a record: it used
to be applied to whichever boot came next, so a stale pointer outvoted a
passphrase typed at the gate, and a browser whose extension was later
uninstalled could not boot at all. It is now written after a boot that
succeeded, naming the identity that actually opened, and read only by a
boot that carries nothing (a reload, the app's own probe). (b) The
restart snackbar went with the toggle, because the choice is no longer
something applied to a running engine - it is the boot.

Unchanged from this issue and still load bearing: the loud init refusal
(no silent fallback to the local key), the worker-side signer bridge,
and the marker-slot storage shape from multi-account 01. Still unverified
by the same route as before - a live nos2x round trip in a real browser.
