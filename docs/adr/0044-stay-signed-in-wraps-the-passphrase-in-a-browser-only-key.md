# Stay signed in wraps the passphrase in a key this browser cannot export

Date: 2026-11-02
Status: accepted
Amends: ADR 0037 (the sealing passphrase stays a boot-time input; this adds a second way that input can arrive on the web tier). Practices ADR 0040's consent rule (never pre-ticked, never called secure).

## Context

The wasm engine lives in a Web Worker, and a Worker dies with its page. So on
the browser tier every reload is a cold boot, and ADR 0037's boot-time input has
to be typed again: the owner's report of 2026-11-01 put it as "App logouts
anyway on reload". It is not a logout — nothing closed, nothing was revoked — but
the reader cannot tell that from the screen, and a screen that asks for the
passphrase on every navigation is functionally a logout for anybody who is not
holding the key's threat model in their head.

Three ways to stop asking, considered:

- **The passphrase in `sessionStorage`.** Rejected outright. It is the secret in
  clear text, readable by any script in the origin for the lifetime of the tab,
  which is ADR 0037's forbidden copy written into the one place a cached XSS
  payload looks first — and it is the option that would have been chosen by
  default, because it is two lines of code.
- **The unsealed key in IndexedDB, encrypted under a non-extractable key.**
  Rejected. It is the stronger-sounding option and the worse one. The bytes
  protected are the account key itself rather than one string, so every rule
  about them has to be re-derived (what happens on a passphrase change, on a
  rotation, on the engine's own envelope re-seating), and it would need a new
  `hy_init` path that accepts key material from the host — new engine surface,
  on the tier where the host is a browser page.
- **The passphrase itself, wrapped under a non-extractable AES-GCM key held by
  IndexedDB.** Chosen. The unwrapped value is byte-for-byte what the gate would
  have handed the engine, so nothing new ever holds unsealed key material:
  resume supplies ADR 0037's input rather than replacing its mechanism. A
  passphrase change re-wraps one string. No engine surface changes at all.

**Threat model, stated because the cost is only honest next to it.** The
adversary assumed is the same low-effort one ADR 0040 names: opportunistic
malware, a phished session, somebody's unlocked machine, a script that got to run
in this origin. What enrollment gives up is precise: the wrapped blob and the key
that opens it live in the same IndexedDB origin, so anyone who can read that
origin's storage, or run code inside it, can open this account without asking.
The non-extractable flag stops **exfiltration** — the key's bytes cannot be read
out, posted to a server, or survives copying — and it does nothing about **use**:
code running in the origin can hand the ciphertext to the same key and get the
passphrase back. That is exactly the trade every "keep me signed in" checkbox in
every other app makes, and this one says so in the copy instead of implying a
stronger property than it has. The ceiling it does not raise is the one ADR 0042
names: a key worth a targeted effort should not be enrolled on a machine that is
not the owner's.

## Decision

**Enrollment is one record per account, written only after a boot the typed
passphrase opened, and only when the reader asked for it.** `web/hyfae_bridge.js`
generates an AES-GCM-256 key with `extractable: false`, wraps the passphrase that
just worked, and stores the key object plus the IV and the ciphertext under
`resume:<pubkey8>` in the identity database it already owns. It writes nothing
else: ADR 0037's envelope stays exactly where it was and is still re-seated by
every `identity.changePassword`. A boot that failed enrolls nothing, which is the
same rule that already governs the envelope write — a create that then died must
not leave behind a credential for an account nobody got.

**The ask is a checkbox on the gate's passphrase form, never pre-ticked** (ADR
0040's rule, in the form this tier needs it): "keep me signed in on this
browser". Not disabled-with-an-explanation and not a Settings switch — the two
places a choice like this has historically ended up. Where the capability is
absent the row is absent, which is the rule auth-login ticket 03 settled for the
extension's row: no crypto in a non-secure context, no browser at all on the
native tiers, and no passphrase to wrap for an account the extension signs for.

**Resume is a credential-less boot that finds a record for the account it is
about to open.** It unwraps and boots with that passphrase, on the same argument
`hy_init` has always taken, and from the engine's side there is no difference
between a resume and a typing. Two things outrank it:

- auth-login ticket 01's hold. An unanswered "close this session" is asked not to
  open anything, and a resume that boots the account is precisely the bug that
  hold was written to stop. The hold is read first and the resume is not reached.
- The picker naming an account. A row tapped for one account resumes *that*
  account, or asks its passphrase; it never resumes a different one because a
  record happened to exist.

A browser holding several accounts resumes when exactly **one** of them has a
record, which is the same shape as the older habit of unlocking the only local
key there is: one remembered account is unambiguous, two are a person's choice
about which they mean, and a boot that picked for them would be a boot that
opened the wrong account in front of somebody who is not looking. So a
multi-account browser that enrolled one account reloads straight into it, and a
browser that enrolled two gets its picker and resumes nothing until one of the
records is revoked. Saying it the other way round: the feature is per account,
but a credential-less boot is a single question, and the answer is either
unambiguous or absent.

**Revocation is deletion, at three moments.** Log out destroys every resume
record and key alongside writing the hold, so "signed out" keeps meaning "the
next load asks", which is the one property the reader is entitled to assume
without reading this file. Changing the passphrase re-wraps the new one into the
account's record — through the same host write that stores the new envelope, so
the two can not disagree — because a record holding the old passphrase is not a
resume, it is a refusal with extra steps. Clearing the browser profile deletes
everything, as it does today; there is no server holding a copy, because the
whole design is that nothing leaves the browser.

**A resume that cannot be unwrapped says which thing failed, then asks.** Missing
record, unreadable record, an IV that no longer opens (storage restored from a
different backup, an eviction that took the key and left the ciphertext): the
bridge drops the broken record, boots credential-less, and leaves the gate a
one-shot note that the saved sign-in could not be opened. The gate shows it as a
sentence above the passphrase field. The reason it is a note rather than a boot
refusal with a reason is the same reason ticket 03's silent extension became a
gate-side sentence: a resume that failed is not a new state of the device — the
key is still sealed and still the reader's own — and `AccountReasons` mirrors
`backend/pkg/v3/account`, so a browser-side condition has no business being added
to it. A fallback that arrives silently would tell a reader their account is gone
when what changed is that the browser stopped remembering.

## Consequences

- The property bought is per account and per origin. A second browser, a second
  profile, or a phone does not get it, and does not get a hint that it is missing
  anything: no record, no checkbox promised, passphrase as usual.
- The passphrase stays the only credential that opens a local account, on every
  tier. This adds a carrier for it, not an alternative, which is why nothing in
  `backend/` changes for this decision. It is also why the passphrase change flow
  now has a second thing to keep true, and why that flow's host write is the one
  place that does both.
- A wrapped passphrase is a recoverable copy of the secret, which ADR 0037 said
  would not exist and ADR 0040 already conceded once for the exported backup. The
  concession here is narrower than 0040's in one way (the copy cannot leave this
  origin as bytes) and wider in another (it is created by default behaviour the
  reader may tick without reading, on the device they use most). That asymmetry
  is what the checkbox wording and the log-out-revokes rule are for.
- The `identityMode` pointer (auth-login ticket 03) answers "which account did
  this browser last open" for a credential-less boot. Once a resume can carry a
  passphrase, that pointer is the remaining half of the same habit; a resume that
  names its account by record makes it redundant, and the record can retire when
  per-account resume lands.
- Nothing here touches the artifact a reader carries away. The NIP-49 backup and
  its own password are unchanged (ADR 0040), and the two must not be conflated in
  copy: one survives this browser being destroyed, the other does not.
