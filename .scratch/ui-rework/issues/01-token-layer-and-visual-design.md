# 01: Token layer and visual design language

Type: task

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
