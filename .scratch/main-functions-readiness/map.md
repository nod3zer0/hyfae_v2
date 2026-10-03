# Main-functions readiness — a go/no-go map for the app's core loop

## Destination

Each question area from the user's readiness checklist (discovery, tag
subscription/block, filtering, user search, media, moderation,
contribution visibility) carries a severity verdict against the
**test-user bar** — "a test user can complete the core loop without
hitting a wall" — and every **ship-blocking** gap has a decided way
forward. The map ends when nothing ship-blocking is left undecided.

The user's checklist is the authority; prior vision docs
(`.scratch/common-vision/`, `docs/product-vision.md`) are input to each
verdict, not a second checklist. Degraded-but-usable gaps are recorded
in the verdicts for a later effort, not ticketed here. Building is a
follow-up effort per area: this map produces decisions, not
deliverables.

## Notes

- **Survey, 2026-09-29** (fork agent, findings summarized in ticket
  bodies where relevant): the codebase state behind every verdict.
  Headlines: tag pin/unpin works; media works (images + videos,
  multi-source fallback walk, cache viewer); attach-context works;
  tag block/mute, user search, vote-tally moderation, and default
  per-tag quality ordering do not exist.
- **Settled standing decisions from this charting session** (grilling,
  2026-09-29 — these are pre-decided, not open questions):
  - Severity ruler = test-user readiness, not thesis defensibility;
    thesis defensibility rides along on the same gaps.
  - Ship-blocking set: user search, vote tally/needs-more-votes tier,
    tag block/mute, default quality ordering per tag feed.
  - Media gets a verdict from existing evidence (images and videos
    render; fallback walk designed and commented) — no live
    reliability ticket; the media deferral register
    (next-horizon 06) rides as input to that verdict.
  - Moderation expertise is IN this map's destination as a
    **functional-expertise trust axis** (user: "wot can already have
    easily multiple instances... third direction for functional
    expertise (like things people do)"), designed together with
    contribution behavior (seed/leech) in ONE ticket because both are
    "trust from what a node does, not what it's rated as."
  - Boundary inherited from common-vision (resolved, do not re-ask):
    no admin moderation ever; no network-wide content removal; WoT
    flags are filter-only; FriendBridge is out of LVP scope
    (rescoped, not deleted).
- **next-horizon disposition** (supersedes the effort's frame):
  01 next-track selection and 02 refinement tier close as superseded
  (this map is the planning frame now); 03 relay robustness, 04
  trust-weighted flagging, 05 escalation tail are absorbed as this
  map's tickets; 06 media deferral register rides as input; 07 key
  custody stays open in next-horizon — that effort keeps exactly one
  open ticket.
- Ticket types skew grilling (design decisions with the user);
  consult `grilling` + `domain-modeling` skills per session.

## Readiness verdicts (charting-time, from the survey — refined as tickets resolve)

| Area | Verdict | Evidence |
|---|---|---|
| Popular/recently-active tags visible+queryable | **degraded** | `post.tagCounts` drives the chip rail (total-hold counts; no recency/activity dimension, no trending-tags surface) |
| Tag subscribe/unsubscribe | **ready** | pin/unpin via `pinned_tags_provider.dart`, drives feed tabs + retention scope |
| Tag block/mute | **ship-blocking** | no op in topic/post/relay; `moderation_sheet.dart` self-documents as report-only by decision → ticket 03 |
| Filter by users/tags/keywords/attributes | **degraded** | four live-apply dials (quality/agreement/trust/recency) + tag/author scoping; no keyword, no per-user list |
| User search | **ship-blocking** | no backend op (profile has get/set/fetch-by-key only), no screen; only path is exact npub/hex paste in the follow dialog → ticket 01 |
| Images/videos work | **ready** | `media` module multi-source walk (local→Bitswap→HTTP mirror→Blossom), post-card tiles, media_kit video player, cache viewer; reliability on relay-restricted hosts untested but designed-for — verdict stands unless a ticket surfaces contrary evidence |
| Posts ordered by quality per tag | **ship-blocking** | quality re-rank exists only as an opt-in filter dial; default tag feed is unranked → ticket 04 |
| Report + WoT auto-trust / needs-more-votes | **ship-blocking** | one fixed threshold (trusted flagger trust ≥ 0.1 applies a label, rendered as a badge); no vote accumulation, no middle tier → ticket 02 |
| Separate moderation expertise | **ship-blocking-design** | nowhere in code or specs; user's new frame: functional-expertise axis → ticket 05 |
| Attach context | **ready** | `post.attachContext` + flag Reason field + `add_context_sheet.dart` |
| Contribution visibility (cached/used/served) | **degraded** | swarm stats + media cache stats + relay coverage exist; `p2p_ledger` has zero writers (dead without the swarm running); no bridging in scope |
| Contribution configurable | **degraded** | `retention.set` per-scope budgets + swarm toggle; no byte-level media cache budget in UI |

## Decisions so far

- [User search — finding people without knowing their key](issues/01-user-search.md): a new unified `search` module with a provider registry (profile/wiki/tags register into it; one `search.query` op with scopes), a unified frontend search screen with scope selection replacing the wiki-only search icon, and a `name-search` wantlist variant so peers answer name queries through the existing Have→fetch pipeline.

## Not yet specified

- Per-namespace moderation effects (hide/blur/demote) beyond what the
  trust-weighted flagging ticket settles — the boundary between "label
  applies" and "label acts" may deserve its own surface decisions once
  the tally rule exists.
- The moderation-expertise / seed-leech axis's combination rule with
  per-tag quality trust may reshape the flagging tally itself — expect
  fog to graduate here when ticket 05 resolves.
- Bridging stats (FriendBridge is rescoped out; if a future transport
  effort revives it, contribution visibility wants a served/bridged
  ledger — see the dead `p2p_ledger` for the shape).
- Recently-active tags: a recency dimension on `post.tagCounts` or a
  trending surface — sharp question, deferred as degraded; graduates
  only if a ship-blocking resolution reveals it as load-bearing.
- Keyword/per-user feed filtering — deferred as degraded; the four
  dials cover the test-user bar.
- The p2p served-stats ledger (writing `p2p_ledger`) — deferred as
  degraded; rides with contribution visibility.
- Posts-by-content search — a fourth scope for the unified search
  module (local substring over notes is cheap; the wantlist variant
  would be a second protocol addition); rides with the
  keyword-filtering degraded verdict.

## Out of scope

- Admin moderation or network-wide content removal — common-vision's
  permanent boundary; never re-asked.
- FriendBridge / cross-transport bridging — rescoped out by
  common-vision issue 08; returns only as a fresh effort if the
  destination is redrawn.
- Media live-reliability testing — the user ruled "skip this for now,
  just check it's working"; the verdict is evidence-based. A future
  effort may reopen it on a swarm-enabled host.
- Thesis write-up, argumentation, or corpus work — the severity ruler
  is test-user readiness; thesis defensibility rides along but is
  never the ticket's question.
- Key custody UX — stays open in next-horizon (issue 07); this map
  leaves it untouched.
