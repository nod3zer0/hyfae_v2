# The sealing passphrase is a boot-time input, and locked means no engine

Date: 2026-10-25
Status: accepted

## Context

User-testing ticket 05 asked for create-account, log-in and log-out. The
question underneath it is what a passphrase would actually protect. Before
this ticket the device key sat in the clear where any read could reach it:
`<dataDir>/identity.mnemonic` on the native tiers, and on the browser tier
the mnemonic itself round-tripped through IndexedDB
(`cmd/hyfae_ffi/identity_js.go`) and through the init config. An
unencrypted Android backup carries that file, and the browser profile
directory is one `find` from the same thing.

A UI-only gate was the obvious cheaper option and it was rejected: it hides
the app, not the key. A password that gates a screen while the key sits
plaintext next to it buys a lock icon. What was wanted was that a wrong
passphrase leave the key *closed*, which means the key must not exist in
recoverable form until the passphrase has been checked — Argon2id-derived
key, AES-256-GCM over the mnemonic, in Go (`pkg/sealedkey`), so the browser
tier and the native tiers share one implementation rather than two
assertions about the same bytes.

The constraint that decides where the passphrase can be asked for is not in
the ticket. It is that **most of the node refuses to boot without an
identity**. Of the twenty modules the standard manifest registers, eleven fail
their own `Validate()` with no signer — `post`, `comment`, `follow`, `dm`,
`rating`, `profile`, `wiki`, `notification`, `moderation`, `friendship`,
`community`, each answering "no identity configured", because an operation
that signs nothing has no honest answer — and `Engine.Init` aborts on the
first such refusal. Five (`relay`, `topic`, `media`, `search`, `rendezvous`)
check only their host handles and would boot keyless; three (`bazaar`,
`retention`, `swarm`) implement no `Validate` at all. So the engine *library*
permits a keyless engine — `WithSigner` says so in its own doc comment — while
the composition root cannot: a node where eleven modules refused to be
provisioned is not a degraded node, it is a failed boot. `InitEngine`
therefore has to produce a key or produce no engine. There is no running node
to hand a passphrase to, so the passphrase arrives before the node exists, and
"logged out" cannot be a field on a running engine.

Measured cost of the choice, on this machine (`pkg/sealedkey`, `-count=1`):
the generic Blake2b long the browser tier uses, Seal 169 ms / Open 133 ms;
the `blamka_amd64` path on native, Seal 137 ms / Open 108 ms.

## Decision

**The passphrase is an input to boot, not a parameter of an operation.**
`hy_init`'s config carries `password`, `createAccount`, `restore` and
`sealedKey`; `InitEngine` resolves the account before a single module
exists, and every refusal happens there. The policy lives in
`cmd/hyfae_ffi/account.go`, build-tag-free, one state machine —
create / restore / unlock, and the refusals — shared by the native tiers and
the browser tier. Those tiers supply only `keyStore`: three methods, plus
`installSealedKey` for a re-sealed envelope. Anything else split by tier
would be a second answer to "what does a wrong passphrase do", and the
browser tier is the primary target where the two would drift.

**Locked is the engine's lifecycle, not a state inside it.** Log out by
calling `hy_shutdown`; `shutdownLocked` drops the opened account along with
every module's cached copy of the pubkey. Log back in by booting again with
a passphrase. A "locked" flag on a live engine would keep those caches
reachable and would let a module answer with a signer nobody authorised —
the opposite of the thing asked for.

**A refusal names itself in a reason beside the stage.** `InitFailure`
gained `reason` next to `stage`, because one prose string written for a bug
report cannot drive a screen: `locked` and `no-account` are two different
screens, and `wrong-passphrase` is the first one re-asked rather than a dead
end. The vocabulary is `pkg/v3/account`'s and `identity.changePassword`
answers with the same words, so the lock screen and the change-passphrase
form cannot spell one condition two ways — which is how a UI ends up with a
screen that never appears.

**Key custody stays with the composition root.** The identity module answers
`state`, `reveal` and `changePassword` through a `Custody` handle attached
to a pre-made instance — the wiring the relay, follow and media modules
already use for their host handles — so the module that speaks for the
account never owns the key, its passphrase, or the storage either lives in.
ADR 0027's rule holds one layer over it: the `Signer` port carries
capabilities, never key material, and the phrase reaches a module through an
interface a module can be built without. A registry-built instance (hyfsim's
scripted personas, a unit test) has an identity and no custody, and says so:
`state` reports custody `unavailable` and `reveal` refuses.

**The browser tier's storage is supplied by its host, in both
directions.** `InitEngine` is synchronous and a worker blocked inside a Go
call cannot await its own IndexedDB, so the blob arrives in the config the
host read beforehand, and leaves through the `hyfaeNewSealedKey` global
after a create. A passphrase change is not given a second global: the new
envelope comes back in the *response*, on the thread that asked for it, so
there is one channel and the caller learns whether the write carried it.

**A legacy plaintext key is named and refused.** Never read, never
overwritten, never deleted: on native the path, on the browser tier the
IndexedDB triple. `config.mnemonic` survives as the field that means "a
legacy key exists here" precisely for the case the tier can be caught in —
stale `hyfae_bridge.js` against a newer `hyfae.wasm`, shipped separately and
so independently versioned. That combination gets a refusal naming the key
rather than a fresh identity, because silent re-generation is the one failure
this file exists to make impossible.

**`identity.reveal` is allowed to be what it is.** It exports the account
key, gated on the account being open at all — which on every tier means
somebody typed the passphrase this session. It is recorded as an act on the
way out (the identity, the word count, never the words) and it refuses on
the two paths where there is nothing to show: no custody, and the extension
identity whose key lives in `window.nostr`.

**Redaction is shared and measured, not copied.** `hy_init` logged its
config verbatim, which was a mnemonic and became a passphrase. One
`redactedConfigJSON` now serves both tiers, and its test walks every string
field of the config by reflection, failing unless the field is blanked or
argues, in a reviewable allowlist, that printing it is fine.

## Consequences

- **Every boot pays the KDF**, once, 137-169 ms. The `cmd/hyfae_ffi` suite
  pays it about fifty times and went from 2.3 s to ~11.7 s. That cost was
  accepted rather than avoided with a weakened test KDF, because a suite
  that stubs the derivation also stops noticing a blob that opens under the
  wrong key.
- **No screen can ask the engine whether it is locked.** There is no engine
  to ask. The answer comes from the boot that failed, on
  `hy_last_error_json`, and `identity.state` deliberately reports no
  `locked`/`no-account` — a screen that asked it would hang, and one that
  invented it would read a field nobody sets.
- **The opened account holds its phrase in RAM** for as long as the engine
  runs, because `reveal` can be invoked hours after the unlock that made it
  possible and an account that cannot reproduce its own phrase cannot answer
  it. Go offers no way to promise the bytes leave memory, and the comment on
  `accountAnswer.Mnemonic` says so rather than implying a guarantee. What
  `shutdownLocked` buys is that nothing in the process can still sign or show
  it, because nothing holds the object that knows it.
- **A passphrase change cannot change the identity, and a refusal changes
  nothing.** The current passphrase is verified by opening the envelope the
  account came from — not by comparing phrases held in memory, which would
  pass on a bug that passed the phrase instead of the passphrase — and the
  in-memory pointer to the current envelope moves only after the new one is
  installed, so a refused change does not leave the next attempt failing
  against a file that was never written.
- **There is no in-process account switch.** Logout tears the engine down and
  login rebuilds it; the FFI shim was already a process singleton with a
  tested re-init path, so this is the existing lifecycle rather than a new
  one.
- **Nothing records when an account was created**, so `identity.state`
  reports no creation time. A file's mtime would be a number that changes on
  copy and says nothing about the identity, and the ticket asked for it;
  saying so is cheaper than shipping a figure the UI cannot trust.
- **Not done, on purpose, this round**: no biometric unlock, no key rotation,
  no second account per data directory, and no recovery of a lost passphrase
  — the recovery phrase, shown once at creation and behind an explicit
  `reveal` afterwards, is the recovery path.
