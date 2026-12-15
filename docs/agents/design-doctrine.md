# Design doctrine: the rules, mapped to Flutter

The `ux-ui-agent-skills` plugin's design doctrine is authored for the web
(CSS, DOM, Playwright). This project is Flutter, so the RULES apply and the
GATES must be translated. This file is the translation; it is what an agent
should load before any UI work here, alongside the kit's own
`design-doctrine` skill.

Also binding, and older than this file: `docs/archive/ui-ux-principles.md` — the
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
| Contrast on computed styles | WCAG ratio computed from the token values themselves — exact, because every color IS a token. Since 2026-10-19 the test also *reads* `AppTheme.darkTheme` instead of transcribing it, so the pairs asserted are the ones the theme actually composes (a fill and a tier the app still uses) | `test/theme_contrast_test.dart` |
| `lint_hardcodes` (raw hex/px in CSS) | no raw `Color(0x...)`, no `fontSize:` literals outside the token files, and the 11px floor applied *inside* the token files too | `test/design_doctrine_guard_test.dart` |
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
  on it measured **3.87:1** — no text color rescued that surface. That one
  figure is history now: the palette decision lifted the same pairing to
  **5.53:1**, both printed side by side every run. The band stays gone
  regardless, on this entry's other reason, which no token value moves: an
  accent band is the loudest thing on a list where most rows are unread, so the
  list read as *selected*.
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
  none of it in the current artifact set. The prescription written here at the
  time named the wrong tier: it said "raising `textTertiary` is that decision",
  and the decision raised `textSecondary` and left the decoration tier exactly
  where it is (§ *The palette decision, taken*). What that leaves is a sweep
  rather than a decision — the tier these sites belong on is now legal on every
  fill, so each one is a single token swap — but a sweep no gate can rank,
  because the same token legitimately paints a close glyph, a chip's delete
  icon and an input hint. It stays owed, and it stays counted at the figure in
  § *The remainder, named so it is not mistaken for done* rather than
  re-counted here: two numbers for one population is how a count drifts.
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
| the reflex, **as the tier then read** (`#7A8572`) | 3.76:1 | 3.58:1 |
| the reflex, as the tier reads now | 5.38:1 | 5.11:1 |
| `textPrimary` (what shipped) | 10.54:1 | 10.02:1 |

So the reflex tier **failed AA there**, on small text over a 12–15% tint, in a
test file that had been measuring `textSecondary` against flat surfaces all
week and passing — and the third row exists because that sentence now needs its
past tense saying out loud. The palette decision moved this pairing from 3.76 to
5.38 without anyone touching the compass, which is the sharper version of the
lesson: **"fails AA" is not a property of a tier, only of a pair, and a pair
has two tokens that can both change.** Both rows are printed every run, the old
one labelled with the hex the tokens file no longer contains.

What did not change is where the legend ships. `textPrimary` stays, and for the
reason the test carries in its own comment rather than in this table: the
secondary tier clears the tint now by 0.6–0.9, on two blends picked by hand from
the ends of one slider over one card fill, and a legend that is readable only at
the exact worst case is one palette nudge from invisible. Two rules come out of
that, and neither is about this legend: measure the pair against the composite
the user actually sees, not the token's nominal surface; and small text is not
exempt from being content — it is *less* able to survive a thin margin, not
more.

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
  the second-pass ledger). The `textSecondary` palette decision it pointed at
  has since been taken (§ *The palette decision, taken*); it moved the tier
  rather than restoring the band, and the band stays gone on the honesty
  reason — the leg that never depended on a value.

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
textSecondary 2.33:1, bg 3.04:1, chipLabelSelected 4.57:1`, and the figure the
original choice was made against - `the same label on the OLD textSecondary
(#7a8572): 1.63:1`. Those two secondary figures are the palette decision
passing through this entry: the tier lifted 1.63 → 2.33 and is **still under
AA**, because a mid-tone fill does not care how bright the text tier got. The
test asserts that now (*the tier lift does not reach a mid-tone fill*), which is
what stops the next pass re-deriving "secondary is AA everywhere now, use it"
from the AA group's own success - true of every fill except the one this chip
is.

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
decoration tier because secondary "looked wrong there". This is the table as
it printed then - the middle column is what the pass was arguing with, and it
is that column which ended the pass on a palette question:

| fill | tertiary | secondary (then) | primary |
|---|---|---|---|
| `surfaceHigh` (cards, input fills, menu tiles, the sheets' old fill) | 2.05 | 4.30 | 12.06 |
| `surface` (sheets, the page behind lists) | 2.20 | 4.62 | 12.93 |
| `spore` (synthetic cards, the language flag's pill) | 1.61 | 3.39 | 9.48 |

Read as it stood, the rule was: **on `bg` and `surface` the secondary tier is
free; on a raised fill there is exactly one tier that holds, and it is the
reading tier.** The palette has since moved (§ *The palette decision, taken*):
the test now prints a second, labelled row with the middle column at **6.60 /
6.15 / 5.68 / 4.84** over `surface`, `surfaceHigh`, `surfaceHighest`, `spore`.
So the first half of that rule is obsolete and the second half is what
survives it - **the tertiary column did not move and still holds nowhere, and
the fill a line lands on still decides what that line may wear.** Acting on
the first half as it read at the time, the pass moved:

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
  which is why the tuning card's icon stayed and its question moved. That
  pair now measures 4.84 and clears both, so the example has been eaten by
  the palette decision and the rule is all that is left of it - which is the
  right outcome, because the rule was never about this pair: a graphic and a
  sentence on one fill still have different floors, and 3:1 has never once
  been a pass for copy.

### The sheets were painted one level too high

`_TagBrowserSheet` and `InterestPickerSheet` opened with
`backgroundColor: surfaceHigh`, the same value the input theme gives a
`TextField`. In the artifact the tag browser's search field was literally
the same color as the sheet it sat in, and only its hairline said a field
was there. The layer order this app draws is page (`bg`) → sheet
(`surface`) → card and field (`surfaceHigh`); both sheets skipped a level,
which flattened the top two and - the part that mattered *then* - put every
caption-tier line inside them under AA by construction, since secondary was
4.30 on `surfaceHigh`. The palette decision has made the contrast half of
that sentence moot, and what survives is the half that never depended on a
value: **a field the same color as the sheet holding it is invisible whatever
tier it wears.** So the ladder is asserted rather than trusted - page < sheet
< card/field < tallest, in luminance, in `theme_contrast_test.dart` - and one
constant, `_sheetFill`, carries the decision so the next sheet inherits it.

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

## The palette decision, taken (2026-10-19)

The item the fourth pass refused to decide on someone else's behalf has been
decided, and it was decided in the tokens rather than in the screens:
`HyfaeTokens.textSecondary` moved from `#7A8572` to `#97A091`. One value, and
the raised-fill population that pass had been walking by eye stopped being a
population.

**The old value was a page color wearing a tier's name.** It cleared AA on the
two flattest fills (4.96 on `bg`, 4.62 on `surface`) and failed all three
raised ones (4.30 on `surfaceHigh`, 3.97 on `surfaceHighest`, 3.39 on `spore`
- all five still printed every run under *what the OLD secondary tier cost*,
because a decision nobody can re-measure is a story). Cards, sheets, input
fills and synthetic cards are where captions actually live, so every screen
the harness photographs had quietly hand-lifted its copy to `textPrimary` to
stay readable, and the screens nobody photographs shipped sub-AA. That
asymmetry is what made "walk every screen instead" the worse of the two
options the fourth pass named: **the walk only covers the screens someone
remembers to look at**, and the population it covers shrinks as the app grows.

**The new value is set by the binding constraint, with margin, not at the
line.** Lightening continued until the hardest fill clears rather than lands:
`spore` is the constraint and measures **4.84** (bg 7.09, surface 6.60,
surfaceHigh 6.15, surfaceHighest 5.68). Bringing `spore` to exactly 4.50 would
have re-created the compass lesson inside the token itself: a 12-15% tint, one
lighter card tier, or a fill nobody has added yet puts the tier back under AA,
and a tier that is legal only on its best day is not a tier. The constraint
gets headroom; the flat fills get a cushion.

**The hierarchy the tier exists to create survives the lift**, and this is the
figure any future "it looks too loud" argument has to be settled with:
**1.96:1** below `textPrimary`, **3.00:1** above `textTertiary`, printed every
run as *tier separation*. "Quieter" still means something in both directions,
so nothing that was placed relative to the tier needed re-walking for the
opposite reason. Contrast was never the scarce resource here, either - the
scarce resource is a tier that means something.

**What was deliberately not lifted: `textTertiary`.** It stays at 2.36 / 2.20
/ 2.05 / 1.89 / 1.61 across the five fills, printed, asserted below 4.5 in the
deviation group so it cannot drift upward by accident. The tier does one job -
timestamps, routing metadata, chevrons, the marks that repeat a state rather
than carry it - and "never put the decoration tier on text a user must READ"
is an enforceable rule only while the tiers are measurably different. Lift it
and the distinction dissolves into a style note. So the 206 tertiary
references counted above are **not debt**: they are a tier doing its job, and
the handful the sweep found doing someone else's job (a destination name, a
row's subtitle, an empty state's sentence) got fixed at their call sites. That
difference - between a tier and a gray - is the whole reason the decision
moved one value and left the other alone.

### The fix no screenshot could have caught

The pass's most severe defect was in the **shell**, and no artifact in four
passes had ever contained it: `AppTheme`'s `navigationBarTheme` and
`navigationRailTheme` wore the decoration tier on all five destination names -
the only text that says where a tap goes - at **2.20:1** on the bar's own
`surface`. Every artifact photographs a screen; the bar is on the shell *below*
every screen, so the rating-compass section's line - *a tier that only exists
inside a surface nobody captures is a tier nobody reviews* - was true of the
app's primary navigation, at a scale the compass it was written about did not
have. Both bars now wear the content
tier when unselected (6.60), and selection still does not rest on color: the
filled-glyph swap and the accentGlow pill are the two signals that survive a
bad display, the accent is the third.

Two consequences, one taken and one named as owed:

- **Taken: the theme is measured now, not copied.** `theme_contrast_test.dart`
  has a group that reads `AppTheme.darkTheme` and pins the pairs the theme
  actually composes - the bar's resolved unselected label against its own fill
  (re-measured from the `WidgetStateProperty`, not from a value transcribed
  into the test), the rail against the bar, the sheet fill's place in the
  surface ladder, the tier and size of the text Material writes on the app's
  behalf. Before that group, every theme-level number in this repo was
  hand-copied out of `app_theme.dart`: change the theme and the test stayed
  green while measuring a fill the app had stopped using. It is the
  call-site-pin rule applied to a file that has no widgets to pump.
- **Named, and not fixed: the harness still photographs no shell.** Closing it
  properly means capturing `app.dart`'s own `Scaffold` with the engine and
  router mounted, so the bar, the rail and the FAB row are in frame - a bigger
  harness change than one shot is worth, and the theme pins above cover this
  defect specifically. What stays open is the general hole, and it should be
  read as a property of the review method rather than an oversight: **the
  review set is screens, so anything the shell paints gets reviewed by
  measurement or not at all.**

### The floor the ratchet could not see

Framework-authored text was the second half of the same blind spot, and it was
protected by a gate rather than by a person: nobody selects `bodySmall` per
screen - it is what Material renders for input helper text and trailing
captions - so no review pass ever saw a choice being made, and it shipped at
the decoration tier **and** at 10px. The 11px floor is guarded by the ratchet,
and the ratchet **skips the token files**. That exclusion is correct for colors
and was a hole for sizes: the one file permitted to set a size was the one file
with no floor, and it used the room. `bodySmall` and `labelSmall` are 11px on
the content tier now, and the guard has a floor check written for the token
files specifically - the shape of the bug is worth keeping in mind, because
nothing was ever wrong in the numbers: a gate with an exception carved for the
material it polices reports green while the exception ships.

### The alias layer forwards; it does not freeze

Non-negotiable 2 used to call `HyfaeColors` an alias layer "kept so untouched
legacy screens render unchanged", and that sentence is false in a way this
decision exposed. `HyfaeColors.textDim` *is* `HyfaeTokens.textSecondary`; the
alias carries the old vocabulary and forwards to the current values, so moving
one token re-tinted every legacy screen that reads it - which is exactly how a
hundred-odd call sites got fixed without editing them. The layer exists so
those screens need no **edits**, never so they keep being painted the old way,
and "unchanged" was ever true of the source, not of the pixels. The risk of the
old wording is concrete: a future session that reads it as pixels restores the
old look by re-freezing an alias (`textDim = Color(0xFF7A8572)`), and **no
other gate here would notice**, since `app_theme.dart` is sanctioned to hold
raw colors. So the direction of the map is a test now - *HyfaeColors forwards
to HyfaeTokens instead of freezing it* - and the same test pins the naming
hazard it has always carried: `textDim` is the content tier, `textMuted` is the
decoration tier, which is not the ranking the English implies.

**That test has been seen to fail**, which is the difference between a guard and a
hypothesis: `textDim` was re-frozen to `Color(0xFF7A8572)`, the exact edit this
paragraph says somebody will eventually make, and the run failed at
`theme_contrast_test.dart:882` - the line asserting the forwarding - then passed
again once the file was restored. What the probe does *not* establish is the sentence
two lines above it: only that one test file was run against the mutation, so "no
other gate here would notice" is still an argument from those gates' exemption lists
and not a measurement. A negative probe proves the instrument; it does not prove the
instrument is the only one in the room.

**Read the map, never the name** - and if a name like `captionMuted` or
`timestamp` reappears in `app_theme.dart`, it is a second vocabulary being born;
the dead set that file used to export (five styles, zero readers, `timestamp` = 11px decoration)
was deleted rather than kept as a courtesy, because a plausible name is how a
doctrine-bypassing choice survives a palette fix.

## What the fifth screenshot pass found (2026-10-19) — profiles

Ten profile frames joined the harness: the own profile, its Corrections tab, its
Reputation tab, another author's profile, her action stack, her trusted-reports
section, her trust radar, the editor reached the way a user reaches it (through
Settings, because the profile screen itself does not link to it), the same page at
280dp, and the set again in Czech. The harness runs 17 green; every one of the ten
profile frames was looked at, and the two that a fix changed were looked at again
after the re-shoot rather than trusted because the run went green.

The frames yielded two geometry defects. The pass's three largest findings were not
in any frame, and one of them had been re-drawing the app's most common controls in
the wrong typeface since `app_theme.dart` was written. That ordering is the section's
shape: what looking found, then what looking structurally cannot find.

### A sixth typeface, seven per cent of a word wide

`ThemeData(fontFamily: 'Inter')` seeds `textTheme` **and nothing else**. A component
theme's text style is applied by its widget *as* the style rather than merged into
the ambient one, so a `chipTheme` or `filledButtonTheme` entry that declares a size
and no family replaces the Inter-carrying default with the embedder's fallback face.
`FilledButton`, `TextButton`, `OutlinedButton` and `Chip` — the most common text in
the app — were all drawing in a face the design system does not own, while
`InputDecoration`, `SearchBar` and `ListTile`, which merge instead of replace, kept
Inter. The split ran through the middle of every sheet.

Measured on the linux embed rather than reasoned about: **"Corrections" at 12px is
62.0px in the fallback and 66.3px in Inter**, i.e. the fallback set the app's buttons
about 7% narrower than the type system thinks they are. Thirteen theme entries now
name the family, and the guard test `every sized style the theme declares names the
font family` keeps it that way. Two things about that guard are worth more than the
fix:

- **Its scope is a measurement, not a preference.** 294 `TextStyle`s in `lib/`
  declare a size with no family and **not one is a defect** — `Text(style: …)`
  merges with the inherited `DefaultTextStyle` and keeps Inter (verified: merged
  family = Inter). A guard that fired 294 times would be deleted inside a week; this
  one fires only when a theme entry opts the app out of its own typeface.
- **Nothing can see it.** The fallback face is a plausible sans-serif, so every
  screen of it reads as "the app", and the pass whose whole method is *look at the
  PNGs* could not have found it in a thousand frames. What gave it away was a
  symptom: a tab label clipping mid-word at 280dp. 7% of width is invisible until a
  label was already at the edge of its tab — which is why
  `_expectTabLabelsReadable` now measures every tab label against its real offered
  width in both locales at both widths, and refuses to measure at all unless
  `tabBarTheme.labelStyle` names a family. Last run: `[profile cs, 280dp]
  "Reputace" needs 54.2px, the tab offers 77.3px (23.1 spare)`.

The retroactive consequence is the part to remember: **every fit judgement made
before this was written was made on glyphs ~7% narrower than the ones on screen.**
Any "it fits" in a ticket comment predating this section is suspect in the direction
where it matters.

### Every primary action in the app looked disabled

`primaryContainer` and `onPrimaryContainer` were set to mirror `primary` and
`onPrimary`, which is what they looked like they were for. They are not: `FilledButton`
composes fill *and* label from the container pair, so every filled button painted
`accent` text on `accentDim` — **2.17:1, on 11 call sites**, in the primary action of
every sheet in the app (Save, Apply, the interest picker, the rating sheet). At
2.17:1 on an 11px label it does not merely fail contrast, it reads as *disabled*,
which is the failure this doctrine has its sharpest rule about: the disabled look
belongs to disabled controls, and a form whose Save button cannot be read is a form
whose user cannot tell whether submitting worked.

It is now the pair the app already paints by hand everywhere a color was typed
manually — the FAB, the Follow button, a selected chip: accent ground, `bg` ink,
6.60:1. Nothing in `lib/` read those two slots by name, so the only thing the change
moves is the button, which is the argument for making it. The frame that shows it is
`profile_editor.png`: the editor has one primary action, and it is now a solid accent
ground with dark ink instead of a green-on-green whisper — the first frame in five
passes where the thing a user is supposed to press looks pressable.

The same reading found `onError` and did **not** fix it: `bg` on red is 2.62 and
`text` on red is 3.53, so `text` is the better of two failures rather than a pass.
Red is the one hue in this palette with no text tier, which is why the app keeps red
on glyphs and hairlines and gives red *words* a tier; the pair is asserted in
`theme_contrast_test.dart` so the compromise is visible rather than inherited.

### One person, nine faces — and a crash in the ninth

The same human being was rendered nine ways depending on where you met them: two
characters of their nickname in the feed (the first two *characters*, so "Marta" →
"MA"), one in the editor, an `Icons.person` glyph in the profile header — a
hand-rolled `Container`, because the header never used the avatar widget — the
literal `'U'` in search results, a fragment of their public key in the DM list, the
**whole nickname** in the wiki header (a 15-character string in a 20px circle,
painted over the text beside it), and a Material `CircleAvatar` in the author trust
sheet with its own fill token and its own fallback letter. One identity, per-screen
dialects, every one of them composed at the call site out of a free `initials:`
string.

`AvatarWidget(name:)` owns the derivation now, and `test/avatar_fallback_mark_test.dart`
is the rule written as measurements: the mark is the name's **first character,
uppercased**, taken as a grapheme cluster and not a code unit; no name renders the
glyph and — the load-bearing half — **no `Text` at all**, which excludes `?`, `U`,
`A`, `AN` and a key fragment simultaneously, including the placeholder variants
nobody has thought of yet; the mark never sits under the type scale's floor; the ring
is one rule about size rather than one decision per call site.

The ninth face was also a crash. A hand-rolled `substring(0, 1)` throws `RangeError`
on the empty string, so an author with a kind-0 record whose display name was blank
**crashed the wiki version list**. That is in the test as `takeException isNull`
across `null`, `''` and `'   '`, because "the fallback must not throw" is a different
claim from "the fallback must look right" and only one of them was ever made. And
because an app can always grow a second avatar component — Material ships one —
the guard test counts second dialects (`CircleAvatar` / `Avatar(`) outside the seam:
**second-dialect avatar call sites: 0**, printed every run.

### A chart whose ink is a cross, boxed as a square — and then bounded wrong

Two defects, one per pass over the same file, and the second was inside the fix for
the first. `RadarChart` had been given a derived *width* while its height stayed a
square, so at 390dp the widest axis word bounded the radius at ~74px, the labels
needed ~30px of height, and the remaining ~112px of a 320px square held nothing —
above and below a cross-shaped ink field, which reads as a component that failed to
finish loading. Deriving the height from the ink removed it.

Deriving it was not the same as measuring it. The first derivation bounded the
height with `2 * (radius + labelReserve)`: one worst-case label, mirrored. But a
label sits at `radius × sin(angle)` from the center, so **only a spoke that points
straight up or down reaches the rim.** On three axes the lower two sit at ±30° from
horizontal and stop at half the radius, so half a radius of box was ink-free — and
because the top spoke *does* point straight up, all of it collected at the bottom of
the card, where a reader has just finished the last line on it. Measured in the
raster: **60dp of card below the bottom labels against 20dp above them**. After the
per-side fix: **304dp card, 20dp above the ink and 20dp below**, i.e. the asymmetry
is gone and what remains is the card's own padding. Four axes were exact and three
were wrong by half a radius, and the axis count is the author's rating history —
**the amount of nothing in the card was a function of how many tags somebody had
rated.** The test that pins it is font-independent by construction (one-character
labels, three axes against four, same set): the triangle's box must be shorter than
the square's, because the box follows the spokes rather than the rim they could have
reached.

### The section that floated out of its own page

The trusted-reports section's heading and its `careful` badge began ~70px right of
every card on the screen. The cause was not the section's padding, which was
correct, but the absence of a `crossAxisAlignment` on the profile body's `Column`:
the default is `center`, so children shrink-wrap, and a section's own `EdgeInsets`
then lives **inside** the box that already shrank — padding as a margin inside a box
of the wrong width. `SizedBox(width: double.infinity)` around it fixes the box and
lets the padding do what it said.

Verified in the raster, not by eye: the heading and the badge moved from rendered
x=140 to x=32, which is exactly the edge their own Unfollow / Mute / Report siblings
sit at. The pass's own rule applies — a fix is confirmed by looking at the artifact,
and the measurement is what stops "looks aligned in a thumbnail" from being the
evidence.

What the same measurement exposed and did **not** fix: the post cards' left edge is
x=16, because `TwitterPostCard` carries its own `space2` margin — the feed's rhythm,
owned by the card and shared by every feed screen — while the profile's own sections
sit at 16dp. Two left edges on one screen, 8dp apart, decided by which widget holds
the inset. Aligning them means either moving every feed or buying a compensating
magic number on one screen; neither is a design pass's call, so it is ledgered.

### The number a chip ranks by, and the word a painter hardcoded

The expertise chips size themselves by how many of the viewer's own ratings fall
under a tag, and never said so; they do now (`profileTagChipCount`, "N rated", with
the same figure in the chip's accessibility label as a full sentence). And the radar's
per-axis caption was assembled *inside* the painter with the English word written
into the Dart — a `CustomPainter` has no `BuildContext`, so nothing downstream could
reach a table. That is the rating compass's defect class, second occurrence, same
root cause, and the rule it teaches is the one the compass already stated: **a
painter draws finished text; the caller localizes it.** `radarAxisFriendCount` is a
plural-aware l10n string now, and the plural matters for the reason the l10n guard
exists — Czech has three forms, and `"{count} peers"` was wrong in one of them even
if the word had been translated.

### Three problems wearing one helper's name

`_showAndExpectOnScreen` is where every below-the-fold frame goes now, because the
harness had been conflating three separate failures and each one looked finished:

- A lazy list never **builds** what is below the fold, so `ensureVisible` throws
  `Bad state: No element` instead of scrolling. The editor's target row existed in
  the product, three items down. `scrollUntilVisible` is what reaches it.
- Built is not **seen**: the first version dragged a fixed distance, landed past the
  buttons, and wrote `profile_person_actions.png` over a picture of post cards with
  every assertion green, because the buttons were in the tree, offstage. Visibility
  is now a rect inside the viewport.
- A rect inside the viewport is still not legible, because **pinned chrome paints
  over** the scroll view: measured `subject careful: y=104..120, chrome ends y=104` —
  legally in frame, merged with the tab strip's hairline in the raster. Two tiers
  follow: clear-of-chrome is asserted, a comfortable margin is asked for and
  *printed* when the list has no scroll left to give, because demanding the margin
  fails tests whose artifacts are fine, which makes a worse instrument.

And the editor's own path recorded a copy finding: the menu sheet's group header and
its single tile both read "settings", so the plain finder reached the 11px
decoration-tier header rather than the row; the disambiguation is by size. The row
is "Profile Details" and the screen it opens is titled "Edit Profile" — one object,
named twice across a tap, which is also why `find.text('Edit Profile')` after the
tap is an assertion rather than a finder.

### What the widget tests could not see, and the two ways they hung instead

Three findings live in the deviations ledger with their measurements and are not
repeated here: **a widget test can measure real text** (Ahem 132.0 vs Inter 66.29 for
the same word, pinned by `test/real_font_metrics_test.dart`), **an un-answered engine
request is a spinner forever** in the mock, and the two 10-minute silent hangs they
produced (`Scrollable.ensureVisible` with a non-zero duration awaited inside a test
body; `pumpAndSettle` against that spinner). What belongs to the method is the fourth:
before blaming the product for an unreachable chip, **measure the scroll extent** —
`maxScrollExtent: 199.5` said the reputation tab scrolls and the chip is reachable,
so the defect was in the test, unlike the Home family-key bug two passes back, where
the artifact lied because the product did. Three tests in this pass were pinned to
old copy or old geometry (`#myco` vs the real tag, a chip's folded position, the
radar's square) and were changed rather than worked around; a test that asserts a
value the product stopped producing is not a regression detector.

### What the ratchet gave back: nothing, measured

All three instruments were re-measured from the tree rather than adjusted by the
diff: **`fontSize:` literals 290, sub-floor sites 59, Material `Colors.` uses 73** —
each exactly at its ceiling, none drifted. This change contains **zero** `fontSize:`
lines and **zero** `Colors.` lines, so the constants did not move because nothing
moved, not because nobody looked: a pass that fixed geometry and identity had no
type debt to give back, and the count is the check on that claim rather than a
decoration on it.

The pass's own limit is the interesting half. The two largest defects — a wrong
typeface on the app's most common controls, and a 2.17:1 primary action — are
invisible to all three instruments, because the instruments count **literals** and
neither defect is a literal: the theme entry had a family *missing*, and a button's
contrast is a property of two slots no counter looks at together. Which is the same
conclusion the shell pass reached from the other direction, now with the arithmetic:
counts catch drift, only measurement catches composition.

### Recorded, not fixed

- **The severity ladder on a person's profile is inverted.** **Resolved 2026-10-20,
  by re-ordering rather than re-colouring — see the sixth pass below.** Unfollow and
  Mute wear `red` outlines and red glyphs; Report — the public, WoT-weighted
  statement about somebody, the one with consequences for them rather than only for
  the viewer's feed — is neutral grey. So the reddest words on the screen are the two
  reversible ones. Red here is a *reversibility* signal wearing a *harm* color, and
  the fix is a decision about what red means in this app, not a sweep.
- **The extended FAB covers card copy, and 280dp is where that stops being
  normal.** Content passing under a floating button is how a floating button works,
  and at 390dp the pill overlaps a mid-list row that scrolls away. At 280dp the pill
  is nearly as wide as the viewport and it sits over the **first** post's body copy
  at the top of the scroll — the obscuring is at the place where reading begins. Fix
  is width-triggered collapse to the icon-only FAB, or a bottom inset on the list;
  recorded because the answer is a product decision about the label, not a pixel.
  Method note attached to it, since it cost a judgement: the Reputation row whose
  truncation this pass wanted to measure is the row the pill covers in that frame, so
  the frame is not evidence about that row. An artifact you cannot read is not a
  passing artifact.
- **The Reputation tab's excerpt clamp ends mid-word** ("Four days from soa…", "two
  or th…"). It was one line and is two now, which is the fix the row could actually
  make: a Flutter clamp cannot end at a word boundary, and cutting at one in code
  needs a character count, which lies the moment the font scale or the language
  changes. The honest limit is written at the call site rather than declared solved.
  The same excerpt renders complete on the Corrections tab, which is the evidence
  that the clamp — not the data — is what abbreviates.
- **The Settings sheet names its group and its tile the same word**, which is a
  finder hazard and a reading hazard at once, and the row/screen pair says it again
  one tap later (`Profile Details` → `Edit Profile`). Copy decision, ledgered
  alongside the title-case seam above.
- Carried from earlier passes and still open: the shell is photographed by no frame;
  **does every loading state have an exit when the node never answers**; the 9px
  white video overlays on pixels no token owns; `accent.withValues(alpha: .2)`-style
  tints that no token owns; golden pixel-diff pinning of the approved shots.

## What the sixth pass found (2026-10-20) — profile verbs and the network map

Prompted by the fifth pass's open ledger item ("the severity ladder on a person's
profile is inverted") plus the first artifact the network map ever had: one new
harness frame (`network map: the populated graph` over a canned `rendezvous.graph`
fixture). The pass also carried backend ticket 05 from `.scratch/network-map-v2/`.

### The severity ladder was an ordering defect wearing a colour's clothes

The ledger item asked which tone Report should wear relative to Unfollow and Mute.
Asked as **ordering** it dissolved: another person's profile opened Unfollow → Mute →
Report, with Send Friend Request *last*, below the posts. The verbs a reader came
for — Follow, Send Friend Request — now lead the page (the file's own standing rule:
following is the positive act, everything else is secondary to it), and Mute /
Report — consequences, not verbs — left the body entirely for an AppBar kebab sheet
that reuses the post-card `ListTile` idiom. No red was redesigned, because there is
no red ladder at the top of the page left to invert. **Rule: before re-colouring a
hierarchy, re-order it — most "X is louder than Y" defects are placement, not
paint.** Mechanical note with a doctrine edge: the sheet's confirm dialogs and
snackbars are anchored to the *page's* context, because the sheet's own context dies
on pop — a snackbar launched from a dying context never paints, silently.

### A canvas is a screen too: the map's six classes

The map was reviewed twice by use, never by pass — and it carried every defect class
the widget passes had already evicted from lists and cards:

1. The self node wore `Colors.white` on the accent fill with a raw `fontSize: 12` →
   the accent/body-bg pairing the chip pass proved (6.60:1) and a `HyfaeText` token.
2. The relay host word sat at `fontSize: 10` and, when the relay was disabled, in
   `textMuted` — the node's *identity* wearing the decoration tier below the app's
   own floor → an 11px token; "off" is state (the icon and ghosting carry it), not
   decoration, so the word stays in the content tier.
3. Empty and filtered-empty *sentences* in `textMuted` — the notification-preview
   class again: copy the reader must read is never decoration.
4. Load-error copy as red words — the snackbar rule ("the words carry the failure;
   the hue cannot carry it legibly"): red stays on the icon, the words take the text
   tier.
5. Inbox edges at amber-with-0.4-alpha: measured **2.08:1** against the canvas (the
   blend on `bg` is ~#59451F), under the 3:1 a thin meaningful stroke owes — and
   invisible to a PIL scan for amber pixels, because at 0.4 alpha nothing on screen
   is amber. Full amber measures **7.06:1** and holds at 1.2px. **Rule: a tint no
   token owns cannot carry meaning at hairline weight; a full-strength stroke can.
   Measure the blend, not the token.**
6. No legend anywhere: trust tint ramp, three edge colours, six glyphs, the ghosted
   disabled relay — all unexplained. Fixed with a legend sheet (AppBar ⓘ) whose
   swatch rows share the node/edge paint math, so the legend cannot drift from the
   canvas it describes.

(Plus the stale-header class: the file header still claimed the layout was
force-directed long after `_RadialLayoutAlgorithm` replaced it.)

### The legend rule, generalized

The compass pass wrote "a chart whose judgment the colour cannot carry alone gets a
legend." The map shows the rule is wider: **any canvas whose encodings — fills,
strokes, glyphs — are unexplained gets a legend**, whether or not a judgment rides on
it. And the legend's swatches must be built from the canvas's own constants, because
a legend that re-describes its canvas is a second source of truth that will drift.

### Open position is designed, and additive margins lie

`InteractiveViewer` without a `TransformationController` opens the ~900dp canvas
top-left-aligned, so self — the load-bearing node, the "which are we" — sat at the
edge with half the graph off-screen, and the tap-test's Alice was out of the viewport
entirely. Open now centers self once and fits the **people ring** — and only it: the
relay ring stays one pan away, because fit-everything was measured and rejected
(`InteractiveViewer` scales the text *raster*; at the relay-fit scale the 13px labels
read as ~5px). Two instrumented lessons cost real failures:

- **Subtract the margin from the viewport; do not add it to the ring.** `2·(r+m)`
  divides the margin by `(r+m)`, so the planned 96dp shrank to 59dp at 390dp and the
  angle-0 chip *still* clipped — its border measured on the last pixel column of the
  re-shot PNG. `(w − 2m) / 2r` guarantees the 96dp at any width.
- **Pan is a zoomed-in interaction.** At the fit scale the whole map is on screen, so
  a drag has no runway and clamps to nothing; the widget test that asserts panning
  zooms the controller first. A test that fails after a correct design change is
  measuring the interaction model, not a regression.

### Ticket 05: the map's nameless people were a backend gap

"Too much users without name" (first-session user report) survived the graph work
because the graph's people set — follows ∪ WoT self-vector targets — is wider than
the backfill's (self + follows). Fixed in the profile module (the ticket's option
b): an **empty** `profile.fetch` request derives self ∪ follows ∪ trust targets
inside the module, fetched through the existing missing-only leg, fired at boot and
on every follow change by a shared `fireProfileFetch` (the `fireRelayListFetch`
idiom). Until a given person's kind-0 lands, the 8-hex fallback is the honest label —
and the harness fixture keeps one nameless trust target on stage on purpose.

### What the ratchet gave back

Re-measured from the tree per the documented one-liners, never subtracted from the
constant: **`fontSize:` literals 290 → 287** (the map's three raw literals — self 12,
relay host 10, error copy 13 — moved onto `HyfaeText`), **sub-floor sites 59 → 58**,
**Material `Colors.` uses 73 → 72**. Each constant equals today's measurement
exactly, which is the whole instrument: an upper bound nobody re-measures is not a
ratchet but an allowance reporting green.

## The five non-negotiables, in this repo

1. **Token by intent.** `HyfaeTokens` / `HyfaeText`
   (`lib/shared/theme/hyfae_tokens.dart`) are the single source of truth.
   Destructive actions wear `HyfaeTokens.red` at every site they appear
   (trigger AND confirm). A blue Delete is a bug here too.
2. **One theme, one source of truth.** `HyfaeColors`
   (`app_theme.dart`) is a sanctioned alias layer that **forwards** to
   `HyfaeTokens` — it exists so untouched legacy screens need no edits, not
   so they keep being painted the old way; a token value changes their
   pixels on purpose, and that forwarding is pinned by a test (see § *The
   alias layer forwards; it does not freeze*). New surface code uses
   `HyfaeTokens` / `HyfaeText` directly. Raw `TextStyle(fontSize: ...,
   color: ...)` is legacy debt, not a style choice.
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
- **One avatar component.** `AvatarWidget(name:)` owns what a person looks like:
  the name's first character, uppercased, as a grapheme cluster; when there is no
  name, the glyph and **no text at all**. A second avatar — Material's
  `CircleAvatar` included, which is why the guard counts rather than trusts — is a
  second opinion on the same identity, and one person wearing eight faces is what
  that opinion costs.
- **A sized style declared in the theme names its font family.**
  `ThemeData(fontFamily:)` seeds `textTheme` and nothing else, so a component-theme
  style with a size and no family draws in the embedder's fallback face (~7% off).
  Call-site `TextStyle`s are exempt on measurement, not on taste: `Text` merges with
  the inherited style and keeps Inter.
- **Copy never lies about behavior** — `ui-ux-principles.md` #2. A
  "Show less" must rank, not hide; an "Active tag" count must be local
  truth ("in your network"), never a global claim.

## The ratchet (how the debt burns down)

The pre-token UI predates `HyfaeTokens`: ~330 `fontSize:` literals across
55 files when the guard landed; **290** now, measured rather than
subtracted (the constant had drifted 29 above the tree it guards before
anybody re-measured — and this section's own prose then drifted too, quoting
297 for two passes after the tree had moved to 290, which is what a number
outside the gate that checks it is worth). The guard does not demand zero on
day one — it holds a ratchet:

- `fontSize:` literals outside the token files: **must not grow**. Every
  migration PR lowers the constant in `design_doctrine_guard_test.dart`
  to the new measured count. When it hits zero, the ratchet becomes an
  assertion of zero.
- `fontSize:` literals **below the 11px floor**, same scope: **59** measured.
  The instrument above counts occurrences and is indifferent to their value, so
  `fontSize: 9` passes it as long as it is the only new one — which is how a tag
  line shipped at 10px with every count green. This one reads the number.
- Material `Colors.<name>` uses outside the token files: **73**,
  `Colors.transparent` excepted. A hex guard cannot see a class-scoped color and
  the contrast test has no token pair to measure, so a call-site hue is invisible
  to both; without its own counter it is invisible to the suite as well.

All three sit **exactly at their measured ceilings today** — 290 / 59 / 73 — and
that equality is the whole point of a ratchet: a ceiling equal to the measurement
cannot admit one more, while a ceiling a few above it is not a ratchet at all but an
allowance that reports green. Every constant declaration carries the one-line command
that re-measures it, because the number in the comment and the number the test counts
are two different measurements if nobody makes them the same one.
- Raw `Color(0x...)` outside `hyfae_tokens.dart` / `app_theme.dart`:
  **zero tolerance** (one straggler was fixed when the guard landed).
- `.withOpacity(`: zero tolerance (deprecated API; use `.withValues()`).
- The token files are exempt from all of the above **except the 11px floor**,
  which they get their own check for. They need the exemption to define
  anything at all, and that exemption is precisely where two 10px styles lived
  for a month: the file allowed to set a size was the file with no size floor.
  An exemption from a count is not an exemption from a rule, and if those two
  sentences ever get merged back into one check, the 10px comes back with them.

## Deviations ledger

Measured, recorded, deliberately not silently passed:

- `textTertiary` measures far below AA everywhere it renders — **2.36 / 2.20
  / 2.05 / 1.89 / 1.61** over `bg`, `surface`, `surfaceHigh`,
  `surfaceHighest`, `spore`, printed every run and asserted below 4.5 in the
  deviation group. It is the decoration tier — timestamps, routing metadata,
  chevrons — but anything a user must READ (an unblock button's label, a nav
  destination, a row's subtitle) must not use it. After the palette decision
  this sub-AA status is **held deliberately rather than tolerated**: it is the
  only thing that keeps "not the decoration tier" a rule instead of a taste
  note, which is why the tier was left alone while its neighbour moved.
- ~~`textSecondary` on the raised surfaces (`surfaceHigh`, `spore`) measures
  below 4.5:1~~ — **decided 2026-10-19; the tier was a page color wearing a
  tier's name.** The old `#7A8572` measured **4.96 / 4.62 / 4.30 / 3.97 /
  3.39** over the five fills, i.e. legal exactly where nothing sits on top of
  it; `HyfaeTokens.textSecondary` is `#97A091` and the same five pairs measure
  **7.09 / 6.60 / 6.15 / 5.68 / 4.84**, all six asserted ≥ 4.5 in the AA group
  with `spore` (the binding constraint) given margin instead of landing on the
  line. The test prints **both rows** every run, the old one under *what the
  OLD secondary tier cost* and the old hex as a constant in the test file,
  because the tokens file no longer contains it and a decision quoted from
  prose is a decision that drifts. What the decision did *not* buy is
  hierarchy: separation is **1.96:1** up and **3.00:1** down, printed as *tier
  separation*, and if the app ever "reads flat" that is the figure to argue
  from before anybody invents a seventh color. The old consequence — "on a
  raised fill, content copy cannot use this tier at all, so every card and
  sheet walks its text up to `textPrimary` or ships 4.30:1 body copy" — is
  gone, and with it the per-screen accrual the fourth pass named.
- ~~Translucent composites (`accentGlow` over surfaces) are not
  measurable by flat-pair math~~ — **resolved, and the ledger line was
  wrong**: a solid translucent token over an opaque surface is a
  source-over blend the rasterizer performs in sRGB, so it is exact
  arithmetic. `theme_contrast_test.dart` now does it (`_over`) and
  printed `accentGlow over surface blends to #22291d`, `textTertiary on
  that band: 1.84:1`, `textSecondary on that band: 3.87:1`. Any future "it is
  only a translucent overlay, I cannot measure it" is a refusal to write the
  blend, not a limit of the method.
  - **And one leg of that argument has since gone, which is worth recording
    more carefully than the fix itself.** The band was dropped for two reasons:
    no text tier cleared it, *and* it made three unread rows read as a selected
    list while the one read row looked switched off. The palette decision moved
    the first reason out from under the fix — the same preview line on the same
    band now measures **5.53:1**, comfortably AA, printed next to the 3.87 it
    used to be. The band stays gone, on the strength of the second reason alone.
    The lesson is not that the measurement was wrong; it is that a decision
    standing on two legs should say which one is load-bearing, because a future
    reader who finds one leg missing will reasonably assume the whole verdict
    was mistaken and put the highlight back.
- **The theme sat outside the 11px floor, because the gate that polices the
  floor skips the theme file.** `bodySmall` and `labelSmall` shipped at 10px in
  `app_theme.dart` — and `bodySmall` is the style Material renders input helper
  text and trailing captions with, so no screen ever chose it and no review
  pass ever saw a choice being made. Fixed (11px, content tier) and the guard
  now floor-checks the token files on their own. Recorded for the shape: every
  count in every gate was green throughout, because the exemption was in the
  gate, not in the code.
- **The review set is screens, so the shell is reviewed by measurement or not
  at all.** The bottom bar, the rail and the FAB row have never appeared in an
  artifact, and five destination labels wore the decoration tier (2.20:1)
  through four screenshot passes as a result. The specific defect is pinned at
  the theme now; the harness gap is open, and closing it means capturing
  `app.dart`'s `Scaffold` with the engine and router mounted. Until then, no
  amount of green on `integration_test` is evidence about the chrome.
- `HyfaeColors`' tier names are not in the order the English implies:
  `textDim` is the content tier (`textSecondary`), `textMuted` the decoration
  tier (`textTertiary`). Measured and pinned so the map's direction, and the
  ranking, cannot be "corrected" by someone reading the names.
- **A widget test can measure real text, and almost nothing here does.** The
  doctrine's "Ahem makes glyph metrics unmeasurable in `flutter test`" was true
  of the default font and written as though it were true of the environment: the
  app bundles Inter as ordinary assets, `rootBundle` serves pubspec assets to a
  widget test, and `FontLoader` loads them, so real advances are available in the
  fast suite. Measured: "Corrections" at 12px is **132.0px in Ahem, 66.29px in
  Inter** — the test font overstates this word by ~2x, so a fit conclusion drawn
  from it is wrong in an unknown direction, not merely imprecise. Pinned by
  `test/real_font_metrics_test.dart`, which also records the hazard: load under a
  probe family, because registering `Inter` gives every later test in the file
  real layout and makes a suite's geometry depend on which test ran first. What
  is owed is the use, not the discovery — label fit, truncation and chip width
  could be asserted ~450-times-a-run instead of once per desktop embed.
- **An un-answered engine request is a spinner forever, and the harness makes
  that easy to hit.** `MockHyfaeEngine` answers an op it has no fixture for with
  `ack`, which the providers read as "pending", so any screen that mounts a card
  asking for an op the test did not think of keeps a `CircularProgressIndicator`
  repeating — off-screen, silently — and turns `pumpAndSettle` into a 10-minute
  `TimeoutException` with no assertion in it. Two consequences: a test file over
  such a screen must pump a bounded number of frames (see
  `test/profile_tag_filter_test.dart`), and the product question stays open —
  **does every loading state have an exit when the node never answers**, which no
  gate here measures and no artifact has ever shown.
- **App-bar titles are capitalized two ways, and the seam is a navigation
  boundary.** Counted over `app_en.arb`'s `*Title` strings: **58 capitalized, 6
  lowercase**, and the six are exactly the destinations — `profile`, `chat`,
  `wiki`, `compose`, `notifications`, `direct message`. So the case is not random
  drift; it encodes "you are at a destination". What it also means is that the
  case changes mid-flow, at the most literal seam the profile pass photographed:
  the screen titled `profile` opens a screen titled `Edit Profile`. A rule and an
  inconsistency at once, which makes it a copy decision rather than a sweep —
  and `jj` history shows no ADR for it, so nobody should "fix" 58 strings by
  inferring one.
