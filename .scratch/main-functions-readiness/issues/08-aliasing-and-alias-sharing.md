# 08: Aliasing and alias sharing — one identity, many names

Type: grilling
Status: resolved

## Question

The user's live-test note (2026-09-30, on the ticket-02/01 run): "we
will need to think more on aliasing and alias sharing as that will be
used throughout the whole app on lot of places."

Aliases are already load-bearing in more than one place, each with its
own ad-hoc shape — the pattern needs one design, not more one-offs:

- Profile names: a node's kind-0 name is one string, but the same person
  appears under different names across peers' nodes tables and search
  results (the ticket-01 search shows whatever name the local store
  holds, which may be stale or absent).
- Nostr's `a`/`d`-tag identity: wiki articles are (author, d-tag)
  pairs — an author retitling or re-publishing under a new d-tag is an
  alias question the wiki revision chain half-answers.
- Tag vocabulary: `off-topic/<tag>` (ticket 02) and future value-based
  sets assume users mean the same thing by the same tag string; near
  synonyms (`golang` vs `go-lang`) are silent splits in every tag feed
  and every trust-per-tag tally.

Decide the way forward:

- **The unit of aliasing**: what is aliased — pubkeys (same person,
  new key), names (same person, new handle), d-tags (same article,
  new slug), tag strings (same topic, different spelling)? Probably
  several, each with its own mechanism; the design should say which
  are in scope for the app's core loop.
- **Sharing aliases**: an alias is only useful if it travels — is it
  a signed event (a kind in the coordination or label family), a
  wantlist-transported structure, or resolved locally per node (each
  peer merges its own view and never asserts it to others)? Note the
  no-admin boundary: an alias mechanism must not become a naming
  authority.
- **Where the app uses it**: search (matching across aliases), follow
  lists (following one alias follows the person), tag feeds (merged
  vocabularies), trust vectors (per-tag trust keyed on which string?),
  moderation labels (flag on one alias, detach on all?).

Not ship-blocking by the test-user bar today — nothing in the core
loop hard-fails on a missing alias — but it is design debt that
compounds with every new use of names, and the user flagged it
before the compounding gets worse.

## Owner direction for tag aliases (2026-11-08, offered early)

The owner described the intended shared-tag model before this ticket's formal
interview:

- Select one tag and another, then declare that they are equal.
- Present the aliased tags as one in the trust table and tag tabs. Removing an
  alias must be possible, so the implementation cannot irreversibly collapse
  the underlying per-tag records.
- Allow the local user to remove aliases.
- Publish alias declarations to relays.
- Another client may apply a declaration automatically when it trusts the
  declarer's aliasing skill. Otherwise, surface a feed suggestion along the
  lines of "Several people are saying these tags are equal. Alias?". Accepting
  the suggestion saves the alias in the local alias table.

This is owner direction for the tag-string branch, not yet the complete shared
understanding. The interview still needs to settle acceptance versus rejection,
removal/retraction propagation, transitive groups, conflicts, display naming,
how trust values combine and separate again, the suggestion threshold and its
declarer independence, and how suggestions avoid becoming notification noise.

## Owner decisions

1. 2026-11-08: keep shared aliasing scoped to tag vocabulary. Profile-name
   freshness, key compromise/migration, and wiki d-tag revisions/forks/merges
   remain separate identity problems; do not force them into this mechanism.
2. 2026-11-08: accepted aliases are symmetric and transitive. Only accepted
   edges form groups; unaccepted suggestions cannot join them. Removing an edge
   recomputes groups from remaining accepted declarations.
3. 2026-11-08, correction to the preferred-tag recommendation: preserve each
   post's original tag spelling by default. Only an explicit local choice to
   replace the display tag everywhere may overwrite presentation throughout the
   UI. The shared tab/trust-table label without that choice is still to be
   settled; no foreign declaration may silently rename local tabs. Any overwrite
   is local presentation only and cannot rewrite historical signed events.
4. 2026-11-08: alias removal unmerges the local view immediately while retaining
   raw declarations and trust records. Removing someone else's accepted
   declaration is local-only; removing one's own also publishes a signed
   withdrawal so others can recompute. It is not global deletion or a veto. The
   owner explicitly accepts eventually consistent/stale alias views elsewhere;
  The purpose is community convergence, not guaranteed up-to-date state.
5. 2026-11-08, correcting the declaration-count recommendation: suggestions are
   based primarily on declarer trust, not a minimum count. Distinct declarers
   and their actual count are evidence/UX information, not the main threshold.
6. 2026-11-08: when no replacement spelling was chosen, shared tabs and trust
   rows show their members together (for example `#go + #golang`, with a
   compact `+N` and expandable member list for large groups). Do not implicitly
   elect a preferred spelling. Individual posts retain their original spelling.
7. 2026-11-08: accepted groups apply consistently to tag tabs/feeds, tag search,
   related-post discovery, trust calculations and local tag-based moderation.
   The alias-management UI must explain those effects, especially blocking and
   moderation, before acceptance. Explicit display replacement remains local
   presentation only and never rewrites signed posts.
8. 2026-11-08: merged trust is recomputed from retained original per-tag rating
   and endorsement evidence, pooled across the accepted group before the normal
   trust calculation rather than adding finished scores. Deduplicate signed
   contributions and preserve direct versus peer-derived evidence. Removing an
   edge recomputes the split groups from their own evidence; no irreversible
   aggregate or score subtraction is needed.
9. 2026-11-08, correcting the auto-accept recommendation: DO NOT automatically
   accept any foreign edge. Use global `fn:aliasing` plus relevant
   `fn:aliasing:<tag>` expertise to decide which declarations to show as
   suggestions. A score of at least 0.1 is suggestible; lower or absent scores
   remain raw evidence without a suggestion. There is no 0.8 automatic-accept
   tier and no trust-loss-triggered unmerge. Start with explicit user ratings of
   aliasing expertise: accepting or dismissing a suggestion does not silently
   publish an endorsement or alter the declarer's score. Local acceptance and
   rejection remain explicit and undoable user actions.
10. 2026-11-08: retain public regular kind 8804 for declarations and add signed
    regular kind 8805 for withdrawals, referencing the original declaration's
    event ID and repeating its tag pair. Add both to Rating's authenticated
    existing graph/topic-scoped subscription and backfill paths; no new firehose
    or relay-selection mechanism. Raw events survive. Local views recompute, and
    best-effort publication failures are reported honestly.
11. 2026-11-08: a block on any accepted member applies to the whole group. If a
    proposed merge would combine a block with a pin/subscription, pause before
    accepting and expose the conflict; require the user to unblock or unpin
    explicitly. Never silently erase a control or let an alias make blocked
    content reappear.
12. 2026-11-08, correcting the no-network-expansion recommendation: YES, widen
    tag-scoped wants over accepted groups. If `go = golang`, a want for `go`
    must also carry `golang`. This includes the standing retrieval performed by
    subscriptions, not merely local matching or one explicit load-more action.
    Expand to the accepted group's members while preserving the want's other
    filters and honest network bounds. Because these wants are public to the
    subscribed hub peers, the pre-acceptance UI must disclose this expansion.
13. 2026-11-08: score each declarer's blended `fn:aliasing` expertise at both
    endpoint tags and use the lower result for that declaration. At least one
    declarer at 0.1 or above makes the pair suggestible. Rank pairs primarily by
    the strongest declarer, using distinct-declarer count and recency only as
    secondary ordering and displayed evidence. Never sum declarer trust into an
    acceptance threshold.
14. 2026-11-08: aggregate suggestions by unordered tag pair but preserve their
    individual signed declarations. Acceptance covers only the declarations
    presented, not future ones. Accepted groups survive through any remaining
    accepted path; a withdrawal removes only its declarer's contribution.
    Dismissal hides that pair until explicitly undone and new declarations do
    not repeatedly resurrect it. Acceptance/dismissal publishes neither a trust
    rating nor an alias declaration. Declare publicly is separate; one's own
    newly signed declaration is accepted locally immediately.
15. 2026-11-08: merged trust rows are aggregate views, not writable pseudo-tags.
    Ratings from posts retain attribution to the post's original tags. In Alias
    management or an expanded group trust row, choose the exact member tag to
    rate. Never copy one rating to every group member; merged values recompute
    from attributable evidence.
16. 2026-11-08: once merged, visible tab Pin/Unpin and subscription controls act
    on the group after explicit confirmation listing every affected member.
    Merging itself does not silently change controls. Individual settings remain
    editable in Alias management, and a later split retains each member's latest
    setting.
17. 2026-11-08: before acceptance, preview the entire transitive resulting group,
    moderation conflicts, display label and expanded want membership. No
    arbitrary group-size cap. Deduplicate tags and preserve every original want
    filter; split oversized filters into bounded requests rather than silently
    dropping members. Large labels use the agreed `+N` and expandable members.
18. 2026-11-08: add Alias management to the tag browser, with the long-press
    sheet retained as a shortcut. Cover pending/dismissed suggestions, accepted
    groups and member trust, per-declaration provenance and withdrawal state,
    accept/dismiss/undo, public declaration, local removal, own signed
    withdrawal, optional display replacement, moderation/pin conflicts and
    network expansion. Use one calm inline suggestion in the relevant tag feed
    plus its management entry, not per-declarer notifications, unsolicited modal
    dialogs or repeated global-feed interruptions.

## Answer

The owner confirmed the complete shared tag-aliasing contract on 2026-11-08.
The eighteen owner decisions above are binding as one design. In particular,
the final contract supersedes the early automatic-application idea and the
interview's no-network-expansion recommendation:

- Aliasing covers tags only. Declarations are attributable public suggestions,
  not a naming authority, and no foreign declaration ever auto-merges.
- Explicit acceptance forms reversible symmetric/transitive local groups;
  suggestions and dismissals do not. Raw declarations and per-tag evidence
  survive every local split and signed withdrawal.
- `fn:aliasing` controls suggestion eligibility/ranking, never automatic
  acceptance. Acceptance is restricted to the declarations shown, and neither
  acceptance nor dismissal silently publishes trust or alias events.
- Accepted groups apply to feeds/tabs, tag search, related discovery, trust
  calculations, local moderation and every tag-scoped want, including standing
  subscriptions. A want for one member must include all accepted group members
  while preserving every other filter and honest request bounds.
- Group trust is recomputed from attributable per-tag evidence. Original post
  spellings remain unless the user explicitly chooses a local display
  replacement; shared rows otherwise use a combined member label. Group
  moderation/pin conflicts and the entire transitive/network effect are exposed
  before acceptance.
- Kind 8804 remains the declaration; new signed kind 8805 withdraws an original
  declaration by event ID. Withdrawal is not deletion or a veto, does not erase
  history, and converges eventually through Rating's authenticated subscription/
  backfill scopes.
- Tag-browser Alias management plus calm relevant-tag-feed suggestions carry
  acceptance, provenance, expertise, conflicts, undo, explicit public
  declaration/withdrawal, display choice and network expansion.

Delivery is [ticket 12](12-shared-tag-aliasing.md). It includes manifest-backed
public operations, consumer integration, the existing kind registry and
multi-node loopback-relay evidence; local repository/widget tests alone are not
proof of sharing.

## Current-code fact check (2026-11-08)

- `rating.declareAlias` normalizes and lexically orders the pair, stores each
  `(tag pair, declarer)` row, signs public regular kind 8804, and publishes it
  best-effort. Lexical order is storage normalization, not a preferred display
  tag. `rating.aliasesFor` returns raw per-declarer rows without trust filtering.
- Foreign kind-8804 ingestion is not wired: Rating subscribes to and ingests its
  other public kinds but not alias declarations. There is no remote-acceptance,
  suggestion, local-group, withdrawal, transitive-closure or removal operation.
- The schema retains raw rows but has no original event ID needed to address a
  signed withdrawal, no accepted/local-only state and no retraction state.
  Existing related-post expansion alone consumes raw direct edges, gated on
  overall author trust greater than zero; shelf/tag feeds and trust tables stay
  literal. The new accepted-group semantics therefore replace this consumer
  rule rather than documenting behavior that already exists.
- Generic `fn:<axis>` and `fn:<axis>:<tag>` expertise supports the desired
  `fn:aliasing` trust concept, including global/per-tag blending, but no
  aliasing-axis writer, accrual rule or consumer exists. Declaration counts are
  independent evidence, not an existing weighted-acceptance mechanism.
- Kind 8804 is a permanent signed historical fact, not a replaceable value.
  NIP-09 is a discretionary deletion request and does not implement the owner's
  withdrawal semantics. Raw declarations and per-tag raw rating evidence must
  survive local removal so groups and trust can be recomputed after a split.
- Current glossary wording incorrectly says aliases surface via similarity
  search and have tag-repair's dispute/status shape. Related discovery is the
  actual current consumer, and alias declarations deliberately have no formal
  dispute/resolution flow. Accepted groups versus raw declarations also need
  distinct glossary terms.

## Comments
