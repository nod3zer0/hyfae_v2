# 11 — Network view screen: relays, coverage, and the forwarding layer

Status: resolved (2026-11-24)
Type: task

## Settled (owner, 2026-11-24)

- **Placement**: dedicated screen, new menu destination — "how am I connected" is its own mental object.
- **Representation**: painted coverage map (relay nodes, author/tag/subject nodes, edges = who serves what) with detail lists below; the `RadarChart`/`CompassGrid` precedent proves painted widgets are doctrine-compatible.
- **Scope v1**: all layers — relays held (with health), followed-author outbox coverage, tag→relay evidence, notice-covered subjects with claimants (the forwarding layer).

## Facts (scout, 2026-11-24)

- **Existing reads**: `rendezvous.graph` (people+follow edges+relays, names joined from nodeRepo), `relay.map` (relays with health/NIP-11/verdicts, tags with observed/adopted sources, connected set), `net.state` (CoordSnapshot: per-relay readouts incl. subscriptions/latency/congestion, want ledger), `rendezvous.coverage.get` (per-relay follow coverage counts). All exported except `net.*` (deliberate sibling exemption).
- **Gap**: the forwarding layer (`NetworkView.NoticeCoverage/NoticeClaimants`, in-memory only) has **no op**. `rendezvousGraph` constant exists and `networkGraphProvider` calls `graph`, but `graph` is missing from `moduleOps`' rendezvous list (conformance quirk to fix or note).
- **Frontend patterns**: providers in `lib/shared/providers/` via `EngineHelper.sendQuery`; `FutureProvider` + self-poll Timer (netState 45s); `NetworkGraphController` exists with `parseForTest`. Painted-widget token sourcing: `HyfaeColors`/`HyfaeTokens`/`HyfaeText` only, labels as `TextPainter` with `HyfaeText.*`, canvas size derived from label metrics, localized strings passed in (painter can't l10n). Doctrine guards: ratchets on Material palette/fontSize literals, `withValues` not `withOpacity`, WCAG over real tokens, screenshot artifacts reviewed (320/280 included), `backend_contract_conformance_test` for new op pairs, apidocgen regen for new ops.

## Design

- **Backend**: new registry op `rendezvous.noticeCoverage` projecting the viewer's computed covered set: per subject `{subjectType, subjectId, claimants[]{pubkey, name?, relayIds, presenceAgeSec}}` — a read-only projection of `NoticeClaimants` + relay lists + presence age, names joined from nodeRepo when available. Regen API.md + BACKEND_API.{md,json}; add to `moduleOps`; conformance green.
- **Frontend**: `Network` screen — painted map on top (relay hubs as anchored nodes; author/tag/subject nodes; edges: author→relay outbox coverage, claimant→subject forwarding edges; presence/trust state as the node treatment), detail lists below (relays with health; per-author coverage rows from graph/coverage; covered subjects with claimant names; tag→relay from relay.map). Provider for the new op. l10n en+cs; doctrine guard + contrast + screenshot harness incl. 320/280.
- **Honesty rules** (`ui-ux-principles`): local-truth scoping ("this node knows"), presence freshness labeled as age, never a global completeness claim; status never color-alone.

## Acceptance

- The screen shows: relays held with health; per-followed-author coverage; covered subjects with the claimants covering them (names, not hex) and their relays; tag→relay evidence.
- Painted map + lists pass doctrine guard/contrast; screenshots reviewed incl. narrow viewport; l10n complete; backend op exported + conformance green.

## Comments

## Answer (2026-11-24)

**Landed.** New `Network` destination ("network coverage" in the menu sheet, lowercase per the menu's convention) with the painted coverage map on top and four evidence sections below.

**Files / symbols**

- `lib/src/core/contracts/backend_endpoints.dart` — new constant `rendezvousNoticeCoverage = 'noticeCoverage'`; `moduleOps[rendezvousModule]` now lists `rendezvousGraph` (the missing entry fixed) and `rendezvousNoticeCoverage`.
- `lib/shared/providers/notice_coverage_provider.dart` — `NoticeClaimant` / `NoticeCoverageEntry` / `NoticeCoverage` models + `NoticeCoverage.parse`, provider `noticeCoverageProvider`. **Poll choice, justified**: FutureProvider + 30s self-invalidation Timer on the `netStateProvider` shape, `retry: (_, _) => null`. The readout carries presence AGES; refresh-on-visit alone would freeze "2m ago" while the reader watches, which is a lie by omission, and the op is a cheap in-memory projection. `NetStateSnapshot.parseForTest` extracted in `net_state_provider.dart` (the `networkGraphProvider.parseForTest` idiom) so the joined-map test pins the wire parse without an engine or a poll timer.
- `lib/modules/network/coverage_map.dart` — `CoverageMapModel` (relays/people/subjects + outbox and forwarding edge index pairs), `CoverageMapPainter` (labels via `TextPainter` + `HyfaeText.*`, canvas size derived from label metrics; three-part layout: relay band on top as anchored hubs, people below-left, subjects below-right, forwarding edges through the hub-free middle channel), `CoverageMapPaint`/`CoverageMapGlyphs` — the legend sheet builds its swatches from these constants so it cannot drift from the canvas.
- `lib/modules/network/network_view_screen.dart` — `NetworkViewScreen`: scope sentence, map card (combines `rendezvous.graph` + `net.state` + `rendezvous.noticeCoverage` via `_combineMapInputs`), then Relays held (net.state + graph selfRelays + coverage.get counts, diagnostics-row idiom and status vocabulary), Followed authors (NIP-65 advertisements worded as "advertises", never "publishes"), Covered subjects (claimant NAMES via shortPubkey fallback, presence age through `RelativeTimestamp`, relay targets), Tag evidence (observed / adopted-via from `relay.map`). Legend sheet in the AppBar. Red stays on icons only; empty states are real sentences.
- `lib/shared/widgets/menu_sheet.dart` — new tile after "network map", route name `network-coverage`.
- `lib/l10n/app_en.arb` + `app_cs.arb` — 38 new keys (`menuNetworkCoverage`, `networkCoverage*`), full parity, gen-l10n regenerated, `untranslated.json` empty.

**Honesty rules applied**: local-truth scoping in the scope sentence and every section intro ("what this node holds/counts just now"); presence is an AGE, never "online" — and no presence label is fabricated for followed authors without presence evidence; relay health without a live verdict renders "known, not connected" rather than an invented state; per-author rows say "advertises" because the graph read reports the relay-list advertisement (kind is the per-relay union), while outbox coverage numbers come from `coverage.get`'s backend computation; claimant relay identities render as hosts when they spell URLs, else as shortened keys — the UI never claims a URL join it cannot make.

**Doctrine gates**: guard green (zero new `fontSize:` literals, zero `Colors.` uses, no raw hex, no emoji, no withOpacity); contrast green (all canvas pairs are already-asserted token pairs — textPrimary/textSecondary/accent/amber over bg/surfaceHigh/surfaceHighest; strokes are full-strength tokens per the map pass's tint rule). Map legend follows the generalized legend rule; canvas carries a `Semantics` label.

**Verification**: `flutter analyze` clean; `notice_coverage_provider_test` (6) + `network_view_screen_test` (4: populated / day-zero / failure-on-text-tier / joined-model joins incl. dedupe + claimant person node with presence age) green; `backend_contract_conformance_test` green (both new pairs against the manifest); `design_doctrine_guard_test` + `theme_contrast_test` green; menu/diagnostics/network-map suites green (the netState refactor touches their path). Desktop-embed harness: four new frames `network_coverage`, `network_coverage_subjects` (below-fold rows, scrolled), `network_coverage_empty`, `network_coverage_cs`, `network_coverage_280` — all captured with assertions on visible copy before capture. **Judgment pass done on every PNG**: first pass found a real defect — at 280dp the ~50px subject nodes overlapped inside the flat 40px row slots (the square-canvas defect class again); fixed by deriving the row slot from the node's own ink (`coverage_map.dart` `_layout`), re-shot and verified the overlap gone. Second review noted claimant-row cramping; row padding lifted to `space1`. Known embed-suite environment flakiness (09-ui) unchanged.

**Not done / notes**: the Go companion's "unused ops" report loses `graph` and `noticeCoverage` from its list (both now wired). Backend untouched. The claimant-relay-identity vs relay-URL join remains backend-shaped (identity keys render shortened, honestly labeled as identities, not URLs).

**Pre-existing failure observed, not this ticket's**: full widget suite (928 tests) shows exactly one failure, `tag_feed_rank_wire_test.dart` "a neutral filter sends no rank block" — `feed_filter_provider.dart`'s `toRankParams` now deliberately returns the explicit backend-default rank block for the neutral dial (its own comment names the bug that change fixed: "Rank by trust disabled in most feeds most of the time"), while the test still asserts the old omit-the-block contract. Two files disagree; neither is touched by this ticket. Whoever owns the feed-tailoring slice should update the stale test (or re-decide the contract).
