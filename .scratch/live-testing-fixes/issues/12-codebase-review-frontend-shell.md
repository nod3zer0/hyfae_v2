# Ticket 12: codebase-review round 3, the frontend shell/widgets batch

Round 3's second reviewer covered the app shell, core/contracts/ffi,
shared widgets, and shared providers (the layers rounds 1-2 never
reached: `lib/src/`, `lib/shared/widgets/`, app shell files, shared
providers). The agent completed but its handback delivery was lost; the
report was recovered from its transcript
(`~/.claude/projects/<proj>/<session>/subagents/agent-a6e20fd54a80c7c19.jsonl`,
the SubagentHandback tool_use input at line 1021). 9 fixed-candidate
findings; every one re-verified by hand against the code before fixing.
All 9 CONFIRMED and FIXED, 0 refuted.

## Finding 1 (BUG): wotScore scale mismatch — backend sends [0,1] / unbounded sums, every renderer assumes 0-5

Three wire legs feed raw values into 0-5 star-scale renderers:

- **post.getContext** (`post.go:898`): `GetScore("", attacher)` — the wot
  engine's documented `[0,1]` output — into `ContextEntry.WotScore`. The
  frontend's WikiBlock fed it to WotBadge / the paragraph-block slider
  (`clamp(1.0, 5.0)`), so a 0.8-trust attacher's badge rendered red "0.8"
  and the rating slider pre-filled at the 1-star floor.
- **wiki.dag** (`wiki.go:1077`): same `GetScore` [0,1] into
  `DagNode.WotScore`, rendered by `colorForWotScore` (thresholds >=4/>=3
  on a "0-5 scale" comment) — every node red unless a score happened to
  clear 3.0, which a [0,1] value never does.
- **wiki.trending** (`wiki.sql ListWikiArticleTrending`): a third scale
  entirely — `SUM(quality)` (each rating 0..1, unbounded sum) — rendered
  as `'${score} / 5'` with `value: score / 5`, so an active author
  showed "7.0 / 5" with an overfull progress bar.

The codebase's own convention is `post_serializer.dart`'s
`avgQuality * 5.0` (and `post_editions_provider.dart`): the shared layer
already normalizes [0,1] quality to 0-5 before rendering; the wiki paths
skipped it.

**Fix**: `wotScoreFromWire` in `wiki_block.dart` (both wiki consumers
already import the file) normalizes at the parse boundary — a value <=1
stretches to 0-5 (the GetScore legs), anything larger clamps to 5 (the
trending sum; it never legitimately sits in (1,2)); null passes through
as the caller's "unrated". Applied in `WikiArticleSummary.fromWire`,
`WikiDagNode.fromWire`, and `post_wiki_context_provider`. Tests updated
to backend-shaped fixtures: DAG/context rows carry 0.5/0.8 (GetScore
shape) asserting 2.5/4.0 stars; trending carries a 3.5 sum (stays) and
a 7.0 sum (clamps to 5.0). wiki.search's null-score test unchanged.

Note recorded, not fixed: the trending "/ 5" label reads a clamped sum
— honest as a bounded display, but "activity score out of 5" is a
display decision for the user (the raw sum is a ranking signal, not a
star rating).

## Finding 2 (BUG): NotificationCenterState.copyWith could never clear `error`

`error ?? this.error` sentinel: the refresh success path passed
`error: null`, which `??` turned into "keep the stale error". A
transient failure's string stayed in state forever (visually masked by
the screen's `error != null && items.isEmpty` gate, but a lie to any
future consumer of `state.error`).

**Fix**: the standard Dart null-sentinel (`Object? error = _unset`,
`identical` check). Pinned by
`a successful refresh clears the error a failed one left`
(notification_provider_test.dart).

## Finding 3 (BUG): SwarmNotifier.start() swallowed backend-reported failure

`start()` used `sendRequest` and discarded the returned event, while
`stop()`/`setConfig()` used `sendCommand` (which throws on an error
event). A failed swarm start (port already bound, yggdrasil init
failing) never reached the settings screen's catch — the toggle
silently did nothing.

**Fix**: `sendCommand` like its siblings; `sendCommand` gained an
optional `timeout` parameter so start keeps its 10s window (the 4s
default is too short for port bind + yggdrasil init).

## Finding 4 (BUG): AddContextSheet._submitNote had no error catch

Only try/finally — a sendCommand exception escaped as an unhandled
async error with zero user feedback, while the same file's
`_attachArticle` catches and shows a snackbar.

**Fix**: `on Exception catch` mirroring `_attachArticle`, new
`contextNoteFailed` string (EN+CS).

## Finding 5 (HAZARD): bootstrap.dart's stderr.writeln on a web-compiled file

The mock-engine fallback catch called `stderr.writeln` from dart:io —
on web that throws `UnsupportedError`, escaping the catch and
white-screening the app in exactly the load-failure case the fallback
exists to handle.

**Fix**: `debugPrint` (the main.dart convention).

## Finding 6 (HAZARD): FeedVideoPlayer had no didUpdateWidget for url changes

The feed's list builds without keys; a recycled State can be handed a
different post's video, keeping the old video playing under the new
card. The file's own sibling `_PlaneResolvedMedia` implements exactly
this rule for images.

**Fix**: `didUpdateWidget` comparing `oldWidget.url`, reopening the
player and resetting position/duration/error state (the
`_PlaneResolvedMedia` rule).

## Finding 7 (HAZARD): TagAggregatesController._load raced its own mutations

`_load`'s state= after the SharedPreferences await could land after a
create/update/delete, silently reverting the in-memory list to storage
and dropping the just-persisted row (it survived on disk only until the
next reload). The sibling providers (blocked_tags, comment_thread)
carry the generation counter.

**Fix**: `_loadGeneration` bumped by `_load` and every mutation, the
blocked_tags rule verbatim.

## Finding 8 (STYLE): four shared widgets with zero importers

`author_header_card.dart`, `card_container.dart`, `error_handler.dart`,
`async_state_builder.dart` — verified by grep: no import of any of the
four anywhere in lib/ or test/ (only references were l10n doc
comments). error_handler additionally pinned 5 arb keys
(errorMessageWithCause, errorClipboardPayload, errorCopiedToClipboard,
errorCopyButton) used nowhere else; async_state_builder pinned
genericError.

**Fix**: all four files deleted; the 5 orphaned arb entries removed from
EN and CS (1385->1377 / 704->700 keys, both re-validated as JSON).

## Finding 9 (STYLE): hardcoded English in CustomPainter labels and default button labels

- `compass_grid.dart` drew 'High quality'/'Low quality'/'Disagree'/
  'Agree' via TextPainter — invisible to the literal-guard test (it
  greps `Text()` literals) and English in every locale.
- `compass_toggle_button.dart`'s default labels ('Rated'/'Rate this
  post') were what the quote-dialog call site rendered (it passed no
  labels).

**Fix**: `CompassAxisLabels` (constructor-injected, hardcoded values
as the fallback for callers that pass none); `_drawLabel` positioned
per-role (`_LabelRole` enum) instead of identity-comparing label text —
the old shape would have mispositioned localized labels. All five
CompassGrid call sites (rating sheet, content_rating_mixin, compose,
post screen, post card) pass l10n strings; the mixin's
CompassToggleButton passes the new localized labels. 6 new strings
(compassAxis*, compassToggle*, EN+CS). The post screen's iconOnly
toggle needs no labels.

## Not re-counted (parked in ticket 10, unchanged)

- context_list_widget's dropped CompassRatingSheet result (the
  tap-path one; wiring needs a decision — two-axis post rating cannot
  target a revision id).
- Dispute reason-on-the-wire (design decision).

## Reviewer's verified-correct list (so nobody redoes it)

EngineHelper's prior fixes intact; wasm bridge's startup-race fix in
place; wantlist query id formats match the backend; swarm wire keys
match; backfill/post_labels dual-spelling reads match their emitters;
PostSerializer normalization; notification/relay/rendezvous/retention/
post/rating/topic/identity/media/comment/moderation/wiki/community wire
keys all cross-checked; npub bech32 codec; provider lifecycle guards
present; no other wire-key drift found.

## Suites

Frontend only (no backend file touched): `flutter test` 333 green
(332 + 1 new notification test); `flutter analyze` 8 infos (below the
9-info baseline — the deleted widgets carried one); both arb files
JSON-validated; gen-l10n clean.
