# 06: Switching between language editions in the feed

Type: task
Status: open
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
