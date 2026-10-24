# 05: Account: create, log in, log out, sealed key at rest

Type: task
Status: open
Absorbs: `next-horizon/issues/07` Q1 (its recommendation was "show the key once
with write-this-down framing"; this is that, plus a sealing password)

## What the owner asked for (2026-10-24)

Login / logout / create-account. On an empty install the app shows the mnemonic
and tells the user to save it. *Create account* generates a mnemonic and has
the user choose a username and a password.

## Decisions taken

- **The password seals the key at rest**: Argon2id-derived key, AES-256-GCM
  over the mnemonic. Logout drops the decrypted signer; login re-opens it; a
  wrong password leaves the key genuinely closed. (Rejected: UI-only gate — the
  plaintext file is readable in an Android backup; rejected: no password at
  all — loses the login/logout the owner asked for.)
- **No migration** (owner: sole current user). A legacy
  `<dataDir>/identity.mnemonic` must be refused with a clear message naming the
  file, never silently overwritten or ignored.
- **The sealing lives in Go, not Dart**, so the browser tier (the primary
  target) and native tiers run one implementation. Go has Argon2id and
  AES-GCM in the standard orbit already; the browser tier already round-trips
  the mnemonic through IndexedDB (`cmd/hyfae_ffi/identity_js.go:42-43`), and it
  will round-trip the sealed blob instead.
- **Username is not the password's peer.** Username is the profile nickname
  (kind:0), public and changeable; the password is local and never touches the
  wire or an op payload. Say so in the UI, because "username and password"
  reads like an account on a server and this app has none.
- `cmd/hyfae_ffi/identity_other.go:14-41` deliberately ignores the config
  mnemonic on native builds ("a second source of truth"). That comment has to
  be rewritten rather than quietly kept: after this ticket the config *does*
  carry a restore path on native, and the reason it is safe is that it is
  consumed once at account creation and never re-read.

## Engine surface (currently `identity` exposes only `whoami`)

- `identity.state` — is there an account, is it open, npub, creation time.
- `identity.create` — generate mnemonic, seal with the password, write profile.
- `identity.unlock` / `identity.lock` — open and drop the signer.
- `identity.reveal` — return the mnemonic, gated on an open signer, logged as
  an act (it exports the account key; it should be visible in diagnostics).
- `identity.import` — accept a mnemonic + password, refuse if a sealed key exists.

Every one of these needs to be honest about which tier can do it — the wasm
tier's storage is OPFS/IndexedDB, so `create` there writes through the js path.

## Front end

Empty state → recovery-phrase screen (show once, require an explicit
"I saved it", offer copy and a QR-style print-safe view) → profile screen
(username + password) → feed. Account sheet from the profile: reveal phrase,
change password, log out. No biometric promise this round.

UI work: read `docs/agents/design-doctrine.md` first; the guard test will count
any raw `fontSize:` written here.

## Tests

- Wrong password cannot read the sealed file (and cannot produce a signer).
- Create → lock → unlock round trip on both tiers' identity paths.
- A legacy plaintext file is refused, not overwritten, and the message names it.
- `identity.reveal` is observable as an act (a test that it is logged).
