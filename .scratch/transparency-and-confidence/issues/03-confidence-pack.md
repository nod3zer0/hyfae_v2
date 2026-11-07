# 03: Rating confidence — honesty line, visible causality, impact digest

Type: task
Status: resolved 2026-11-07
Blocked by: (none; the impact digest's adoption-detection rides
public label events, which exist)

Implements `.scratch/transparency-and-confidence/spec.md`
ticket 3: people are encouraged, not scared, to rate and
contribute; small contributions visibly matter.

## Frontend (the honesty and causality)

- **The honesty line** in the rating sheet (one string, EN+CS):
  what a rating is — your judgment for your feed, public on the
  network, feeding the trust your friends see. Plain wording, no
  legalese, no anonymity pretense (the (b) decision; anonymous
  ratings rejected — they would gut endorsements and the troll
  defenses).
- **The visible causality**: the post-rating confirmation surfaces
  what changed — "updated your trust in <author> under <tag>"
  (the RateResponse.UpdatedTrust map already returns exactly
  this; today the confirmation is a bare snackbar). Disagree/low-
  quality nudges unchanged.
- **First-run compass education**: the compass panel's first open
  shows the two axes' meanings, once (a persisted flag; agreement
  = did they convince you, quality = was it well made — one line
  each, dismissible).

## The impact digest (the mid-grilling principle, made concrete)

A LOCAL, private digest — notification.raise's locally-filed
shape, no public counter, nothing farmable:
- **Detectable adoptions** (all from public wire events this node
  already ingests):
  - your cw/nsfw/spam flag (or post/person/media label) now also
    carried by N people YOU trust — a periodic re-count over the
    label store filtered by your trust graph
  - your community tag (ticket 02) adopted by N trusted others
  - your wiki fix/revision endorsed (the wiki endorsement store)
- **The counting rule** (the anti-farm guard, from the spec):
  adoption counts only when the adopter is in the CONTRIBUTOR's
  own trust graph — a ring self-echoing stays inside the ring
  (its only audience anyway), genuine adoption from trusted
  peers is what surfaces.
- **Delivery cadence**: a daily-or-on-open digest (one
  notification row per contribution with movement, not one per
  event — the M1 budget lesson applies to our own digest).
- Implementation shape: a local job (the engine's existing
  background-worker pattern, rendezvous's cadence shape) that
  diffs label/endorsement counts for the user's own
  contributions against the last digest's snapshot (one small
  local table: contribution key -> last-notified count).

## Acceptance

- Rating a post: the confirmation names the tags whose trust
  changed; the honesty line is visible in the sheet.
- First compass open: the education shows once, never again.
- A friend adopting your existing cw flag: the next digest run
  raises one notification row ("your flag is now shared by 2
  people you trust"); a stranger adopting it raises nothing; a
  ring of accounts you don't trust adopting it raises nothing.

## Tests

- Dart: the honesty line renders; the confirmation names the
  updated tags; the first-run education shows once (second open:
  absent); the ... add-flow n/a here.
- Go: the digest job's counting rule (trusted-adopter counts,
  untrusted doesn't, no double-notify on unchanged counts); the
  snapshot table's upsert; notification.raise integration.

## Out of scope

- Any public counter, badge, or contribution leaderboard (the
  gamification line, standing).
- Anonymous/private rating mode (rejected in the spec).
- The similar-posts reward loop (backlog,
  `.scratch/similar-posts-ux/backlog.md`) — its moment rides the
  same causality visibility but is its own effort.

## Resolution (2026-11-07)

- The rating sheet has the EN+CS honesty line. The inline card and both
  quote/reply compasses share the first-open education; its
  `compass_education_seen` preference is written on opening, not only on
  pressing the dismiss button. A preference failure still shows the help.
- `RatingService.rate` preserves the real command result. The confirmation
  uses the backend's `updatedTrust` keys (sorted and non-empty), rather than
  inferring causality from the post card. Low-quality and disagreement
  explanations and their actions remain appended to that line.
- The local notification worker recounts on start and on a 24-hour ticker;
  `notification.refreshImpact` offers the same pass on demand. Exact
  kind/target/namespace/value groups cover current post, person and media
  labels (community tags included); wiki groups are exact revision
  endorsements. Debunks and near-miss labels are not adoptions.
- A count is distinct adopters other than self with positive belief mass in
  the local trust graph: `found && p > BaseRate * u` through
  `GetOpinion("", adopter)`. Unknown/distrusted rings do not notify. Count
  increases file one private `notification.impact.adopted` row through the
  existing local persistence path; identical counts do not. The scoped
  `impact_digest_snapshots` upsert also records decreases, without a
  notification, so later increases use the real baseline.
- No wire event, public counter, leaderboard or anonymous-rating mode was
  added. API docs and the operation manifest were regenerated, as was sqlc;
  the machine-checked architecture census records the notification worker.

### Verification

- Focused analyzer over the changed Dart files and the new test: no issues.
- `flutter test test/confidence_pack_test.dart`: **5 tests passed**. These
  cover the honesty line, backend-returned sorted tags, preserved low-quality
  and disagreement nudges, absence on a genuinely fresh second education
  open without dismissal, and the impact-digest notification row.
- Design-doctrine and token-contrast suites were also run in the focused
  verification; the full suite includes both and passed.
- `go -C backend test -tags sqlite_fts5 ./pkg/v3/...`: **entire suite
  passed**, including the two new digest integration tests and snapshot
  identity/upsert test.
- Full `flutter test`: **765 tests passed**, exit 0.
- Browser/rendered visual review was unavailable. Contrast, responsive
  behavior, overflow, target-size geometry and accessibility presentation
  were not measured in a browser; token-only tests and widget tests are not
  that review. A chronological 24-hour ticker passage was not separately
  time-tested; the on-demand operation exercises the recount itself.
