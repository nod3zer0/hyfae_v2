# 01: Switching accounts on one device - design before code

Type: research
Status: resolved 2026-10-29 - owner decisions in; burndown 02-04 all resolved 2026-10-30
Blocked by: —
ADR: 0037 (one identity per boot), 0040 (key storage tiers)

## Why

Live report 2026-10-29, third half: "no way to switch accounts." A person with
two Nostr identities - a common shape: one public, one work, one throwaway -
has exactly one slot on this device. Holding a second identity means wiping
the first's sealed key from the platform's storage and typing its passphrase or
phrase back in, over the first account's still-sealed envelope. Nothing in the
app even admits the situation exists.

The 2026-10-29 logout work made this the next question rather than a distant
one: logging out now lands the reader on the account gate in one tap, and the
gate is precisely where an account picker belongs. The door exists; behind it
is a room for one.

## Where today stands (verified, not remembered)

- **One identity per boot is load-bearing.** ADR 0037: the engine boots one
  identity or locks; the sealing passphrase is a boot-time input; a locked
  device has no node to ask anything. Any multi-account design that wants two
  live identities at once is a different, much larger project and is out of
  scope here.
- **One envelope per device, per tier.** Native: the Go side seals the key into
  the data dir (with the platform-vault tier of ADR 0040 in front of it on
  desktop). Browser: `sealedKey` in IndexedDB `hyfae-identity` / store `kv`,
  plus the `identityMode` flag in the same store (local vs NIP-07 extension).
  One key namespace, one record, one identity.
- **One node DB.** `<dataDir>/hyfae_v3.db` on native, `hyfae_v3.db` in OPFS in
  the browser worker. Every module's tables - follow lists, trust opinions,
  WoT state, notification read marks - live in it and are written as *the*
  booted identity.
- **The Go account package already refuses multiplicity, politely.** A create
  or restore requested over an existing account is refused with
  `account-exists` (`backend/pkg/v3/account/account.go:43`). That guard is a
  one-slot invariant, not a selector: nothing on the wire names *which*
  account a request means, because today the answer is always the only one.

## The design space

Three decisions, in dependency order.

### 1. Slots: N envelopes instead of one

The storage tiers keep their shapes, only the key namespaces grow:

- Browser: IndexedDB records keyed by pubkey (or pubkey8) instead of the
  single `sealedKey` row; `identityMode` becomes per-slot. OPFS gets one DB
  per account (see decision 2).
- Native: one sealed envelope file (or one vault item) per account, keyed by
  pubkey8 - the short prefix is enough to disambiguate a handful of local
  slots and leaks nothing the npub doesn't.

The boot request gains a selector: "unlock *this* slot" carries the slot's
pubkey so the engine opens the envelope the passphrase is actually for. The
`account-exists` guard becomes "that pubkey already has a slot" - same
sentence, finer subject. The wire still never carries the passphrase past the
sealing boundary (ADR 0037 is untouched).

### 2. The node DB: shared or per account - the hard question

**Recommendation: per account.** Native `dataDir/<pubkey8>/hyfae_v3.db`,
browser OPFS `hyfae_v3-<pubkey8>.db`. Reasons, strongest first:

- Trust is authored by an identity. The opinions/WoT tables are evidence *this
  key* gathered and stances *this key* took. A shared DB either leaks one
  identity's view of the world into another's feed (quietly - nothing in the
  schema says whose row it is) or needs a `subject_pubkey` column threaded
  through every trust, follow, and read-state query forever. The per-account
  split makes the existing schema correct by construction.
- Read state is personal. Notification read marks, scroll positions, dm view
  state: shared, they announce in account B's UI what account A has seen.
- Deletion becomes honest. "Remove this account from this device" is a
  directory/file delete, not row surgery across forty tables with foreign
  keys that were never designed to be cut by subject.

The cost is duplication: two accounts follow overlapping authors, so the same
events are stored and the same graph is walked twice. On phone-sized data
dirs that is megabytes, not a design problem.

### 3. Switching is shutdown + reopen

Never concurrent engines (ADR 0037's one node, plus relay sockets, WebRTC
media sessions, and the NIP-07 bridge all assume one signer). A switch is the
logout flow generalized: stop the node, return to the gate, and the gate -
when >1 slot exists - shows the picker above the passphrase field. The
unwinding machinery landed 2026-10-29 (`logout_flow.dart`) and a switch is
the same close with a different next question.

## Decisions (owner, 2026-10-29)

1. **Picker rows show name + avatar, cached unencrypted, when set** - the
   owner's own refinement, verbatim: "avatar + username we can store
   unencrypted so we can show it in the list (if set)". The ground it stands
   on is sound: kind-0 is published, public relay data, so a local
   unencrypted cache of it leaks nothing the relays do not already broadcast.
   The cache (display name + avatar URL) is written only while unlocked, on a
   profile set or fetch, so nothing reaches local storage that the key's owner
   did not first publish. With neither set the row falls back to the truncated
   npub. The avatar renders through the app's one avatar component with its
   fallback (offline, or never cached); the picker fetches the image lazily
   from the URL - a locked device has no node, but it has HTTP.
2. **No migration.** There are no installs (owner, 2026-10-29), so the layout
   is uniform from the very first account - native `dataDir/<pubkey8>/`,
   browser records keyed by pubkey - and the adopt-in-place legacy path is
   never built. This is the "whatever is best design" branch the owner
   delegated, and without a migration burden the uniform layout is it.
3. **Gate verbs live behind an "add account" row.** The gate opens on the
   picker (unlock is the everyday act); create, restore and import sit behind
   a plus row at its bottom.
4. **NIP-07 is a marker slot.** A slot record holds pubkey + mode=extension
   and no envelope; its row carries the custody sentence the account screen
   already has ("signed by your browser extension"), so a list titled "this
   device's accounts" never silently claims a key it does not hold.

## Explicitly out of scope

- Two identities live at once (concurrent engines, merged feeds).
- Sharing or merging node DBs, including "just the follow list."
- Any change to sealing, the vault tier, or what crosses the FFI boundary.

## Comments

- **2026-10-29**: Drafted from the live report's third item, after the first
  two (the post-create name step, and the menu logout with its stack-unwind
  fix) landed the same day. File references verified against the tree while
  drafting: `account-exists` at backend/pkg/v3/account/account.go:43; the
  browser envelope at frontend/web/hyfae_bridge.js (IndexedDB `hyfae-identity`/
  kv); OPFS `hyfae_v3.db` at frontend/web/hyfae_worker.js; the native DB DSN as
  `<dataDir>/hyfae_v3.db` in backend/cmd/hyfae_ffi tests.
