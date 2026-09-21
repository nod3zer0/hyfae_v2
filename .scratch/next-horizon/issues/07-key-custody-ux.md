# 07: Key custody UX — backup before reputation is real

Type: grilling
Status: claimed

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

## Open questions (recorded)

- Identity migration (new phone, restored backup): does WoT continuity
  need anything beyond the nsec — the rating history the *user gave*
  lives on relays, so arguably no; verify when the backup ticket lands.
