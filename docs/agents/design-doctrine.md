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
  missing it.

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
55 files. The guard does not demand zero on day one — it holds a ratchet:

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
  measures below 4.5:1 — borderline for small body text. Pending a
  palette decision.
- Translucent composites (`accentGlow` over surfaces) are not measurable
  by flat-pair math; they need golden/manual review.
