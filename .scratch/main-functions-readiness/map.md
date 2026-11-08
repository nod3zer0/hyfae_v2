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
| Tag block/mute | **decided, ready to implement** | resolved as ticket 03: `post.blockTag` with storage-level rejection and purge (own content excepted), tag browser as the undo home |
| Filter by users/tags/keywords/attributes | **degraded** | four live-apply dials (quality/agreement/trust/recency) + tag/author scoping; no keyword, no per-user list |
| User search | **ship-blocking** | no backend op (profile has get/set/fetch-by-key only), no screen; only path is exact npub/hex paste in the follow dialog → ticket 01 |
| Images/videos work | **ready** | `media` module multi-source walk (local→Bitswap→HTTP mirror→Blossom), post-card tiles, media_kit video player, cache viewer; reliability on relay-restricted hosts untested but designed-for — verdict stands unless a ticket surfaces contrary evidence |
| Posts ordered by quality per tag | **decided, ready to implement** | resolved as ticket 04: the feed builder (window + quality rank + BoD + quota composition), backend-composed |
| Report + WoT auto-trust / needs-more-votes | **ship-blocking** | one fixed threshold (trusted flagger trust ≥ 0.1 applies a label, rendered as a badge); no vote accumulation, no middle tier → ticket 02 |
| Separate moderation expertise | **decided, ready to implement** | resolved as ticket 05: `fn:`-prefix axes on the existing WoT engine, grandfathering `flag:`; shrinkage-blended global + per-tag |
| Attach context | **ready** | `post.attachContext` + flag Reason field + `add_context_sheet.dart` |
| Contribution visibility (cached/used/served) | **degraded** | swarm stats + media cache stats + relay coverage exist; `p2p_ledger` has zero writers (dead without the swarm running); no bridging in scope. Ticket 05 decided the axis it reads (`fn:contribution`, visible) — the ledger writers are its prerequisite |
| Contribution configurable | **decided, ready to implement** | active-account local-data overview; protected/cache distinction; age/count database limits and evictable-media byte caps; least-restrictive explicit scopes; scoped purge + measured compaction → tickets 13–17, group integration in 18 |
| Aliasing and alias sharing | **decided, ready to implement** | tag-only signed declarations and withdrawals; explicit trust-ranked suggestions, no foreign auto-accept; reversible accepted groups across feeds/search/related/trust/moderation and expanded tag wants, with local display and group controls → tickets 08 + 12 |
| Visible load-more / backfill trigger | **decided, ready to implement** | Rich Shelf pagination, explicit older-history wants, honest retryable status, root-reference comment asks, and session/action-type consent are owner-confirmed → ticket 09 (2026-11-07); delivery follows in the load-more-retrieval effort. The old unexplored verdict is superseded by that contract. |

## Decisions so far

- [User search — finding people without knowing their key](issues/01-user-search.md): a new unified `search` module with a provider registry (profile/wiki/tags register into it; one `search.query` op with scopes), a unified frontend search screen with scope selection replacing the wiki-only search icon, and a `name-search` wantlist variant so peers answer name queries through the existing Have→fetch pipeline.
- [Trust-weighted flagging and the vote tally](issues/02-trust-weighted-flagging-and-vote-tally.md): weighted tally (per-tag flagger trust + flagging-endorsement + graph-distance benefit of the doubt) with an interactive agree/disagree vote that accrues the flagger's trust-for-flagging and trust-in-flagged-tags; value-based effects (nsfw blur, off-topic read-time tag detach, spam hide-behind-reveal, extensible base set, poster self-labels for own-content values, settings kill-switch); pkg/v3/labels extraction across all kind:1985 call sites; appreciation namespace stays for future positive labels.
- [Tag block-mute — the missing exit](issues/03-tag-block-mute.md): one verb, block, with strong semantics — storage-level (posts carrying a blocked tag are never stored, other tags don't matter), purge on block (user-created content excepted), lossy unblock, mutually exclusive with pinning; post.blockTag ops, blocked list on tagCounts; moderation sheet + long-press to block, tag browser to undo; dead references get a fetch-anyway/unblock-and-fetch dialog.
- [Default quality ordering per tag feed](issues/04-default-quality-ordering.md): resolved as a FEED BUILDER, not a sort — sliding window (last N held posts) ranked by quality inside, benefit-of-the-doubt for in-graph unrated authors (shown so they get rated, decays if still unrated; out-of-graph strangers stay low), then a composition layer interleaving ranked pools by quota (agreement split, BoD share, author-spread) with soft quality floor and graceful starvation backfill; backend composes (post.feed grows composition params), dials re-mean as floor/split/share/window and re-request; tag feed only; extendability as a first-class typed-config requirement; multitag tabs (any-of AND all-of, exclusion list) recorded as fog.
- [Functional-expertise trust axis](issues/05-functional-expertise-trust-axis.md): functional expertise = reserved-prefix axes on the EXISTING WoT engine (`fn:` prefix; ticket 02's `flag:` axes grandfathered as the first instance); transferable global + per-tag offsets blended Bayesian-shrinkage-style; contribution = own ledger + trust-gated attestations with matched-to-want serving, attester-weighted attestations, and decay as the anti-gaming rules; the contribution score is VISIBLE to users (rides the contribution-visibility area).

- [Relay robustness — self-healing on relay loss and follower-coverage convergence](issues/06-relay-robustness.md): per-relay canary riding Healer's 1-min tick (3 consecutive misses of a re-request of own recent event = wiped verdict marked in NetworkView, single hit resets; one convergence kick on verdict, generation-guarded replanNetPump makes the kick safe; no new RelayThread role — thread routing rides RelayHints); a **publication watermark** — author-published, per-week (ISO-week d-tag) replaceable to outbox relays, per-kind counters over ALL client-generated kinds, Monday-UTC weekly reset, only the latest week kept up to date (older weeks prunable, history falls back to the existing time-window ask); followers count seen-since-Monday on demand from the notes table and gap-fill via wantlists (the `Since` field already exists); self-redelivery on a wiped verdict = last-N posts (~1 month cutoff) + current state revisions (profile/follow/relay lists + watermark), edge-triggered with per-relay daily cooldown, no periodic re-push.

- [Load-more buttons and explicit history retrieval](issues/09-load-more-wantlist-buttons.md): owner-confirmed shared contract after fourteen decisions and one final confirmation (2026-11-07). One rich, cursor-paginated Shelf for own and other identities, older author/tag/kind-1 wants with same-second inclusive rediscovery and event-ID deduplication, and root-reference comment retrieval. Locally held pages reveal immediately but do not count as network arrivals. Pending asks keep their range/query/baseline; rapid taps coalesce and honest bounded waits retain content with a retryable network-specific timeout message. Consent is per action type (Shelf, comments, search, wiki), signed-in identity, and app session for initial and trailing explicit wants; the old global persisted affirmative no longer bypasses it. This map remains design-only: delivery belongs to [load-more-retrieval](../../load-more-retrieval/issues/01-load-more-shelf-and-comments.md), preserving `post.shelf` compatibility.

- [Escalation-tail leftovers](issues/07-escalation-tail-leftovers.md): resolved 2026-11-08 — reject a claim/moment content taxonomy, heuristic classifier and class-based filtering; tags carry subject while quality can evaluate wording, images, enjoyment or craft in any post. Add only a same-root contribution nudge that always permits independent articles and declares no global canonical winner. Delivery is [post-improve-flow 07](../../post-improve-flow/issues/07-existing-article-contribution-nudge.md).

- [Aliasing and alias sharing](issues/08-aliasing-and-alias-sharing.md): owner confirmed 2026-11-08 after eighteen decisions. Signed kind-8804 declarations and kind-8805 withdrawals are raw attributable evidence, never canonical naming. No foreign edge auto-accepts; explicit `fn:aliasing`-ranked suggestions form reversible symmetric/transitive groups only on acceptance. Accepted groups affect feeds/tabs, tag search, related discovery, recomputed evidence-based trust and local moderation, and every tag-scoped want expands to all members while preserving other filters. Preserve original post spelling by default, expose conflicts/network expansion before acceptance, and provide tag-browser Alias management plus calm relevant-feed suggestions. Delivery and multi-node sharing evidence are [ticket 12](issues/12-shared-tag-aliasing.md).

- [Cache visibility, storage budgets and purge controls](issues/13-cache-data-visibility-and-purge.md): owner confirmed 2026-11-08 after twenty decisions. Per-active-account Storage/Profile/tag surfaces distinguish unique physical usage from non-additive authorship/tag attribution and protected cache exclusions. Database content uses authored-age/unique-item limits; media uses unpinned byte caps. Explicit least-restrictive scopes retain overlapping objects, anti-churn eviction preserves newest active content while colder candidates exist, and explicit over-limit reads can be transient. Scoped whole-object purge previews shared effects and likely refetch without changing moderation/subscriptions/relays; outcomes measure logical, reusable and actual bytes separately, with optional measured compaction. Delivery is [14](issues/14-local-storage-accounting.md), [15](issues/15-retention-and-eviction.md), [16](issues/16-scoped-purge-and-compaction.md), [17](issues/17-storage-management-ui.md), and [accepted-group integration 18](issues/18-accepted-group-storage-integration.md).

## Not yet specified

- The moderation-expertise / seed-leech axis's combination rule with
  per-tag quality trust — ticket 02's resolution landed the
  flagging-trust accrual half (agree/disagree votes adjusting
  trust-for-flagging and trust-in-flagged-tags) as part of its
  implementation; ticket 05's remaining question is the general
  schema around it (seed/leech contribution behavior, combination
  rules with quality trust, visibility).
- Multitag pinned tabs (ticket 04's fog): pinned tabs like
  `#tech #go #programming` minus `#pokemon`, with BOTH any-of and
  all-of matching; the feed builder's request already takes a tag
  set + exclusion list shaped for it, but the pin storage, the rail
  UI, and the mix/share ideas around composed tabs are uncharted.
  Graduates when sharp.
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
