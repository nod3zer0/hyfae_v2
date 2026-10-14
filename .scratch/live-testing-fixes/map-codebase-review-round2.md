# Map: codebase-review round 2

## Notes

Round 3 COMPLETE (both tickets landed 2026-10-14): ticket 11 (backend
pkg/v3 core) and ticket 12 (frontend src/widgets). The round-3 review
surface now matches rounds 1-2's combined coverage — no known
unreviewed layer remains.

Round 3 launched 2026-10-13 after ticket 09 landed (both round-2
tickets complete): two reviewer agents over the areas rounds 1-2
never covered —
1. **frontend src/widgets reviewer** — lib/src/, lib/shared/widgets/,
   app shell (app.dart/main.dart), shared models/notifications/utils/
   theme/engine_provider.
2. **backend pkg/v3 core reviewer** — repository/ (sqlc store layer
   + sql/queries/), social/, wot/, labels/, embedding/, messaging/,
   module/ framework, identity/, engine/ core.
Findings land as tickets 11/12 when the reports arrive, same
per-finding hand-verification rule.

Continuation of the standing overnight ask (round 1 fully landed:
tickets 05-08, four changes on top of live-testing-fixes 01-04).
Round 2's two reviewer agents, launched 2026-10-13 after ticket 08
landed:

1. **fix-regression reviewer** — reviews the round-1 fix changes
   themselves (pnytnzwx, svpylunr, ppqlkwls, tsvyqtpp): does each fix
   do what its description claims, did it introduce a new bug, does
   its test actually pin the behavior.
2. **frontend module/UI reviewer** — the screens and widgets under
   frontend/lib/modules/ (no prior round covered them; the
   shared-plumbing round stopped at providers/models). Wire-key
   drift, dead UI, widget lifecycle, user-visible wrongness.

Findings verified by hand before any fix lands, per the standing rule.

## Tickets

- 12-codebase-review-frontend-shell — FIXED AND LANDED (see
  issues/12-codebase-review-frontend-shell.md): the round-3 frontend
  src/widgets reviewer's 9 findings all processed, 9 fixed, 0
  refuted — the wotScore scale mismatch (three wire legs: GetScore's
  [0,1] into ContextEntry/DagNode and trending's unbounded
  SUM(quality), all rendered against 0-5 star-scale thresholds, so
  trusted authors' badges rendered red and trending showed '7.0 / 5';
  normalized at the parse boundary, the post serializers' own
  avgQuality*5 convention), NotificationCenterState.copyWith's
  uncleared error (null-sentinel), SwarmNotifier.start() swallowing
  backend-reported failures (sendCommand like its siblings),
  _submitNote's missing error catch (the _attachArticle rule),
  bootstrap's stderr.writeln on web (debugPrint), FeedVideoPlayer's
  missing didUpdateWidget on url change (the _PlaneResolvedMedia
  rule), TagAggregates' load-vs-mutation race (the blocked_tags
  generation rule), four dead shared widgets deleted with their 5
  orphaned arb keys, and the compass grid's hardcoded English
  painter labels (CompassAxisLabels injection, per-role
  positioning). NOTE: the reviewer agent completed but its handback
  delivery was lost — the report was recovered from its transcript
  (subagents/agent-a6e20fd54a80c7c19.jsonl, the SubagentHandback
  tool_use input).
- 11-codebase-review-backend-core — FIXED AND LANDED (see
  issues/11-codebase-review-backend-core.md): the round-3 backend
  pkg/v3 core reviewer's 7 findings all processed — the metaspace
  panic on truncated trailing UTF-8 (reproduced, length-guarded, the
  honest degrade; attacker-reachable through suggest-tags and the
  backfill loop, neither of which recovers panics), the
  SearchNodeEventIDs duplicate-id tie (by-construction correlated
  subquery, the wiki queries' own rule), SearchWikiRevisions' same
  GROUP BY + bare-columns shape (same fix), the leaked pool on
  ensureLabelMultiplicityKey's error path, the endorsement replay
  guard's same-second hole (tie-break on event ids, the reviewer's
  match-the-store premise corrected: the ratings upsert is
  unconditional, the module guard is the ONLY replay protection),
  SaveOrigins wrapped in withTx, and the embeddings limit*32
  under-fill documented at the constant (keyset cursor recorded as
  a decision). Six suspicions refuted with evidence, recorded in the
  ticket. One rotating-load flake (rendezvous watermark) on the
  first serial run, green on re-run — round 1's known flake class.
- 10-codebase-review-frontend-modules — FIXED AND LANDED (see
  issues/10-codebase-review-frontend-modules.md): 7 items (the wiki
  provider mounted-guard class across seven controllers, createPost's
  invisible failure, the tag-repair lying reason field, the dead
  wiki block-rating slider now wired to wiki.endorse, the
  follow-modal controller leak, two substring guards). Not-fixed
  recorded: the dropped CompassRatingSheet result on the tap path
  (needs a revision-rating decision), reason-on-the-wire for
  disputes. The TagDispute suspicion refuted.
- 09-codebase-review-fix-regressions — FIXED AND LANDED (see
  issues/09-codebase-review-fix-regressions.md): all 7 findings of
  the fix-regression reviewer processed, 7 fixed, 0 refuted — the
  refused-send throw leaking its predicate listener (moved inside
  the try/finally, now covering an engine.send throw too), the
  StateError-vs-Exception escape from every on Exception catch site
  (both runtime throws are Exception now; the FFI init StateErrors
  stay as startup invariants), the full-buffer Go test racing the
  live eventLoop (startEventLoop is now a swappable package var),
  Healer.Stop's N×10s stall potential (done-aware heal pass, one
  in-flight probe bound, pinned deterministically), the
  composing-slice FAB accent ignoring an active language filter,
  the bridge's unbounded pre-sink buffer + stale sink on shutdown
  (capped at 500, cleared), and checkSelfLabel's stale comment that
  hid a fail-open on a store outage (now propagates, fail-closed).
