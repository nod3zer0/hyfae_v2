# 07: Feed filter by understood languages

Type: task
Status: done
Blocked by: 06

## Question

The user's ask: *"we need some list so user can easily select
languages they understand and then filter posts by that"* — with the
decided semantics: *"if reader doesn't speak language, show neither;
if he speaks both, show just one with the switch in the corner of the
post to switch language."* A reader who picks Czech sees no card for a
group whose every edition is German; a group with a Czech edition
renders as the one card ticket 06 already builds, Czech by default.

This is the spec's own open question ("Should the feed be filterable
by post language?") — answered by the product owner: yes, as a
reader-side preference, not a follow-time or backend axis.

## Why this needs a ticket of its own

The label (ticket 03) and the grouping (ticket 06) make the filter a
small feature, but the decisions are not small: where the preference
lives, what "understands" matches (exact tag? primary subtag?), what
happens to a post with NO declared language, and where in the pipeline
the filter runs so a mixed-language group still collapses to one card
rather than half a card.

## Scope

1. **The preference.** A `List<String>` of BCP-47 primary subtags the
   reader understands, persisted in SharedPreferences
   (`understood_languages`) — the pinned-tags/feed-filter-presets
   stance: device-local personal preference, never network state.
   Empty (the default) means **no filtering**: a hard filter hides
   content the user might want (the spec's own warning), so it only
   engages when the reader opted in. Seeding from the UI locale was
   considered and rejected for the same reason — a silent seed hides
   English posts from a Czech-UI user who never asked.
2. **The match.** Primary-subtag, case-insensitive: a reader who
   understands `cs` reads a post declaring `cs-CZ` (the same rung
   `pickDisplayEdition`'s exact-then-subtag ladder walks, one rung
   shorter — there is no exact-tag rung for a preference list of
   subtags). An unspecified lang (`null`/empty, never `und`-as-claim)
   **passes**: no language is claimed, so no language can be unknown
   (the ticket-03 rule: absent means unspecified, never English).
3. **The pass.** `filterByUnderstoodLanguages(posts, langs)` — a pure
   function in `edition_display.dart` beside its siblings, applied in
   the feed screen over the flat page **before** `groupEditions`. The
   per-post judgement over the flat list is exactly the group
   semantics: a group the reader understands no member of loses every
   member (no card); a mixed group keeps its understood members and
   `groupEditions` still collapses them to one card whose display
   edition picks the understood language. Judging per-post keeps the
   filter group-unaware — no side-load, no O(n²) scan.
4. **The UI.** A "languages you understand" section in
   `FeedFilterSheet` — the sheet is the feed's filter surface (map
   decision Q4's home), and this is a feed filter. Selected languages
   as removable chips plus a text field to add a code, validated by
   the same BCP-47 shape regex the composer chip and the Go
   `NormalizeLang` use (the UI can never assert a code the backend
   would treat as junk). Not a preset axis: the dials compose the tag
   feed's ranking, the language filter is orthogonal to ranking and
   applies to every slice — it lives in the sheet, not in
   `FeedFilter`, so a preset cannot capture half a filter.
5. **Where it applies.** The feed screen only — all four slices, the
   single place `groupEditions` already runs. Profile and thread views
   are deliberately unfiltered: a profile is the author's record, and
   a thread the reader opened on purpose.
6. **Strings.** `filterLanguagesTitle`, `filterLanguagesAddHint`,
   `filterLanguagesInvalidCode` in EN+CS.
7. **Tests.** The pure function (per-member judgement, subtag match,
   unspecified passes, empty preference passes everything); the sheet
   (chip add/remove round-trips the provider, junk code rejected with
   the invalid message); the feed screen end-to-end on the localized
   harness (a German-only group vanishes for a Czech+English reader, a
   mixed group still renders one card in the understood language).

## Acceptance

- A reader with `{cs}` understood sees no card for an all-`de` group,
  one Czech card for a `cs`+`de` group, and one card for a
  no-lang post.
- A reader with `{cs, en}` sees the one card with the switcher (the
  ticket-06 shape, unchanged — the filter never touches the switcher).
- The preference survives restart (SharedPreferences), empty means
  unfiltered, and the sheet's add field rejects junk with a visible
  message.
- Frontend suites green; analyze at the 10-info baseline.

## Out of scope

- Server-side filtering (`{"#l": ["cs"]}` on the feed REQ): the feed is
  composed locally over held notes; a wire filter only changes fan-out
  cost, not what the reader sees. Recorded as a note, not built.
- Per-follow language preferences (the spec's out-of-scope list stands).
- `und` UI (the spec's open question stands: v1 treats it as no tag).

## Comments
