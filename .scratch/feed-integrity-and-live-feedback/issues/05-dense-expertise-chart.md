# Dense expertise chart must remain readable

Type: task

Status: implemented — the radar draws a named top slice; the expertise
cloud keeps every tag.

## Problem

When a profile carries too many expertise tags, the expertise chart
becomes unreadable and overflows.

## Required behavior

- Chart layout handles tag count without collision or clipped labels.
- Dense cases must preserve information: wrap/scroll/paginate/group, with
  every tag reachable.
- No fabricated aggregation or truncation that makes the count lie.
- Tap targets stay accessible; labels may not shrink below the app's
  text-size floor.
- The profile's expertise cloud and chart must agree on the same data.

## Acceptance

- A fixture with many tags renders clean at normal and narrow widths.
- Overflow flags are absent.
- All tags are represented or grouped by an explicit affordance.
- Screenshot review checks the dense layout, not just the small fixture.

## Comments

## Implementation

- `_TrustRadarCard` draws at most the top five spokes (`_radarMaxAxes`)
  and, only when it sliced, prints `profileRadarTopTags(shown, total)`.
- The slice is not a data cap: `_ExpertiseSection` still renders every
  expertise row — the top five large chips, the rest in the explicit
  "rest of tags" pile — and every chip keeps its tap target and 11px
  floor.
- EN/CZ copy added for the slice caption.

## Verification

- `flutter test test/profile_radar_dense_test.dart` — a seven-tag
  fixture shows the "5 of 7" caption and still renders the tail cloud
  chips.

