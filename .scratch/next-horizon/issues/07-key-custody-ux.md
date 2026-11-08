# 07: Key custody UX — backup before reputation is real

Type: grilling
Status: resolved

Not in any vision doc, but load-bearing the moment rating history equals
reputation: the user's nsec lives in a device keystore, one phone-loss
away from identity-loss and therefore reputation-loss. NIP-46 remote
signing and the thin-client split are the bigger adjacent asks; this
ticket keeps both honest and schedules the small one that isn't optional.

## Round 1 (claimable now)

❓ **Q1** - **key-backup UX: what the first version is**: options: (a)
encrypted export behind platform keystore auth (display nsec once with
explicit "write this down" framing + a seed-style QR for another device);
(b) Shamir/social recovery (genuine recovery, large project); (c) nothing
until NIP-46 bunker custody exists. (a) is a day of work; (b) is its own
research; (c) leaves every demo user's identity one accident from zero.

➡️ Recommendation: **(a) as a standalone ticket scheduled right after the
next feature track starts** — deliberately not *inside* the track, so it
doesn't get absorbed by debate-structure work and doesn't bloat it either.

❓ **Q2** - **NIP-46 remote signing: trigger**: who needs it first — (a)
phone + home node sharing one identity, (b) unattended institutional
signing, (c) nobody until third-party clients exist (the whole client set
is one app today). The identity seam is already an interface (v3 identity
module per lvp ticket 02), so waiting costs almost nothing.

➡️ Recommendation: **park until (a) is a demonstrated user need**; the
signer interface is the preservation, no further hedging spend.

❓ **Q3** - **thin vs thick client split: preservation rule**: the
standalone- vs node-backed split (topic-graph-architecture.md) is out of
scope this horizon; its one live cheap preservation already exists and
just needs to be named: the machine-readable ops manifest
(`frontend/BACKEND_API.json`, enforced by the manifest-conformance gate)
IS the de facto future network API of a thin client. The rule is only:
don't break the manifest contract.

➡️ Recommendation: **name the manifest-as-API preservation explicitly in
an ADR** (one paragraph in a docs/adr entry or appended to the existing
contract-gate ADR), so future engine-side changes keep paying attention;
no wire protocol, no daemon mode, no auth story until a real "run this
headless" request arrives.

## Owner decisions

- 2026-11-08, original Q2: park NIP-46 remote signing until a demonstrated
  phone-plus-home-node need to share one identity. Unattended institutional
  signing or speculative third-party interoperability is not a trigger. The
  existing identity interface is the preservation point; no remote-signing
  implementation work is currently authorized.

- 2026-11-08, original Q1 refined after code verification: keep the existing
  mnemonic and NIP-49 paths. Require fresh device authentication where
  supported, otherwise require the current account passphrase, before revealing
  or exporting a locally held key. Never silently fall back to unlocked-session
  export. Browser and Linux use the passphrase fallback. Extension identities
  remain outside this flow because the app holds no exportable key.
- 2026-11-08, original Q1 refinement: NIP-49-imported accounts must be able to
  create a fresh encrypted export directly from their locally held key even
  though the original mnemonic is unavailable. Distinguish encrypted
  re-exportability from original-seed revealability; do not invent a mnemonic.
- 2026-11-08, original Q1 refinement: add generation and scanning for
  password-encrypted NIP-49 QR codes only, never plaintext mnemonic/nsec QR
  codes. Keep manual export/import. Defer Shamir/social recovery until a
  demonstrated need justifies its separate design.
- 2026-11-08, recorded identity-migration question: same-key restoration needs
  no migration claim. It must automatically backfill and rebuild public
  self-authored follows, ratings, and applicable WoT state from relays. Repair
  those reconstruction paths rather than adding a second private WoT-backup
  format. Report reconstruction progress and incomplete relay coverage
  honestly.
- 2026-11-08, original Q3 with owner correction: adopt an ADR naming the
  machine-readable public-operations manifest as the future thin-client API
  preservation boundary, enforced by the conformance gate. However, the app is
  not released; backward compatibility is NOT yet a requirement. Intentional
  pre-release contract changes may update engine and frontend together. Do not
  add a daemon, new wire protocol, or remote-auth design yet.
- 2026-11-08, original Q2 reconciliation: ADR 0042 must recognize both
  high-security custody and demonstrated phone-plus-home-node sharing as valid
  NIP-46 triggers. Multi-device NIP-46 work is postponed until most of the app
  is finished; high-security demand remains an independent trigger. Neither
  authorizes implementation now.

## Answer

The owner confirmed the complete design on 2026-11-08:

- Keep mnemonic recovery and NIP-49 export/import. Add fresh device
  authentication where supported and current-account-passphrase authentication
  otherwise before reveal/export, with no silent unlocked-session fallback.
- Imported NIP-49 accounts may create a fresh encrypted export directly from
  the locally held key without an original mnemonic. Re-exportability and seed
  revealability are distinct. Add encrypted NIP-49 QR generation and scanning,
  never plaintext mnemonic/nsec QR codes; retain manual import/export and defer
  Shamir/social recovery.
- Same-key restoration needs no migration claim. It must automatically rebuild
  public self-authored follows, ratings, and applicable WoT state from relays,
  with honest progress and incomplete-coverage reporting, rather than adding a
  second private WoT-backup format.
- Adopt the machine-readable operations manifest as the future thin-client API
  preservation boundary in an ADR, without imposing backward compatibility
  before release. Coordinated breaking changes remain allowed; no daemon, new
  wire protocol, or remote-auth design is authorized.
- ADR 0042 must recognize both high-security custody and demonstrated
  phone-plus-home-node sharing as valid NIP-46 triggers. Multi-device NIP-46 is
  postponed until most of the app is finished; neither trigger authorizes
  implementation now.

Delivery lives in the existing key-custody-and-recovery effort:
[06](../../key-custody-and-recovery/issues/06-fresh-authentication-for-recovery.md),
[07](../../key-custody-and-recovery/issues/07-re-export-nip49-accounts.md),
[08](../../key-custody-and-recovery/issues/08-encrypted-key-qr-transfer.md),
[09](../../key-custody-and-recovery/issues/09-restore-public-wot-state.md), and
[10](../../key-custody-and-recovery/issues/10-record-preservation-contracts.md).
