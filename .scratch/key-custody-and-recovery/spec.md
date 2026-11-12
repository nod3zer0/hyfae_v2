# Key custody and recovery

Status: open
Opened: 2026-10-28
ADRs: 0040 (vault + NIP-49), 0041 (compromise attestation + quarantine), 0042 (rotation)
Absorbs: `next-horizon/issues/07` Q1 (key-backup UX — this is its option (a) plus
the vault), and its open question on identity migration, which ADR 0042 names
without building.

## Goal

Two failures that are both currently fatal and both fixable without inventing a
protocol.

**Failure 1 — the user never saved the key.** The recovery phrase is the only way
back (ADR 0037:152-154) and it depends on paper discipline from people who do not
have it. Fix: export in the standard NIP-49 `ncryptsec` form and offer to put it
in the platform password manager, where the user already keeps everything else.

**Failure 2 — the key got copied and the user knows it.** Nothing exists in
Nostr: the NIPs index has no revocation, rotation or migration entry (checked
2026-10-28) and the one delegation NIP is `unrecommended`. Fix: a self-signed
compromise alarm plus attestations from other people, honoured locally per viewer.

Deliberately independent. Tickets 01-02 ship value with 03-05 unstarted; nothing
in the backup path waits on the protocol work.

## Constraints agreed with the owner (2026-10-28)

- **Threat model is a low-effort attacker.** Sybil-resistant quorums, guardian
  sets, cool-down state machines and out-of-band identity challenges were raised
  in discussion and dropped as sized for an adversary this deployment does not
  have. ADR 0041 records what survives and why. The ceiling for a targeted
  adversary is ADR 0042's bunker custody, not this effort.
- **Reuse before inventing.** Before any new event kind is minted, check whether
  NIP-32 `kind:1985` signed labels (`backend/pkg/v3/labels/labels.go:27`) can
  carry a pubkey as their target. ADR 0011.
- **The count is computed, never received; a quarantined key cannot vouch for its
  own successor.** These two are correctness, not hardening, and they are the
  cheapest way in which the feature could be a lie.
- **No new plaintext on disk.** Anything this effort writes that a read could
  reach is a bug. The vault is the only place key material may sit outside the
  envelope, and only on the tiers that have one.
- **`BACKEND_API.json` grows** with every op added here; the manifest-conformance
  gate fails otherwise.


### Rejected alternative: pre-committed rotation (2026-11-12)

Considered and declined during the 2026-11-12 prior-art grilling
(ATProto-style pre-registered successor keys — publish "key K2 may
speak for me" while still holding K1). It serves users who prepared in
advance, but a user who prepares stores their key safely (tickets 01–02,
NIP-49 + vault) and never needs rotation; the social-attestation path
exists precisely for users who did not prepare. Adding the stronger
mechanism serves the empty intersection and adds an advance-setup
failure mode the low-effort threat model above does not need. Quoted
here so the decision is discoverable, not re-litigated per ticket.

## Owner-approved continuation (2026-11-08)

The complete decision record is `next-horizon/issues/07`. It adds the following
constraints to the already-delivered backup work:

- Every local-key reveal/export requires fresh device authentication where
  supported and the current account passphrase otherwise; an unlocked app
  session alone is never sufficient.
- A NIP-49-imported account can re-export its locally held key without the
  original mnemonic. Encrypted re-exportability and seed revealability differ.
- QR transfer uses password-encrypted NIP-49 only, never plaintext nsec or
  mnemonic. Manual paths remain; Shamir recovery stays deferred.
- Same-key restoration rebuilds public self-authored follows, ratings and WoT
  state from relays, without a migration claim or another private backup
  format. Progress and incomplete relay coverage must be visible.
- The operations manifest preserves the future thin-client API boundary, but
  backward compatibility is not promised before release.
- ADR 0042 recognizes both high-security and multi-device NIP-46 triggers.
  Multi-device work is postponed until most of the app is finished; neither
  trigger currently authorizes NIP-46.

## Ticket map

| # | Ticket | Tier |
|---|--------|------|
| 01 | NIP-49 export/import in Go | engine, all tiers |
| 02 | Vault save UI, download fallback, passphrase prompt | native + browser |
| 03 | Draft the compromise/migration NIP | spec only |
| 04 | Alarm + attestation + local quarantine derivation | engine |
| 05 | Flagged profile, migration claim, recomputed tally | UI |
| 06 | Fresh authentication for recovery | native + browser + engine |
| 07 | Re-export NIP-49-imported accounts | engine + UI |
| 08 | Encrypted-key QR generation and scanning | native + browser |
| 09 | Restore public self-authored WoT state | engine + relays + UI |
| 10 | Record manifest/API and NIP-46 preservation contracts | docs |

Ship order is 01 → 02 (user value today, no protocol dependency), then 03 → 04
→ 05. Ticket 05's copy is written before its widgets.

The 2026-11-08 continuation ships 06 → 07 → 08. Tickets 09 and 10 are
independent; the QR path must inherit the completed authentication and
re-export behavior rather than opening a secret-specific weak bypass.
