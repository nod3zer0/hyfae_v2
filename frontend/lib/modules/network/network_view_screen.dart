import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/l10n/locale_provider.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/providers/coverage_provider.dart';
import '../../shared/providers/net_state_provider.dart';
import '../../shared/providers/notice_coverage_provider.dart';
import '../../shared/providers/relay_map_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/relative_timestamp.dart';
import '../profile/network_graph_provider.dart';
import 'coverage_map.dart';
import 'relay_detail_screen.dart';

/// The Network view (network-view ticket 11): relays, coverage, and the
/// forwarding layer, as THIS node holds them. A dedicated destination
/// because "how am I connected" is its own mental object; the map up top
/// is the painted picture, the lists below are the evidence the picture
/// summarizes.
///
/// Honesty rules this screen renders by (ui-ux-principles):
/// * local-truth scoping — every section says "what this node holds /
///   knows", never a network-wide claim;
/// * presence is an AGE ("2m ago" through the shared RelativeTimestamp
///   seam), never an "online" boolean;
/// * empty is a real state — day-zero coverage says "no forwarder
///   coverage yet", it does not render zeros that read as activity;
/// * status never rides on color alone: the map pairs every hub state
///   with a glyph and a legend sheet, lists pair icons with words.
String networkCoverageErrorCopy(AppLocalizations l10n, Object error) =>
    error is TimeoutException
    ? l10n.networkCoverageLoadTimedOut
    : l10n.networkCoverageLoadFailed('$error');

class NetworkViewScreen extends ConsumerWidget {
  const NetworkViewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<NetworkGraph> graphAsync = ref.watch(networkGraphProvider);
    final AsyncValue<NetStateSnapshot> netStateAsync = ref.watch(
      netStateProvider,
    );
    final AsyncValue<NoticeCoverage> noticeAsync = ref.watch(
      noticeCoverageProvider,
    );
    final AsyncValue<CoverageData> coverageAsync = ref.watch(coverageProvider);
    final AsyncValue<RelayMapModel> relayMapAsync = ref.watch(relayMapProvider);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.networkCoverageTitle),
        actions: <Widget>[
          // The legend rule: any canvas whose encodings are unexplained
          // gets a legend, and its swatches must be built from the
          // canvas's own paint constants.
          IconButton(
            tooltip: l10n.networkCoverageLegendTooltip,
            icon: const Icon(Icons.info_outline, color: HyfaeColors.textDim),
            onPressed: () => showModalBottomSheet<void>(
              context: context,
              builder: (_) => const _NetworkCoverageLegendSheet(),
            ),
          ),
        ],
      ),
      body: RefreshIndicator(
        color: HyfaeColors.accent,
        onRefresh: () async {
          // Five reads, five invalidations: the next build re-asks each
          // one. netStateProvider restarts its own poll on invalidate.
          ref.invalidate(networkGraphProvider);
          ref.invalidate(netStateProvider);
          ref.invalidate(noticeCoverageProvider);
          ref.invalidate(relayMapProvider);
          ref.invalidate(coverageProvider);
        },
        child: ListView(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            Text(
              l10n.networkCoverageScope,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            _MapCard(
              graphAsync: graphAsync,
              netStateAsync: netStateAsync,
              noticeAsync: noticeAsync,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            _RelaysSection(
              netStateAsync: netStateAsync,
              coverageAsync: coverageAsync,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            _AuthorsSection(graphAsync: graphAsync),
            const SizedBox(height: HyfaeTokens.space3),
            _SubjectsSection(noticeAsync: noticeAsync),
            const SizedBox(height: HyfaeTokens.space3),
            _TagsSection(relayMapAsync: relayMapAsync),
            const SizedBox(height: HyfaeTokens.space2),
          ],
        ),
      ),
    );
  }
}

// ── the map card ─────────────────────────────────────────────────────

/// The three reads the painted map composes. Kept as a value class so the
/// combine below stays honest about which provider blocked rendering.
class _MapInput {
  const _MapInput(this.graph, this.netState, this.notice);

  final NetworkGraph graph;
  final NetStateSnapshot netState;
  final NoticeCoverage notice;
}

/// The last set of inputs that produced a painted map, held by the map
/// card so a poll tick's error cannot blank the canvas the reader is
/// looking at.
///
/// The card's three providers do not fail in step: `netState` and
/// `noticeCoverage` poll on their own cadences (45s / 30s), and on a
/// session whose relays refuse (a 403 wall, a dead seed) either one can
/// land an error while the reader stares at a fully painted map. The
/// old first-error rule then swapped the WHOLE card to the error row
/// every few seconds — the "network chart goes missing after a few
/// seconds" report. A map the reader already saw does not lose its
/// pixels because one poll answer failed: the last good inputs keep
/// rendering until a provider replaces them with a fresh success (or
/// until no good input ever existed, which is what the error branch is
/// honestly for). Held in the card's STATE, not a module field: the
/// cache lives and dies with the screen — a reopened card refetches
/// honestly, and no screen-to-screen state leaks (the shape a module
/// field produced in the view's own test suite).
AsyncValue<_MapInput> _combineMapInputs(
  AsyncValue<NetworkGraph> graph,
  AsyncValue<NetStateSnapshot> netState,
  AsyncValue<NoticeCoverage> notice,
  _MapInput? held,
) {
  for (final AsyncValue<Object?> v in <AsyncValue<Object?>>[
    graph,
    netState,
    notice,
  ]) {
    if (v.isLoading && !v.hasValue)
      return const AsyncValue<_MapInput>.loading();
  }
  // A successful input replaces its slot in the held set BEFORE the
  // error scan: a fresh poll answer outranks a held one even when its
  // neighbor just failed. A full set only exists once ALL three have
  // answered successfully at least once — a partial held set renders
  // nothing, because the painter needs every input.
  final NetworkGraph? graphValue = graph.hasValue
      ? graph.requireValue
      : held?.graph;
  final NetStateSnapshot? netStateValue = netState.hasValue
      ? netState.requireValue
      : held?.netState;
  final NoticeCoverage? noticeValue = notice.hasValue
      ? notice.requireValue
      : held?.notice;
  if (graphValue != null && netStateValue != null && noticeValue != null) {
    return AsyncValue<_MapInput>.data(
      _MapInput(graphValue, netStateValue, noticeValue),
    );
  }
  // Nothing ever painted: surface the first real error.
  for (final AsyncValue<Object?> v in <AsyncValue<Object?>>[
    graph,
    netState,
    notice,
  ]) {
    if (!v.hasValue && v.hasError) {
      return AsyncValue<_MapInput>.error(v.error!, v.stackTrace!);
    }
  }
  return const AsyncValue<_MapInput>.loading();
}

class _MapCard extends ConsumerStatefulWidget {
  const _MapCard({
    required this.graphAsync,
    required this.netStateAsync,
    required this.noticeAsync,
  });

  final AsyncValue<NetworkGraph> graphAsync;
  final AsyncValue<NetStateSnapshot> netStateAsync;
  final AsyncValue<NoticeCoverage> noticeAsync;

  @override
  ConsumerState<_MapCard> createState() => _MapCardState();
}

class _MapCardState extends ConsumerState<_MapCard> {
  /// The last full input set the map painted (see the combiner's doc):
  /// the hold a failed poll tick renders instead of an error row.
  _MapInput? _held;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.networkCoverageMapCaption,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          _combineMapInputs(
            widget.graphAsync,
            widget.netStateAsync,
            widget.noticeAsync,
            _held,
          ).when(
            loading: () => const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            ),
            error: (Object error, StackTrace stackTrace) => _LoadErrorRow(
              message: networkCoverageErrorCopy(l10n, error),
              onRetry: () {
                ref.invalidate(networkGraphProvider);
                ref.invalidate(netStateProvider);
                ref.invalidate(noticeCoverageProvider);
              },
            ),
            data: (_MapInput input) {
              // Remember the set being painted: the next failed poll
              // tick renders THIS instead of tearing the canvas down.
              _held = input;
              final String languageCode = ref
                  .watch(effectiveLocaleProvider)
                  .languageCode;
              final CoverageMapModel model = buildCoverageMapModel(
                graph: input.graph,
                netState: input.netState,
                notice: input.notice,
                l10n: l10n,
                languageCode: languageCode,
              ).bounded();
              if (model.isEmpty) {
                // Empty is a real state: day-zero has no hubs and no
                // people, and a blank canvas would read as a broken one.
                return Text(
                  l10n.networkCoverageMapEmpty,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.textPrimary,
                  ),
                );
              }
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  if (model.omittedNodeCount > 0)
                    Padding(
                      padding: const EdgeInsets.only(
                        bottom: HyfaeTokens.space2,
                      ),
                      child: Text(
                        l10n.networkCoverageMapLimited(model.omittedNodeCount),
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.textSecondary,
                        ),
                      ),
                    ),
                  LayoutBuilder(
                    builder:
                        (BuildContext context, BoxConstraints constraints) {
                          final CoverageMapPainter painter = CoverageMapPainter(
                            model: model,
                            width: constraints.maxWidth,
                          );
                          // The painted hubs are the click targets the rows
                          // below are: a tap on a relay opens the same
                          // RelayDetailScreen (the clickability report). The
                          // hit test is the painter's own layout, so a tap
                          // cannot land on a rect nothing painted.
                          return GestureDetector(
                            behavior: HitTestBehavior.opaque,
                            onTapUp: (TapUpDetails details) {
                              final int? index = painter.hitRelay(
                                details.localPosition,
                              );
                              if (index == null) return;
                              Navigator.of(context).push(
                                MaterialPageRoute<void>(
                                  builder: (_) => RelayDetailScreen(
                                    relayId: model.relays[index].url,
                                  ),
                                ),
                              );
                            },
                            child: Semantics(
                              label: l10n.networkCoverageMapSemantics,
                              child: CustomPaint(
                                key: const Key('network-coverage-map'),
                                size: painter.canvasSize,
                                painter: painter,
                              ),
                            ),
                          );
                        },
                  ),
                ],
              );
            },
          ),
        ],
      ),
    );
  }
}

/// Joins the three reads into the painted map's model. Localized labels
/// are finished strings before they reach the painter (a painter has no
/// `BuildContext`, so it cannot localize).
CoverageMapModel buildCoverageMapModel({
  required NetworkGraph graph,
  required NetStateSnapshot netState,
  required NoticeCoverage notice,
  required AppLocalizations l10n,
  required String languageCode,
}) {
  // Relays: what the node holds first (net.state is polled live, so it
  // has the freshest health verdicts), then the node's own rows from the
  // graph (their disabled verdict survives), then the relays other people
  // advertise — the last carry no health claim, and the map renders them
  // as "known, not connected" rather than inventing one.
  final List<CoverageMapRelay> relays = <CoverageMapRelay>[];
  final Map<String, int> relayIndex = <String, int>{};

  void addRelay(
    String url,
    CoverageRelayState state, [
    String relayType = 'general',
  ]) {
    if (url.isEmpty || relayIndex.containsKey(url)) {
      // First verdict wins: a hub already drawn keeps the state the
      // freshest read gave it.
      return;
    }
    relayIndex[url] = relays.length;
    relays.add(
      CoverageMapRelay(
        label: NetworkGraphRelay(
          url: url,
          kind: '',
          users: const <String>[],
        ).host,
        state: state,
        url: url,
        relayType: relayType,
      ),
    );
  }

  // Health from the polled snapshot, keyed by URL.
  final Map<String, NetStateRelay> byUrl = <String, NetStateRelay>{
    for (final NetStateRelay r in netState.relays) r.id: r,
  };
  final Map<String, bool> ownDisabled = <String, bool>{
    for (final NetworkGraphSelfRelay r in graph.selfRelays) r.url: r.disabled,
  };
  CoverageRelayState stateOf(String url) {
    final NetStateRelay? live = byUrl[url];
    if (live != null) {
      if (live.userDisabled) return CoverageRelayState.off;
      if (live.degraded) return CoverageRelayState.degraded;
      if (live.connected && live.alive) return CoverageRelayState.serving;
      return CoverageRelayState.idle;
    }
    final bool? disabled = ownDisabled[url];
    if (disabled == true) return CoverageRelayState.off;
    return CoverageRelayState.idle;
  }

  for (final NetStateRelay r in netState.relays) {
    addRelay(r.id, stateOf(r.id), r.relayType);
  }
  for (final NetworkGraphSelfRelay r in graph.selfRelays) {
    addRelay(r.url, stateOf(r.url), r.kind);
  }
  for (final NetworkGraphRelay r in graph.relays) {
    addRelay(r.url, stateOf(r.url), r.kind);
  }

  // People: followed authors first, then claimants the forwarding layer
  // routes through. Presence is rendered as the compact age of the
  // claimant's latest presence edition — the claim itself is static while
  // the relationship holds, so the age IS the liveness display.
  final List<CoverageMapPerson> people = <CoverageMapPerson>[];
  final Map<String, int> personIndex = <String, int>{};
  final List<(int, int)> outboxEdges = <(int, int)>[];

  for (final NetworkGraphPerson p in graph.people) {
    if (!p.followed || p.pubkey.isEmpty) continue;
    personIndex[p.pubkey] = people.length;
    people.add(CoverageMapPerson(label: p.label));
    for (final NetworkGraphRelay r in graph.relays) {
      if (r.users.contains(p.pubkey) && relayIndex.containsKey(r.url)) {
        outboxEdges.add((people.length - 1, relayIndex[r.url]!));
      }
    }
  }

  final List<CoverageMapSubject> subjects = <CoverageMapSubject>[];
  final List<(int, int)> forwardEdges = <(int, int)>[];
  for (final NoticeCoverageEntry entry in notice.entries) {
    subjects.add(
      CoverageMapSubject(
        label: _subjectLabel(entry, l10n),
        caption: l10n.networkCoverageSubjectForwarders(entry.claimants.length),
      ),
    );
    final int subjectIdx = subjects.length - 1;
    for (final NoticeClaimant c in entry.claimants) {
      final int? known = personIndex[c.pubkey];
      final int idx;
      if (known != null) {
        idx = known;
      } else {
        idx = people.length;
        personIndex[c.pubkey] = idx;
        people.add(
          CoverageMapPerson(
            label: c.label,
            presenceLabel: c.presenceLabel(languageCode),
          ),
        );
      }
      forwardEdges.add((idx, subjectIdx));
    }
  }

  return CoverageMapModel(
    relays: relays,
    people: people,
    subjects: subjects,
    outboxEdges: outboxEdges,
    forwardEdges: forwardEdges,
  );
}

String _subjectLabel(NoticeCoverageEntry entry, AppLocalizations l10n) {
  if (entry.subjectType == noticeSubjectTypeThread) {
    final String id = entry.subjectId;
    return l10n.networkCoverageThreadFallback(
      id.length > 8 ? id.substring(0, 8) : id,
    );
  }
  return entry.label;
}

/// Presence-age label extension over [NoticeClaimant].
extension NoticeClaimantPresenceLabel on NoticeClaimant {
  /// The compact presence age, localized by the caller — the painter
  /// cannot reach the table, so the label arrives finished.
  String? presenceLabel(String languageCode) {
    if (presenceAgeSeconds < 0) return null;
    return formatRelativeCompact(
      DateTime.now().subtract(Duration(seconds: presenceAgeSeconds)),
      languageCode: languageCode,
    );
  }
}

// ── the sections ─────────────────────────────────────────────────────

/// The section card idiom the diagnostics Network section set: one raised
/// fill, one full hairline, heading first.
class _Section extends StatelessWidget {
  const _Section({
    required this.title,
    required this.intro,
    required this.child,
  });

  final String title;
  final String intro;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(title, style: HyfaeText.heading),
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            intro,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          child,
        ],
      ),
    );
  }
}

/// One load-failure row: red stays on the icon, the sentence that says the
/// load FAILED stays on the text tier, and the retry is a real ask.
class _LoadErrorRow extends StatelessWidget {
  const _LoadErrorRow({required this.message, required this.onRetry});

  final String message;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Row(
      children: <Widget>[
        const Icon(Icons.error_outline, color: HyfaeTokens.red, size: 16),
        const SizedBox(width: HyfaeTokens.space2),
        Expanded(
          child: Text(
            message,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textPrimary),
          ),
        ),
        TextButton(onPressed: onRetry, child: Text(l10n.nodeStatusRetry)),
      ],
    );
  }
}

class _SectionLoading extends StatelessWidget {
  const _SectionLoading();

  @override
  Widget build(BuildContext context) {
    return const Center(
      child: Padding(
        padding: EdgeInsets.symmetric(vertical: HyfaeTokens.space3),
        child: SizedBox(
          width: 18,
          height: 18,
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
      ),
    );
  }
}

class _RelaysSection extends ConsumerWidget {
  const _RelaysSection({
    required this.netStateAsync,
    required this.coverageAsync,
  });

  final AsyncValue<NetStateSnapshot> netStateAsync;
  final AsyncValue<CoverageData> coverageAsync;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _Section(
      title: l10n.networkCoverageRelaysTitle,
      intro: l10n.networkCoverageRelaysIntro,
      child: netStateAsync.when(
        loading: () => const _SectionLoading(),
        error: (Object error, StackTrace stackTrace) => _LoadErrorRow(
          message: networkCoverageErrorCopy(l10n, error),
          onRetry: () => ref.invalidate(netStateProvider),
        ),
        data: (NetStateSnapshot snap) {
          // The node's own relay rows from the graph join here too: a
          // relay the user switched off is still one they hold, and its
          // verdict must stay visible to stay undoable.
          final Map<String, NetworkGraphSelfRelay> ownRows =
              <String, NetworkGraphSelfRelay>{
                for (final NetworkGraphSelfRelay r
                    in ref.watch(networkGraphProvider).value?.selfRelays ??
                        const <NetworkGraphSelfRelay>[])
                  r.url: r,
              };
          final List<NetStateRelay> held = <NetStateRelay>[...snap.relays];
          final List<NetworkGraphSelfRelay> ownOnly = <NetworkGraphSelfRelay>[
            for (final MapEntry<String, NetworkGraphSelfRelay> e
                in ownRows.entries)
              if (!held.any((NetStateRelay r) => r.id == e.key)) e.value,
          ];
          final Map<String, int> covered = <String, int>{
            if (coverageAsync.value != null)
              for (final RelayCoverageItem item
                  in coverageAsync.value!.perRelay)
                item.relayUrl: item.coveredCount,
          };
          if (held.isEmpty && ownOnly.isEmpty) {
            return Text(
              l10n.networkCoverageRelayEmpty,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              for (final NetStateRelay r in held)
                _RelayRow(
                  id: r.id,
                  connected: r.connected,
                  alive: r.alive,
                  userDisabled: r.userDisabled,
                  degraded: r.degraded,
                  temporary: r.temporary,
                  wipedForMe: r.wipedForMe,
                  lastError: r.lastError,
                  subscriptions: r.subscriptions,
                  latencyMs: r.latencyMs,
                  coveredFollows: covered[r.id],
                  l10n: l10n,
                ),
              for (final NetworkGraphSelfRelay r in ownOnly)
                _RelayRow(
                  id: r.url,
                  connected: false,
                  alive: false,
                  userDisabled: r.disabled,
                  degraded: false,
                  temporary: false,
                  wipedForMe: false,
                  lastError: null,
                  subscriptions: 0,
                  latencyMs: 0,
                  coveredFollows: covered[r.url],
                  l10n: l10n,
                ),
            ],
          );
        },
      ),
    );
  }
}

/// One relay row: identity, then the state words. Status rides on icon
/// plus text, never the hue alone (the diagnostics row's own rule).
class _RelayRow extends StatelessWidget {
  const _RelayRow({
    required this.id,
    required this.connected,
    required this.alive,
    required this.userDisabled,
    required this.degraded,
    required this.temporary,
    required this.wipedForMe,
    required this.lastError,
    required this.subscriptions,
    required this.latencyMs,
    required this.coveredFollows,
    required this.l10n,
  });

  final String id;
  final bool connected;
  final bool alive;
  final bool userDisabled;
  final bool degraded;
  final bool temporary;
  final bool wipedForMe;
  final String? lastError;
  final int subscriptions;
  final int latencyMs;
  final int? coveredFollows;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final bool ok = connected && alive && !userDisabled;
    final String statusWord = userDisabled
        ? l10n.diagnosticsNetworkStatusDisabled
        : ok
        ? l10n.diagnosticsNetworkStatusConnected
        : l10n.diagnosticsNetworkStatusOffline;
    final List<String> parts = <String>[
      statusWord,
      l10n.diagnosticsNetworkSubs(subscriptions),
      if (connected) '$latencyMs ms',
      if (wipedForMe) l10n.diagnosticsNetworkStatusWiped,
      if (degraded) l10n.diagnosticsNetworkStatusDegraded,
      if (temporary) l10n.diagnosticsNetworkStatusTemporary,
      if (coveredFollows != null)
        l10n.networkCoverageRelayCovers(coveredFollows!),
    ];
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: InkWell(
        onTap: () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (BuildContext _) => RelayDetailScreen(relayId: id),
          ),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Icon(
              ok ? Icons.cloud_done_outlined : Icons.cloud_off_outlined,
              size: 16,
              // Red belongs to a relay that promised and failed. A relay the
              // reader switched off themselves is quiet by definition - the
              // status word says whose act it was, the icon must not shout.
              color: ok
                  ? HyfaeTokens.accent
                  : !userDisabled && (lastError != null || wipedForMe)
                  ? HyfaeTokens.red
                  : HyfaeTokens.textSecondary,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    id,
                    style: HyfaeText.bodySmall.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  Text(
                    parts.join(' · '),
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                  if (lastError != null)
                    Text(
                      l10n.diagnosticsNetworkRelayError(lastError!),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AuthorsSection extends ConsumerWidget {
  const _AuthorsSection({required this.graphAsync});

  final AsyncValue<NetworkGraph> graphAsync;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _Section(
      title: l10n.networkCoverageAuthorsTitle,
      intro: l10n.networkCoverageAuthorsIntro,
      child: graphAsync.when(
        loading: () => const _SectionLoading(),
        error: (Object error, StackTrace stackTrace) => _LoadErrorRow(
          message: networkCoverageErrorCopy(l10n, error),
          onRetry: () => ref.invalidate(networkGraphProvider),
        ),
        data: (NetworkGraph graph) {
          final List<NetworkGraphPerson> authors = <NetworkGraphPerson>[
            for (final NetworkGraphPerson p in graph.people)
              if (p.followed) p,
          ];
          if (authors.isEmpty) {
            return Text(
              l10n.networkCoverageAuthorsEmpty,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              for (final NetworkGraphPerson author in authors)
                _AuthorRow(author: author, graph: graph, l10n: l10n),
            ],
          );
        },
      ),
    );
  }
}

class _AuthorRow extends StatelessWidget {
  const _AuthorRow({
    required this.author,
    required this.graph,
    required this.l10n,
  });

  final NetworkGraphPerson author;
  final NetworkGraph graph;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    // NIP-65 semantics, worded exactly: the graph read reports which
    // relays a person ADVERTISES; whether this node's read path rides
    // them is what the relays section's coverage number says. The row
    // never upgrades an advertisement into a delivery claim.
    final List<String> hosts = <String>[
      for (final NetworkGraphRelay r in graph.relays)
        if (r.users.contains(author.pubkey)) r.host,
    ];
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          const Icon(
            Icons.person_outline,
            size: 16,
            color: HyfaeTokens.textSecondary,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  author.label,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.textPrimary,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                Text(
                  hosts.isEmpty
                      ? l10n.networkCoverageAuthorNoOutbox
                      : l10n.networkCoverageAuthorVia(hosts.join(' · ')),
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _ShowMoreList extends StatefulWidget {
  const _ShowMoreList({required this.itemCount, required this.itemBuilder});

  static const int pageSize = 50;
  final int itemCount;
  final IndexedWidgetBuilder itemBuilder;

  @override
  State<_ShowMoreList> createState() => _ShowMoreListState();
}

class _ShowMoreListState extends State<_ShowMoreList> {
  int _visible = _ShowMoreList.pageSize;

  @override
  Widget build(BuildContext context) {
    final count = widget.itemCount < _visible ? widget.itemCount : _visible;
    final remaining = widget.itemCount - count;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        for (int index = 0; index < count; index++)
          widget.itemBuilder(context, index),
        if (remaining > 0)
          OutlinedButton.icon(
            onPressed: () => setState(() => _visible += _ShowMoreList.pageSize),
            icon: const Icon(Icons.expand_more),
            label: Text(
              AppLocalizations.of(context).networkCoverageShowMore(remaining),
            ),
          ),
      ],
    );
  }
}

class _SubjectsSection extends ConsumerWidget {
  const _SubjectsSection({required this.noticeAsync});

  final AsyncValue<NoticeCoverage> noticeAsync;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _Section(
      title: l10n.networkCoverageSubjectsTitle,
      intro: l10n.networkCoverageSubjectsIntro,
      child: noticeAsync.when(
        loading: () => const _SectionLoading(),
        error: (Object error, StackTrace stackTrace) => _LoadErrorRow(
          message: networkCoverageErrorCopy(l10n, error),
          onRetry: () => ref.invalidate(noticeCoverageProvider),
        ),
        data: (NoticeCoverage coverage) {
          if (coverage.isEmpty) {
            // Day-zero, named as such: nothing here yet is the honest
            // sentence, not a zero that reads as activity.
            return Text(
              l10n.networkCoverageSubjectsEmpty,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            );
          }
          return _ShowMoreList(
            itemCount: coverage.entries.length,
            itemBuilder: (context, index) =>
                _SubjectRow(entry: coverage.entries[index], l10n: l10n),
          );
        },
      ),
    );
  }
}

class _SubjectRow extends StatelessWidget {
  const _SubjectRow({required this.entry, required this.l10n});

  final NoticeCoverageEntry entry;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Flexible(
                child: Text(
                  entry.label,
                  style: entry.subjectType == noticeSubjectTypeTag
                      ? HyfaeText.label
                      : HyfaeText.bodySmall.copyWith(
                          color: HyfaeTokens.textPrimary,
                        ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              Text(
                l10n.networkCoverageSubjectForwarders(entry.claimants.length),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space1),
          for (final NoticeClaimant claimant in entry.claimants)
            Padding(
              padding: const EdgeInsets.only(
                left: HyfaeTokens.space3,
                bottom: HyfaeTokens.space1,
              ),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  const Icon(
                    Icons.forward_to_inbox_outlined,
                    size: 13,
                    color: HyfaeTokens.textSecondary,
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  Expanded(
                    child: Text(
                      // The claimant's NAME, with the pubkey fallback when
                      // no kind-0 landed yet — never raw hex.
                      '${claimant.label} · '
                      '${l10n.networkCoverageClaimantRelays(_relayForms(claimant))}',
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  // Presence as an AGE through the shared seam, never an
                  // "online" boolean.
                  RelativeTimestamp(
                    when: DateTime.now().subtract(
                      Duration(seconds: claimant.presenceAgeSeconds),
                    ),
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }

  String _relayForms(NoticeClaimant claimant) => claimant.relayIds.isEmpty
      ? NoticeClaimant.shortForm('')
      : claimant.relayIds.map(NoticeClaimant.shortForm).join(' · ');
}

class _TagsSection extends ConsumerWidget {
  const _TagsSection({required this.relayMapAsync});

  final AsyncValue<RelayMapModel> relayMapAsync;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _Section(
      title: l10n.networkCoverageTagsTitle,
      intro: l10n.networkCoverageTagsIntro,
      child: relayMapAsync.when(
        loading: () => const _SectionLoading(),
        error: (Object error, StackTrace stackTrace) => _LoadErrorRow(
          message: networkCoverageErrorCopy(l10n, error),
          onRetry: () => ref.invalidate(relayMapProvider),
        ),
        data: (RelayMapModel map) {
          if (map.tags.isEmpty) {
            return Text(
              l10n.networkCoverageTagsEmpty,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            );
          }
          return _ShowMoreList(
            itemCount: map.tags.length,
            itemBuilder: (context, index) =>
                _TagRow(tag: map.tags[index], l10n: l10n),
          );
        },
      ),
    );
  }
}

class _TagRow extends StatelessWidget {
  const _TagRow({required this.tag, required this.l10n});

  final RelayMapTag tag;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text('#${tag.tag}', style: HyfaeText.label),
          const SizedBox(width: HyfaeTokens.space3),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                for (final RelayMapTagSource source in tag.sources)
                  Text(
                    source.kind == 'adopted'
                        ? '${NoticeClaimant.shortForm(source.relay)} · '
                              '${l10n.networkCoverageTagAdopted(NoticeClaimant.shortForm(source.adoptedVia))}'
                        : '${NoticeClaimant.shortForm(source.relay)} · '
                              '${l10n.networkCoverageTagObserved}',
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

// ── the legend ───────────────────────────────────────────────────────

/// One legend row: a sample drawn with the MAP's own paint constants
/// beside the word it explains. Swatches that re-derive their colors are
/// how a legend drifts from the canvas it describes.
class _LegendRow extends StatelessWidget {
  const _LegendRow({required this.sample, required this.label});

  final Widget sample;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space1),
      child: Row(
        children: <Widget>[
          SizedBox(width: 44, height: 22, child: sample),
          const SizedBox(width: HyfaeTokens.space3),
          Expanded(
            child: Text(
              label,
              style: HyfaeText.caption.copyWith(color: HyfaeTokens.textPrimary),
            ),
          ),
        ],
      ),
    );
  }
}

class _NetworkCoverageLegendSheet extends StatelessWidget {
  const _NetworkCoverageLegendSheet();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.networkCoverageLegendTitle,
                    style: HyfaeText.title,
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(
                    Icons.close,
                    size: 18,
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            _LegendRow(
              sample: _HubSwatch(state: CoverageRelayState.serving),
              label: l10n.networkCoverageLegendRelayServing,
            ),
            _LegendRow(
              sample: _HubSwatch(state: CoverageRelayState.degraded),
              label: l10n.networkCoverageLegendRelayDegraded,
            ),
            _LegendRow(
              sample: _HubSwatch(state: CoverageRelayState.idle),
              label: l10n.networkCoverageLegendRelayIdle,
            ),
            _LegendRow(
              sample: _HubSwatch(state: CoverageRelayState.off),
              label: l10n.networkCoverageLegendRelayOff,
            ),
            _LegendRow(
              sample: _DotSwatch(),
              label: l10n.networkCoverageLegendPerson,
            ),
            _LegendRow(
              sample: _SubjectSwatch(),
              label: l10n.networkCoverageLegendSubject,
            ),
            _LegendRow(
              sample: _EdgeSwatch(
                color: CoverageMapPaint.outboxEdge,
                width: CoverageMapPaint.outboxStroke,
              ),
              label: l10n.networkCoverageLegendEdgeOutbox,
            ),
            _LegendRow(
              sample: _EdgeSwatch(
                color: CoverageMapPaint.forwardEdge,
                width: CoverageMapPaint.forwardStroke,
              ),
              label: l10n.networkCoverageLegendEdgeForward,
            ),
          ],
        ),
      ),
    );
  }
}

/// A miniature relay hub painted with the canvas's own fill, border and
/// glyph math.
class _HubSwatch extends StatelessWidget {
  const _HubSwatch({required this.state});

  final CoverageRelayState state;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: const Size(44, 22),
      painter: _HubSwatchPainter(state),
    );
  }
}

class _HubSwatchPainter extends CustomPainter {
  const _HubSwatchPainter(this.state);

  final CoverageRelayState state;

  @override
  void paint(Canvas canvas, Size size) {
    final RRect rrect = RRect.fromRectAndRadius(
      Rect.fromLTWH(1, 1, size.width - 2, size.height - 2),
      const Radius.circular(4),
    );
    canvas.drawRRect(rrect, Paint()..color = HyfaeTokens.surfaceHighest);
    final Paint border = Paint()
      ..color = switch (state) {
        CoverageRelayState.serving => CoverageMapPaint.relayServing,
        CoverageRelayState.degraded => CoverageMapPaint.relayDegraded,
        CoverageRelayState.idle => CoverageMapPaint.relayIdle,
        CoverageRelayState.off => CoverageMapPaint.relayOff,
      }
      ..style = PaintingStyle.stroke
      ..strokeWidth = state == CoverageRelayState.serving ? 1.5 : 1;
    if (state == CoverageRelayState.off) {
      CoverageMapGlyphs.drawDashedRRect(canvas, rrect, border);
    } else {
      canvas.drawRRect(rrect, border);
    }
    CoverageMapGlyphs.drawRelayGlyph(canvas, state, Offset(9, size.height / 2));
  }

  @override
  bool shouldRepaint(_HubSwatchPainter oldDelegate) =>
      oldDelegate.state != state;
}

class _DotSwatch extends StatelessWidget {
  const _DotSwatch();

  @override
  Widget build(BuildContext context) {
    return CustomPaint(size: const Size(44, 22), painter: _DotSwatchPainter());
  }
}

class _DotSwatchPainter extends CustomPainter {
  const _DotSwatchPainter();

  @override
  void paint(Canvas canvas, Size size) {
    CoverageMapGlyphs.drawPersonDot(
      canvas,
      Offset(size.width / 2, size.height / 2),
    );
  }

  @override
  bool shouldRepaint(_DotSwatchPainter oldDelegate) => false;
}

class _SubjectSwatch extends StatelessWidget {
  const _SubjectSwatch();

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: const Size(44, 22),
      painter: _SubjectSwatchPainter(),
    );
  }
}

class _SubjectSwatchPainter extends CustomPainter {
  const _SubjectSwatchPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final RRect rrect = RRect.fromRectAndRadius(
      Rect.fromLTWH(6, 3, size.width - 12, size.height - 6),
      const Radius.circular(10),
    );
    canvas.drawRRect(rrect, Paint()..color = HyfaeTokens.surfaceHighest);
    canvas.drawRRect(
      rrect,
      Paint()
        ..color = HyfaeTokens.outline
        ..style = PaintingStyle.stroke
        ..strokeWidth = 0.5,
    );
  }

  @override
  bool shouldRepaint(_SubjectSwatchPainter oldDelegate) => false;
}

class _EdgeSwatch extends StatelessWidget {
  const _EdgeSwatch({required this.color, required this.width});

  final Color color;
  final double width;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: const Size(44, 22),
      painter: _EdgeSwatchPainter(color, width),
    );
  }
}

class _EdgeSwatchPainter extends CustomPainter {
  const _EdgeSwatchPainter(this.color, this.width);

  final Color color;
  final double width;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawLine(
      Offset(0, size.height / 2),
      Offset(size.width, size.height / 2),
      Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeWidth = width,
    );
  }

  @override
  bool shouldRepaint(_EdgeSwatchPainter oldDelegate) =>
      oldDelegate.color != color || oldDelegate.width != width;
}
