# 03: Draft the compromise-alarm and migration-claim NIP

Type: task
Status: **drafted 2026-10-28** — `docs/nips/compromise-and-migration.md`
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

## Answers (2026-10-28), in that order

1. **Yes — labels may target a pubkey.** Quoted into the draft rather than
   paraphrased, per the ticket's own rule: NIP-32 says a label event "MUST
   include one or more tags representing the object or objects being labeled:
   `e`, `p`, `a`, `r`, or `t` tags" and "An `l` tag's value can be any string."
   The repo already proves it end-to-end, not just in theory:
   `labels.Label.TargetPubkey` is the p-tag form, `labels.BuildForProfile`
   publishes it, and `moderation.flagPerson` → `person_labels` →
   `handlePersonFlags`' trust split already runs on it. **The ticket shrinks a
   lot: all three statements are label values under the `annotation` namespace,
   no kind is minted.**
2. **One kind, three values** — `key-compromised` (p = old key, signed by the old
   key), `migration-from:<old-hex>` (p = new key),
   `attests-migration-from:<old-hex>` (p = new key). Separate kinds were the
   other option and lost for a concrete reason, not taste: **a label carries
   exactly one pubkey** (`labels.Parse` resolves an event carrying both an `e`
   and a `p` tag to the post target, "one event is one label, not two"), so a
   two-pubkey statement cannot be a label *unless* one pubkey goes into the
   value — which NIP-32 explicitly permits. Given that, a new kind would buy
   nothing and cost interop with every client that already relays and stores
   kind 1985.
3. **Discovery is the hole and it is named in the draft** ("Finding the events"),
   with the answer in two parts. Two of the three statements are authored by keys
   the reader already follows (the alarm by the old key, attestations by friends),
   so the broad kind-1985 subscription moderation already registers ingests them
   with no new plumbing. The claim — authored by a key the reader has no reason to
   be subscribed to — is the weak leg: `module.Context` has **no ad-hoc REQ
   seam** (checked: `Publish`/`Seal` only, and subscriptions are collected once at
   boot, `engine.go:332`), so a client cannot ask a question like this at runtime
   today. The draft's answer is that **the alarm is the index** — a reader only
   ever needs claims about a key they already know is compromised, and for that
   the value is constructible, `{"kinds":[1985],"#l":["migration-from:<old>"]}` —
   which is exactly the generic filter NIP-HR's kind 21000 discovery request
   carries. Plus the honest main path: a human carries the pointer, and the
   attestations are what make the pointer verifiable once followed.
4. **Moot, deliberately recorded as moot.** No kind was minted, so the
   2xxxx/1xxxx convention never applies. Written down so the question is not
   reopened by the next person to find this file.

## Explicitly not in the draft

Global revocation state, auto-unfollow, pre-generated recovery certificates,
quorums and guardians, out-of-band identity challenges, un-doing delivered
content. All considered and rejected with reasons in ADR 0041 and ADR 0042; link
them rather than re-litigating, and say plainly that cross-client this is
invisible because no other client honours it.
