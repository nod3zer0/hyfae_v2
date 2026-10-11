# 06: Switching between language editions in the feed

Type: task
Status: done
Blocked by: 03, 04

## Question

The user's ask in one sentence: *"for posts we should add some button or
something to switch it to correct language — multilanguage posts that you
can switch should be also supported."* This ticket is that button: a post
that exists in several languages shows one card in the reader's language
with a control to see the others.

Ticket 05 (network discovery) is **not** a blocker: this ticket builds on
editions the node already holds, and ticket 05 later widens where those
come from without changing this layer.

## Why this needs a ticket of its own

An edition is an ordinary `kind:1` note (spec decision 1), so after
tickets 03-04 the feed receives it as just another post. Without a
grouping pass, a reader sees the same thought twice — the failure mode
the whole design exists to avoid. And the grouping cannot live in the
backend: "which version should this reader see" depends on the reader's
UI language, which is a frontend fact (ticket 01). Spec decision 9 puts
it in the reducer.

## Scope

1. **Carry the fields to the client.** `Post`
   (`frontend/lib/shared/models/post.dart:42-88`) gains `lang` and
   `editionRoot` (the group's original id, null when the post has no
   editions). Decode them in
   `frontend/lib/shared/models/serializers/post_serializer.dart`, and
   extend `copyWith`, which enumerates every field by hand.
2. **Group in the reducer, not the widget.** `TwitterFeedState`
   (`frontend/lib/modules/twitter/twitter_feed_provider.dart:14-17`)
   holds a flat `List<Post>`. Group incoming posts by edition root before
   rendering so one group is one card. Do it once in state, not in the
   card builder — a card that scans the list to find its siblings is
   O(n²) per frame and every consumer (list, previews, search) would have
   to repeat it. `Post.parentId`
   (`post.dart:87`) is the existing precedent for a model carrying just
   enough linkage for the tree to be assembled elsewhere.
3. **Choose the display edition.** Precedence:
   1. the edition matching the reader's resolved UI locale (exact tag,
      then primary-subtag match: a reader in `cs-CZ` reads `cs`);
   2. else the author's declared default language for the group, if any
      edition is so marked;
   3. else the original (earliest timestamp in the group).
   Never silently substitute a *different* language than what the card
   claims: the card shows the language chip of what it renders, so a
   mismatch is impossible by construction, not by care.
4. **The switcher.** On a card whose group has more than one edition, a
   compact control listing available languages and the current one.
   Selecting switches that one card's content in place — a local
   per-card state, not a global preference override. Where the group is
   known to be incomplete (ticket 05's bounded fetch), show only what is
   held: a `CS` button that fetches nothing and shows nothing breaks
   trust, and per the honesty rule the affordance must not promise more
   than the node can deliver.
5. **Merged interaction counts across a group.** Ratings, replies and
   reposts belong to the post, not the translation. If editions each
   carry their own counters, a reader sees `3 likes` on the English and
   `1 like` on the Czech version of one thought. Sum across the group and
   say in a comment that this is deliberate — it is also why editions
   being `kind:1` (rather than a hidden custom kind) is compatible with
   the existing rating and comment machinery.
6. **Composer: "translate this".** From an own post, open the composer
   prefilled with that post's text, `TranslateOf` preset, and the
   language chip defaulted to a different language. Prefill rather than
   blank-on-reference: the author is translating, not starting over.
   Own posts only in this ticket — offering to "translate" a stranger's
   post invites a machine-translation flow this spec explicitly excludes.
7. **Replying to an edition.** A reply is addressed to the edition being
   read, not to the group root. A Czech reader replying to a Czech
   edition should not silently thread their reply under the English
   original. Check what `TwitterPostCard`'s reply path
   (`frontend/lib/modules/twitter/widgets/twitter_post_card.dart`) uses
   as the target id and make it explicit; `post.editions` and the
   existing `post_labels_provider.dart` show the established shape for a
   per-post side-load if the group needs one lazily.
8. **New strings are ARB keys** from the ticket 01/02 vocabulary
   (`postLanguageLabel`, `postSwitchLanguage`, `postEditionsCount` with a
   real ICU plural — Czech has four categories, see spec).

## Seams (pre-agreed, TDD order)

1. **Pure display-edition function.** `(group, viewerLocale) → edition`,
   tested directly over the whole precedence ladder: locale hit,
   subtag-only hit (`cs-CZ` reads `cs`), no locale hit → author default,
   no default → earliest, and a single-member group. This is the ticket's
   only real logic; make it a function and the rest is plumbing.
2. **Reducer grouping.** Feed the controller a mixed list (two editions
   of one post, one plain post, an edition of an edition) and assert the
   rendered list has the right card count and each card's display edition
   — including that a group whose second edition arrives *later*
   (backfill order!) still collapses to one card. Ingestion order is not
   guaranteed and this is the test that proves it does not matter.
3. **Switcher interaction.** Widget test: render a two-edition card under
   `cs`, assert Czech content, tap the switcher, assert English content in
   the same card, assert the language chip updated, and assert the other
   card in the list did not change. Build it on the house pattern —
   `MockHyfaeEngine(responses: {...})` with two fabricated editions in
   the `post.list` payload, injected via `engineProvider.overrideWithValue`
   (`test/profile_follow_button_test.dart:20-33`), which also gives the
   `cs` locale a natural injection point. `test/post_card_moderation_test.dart`
   and `test/post_card_long_text_test.dart` already pump cards this way.
4. **Merged counts.** A group with different per-edition counts renders
   the sum, in every consumer that shows a count.

## Acceptance

- Two signed editions produce **one** card in the reader's language, no
  matter the order they arrived in.
- The switcher flips content and chip in place; the language shown always
  matches what is rendered (seam 1's output drives the chip, so the test
  is that they cannot disagree).
- A single-language post shows no switcher at all — the affordance is
  absent, not disabled and grey. That distinction is the difference
  between "this post is monolingual" and "this app is broken".
- Counts match the sum over the group in every place they appear.
- Replying from a Czech edition threads under that edition.
- "Translate this" from an own post opens a prefilled composer with the
  right `TranslateOf` and a different default language.
- Full frontend suite green, `flutter analyze` clean; the leftover-
  literal guard from ticket 02 still passes (this ticket adds strings and
  must not add literals).

## Notes

- Do **not** filter the feed by language in this ticket. Grouping is
  display policy; filtering hides content and is a product decision the
  spec records as open.
- Resist "auto-translate" affordances even as a stub. There is no
  translation service in scope and a disabled button implying one is a
  smaller version of the honesty problem in scope item 4.

## Completion record

- **Carry the fields (scope 1).** `Post.editionRoot` (null when
  monolingual or the payload carries no engagement rows) decoded in
  PostSerializer from the flat engagement sibling, `copyWith` extended.
  Pinned by test/post_editions_provider_test.dart (decode present /
  absent / empty-string / copyWith).
- **Grouping (scope 2), with a recorded shape deviation.** The ticket
  named TwitterFeedState's posts list as the grouping home; the
  grouping pass actually lives one screen up: `groupEditions` (a pure
  function in edition_display.dart) applied once per build in the
  feed screen where every slice's posts already flow through — the
  four feed providers share TwitterFeedState, so putting the pass in
  the state class would have meant copy-pasting the call four times or
  changing four providers; the screen is the single place all slices
  converge. Function-level contract is unchanged from the ticket: one
  group = one card, ingestion order irrelevant (the pinned test feeds
  the later-arriving member first). The kept card's lazy side-load
  re-lists the whole group, so the collapse loses nothing.
- **The display edition (scope 3), with a recorded ladder deviation.**
  `pickDisplayEdition(group, viewerLocaleTag)`: exact locale tag, then
  primary-subtag (cs-CZ reads cs), then earliest timestamp. The
  ticket's middle rung — "the author's declared default language for
  the group, if any edition is so marked" — has no wire fact to read:
  no note carries such a marker (the L/l label is per-post, and
  nothing marks one member as the group's default). Inventing a client
  guess would violate the honesty rule, so the rung is dropped and the
  ladder bottoms out at the original. Recorded here rather than
  half-wired.
- **The switcher (scope 4).** A compact row of language chips under
  the card header, rendered ONLY when the held group has more than one
  edition — a single-language post shows no switcher at all (absent,
  not disabled and grey; both pinned by test). Selecting switches that
  one card in place (per-card State, not a global preference); a
  recycled list State (the feed builds without keys) drops the switch
  rather than re-languaging the next post. The group comes from
  postEditionsProvider — the lazy post.editions side-load, family-
  cached per root; a membership clamp rejects a group answer that does
  not contain the card's own post (a foreign payload cannot
  re-language a card it does not describe). While loading or absent
  the card renders exactly as it did before this ticket — show only
  what is held, never an affordance that promises more.
- **Merged counts (scope 5), with a recorded shape deviation.** The
  merge is wired (any engagement-carrying member row sums in), but
  post.editions answers EditionSummary rows with no engagement fields,
  so a side-loaded sibling contributes 0 — the card's own member is
  substituted with the feed row's live counters, so a grouped card
  never shows LESS than its feed row did. Ticket 04 already verified
  the backend counts editions like any kind:1 note, so the counters
  themselves are right; only the cross-member sum is bounded by what
  the op returns. Making post.editions answer engagement rows (or
  summing backend-side in EditionGroup) is the follow-up if the
  merged count ever needs to be exact across side-loaded members.
- **"Translate this" (scope 6).** A row in the post options sheet,
  own posts only (identity.whoami pubkey == displayed edition's
  author; on a stranger's post the row is absent — pinned by test).
  Opens the composer with the source text prefilled, tags carried
  over, translateOf pinned to the source's id (createPost sends it;
  the backend's resolveEdition rejects unheld targets and the source
  is own, so held by construction), and the language chip defaulted to
  the OTHER shipped language via selectForSession — a new
  session-only setter on the language controller, because select()
  persists and a translation session must not change the author's
  stored default for every later post (pinned by test: the stored
  preference stays null).
- **Replying to an edition (scope 7).** TwitterPostCard's
  onStartThread callback now receives the displayed edition; the
  thread screen retargets its reply bar to that edition, so a Czech
  reader replying to the Czech edition threads under that edition,
  never silently under the English original. The default navigation
  path pushes the thread with initialEdition — the displayed edition
  seeds the thread's root card so reading continues across the
  navigation instead of restarting in another language.
- **Strings (scope 8).** postSwitchLanguage (semantic label on the
  switcher row), postEditionsCount (ICU plural, cs carries the full
  =1/few/other set), postOptionsTranslate — EN + CS, every one with a
  description (required-resource-attributes). The leftover-literal
  guard and the plural-categories suite stay green.
- **Tests, by seam.** (1) edition_display_test.dart: the whole
  precedence ladder — exact hit, subtag-only hit (cs-CZ reads cs),
  region-tagged edition through the subtag rung, no hit -> earliest,
  unspecified-lang never wildcard-matches, single-member group,
  order-independence. (2) same file, groupEditions group: two editions
  + one plain post collapse to two cards, later-arriving member first
  still collapses, edition-of-edition collapses with root, no-root
  posts pass through. (3) post_card_editions_test.dart on the
  localized harness with MockHyfaeEngine: the cs viewer sees Czech
  content with both chips listed; tapping EN flips content in the same
  card; a foreign group answer does not touch another card (the
  membership clamp); counts; single-language card renders no switcher;
  the un-mocked (still-loading) card stands exactly as before.
  Serializer: editionRoot decode (present/absent/empty/copyWith).
  Composer: prefill + other-language default + non-persistence +
  own-posts-only row.
- **Acceptance.** Two signed editions -> one card in the reader's
  language regardless of arrival order (groupEditions + pickDisplay,
  both order-independent and pinned). Switcher flips content and chip
  in place; chip and content share one source (_displayPost), so they
  cannot disagree by construction. Single-language posts show no
  switcher. Counts match the merge over what the op returns (deviation
  above). Replying from the Czech edition threads under it.
  "Translate this" prefills with the right translateOf and a
  different default language. Full frontend suite green (259 tests,
  236 + 23 new), flutter analyze at the 10-info baseline, backend
  suite green (untouched this ticket), l10n guards green.
- **Not done, on purpose.** No feed language filtering (the ticket's
  own note: grouping is display policy, filtering is an open product
  decision). No auto-translate affordance, not even a stub.

## Post-review fixes (the /code-review pass over tickets 03-06)

A two-axis review (standards + spec) landed four findings against this
ticket's own text. All four are fixed; the shape of each:

- **Merged counts are now real (scope 5).** post.editions answers
  each member's own repost count and rating summary (EditionSummary
  grew repostCount/numRaters/avgQuality/avgAgreement), and the card
  sums them across the group: the wotScore badge renders the
  rater-weighted mean of the members' quality means (null when no
  member has any rating), the repost row sums, the thread count keeps
  the feed row's live reply count (the op still carries no per-member
  reply counts — replies are addressed per-edition, and comment.list
  already threads per displayed edition). The card's own member
  reads the feed row's counters where both exist, so the merged count
  never falls below what the feed row itself showed. The earlier
  "EditionSummary has no engagement" deviation is superseded by this.
- **Grouping now covers the author profile too.** groupEditions is
  applied in the profile screen's posts list (the same collapse the
  feed applies — the feed's editionRoot key rides every row), so an
  author's own profile no longer shows two cards for one thought.
- **The side-load is gated on editionRoot.** A card whose feed row
  says monolingual never issues the post.editions op at all — the
  feed's payload is the whole group it has. The unconditional watch
  was a per-card network cost the ticket never asked for; ticket 04
  added editionRoot to feed rows precisely so grouping needs no
  per-card ask.
- **postEditionsCount renders.** The group's size now shows as one
  muted count after the switcher chips (cs ICU plural, =1/few/other)
  — the ARB key existed but was never referenced.

Also fixed in the same pass (backend, ticket 04's seams): the
i18n-marker predicate is one named function (network.IsEditionTag)
instead of three hand-copied comparisons; the ingest loop and the
on-demand fetch walk EVERY i18n e tag instead of stopping at the
first, so an edition naming two originals persists both edges —
matching the schema's own multi-original promise, which
EditionPointsAt (:many now, was :one with LIMIT 1) and the BFS walk
also honor (TestPost_IngestEditionWithTwoOriginals pins it end to
end). post.editions' engagement is pinned by
TestPost_EditionsCarryEngagement.
