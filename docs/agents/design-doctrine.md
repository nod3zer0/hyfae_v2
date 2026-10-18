# Design doctrine: the rules, mapped to Flutter

The `ux-ui-agent-skills` plugin's design doctrine is authored for the web
(CSS, DOM, Playwright). This project is Flutter, so the RULES apply and the
GATES must be translated. This file is the translation; it is what an agent
should load before any UI work here, alongside the kit's own
`design-doctrine` skill.

Also binding, and older than this file: `docs/ui-ux-principles.md` — the
product-level rules (WoT is signal not gate, the UI must not lie about
behavior, idea space stays approachable). Where the kit speaks to craft,
that doc speaks to honesty; both hold.

## The Playwright verdict

The frontend HAS a web target (`web/` — the Go engine compiled to
`hyfae.wasm`, loaded through `hyfae_bridge.js`). That does not rescue the
kit's browser gates: Flutter web renders into a canvas. The DOM the gates
walk is an empty shell around that canvas, so computed-style contrast,
media-query responsiveness, target-size and the slop-tell render checks
measure nothing. Installing Chrome + Playwright would produce
`SKIPPED`/vacuous passes — the doctrine's own rule: a skipped gate is not a
pass.

What each kit gate becomes here:

| Kit gate (browser) | Flutter equivalent | Enforced by |
|---|---|---|
| Contrast on computed styles | WCAG ratio computed from the token values themselves — exact, because every color IS a token | `test/theme_contrast_test.dart` |
| `lint_hardcodes` (raw hex/px in CSS) | no raw `Color(0x...)`, no `fontSize:` literals outside the token files | `test/design_doctrine_guard_test.dart` |
| One-sided accent-border tell | no `Border(left:/right:/top:/bottom:)` on cards | same guard (allowlist below) |
| `check_no_emoji` (web extensions) | same scan over `.dart` sources | same guard |
| Render-and-look (screenshots) | `flutter test integration_test -d linux`: the desktop embed renders with real fonts and the real rasterizer (widget tests draw the fake test font — solid boxes); PNGs land in `frontend/.screenshots/` and get looked at | `integration_test/screenshot_test.dart` + a review pass that reads the PNGs |
| Responsive at 280/320/414 | Flutter lays out to the viewport; the meaningful check is narrow-viewport shots | same harness (a 320-width capture) |
| a11y / axe | `Semantics` labels on custom controls, tap-target sizes, screen-reader phrasing in widget tests | partial — per-surface tests |

The screenshot tier deserves its own note: `flutter test integration_test
-d linux` (from `frontend/`) pumps the real surfaces over the mock engine
and writes PNGs to `frontend/.screenshots/`. Those images are review
artifacts, not regression goldens — the judgment pass (an agent reading
the PNGs, or you) must actually LOOK at them and argue: hierarchy,
rhythm, the slop tells, what the theme looks like composed. A green run
proves nothing about taste — and neither does a green test: the first
pass caught a tag-browser shot that was actually the feed (the tap
missed into the horizontal rail; the harness now asserts the sheet is
open before spending a capture on it). Pinning approved shots as
pixel-diff goldens is deliberate future work; when it lands, the
fake-font problem does not apply on the desktop embed (real fonts),
only in plain widget tests.

What the first pass (2026-10-18) found and what happened to it:

- **Home's family key re-requested the engine forever** — the
  multi-tag family keyed by a fresh `List` per build, so every rebuild
  minted a new provider: the request storm was invisible to every
  widget test (all ran the no-subscription path) and showed up as an
  eternally empty Home. Fixed with `MultiTagFeedKey` (structural
  equality), pinned by `test/home_feed_family_key_test.dart`.
- **Cold start buried its own affordances** — the empty message sat in
  an `Expanded` of its own, centered, pinning the interest picker and
  discover cards to the bottom edge where the FAB row clipped one.
  Regrouped as one centered unit.
- **accent-on-spore was an unmeasured pair** while being the most
  common chip surface in the app; now an asserted pair (it lands at
  the AA line by measurement).
- Open taste-note, deliberately unfixed: at 320 width the post action
  row's fourth control lives behind the row's horizontal scroll —
  reachable by design, discoverable by luck. Revisit if a user reports
  missing it. *(The second pass revisited it: the 280dp artifact showed
  the straddling label cut mid-word, which is not a discoverability
  judgment but a rendering tell. The row wraps now.)*

## What the second screenshot pass found (2026-10-18)

The pass ran on the standing request "test the UI and fix errors you
find": run the harness, look at every PNG, fix what the looking turns up.

In the app:

- **An open tag slice announced nothing** — reported by the user from
  the artifact ("current version does not tell user that he has opened
  tag x"), and the PNG said it plainly: a page of posts with no chip
  selected and no tag named anywhere in the chrome. The rail lists the
  fixed slices only, so opening a tag switched the feed underneath a rail
  that still looked like the slice the reader came from. Two layers now
  answer it, both reading one `activeTag`: the rail's leading selected
  `#tag` chip with a 24dp ✕ exit, and the pinned app bar, which carries
  an overline ("Reading tag") plus the tag at title size in accent.
  Pinned by `test/tag_slice_rail_identity_test.dart` (state and visible
  copy, then the ✕ returning the title to `hyfae`) and by the harness's
  `tag_slice` / `tag_slice_cs` artifacts — the Czech shot exists because
  new copy in a pinned bar needs to be judged in the locale that runs
  longer, not in the one that was measured.
- **The menu sheet hid most of itself** — ten destinations plus three
  settings in a fixed `Column` inside a default bottom sheet (capped at
  9/16): 231px of overflow, the settings section unreachable, the
  overflow stripes painted across it. Now scroll-controlled with
  `maxHeight: 0.8 × screen`, the cap keeping the scrim visible so "tap
  outside" still reads as possible.
- **Notification timestamps rendered English in every language** —
  `_NotificationTile` called a private `_relativeTime` that produced
  `now` / `5m` / `18.10.` regardless of locale, while this app already
  has `RelativeTimestamp` + `formatRelative` because `timeago` defaults
  to `en` (see `test/relative_time_localization_test.dart`: text no ARB
  key covers and no string sweep can see). Swapped to the shared widget.
  This one is invisible to every gate and to a monolingual review pass —
  the artifact only pointed at the file. The re-rendered shot reads
  "40 minutes ago / 3 hours ago / 2 days ago" where it had said
  `40m / 3h / 2d`.
- **The same person had two names.** A `post.mentioned` row built its
  preview with `by.substring(0, 8)` and printed `a4311d4f: …` — raw hex
  that reads as a glitch — while the feed, the profile and the thread all
  render `npub15sc…44pm` through `shortPubkey`. Fixed to the shared
  helper, and the seam is now pinned (`test/notification_center_tap_test
  .dart`: the row renders a `RelativeTimestamp`, the old `3h` abbreviation
  is absent, and the preview starts `npub1`).
- **At 280dp an ellipsis fused with a timestamp** on the wiki teaser
  card: "Substrate pasteuri…258d ago", one garbled string instead of two
  fields. The row now reserves `space3` between them.
- **Sprout was tappable with an empty draft** — the composer's submit is
  now `onPressed: null` until there is content, so the disabled state is
  real and the shot shows it (non-negotiable 3).
- Smaller: a failed wiki load rendered its error with no way to retry;
  the notification center's empty state was uncentered inside a list
  that could not be dragged (`AlwaysScrollableScrollPhysics`); the
  subscriptions surface's "new" dot was meaning-by-color alone and now
  carries a `Tooltip` + `Semantics` label.
- **The notification preview was notification content in the decoration
  tier, on a band that ate the rest of its contrast.** `textMuted` IS
  `textTertiary` (see `HyfaeColors`), the tier this file's own ledger
  names as "decoration: timestamps, routing metadata — never anything a
  user must READ", and the line carrying "Two days longer than I would
  have guessed…" wore it over `accentGlow`: **1.84:1** as measured. The
  band went rather than being re-colored, because even the correct tier
  on it measures **3.87:1** — no text color rescues that surface.
  Unread is now carried by the accent icon, the bold title and the dot
  (three signals, two of them not color), which also stops the read row
  looking switched-off. Pinned twice: the pair in
  `theme_contrast_test.dart`, the call site in
  `notification_center_tap_test.dart`.
- **Three more hand-rolled English timestamps, one of them the most-seen
  string in the app.** `DateTimeUtils.timeAgo` (post cards + wiki
  teasers, now deleted), `cached_media_screen._formatAge`, and the
  notification center's deleted `_relativeTime` each hardcoded
  `m ago` / `hr ago` / `d ago`; the Czech build's post cards read
  `290d ago` while every ARB-covered string around them was Czech. The
  reason they kept being re-invented is that the sanctioned seam offered
  only the long form, so the dense surfaces had no legitimate way to be
  terse: `formatRelativeCompact` / `RelativeTimestamp(compact: true)`
  now answer it through `timeago`'s own short tables (`290d`, `10 měsíců`
  — the locale's plural rules included), with `cs_short` registered
  alongside `cs` (an unregistered `cs_short` is the same silent-English
  failure one register over, and `relative_time_localization_test.dart`
  says so). The class is gated, not reviewed: `design_doctrine_guard_test
  .dart` fails any `ago'` literal in `lib/` outside generated
  localizations.
- **The post action row's six actions no longer hide behind a scroll.**
  The first pass recorded this as taste and left it; the 280dp artifact
  made it mechanical — a scroll viewport of fixed-width children cuts
  WHICHEVER label straddles the card edge, at rest, with nothing to
  explain it, so the row printed "Imp" and put Improve (wiki escalation),
  Context and Tags (tag repair) behind a gesture nobody advertises. The
  row is a `Wrap` now: two lines at 780, three at 280, every entry
  visible on every width. The density cost is real and deliberate; the
  alternative — a "More" sheet holding the three secondary entries — is
  the owner's call if the height turns out to matter more.
- **`textMuted` is `textTertiary`, and it had been used as "the gray
  text" all over.** Once the preview line was measured, the same tier
  turned up on the notification center's state message — the sentence an
  empty state exists to say, and the sentence a LOAD ERROR exists to
  say — now `textDim` (textSecondary), pinned by the empty-state
  artifact's own assertion. Recorded and NOT swept: dialog body copy
  elsewhere uses `textMuted` the same way (`twitter_post_card.dart`'s
  discard dialog, `tag_repair_sheet`'s explainer, `tag_alias_sheet`),
  none of it in the current artifact set, all of it downstream of the
  palette decision owed below. Raising `textTertiary` is that decision;
  repainting each site is a hundred of them.
- **The activity card had a void where its composition should be.** Its
  count and its Join button each had a line to themselves, and the
  button's 48dp tap minimum under three short lines left ~90px of
  nothing between "7 recent posts in your network" and "Join" — the
  shape an eye reads as unfinished, in the one card whose job is to be a
  doorway. They share a row now, and the count gets `Expanded` WITHOUT an
  ellipsis: "in your network" is the honest scope of the number, so
  truncating it would trade a layout tell for a copy lie (`ui-ux-principles.md`
  #2). It wraps instead.
- **Opening a tag slice resets the rail.** The identity chip is the
  rail's FIRST child, and a ScrollPosition survives a rebuild, so a rail
  the reader had scrolled earlier kept its offset and the chip arrived
  with its `#` past the screen edge (`tag_slice_cs.png`). The scroll view
  is now keyed by the open slice, so a new slice starts at its head.

In the harness — every one of these is a way an artifact lies, and none
of them failed a test:

- **A fixture that fits the viewport cannot scroll**, so scroll-triggered
  behavior silently never happens. The tag slice's backfill bar never
  appeared because the filtered page measured `maxScrollExtent == 0`: no
  scroll notification, no debounce, no want, no bar. The test now feeds
  a page that overflows and asserts `maxScrollExtent > 0` BEFORE it
  claims anything about scrolling — the difference between "the bar is
  broken" and "the fixture was too short to test it".
- **Assert visible copy or real state, never the presence of a widget
  that may legitimately be empty.** `BackfillStatusBar` renders
  `SizedBox.shrink()` with nothing to say; a zero-size box reports
  `visible == false`; finders skip offstage candidates. A widget that is
  CORRECTLY empty is invisible to a type finder, so its absence proves
  nothing either way.
- **An empty state photographed under a list's name is the lying
  artifact again.** `notifications_center` was fed `{items: []}` for a
  whole pass: the harness reviewed "nothing yet" twice (bell sheet and
  center) while the row layout — icon, title, preview, timestamp, unread
  marker — appeared in no artifact at all. The center is now fed four
  rows (three with previews, one already read, ages spread across
  minutes/hours/days so the timestamp buckets are exercised), the test
  asserts the section header and a row's own copy before spending the
  capture, and the empty state got an artifact named for itself.
- **A stale PNG is a lying artifact too.** `.screenshots/` outlives the
  surfaces that wrote it: `notifications_sheet.png` was still being read
  as current after the bell stopped opening a sheet and started pushing
  the center, so no test produced it any more. Rule: the directory holds
  exactly the names the harness captures — delete what nothing writes,
  or a reviewer ends up judging a screenshot of an app that no longer
  exists.
- **`ensureVisible` parks a target under a pinned `SliverAppBar`** (its
  default alignment is the viewport's leading edge), and under
  `IntegrationTestWidgetsFlutterBinding` + `setSurfaceSize` neither
  `hitTestOnBinding` nor `tap`'s `warnIfMissed` can see it: they probe
  the binding's implicit view (1280×720), not the resized view the app
  renders into (the PNGs are 780×1688). A missed tap is SILENT. Only an
  assertion on what the tap CHANGES distinguishes them.
- **The mock ignores the request's tags** — `post.feed` answers with the
  page it was handed, so per-slice filtering is not judgeable from a
  PNG. The slice artifact is fed the page a filtered slice would
  actually get (every row carrying the tag, rows kept distinct — a page
  of duplicates judges nothing) and the wire question stays with
  `test/tag_feed_rank_wire_test.dart`.
- **`enterText` does not pump.** `onTap: hasContent ? go : null` is
  decided at build, so tapping immediately after entering text hits the
  previous frame's disabled button. That was a real bug in
  `test/twitter_create_failure_test.dart`, not in the app.

- **A passing position assertion is not a legibility assertion.** The
  first check on that clipped chip was `chip.left >= 0` and it PASSED: a
  Text's layout box can sit two pixels inside the viewport while its
  first glyph is under the edge. The assertion that fails is on the
  CAUSE — the rail's `ScrollPosition.pixels == 0` — and the geometry
  check only backs it up. State first, pixels second.
- **A test that pumps twice is one test comparing a value with itself.**
  `ProviderScope` reads `overrides` when it first builds and ignores a
  changed one on rebuild, so a locale test that pumped Czech then English
  inside a single `testWidgets` read Czech twice and its
  "cs differs from en" assertion compared `'5 min'` with `'5 min'`.
  Locale-preference comparisons need one pump per test.

Open taste-notes, recorded and deliberately not changed:

- Compose's `Sprout` is an orphan: right-aligned alone under the tool
  row with a void beneath it (the shot has no keyboard, which is the
  only reason the position looks defensible). Grouping it with the
  compose row, or pinning it as a bottom action bar, is a design call
  for the owner — not a defect to fix silently.
- ~~The rating compass's axis labels sit tight against the grid's frame
  and read dim; legible, but the least considered surface in the app.~~ —
  **no longer a taste-note**: "reads dim" turned out to be 1.79:1 with a
  line drawn through every one of the four words (see the third-pass
  ledger). Fixed by measurement, not by the eye that called it dim.

## What the third screenshot pass found (2026-10-19)

Resumed on the two artifacts the second pass's last fix wave had
regenerated (both clean: the activity card's count and its `Join` share a
line now, the notification empty state reads at its tier), then continued
over the rest. The populated notification center confirmed the band removal
in the state that matters — four rows no longer read as three selected plus
one disabled — and the 280px feed confirmed the action-row `Wrap` holds at
the narrowest width the harness shoots. One surface did not survive looking.

### The rating compass: a legend that had to be measured twice

`CompassGrid` paints its own axis labels, outside the widget tree, with
`textMuted` at `fontSize: 8`. Three defects were stacked in that one call:

- **The tier.** `textMuted` is `textTertiary` — the decoration tier the
  ledger reserves for timestamps and routing metadata. These four words are
  the *only* thing that says which axis is which: you cannot place the dot
  without reading them. Content wearing the decoration tier, the same class
  as the notification preview line.
- **The size.** 8px, under the app's own 11px floor, and a raw literal
  feeding the ratchet rather than a token style. Now
  `HyfaeText.label.copyWith(...)` — same 11px/w500 intent, on scale.
- **The strikethrough.** All four labels are centred *on* their own axis,
  and both axes were drawn full-bleed, so every label was painted with a
  line through the middle of the word. On a control whose subject is
  disagreement, "High quality" reading as a struck-out word is a bad
  accident. The axes now stop short of the labels (laid out first, then a
  4px gap, and the labels painted after the lines so a long translation
  wins the collision instead of losing it).

**The lesson the tier alone would have missed.** The obvious fix was
`textSecondary` — content is `textSecondary`, that is the reflex, and it is
what the first version of the fix shipped. Then the background was
questioned: the grid *tints the marker's quadrant* red or accent as you
drag, so the labels never sit on the card, they sit on a composite that the
user's finger controls. Measured over the worst composite the drag produces
(`theme_contrast_test.dart` prints it: red 15% over `surfaceHigh` blends to
`#332622`, accent 12% blends to `#272f22`):

| pairing | on red tint | on accent tint |
| --- | --- | --- |
| as shipped (`textTertiary`, 8px) | 1.79:1 | — |
| `textSecondary` (the reflex) | 3.76:1 | 3.58:1 |
| `textPrimary` (what shipped) | 10.54:1 | 10.02:1 |

So the reflex tier **fails AA here**, on small text over a 12–15% tint, in a
test file that had been measuring `textSecondary` against flat surfaces all
week and passing. Two rules come out of that: measure the pair against the
composite the user actually sees, not the token's nominal surface; and small
text is not exempt from being content — it is *less* able to survive a thin
margin, not more.

### The ratchet had stopped being a ratchet

Removing the 8px literal should have taken `fontSize:` debt from 333 to 332.
Measuring instead of subtracting found the real count was **304** — the
constant had drifted 29 above the tree it guards, because the rule says
"lower it with every migration" and nobody had. An upper bound nobody
re-measures is not a ratchet, it is a 29-literal allowance that reports
green. It is now 304 and the declaration carries the one-liner that
re-measures it, so the next lowering is a command rather than a guess.

Worth naming why any of this was visible at all: the rating-panel artifact
asserts the panel is *open* before it shoots (the first pass's
lying-artifact rule). A tier that only exists inside a surface nobody
captures is a tier nobody reviews.

- ~~The notification center's unread treatment (`accentGlow` fill)~~ —
  **no longer a taste-note**: it stopped being an opinion the moment it
  measured 1.84:1 under the preview line. Dropped, not repainted (see
  the second-pass ledger). The `textSecondary` palette decision below is
  still owed and untouched — removing a translucent fill at one call
  site changes no token value.

## What the fourth screenshot pass found (2026-10-19)

Two classes, both of them the same mistake seen from two sides: **a text
style was chosen by how important its author felt about the line, when the
only thing that decides a text color is the fill it lands on.**

### The selected chip: an accent surface wearing an accent label

Recorded here a beat late, because it was found by measuring and confirmed
by an artifact the harness had never produced. `accentDim` is the SELECTED
state of the chip idiom (the composer's language/tags/mention chips and its
submit button, the compass sheet's submit, the alias pill, the backfill
"history found" pill, the FAB default), and the label on it was `accent`.
No gate had ever paired them, because every other accent case in
`theme_contrast_test.dart` measures accent *text* against a *surface* token.
The fill is opaque, so there is no blend to argue about. Printed by the
test: `accentDim is #4a6836`, `label on a selected chip: accent 2.17:1,
textSecondary 1.63:1, bg 3.04:1, chipLabelSelected 4.57:1`.

Three things worth keeping from it:

- **"Use the button pairing instead" is not a fix.** Buttons put `bg` on
  `accentDim` and that reads because a button is a big mid-tone target; at
  3.04:1 on a chip it is not a fix either, which the test pins so the
  suggestion has to be re-derived rather than repeated.
- **The sibling was measured before it was swept.** The `accentGlow` chips
  carry the same accent label on a paler version of the same idea; the test
  prints `accent label on a glow chip: 4.76:1` and asserts it, so the fix
  stopped at the real boundary. A sweep of every accent-on-accent in sight
  would have been noise with a diff attached.
- **The harness had a hole, not the palette.** Every compose artifact
  photographed the EMPTY composer, so the enabled-and-selected state - the
  only state a submission ever happens in - was never on screen to be
  judged. `compose_filled` closes it and asserts the submit label's token,
  which is the lying-artifact rule pointed at a state rather than a screen.

The token exists so the pairing cannot be re-derived wrong:
`HyfaeTokens.chipLabelSelected`.

### The tier is a function of the fill, and four fills decide everything

The fourth pass looked at the sheets and the cards (`menu_sheet`,
`subscriptions_surface`, `interest_picker_sheet`, `tag_browser_sheet`,
`cold_start_cs`, `feed_scrolled`, `tag_slice`) and found the same line of
copy written the same way in seven places: content styled "secondary" on a
raised fill where secondary does not hold, then answered by dropping to the
decoration tier because secondary "looked wrong there". The table the
contrast test now prints every run:

| fill | tertiary | secondary | primary |
|---|---|---|---|
| `surfaceHigh` (cards, input fills, menu tiles, the sheets' old fill) | 2.05 | 4.30 | 12.06 |
| `surface` (sheets, the page behind lists) | 2.20 | 4.62 | 12.93 |
| `spore` (synthetic cards, the language flag's pill) | 1.61 | 3.39 | 9.48 |

Read it as a rule and the fixes write themselves: **on `bg` and `surface`
the secondary tier is free; on a raised fill there is exactly one tier that
holds, and it is the reading tier.** So:

- menu tile subtitles (the line that explains what "bazaar" and "swarm"
  are), the subscription counts, the aggregate member list, the tag
  browser's counts and its honest-scope sentence, the provenance block
  ("routed via N trusted signals", per-relay signalers), the backfill
  bar's three status lines, the activity card's "Active tag" overline and
  count, the tuning prompt's question, the wiki teaser's excerpt, the
  post card's language flag and edition count - all off the decoration
  tier and onto the one tier their fill supports.
- **Two of those were not taste misses but the failure of the copy's whole
  job.** The activity card's overline is what says "synthetic card, not a
  post"; at 3.39:1 on its own spore fill it read as a slightly dim post,
  i.e. the masquerade the spore fill exists to prevent. The tag browser's
  "Recent posts among what this device holds" is the sentence that keeps
  "Active now" from being a trending-worldwide claim about an architecture
  with no global view. Copy that exists to keep a promise is not
  decoration.
- **Icons and text have different bars, and the ledger should say so.**
  WCAG asks 3:1 for a meaningful graphic and 4.5:1 for text.
  `textSecondary` on `spore` (3.39) clears the first and not the second,
  which is why the tuning card's icon stayed and its question moved.

### The sheets were painted one level too high

`_TagBrowserSheet` and `InterestPickerSheet` opened with
`backgroundColor: surfaceHigh`, the same value the input theme gives a
`TextField`. In the artifact the tag browser's search field was literally
the same color as the sheet it sat in, and only its hairline said a field
was there. The layer order this app draws is page (`bg`) → sheet
(`surface`) → card and field (`surfaceHigh`); both sheets skipped a level,
which flattened the top two and - the part that mattered more - put every
caption-tier line inside them under AA by construction, since secondary is
4.30 on `surfaceHigh` and 4.62 on `surface`. One constant, `_sheetFill`,
carries both reasons so the next sheet inherits the decision.

### Type hierarchy that pointed the wrong way

`HyfaeText.label` is 11px and `caption` is 12px. Anywhere a row titled
itself with `label` and explained itself with `caption`, the explanation
rendered larger than the thing it explained: the menu sheet's ten
destinations ("posts and wiki teasers" bigger than "feed"), and the tag
browser's two action rows sitting smaller than the tag rows below them. The
token files' own comments say which style owns which slot ("card titles,
list headers" is `heading`); the rows now use it, and hierarchy comes from
the type step (14/w500 over 11) instead of from dimming the content.

### The disabled look belongs to disabled controls

The blocked-tag row painted everything - tag name, strikethrough, block
icon, subtitle - in the decoration tier, which reads as a control that has
been switched off. It is the opposite of switched off: it is the undo path,
the one row the user has to read carefully enough to un-block the right
tag. The strikethrough stays (the icon and the subtitle repeat the state,
so nothing rides on color), the legibility comes back.

### Two things named and deliberately not fixed

- **The menu does not say which destination you are on.** Its "feed" row
  wears the same chevron as the nine rows that navigate, and taps to
  dismiss. Owner's call: marking the current destination needs a signal
  that is not color, and an invented one deserves its own decision.
- **The subscriptions row's unread dot** carries a semantics label and a
  tooltip and nothing a sighted touch user can invoke. The filled-circle
  versus tag-icon swap is a convention, so it stays; if it drifts into
  anything with more than one meaning it needs words.

### What the ratchet gave back

302 → **297**: the post card's `fontSize: 8` language flag (1.61:1 on its
own pill, under the app's 11px floor, on the one mark whose job is to be
noticed by a reader who does not read this language), its `fontSize: 10`
edition count, and the backfill bar's three status lines at a raw 11. The
count is re-measured with the one-liner in the guard's own doc comment
rather than decremented by hand.

### The remainder, named so it is not mistaken for done

The class is fixed on every surface the harness photographs. It is not
fixed everywhere, and the remainder is counted rather than waved at (every
figure below is a `grep -c` on `lib/` excluding the token files and
`l10n/generated`, run when this was written):

- Caption styles explicitly downgraded to the decoration tier: **20 → 8**.
  The eight live in `wiki_link_preview`, `wiki_wikilink_autocomplete`,
  `wiki_highlighted_prose` and `content_rating_mixin`, in screens no
  artifact has ever photographed, and at least one of them is an input
  `hintStyle`, which is the decoration tier doing a decoration tier's job.
- Color references to the tertiary tier: **206**. To the secondary tier:
  **116**. Neither number is a defect count and neither can be made into
  one by `grep`, because the same token paints a chevron, a
  `decorationColor`, a disabled icon and a paragraph you have to read. The
  only instrument that can tell them apart is an eye on a rendered screen,
  which is why the sweep followed the harness and stopped where the
  artifacts stop.

What that leaves is **the palette decision, not two hundred more edits**:
lighten `textSecondary` until it clears 4.5 on `surfaceHigh` and `spore`
and the whole raised-fill population is fixed by one value, or keep the
palette and accept that every screen that paints a card or a sheet has to
be walked by eye. Both are defensible; the choice is not this file's to
make, and it has been open since the first pass.

## The five non-negotiables, in this repo

1. **Token by intent.** `HyfaeTokens` / `HyfaeText`
   (`lib/shared/theme/hyfae_tokens.dart`) are the single source of truth.
   Destructive actions wear `HyfaeTokens.red` at every site they appear
   (trigger AND confirm). A blue Delete is a bug here too.
2. **One theme, one source of truth.** `HyfaeColors`
   (`app_theme.dart`) is a sanctioned alias layer kept so untouched legacy
   screens render unchanged — new surface code uses `HyfaeTokens` /
   `HyfaeText` directly. Raw `TextStyle(fontSize: ..., color: ...)` is
   legacy debt, not a style choice.
3. **Every interactive element ships its states.** Default Material
   states plus: disabled = `onPressed: null` (never a no-op callback),
   loading replaces content honestly, selected is visible, and custom
   controls carry `Semantics(button: true, label: ...)` — see
   `TagActivityCard` for the idiom.
4. **One thing leads.** A screen has one focal point; `HyfaeText.display`
   is for it. Four equal cards is a generated screen.
5. **Output completeness.** Deliver full files, all N components.

## House rules

- **No one-sided colored borders** on cards/alerts/toasts/callouts — full
  hairline `Border.all(color: HyfaeTokens.outline, width: 0.5)` or surface
  separation. Status by icon + text, never color alone.
  - Allowlisted deviation: `comment_thread_widget.dart`'s left rule on
    nested replies — a thread-depth cue (the Reddit/HN indentation
    convention), functional, not decoration.
- **Zero emoji** in UI, code, copy, comments, commit messages. Icons are
  Material `IconData` (the kit's "lucide" stand-in).
- **No em-dashes in NEW copy.** The legacy copy voice uses them (~20
  strings in the ARBs, preserved deliberately); new strings use the
  hyphen form, matching `feedEmptyAggregate`.
- **No native `<select>`** maps to: never a bare dropdown where the app's
  established pattern is a bottom sheet (`_TagBrowserSheet`,
  `FeedFilterSheet`); follow the existing sheet idioms.
- **Copy never lies about behavior** — `ui-ux-principles.md` #2. A
  "Show less" must rank, not hide; an "Active tag" count must be local
  truth ("in your network"), never a global claim.

## The ratchet (how the debt burns down)

The pre-token UI predates `HyfaeTokens`: ~330 `fontSize:` literals across
55 files when the guard landed; **297** now, measured rather than
subtracted (the constant had drifted 29 above the tree it guards before
anybody re-measured). The guard does not demand zero on day one — it holds
a ratchet:

- `fontSize:` literals outside the token files: **must not grow**. Every
  migration PR lowers the constant in `design_doctrine_guard_test.dart`
  to the new measured count. When it hits zero, the ratchet becomes an
  assertion of zero.
- Raw `Color(0x...)` outside `hyfae_tokens.dart` / `app_theme.dart`:
  **zero tolerance** (one straggler was fixed when the guard landed).
- `.withOpacity(`: zero tolerance (deprecated API; use `.withValues()`).

## Deviations ledger

Measured, recorded, deliberately not silently passed:

- `textTertiary` measures far below AA everywhere it renders (see the
  contrast test output). It is the decoration tier — timestamps, routing
  metadata — but anything a user must READ (an unblock button's label)
  must not use it.
- `textSecondary` on the raised surfaces (`surfaceHigh`, `spore`)
  measures below 4.5:1 — printed by the fourth pass as **4.30** and
  **3.39** respectively, against **4.62** on `surface` in the same print,
  and legal on `bg` and `surface` only because the AA group asserts those
  two pairs (asserted, not printed: if a number is going to be quoted from
  this ledger later, it has to be one the test actually emitted). Pending
  a palette decision, and since the fourth
  pass the consequence is specific rather than "borderline": on a raised
  fill, content copy cannot use this tier at all, so every card and sheet
  either walks its own text up to `textPrimary` or ships 4.30:1 body copy.
  That is the cost of not deciding, and it accrues per screen.
- ~~Translucent composites (`accentGlow` over surfaces) are not
  measurable by flat-pair math~~ — **resolved, and the ledger line was
  wrong**: a solid translucent token over an opaque surface is a
  source-over blend the rasterizer performs in sRGB, so it is exact
  arithmetic. `theme_contrast_test.dart` now does it (`_over`) and
  printed `accentGlow over surface blends to #22291d`, `textTertiary on
  that band: 1.84:1`, `textSecondary on that band: 3.87:1`. Nothing
  reached AA on that band, which is why the unread fill is gone from the
  notification row rather than re-colored. Any future "it is only a
  translucent overlay, I cannot measure it" is a refusal to write the
  blend, not a limit of the method.
