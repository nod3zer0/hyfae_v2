# 01: Token layer and visual design language

Type: task
Status: resolved

Foundation ticket one of two. The current theme is a flat `HyfaeColors`
(dark-only, extracted from the HTML mockup) with no typography or spacing
scale at all — the token layer is greenfield. Per the map's decisions, the
Penpot library is UX inspiration only; **visual design is authored here by
Claude**, delegated explicitly by the user.

## Scope

- Extend `frontend/lib/shared/theme/app_theme.dart` into a real token
  layer: color roles (surface/background/outline/content tiers on top of
  the existing palette), a typography scale, spacing and radius scale, and
  component-level tokens where the sketched surfaces need them.
- Dark mode remains the only mode (no light theme).
- Design for mobile single-column first (design of record); desktop
  adaptation is fog, out of scope here.
- The visual language must serve all ten sketched surfaces — sanity-check
  the token set against the sketch inventory (post card feed, article
  detail/prose, fork graph, feed filter, moderation sheet, label/context
  attach, tag rail, profile, menu sheet) before resolving.
- Do not restyle the two-axis compass (`ContentRatingMixin` +
  `CompassGrid`) beyond what the shared tokens force — it is out of scope
  and the user is happy with it as-is.

## Done when

`HyfaeColors` callers migrate to the token layer (or the old names become
thin aliases), and a downstream surface ticket can build purely against
tokens without inventing local styles.

## Answer

Resolved 2026-09-25. Calibration answers (user): alias-only migration
(untouched screens keep rendering via `HyfaeColors` aliases), single
bundled family Inter (RSMS v4.1 static weights, 5 files ~2.5MB under
`frontend/assets/fonts/`), evolve the existing moss-green-on-near-black
palette rather than rethink it.

Delivered:

- `frontend/lib/shared/theme/hyfae_tokens.dart` — `HyfaeTokens` (surface
  tier bg/surface/surfaceHigh/surfaceHighest, outline tier, text tier
  textPrimary/Secondary/Tertiary, accent trio, semantic amber/red with
  dim background variants, spacing scale space1–6 on a 4pt base, radius
  scale sm/md/lg) and `HyfaeText` (display/title/heading/body/bodySmall/
  caption/label, role-named, all Inter).
- `HyfaeColors` in app_theme.dart is now a pure alias layer over the
  tokens (old names → token constants); all 56 consuming files
  untouched and analyzer-clean.
- `ThemeData` carries `fontFamily: 'Inter'`, so every existing themed
  TextStyle inherits the family; theme sizes/weights deliberately
  unchanged (alias-only decision). Pubspec declares the 5 font files.
- New surface tickets (03–11) build against `HyfaeTokens`/`HyfaeText`
  only; `HyfaeColors` is the frozen compat layer.

Verification: `flutter analyze` — 11 issues, all pre-existing, none in
new/modified files; `flutter pub get` clean.
