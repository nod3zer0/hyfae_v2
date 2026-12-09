# Map: ui-crash-fixes

## Notes

Three runtime issues reported by the user while testing the app live
on 2026-09-28, against the trust-surfacing and implicit-endorsement
stack: an unhandled async crash from disposed Riverpod refs, follow
operations timing out, and discovery strangers showing empty
profiles.

## Tickets

- [01-disposed-ref-follow-timeout-discovery-profile](issues/01-disposed-ref-follow-timeout-discovery-profile.md)
  — done 2026-09-28: ref.mounted + generation guards on every feed
  controller, follow publish moved off the request path (with the
  created_at and self-echo ingest fixes it forced), and the
  author-scoped reads including discovery rows so a Discovery
  author's profile shows their sampled posts.

- [02-flutter-3443-overlayportal-layout-crash](issues/02-flutter-3443-overlayportal-layout-crash.md)
  — done 2026-12-09: "screen failed to draw" root-caused to upstream
  flutter/flutter#188500 (OverlayPortal reactivation during
  LayoutBuilder layout); fix ships first in 3.46.0-0.1.pre, no 3.44.x
  has it. Local SDK 3.44.3 → 3.47.9 and the four wasm-pages.yml
  flutter-version pins bumped to match.
