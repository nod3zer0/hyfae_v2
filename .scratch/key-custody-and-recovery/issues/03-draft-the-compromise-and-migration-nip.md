# 03: Draft the compromise-alarm and migration-claim NIP

Type: task
Status: not started
Blocked by: —
ADR: 0041

## Scope

A spec at `docs/nips/` (alongside `content-requests.md` and
`webrtc-signaling.md`) covering:

- **The alarm** — self-signed by the account key, non-retractable by that key.
  The constraint that decides its shape: the attacker copied the key and the
  victim still holds it (owner, 2026-10-28), so signing is available to both, and
  anything the key can undo the thief undoes first.
- **The migration claim** — "pubkey A is now pubkey B", publishable by anyone,
  including the attacker. Weight is the only defence and ADR 0041 protects the
  weight.
- **The attestation** — a signature from a third party saying they believe the
  claim. Shareable because each one must be independently verifiable, which is
  what lets every viewer recompute a tally against their own trust instead of
  trusting a supplied figure. Record the privacy consequence: this is a permanent
  public linkability statement between two identities.

## Decide and write down, in this order

1. **Can `kind:1985` labels target a pubkey?** Read `backend/pkg/v3/labels/labels.go`
   and the NIP-32 text. If yes, both alarm and attestation are label *values* on
   an existing kind and this ticket shrinks a lot. ADR 0011 requires the check
   before any kind is minted. Record the answer with a quote from the spec, not a
   summary.
2. Which of these are separate event kinds vs one kind with a property.
3. How a viewer obtains alarms and attestations at all — the fetch/subscription
   path, since an alarm the network cannot discover is not an alarm. This is where
   the design most likely has a hole; the event exists, nobody sees it.
4. Whether `content-requests.md`'s family (kinds 21002/11002) is the numbering
   convention to follow for anything genuinely new.

## Explicitly not in the draft

Global revocation state, auto-unfollow, pre-generated recovery certificates,
quorums and guardians, out-of-band identity challenges, un-doing delivered
content. All considered and rejected with reasons in ADR 0041 and ADR 0042; link
them rather than re-litigating, and say plainly that cross-client this is
invisible because no other client honours it.
