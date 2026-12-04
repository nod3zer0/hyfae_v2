import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/standing_requests_provider.dart';
import '../../shared/widgets/standing_search_query_row.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/relative_timestamp.dart';

/// Settings → Network requests (relays-as-trackers ticket 14): what this
/// node is currently chasing over the network, split into what the reader
/// themselves asked for (cancelable) and what the background gap-scanner
/// noticed and is quietly trying to fill on its own (read-only, since
/// cancelling one would not make the local gap it answers go away).
///
/// A purpose-built, user-facing screen rather than an extension of the
/// developer-facing Diagnostics screen (ticket 08) — "track your standing
/// requests" is a feature for understanding what the app is doing, not a
/// debug panel. Both read the same `net.state` op; this is a second parse
/// of that one payload, not a second network read.
///
/// The Outstanding tab retains ticket 14's live/cancel behavior. History adds
/// the persistent completed half (ticket 23): successful satisfactions only,
/// with request and completion ages, never cancellations or timeouts.
class StandingRequestsScreen extends ConsumerWidget {
  const StandingRequestsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<StandingRequestsSnapshot> snapshotAsync = ref.watch(
      standingRequestsProvider,
    );

    return DefaultTabController(
      length: 2,
      child: Scaffold(
        backgroundColor: HyfaeColors.surface,
        appBar: AppBar(
          backgroundColor: HyfaeColors.surface,
          title: Text(l10n.standingRequestsTitle),
          bottom: TabBar(
            tabs: <Widget>[
              Tab(text: l10n.standingRequestsOutstandingTab),
              Tab(text: l10n.standingRequestsHistoryTab),
            ],
          ),
        ),
        body: snapshotAsync.when(
          loading: () => const Center(
            child: CircularProgressIndicator(color: HyfaeColors.accent),
          ),
          error: (Object error, StackTrace _) => _Message(text: '$error'),
          data: (StandingRequestsSnapshot snapshot) => TabBarView(
            children: <Widget>[
              _OutstandingRequests(snapshot: snapshot),
              _RequestHistory(entries: snapshot.history),
            ],
          ),
        ),
      ),
    );
  }
}

class _OutstandingRequests extends ConsumerWidget {
  const _OutstandingRequests({required this.snapshot});

  final StandingRequestsSnapshot snapshot;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return RefreshIndicator(
      color: HyfaeColors.accent,
      onRefresh: () => ref.refresh(standingRequestsProvider.future),
      child: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space1),
            child: Text(
              l10n.standingRequestsIntro,
              style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textDim),
            ),
          ),
          const SizedBox(height: HyfaeTokens.space4),
          if (snapshot.isEmpty)
            _Message(text: l10n.standingRequestsEmpty)
          else ...<Widget>[
            if (snapshot.searchWants.isNotEmpty) ...<Widget>[
              _SectionHeader(l10n.standingRequestsSearchQueriesHeader),
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: HyfaeTokens.space1,
                ),
                child: Text(
                  l10n.standingRequestsSearchQueriesIntro,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeColors.textDim,
                  ),
                ),
              ),
              const SizedBox(height: HyfaeTokens.space2),
              for (final SearchStandingEntry entry in snapshot.searchWants)
                _SearchQueryRow(entry: entry),
              const SizedBox(height: HyfaeTokens.space3),
            ],
            if (snapshot.userCreated.isNotEmpty) ...<Widget>[
              _SectionHeader(l10n.standingRequestsSectionUserCreated),
              for (final StandingRequestEntry entry in snapshot.userCreated)
                _RequestRow(entry: entry),
              const SizedBox(height: HyfaeTokens.space3),
            ],
            if (snapshot.automatic.isNotEmpty) ...<Widget>[
              _SectionHeader(l10n.standingRequestsSectionAutomatic),
              for (final StandingRequestEntry entry in snapshot.automatic)
                _RequestRow(entry: entry),
            ],
          ],
        ],
      ),
    );
  }
}

class _RequestHistory extends ConsumerWidget {
  const _RequestHistory({required this.entries});

  final List<CompletedStandingRequestEntry> entries;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<CompletedStandingRequestEntry> userCreated = entries
        .where((entry) => entry.userCreated)
        .toList(growable: false);
    final List<CompletedStandingRequestEntry> automatic = entries
        .where((entry) => !entry.userCreated)
        .toList(growable: false);
    return RefreshIndicator(
      color: HyfaeColors.accent,
      onRefresh: () => ref.refresh(standingRequestsProvider.future),
      child: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: <Widget>[
          if (entries.isEmpty)
            _Message(text: l10n.standingRequestsHistoryEmpty)
          else ...<Widget>[
            if (userCreated.isNotEmpty) ...<Widget>[
              _SectionHeader(l10n.standingRequestsSectionUserCreated),
              for (final entry in userCreated) _HistoryRow(entry: entry),
              const SizedBox(height: HyfaeTokens.space3),
            ],
            if (automatic.isNotEmpty) ...<Widget>[
              _SectionHeader(l10n.standingRequestsSectionAutomatic),
              for (final entry in automatic) _HistoryRow(entry: entry),
            ],
          ],
        ],
      ),
    );
  }
}

String _kindLabel(AppLocalizations l10n, StandingRequestKind kind) =>
    switch (kind) {
      StandingRequestKind.profile => l10n.standingRequestsKindProfile,
      StandingRequestKind.replies => l10n.standingRequestsKindReplies,
      StandingRequestKind.id => l10n.standingRequestsKindPost,
      StandingRequestKind.wantedId => l10n.standingRequestsKindWanted,
      StandingRequestKind.savedArticle => l10n.standingRequestsKindSavedArticle,
    };

/// A successful request's complete lifetime. This row deliberately shares the
/// pending card's shape and kind vocabulary but has no cancellation action.
class _HistoryRow extends StatelessWidget {
  const _HistoryRow({required this.entry});

  final CompletedStandingRequestEntry entry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String shortId = entry.id.length > 12
        ? '${entry.id.substring(0, 12)}…'
        : entry.id;
    final TextStyle timestampStyle = HyfaeText.caption.copyWith(
      color: HyfaeColors.textDim,
    );
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            '${_kindLabel(l10n, entry.kind)}: $shortId',
            style: HyfaeText.body,
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Wrap(
            spacing: HyfaeTokens.space1,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(l10n.standingRequestsRequested, style: timestampStyle),
              RelativeTimestamp(when: entry.requestedAt, style: timestampStyle),
            ],
          ),
          Wrap(
            spacing: HyfaeTokens.space1,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(l10n.standingRequestsSatisfied, style: timestampStyle),
              RelativeTimestamp(when: entry.satisfiedAt, style: timestampStyle),
            ],
          ),
        ],
      ),
    );
  }
}

/// One outstanding request: what it is (kind + a shortened id, never the
/// full 64-char hex — this is a status row, not a lookup tool), how long
/// it has been waiting, and — for the cancelable kinds only — a way to
/// stop waiting on it.
class _RequestRow extends ConsumerWidget {
  const _RequestRow({required this.entry});

  final StandingRequestEntry entry;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String shortId = entry.id.length > 12
        ? '${entry.id.substring(0, 12)}…'
        : entry.id;
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeColors.border),
      ),
      child: Row(
        children: <Widget>[
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  '${_kindLabel(l10n, entry.kind)}: $shortId',
                  style: HyfaeText.body,
                ),
                const SizedBox(height: HyfaeTokens.space1),
                RelativeTimestamp(
                  when: entry.requestedAt,
                  style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
                ),
              ],
            ),
          ),
          if (entry.cancelable)
            TextButton(
              onPressed: () async {
                final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
                  context,
                );
                await cancelStandingRequest(
                  engine: ref.read(engineProvider),
                  entry: entry,
                  onCancelled: () => ref.invalidate(standingRequestsProvider),
                );
                if (!context.mounted) return;
                messenger.showSnackBar(
                  SnackBar(content: Text(l10n.standingRequestsCancelled)),
                );
              },
              child: Text(l10n.standingRequestsCancel),
            ),
        ],
      ),
    );
  }
}

/// One standing search query, delegated to the shared row widget
/// (`shared/widgets/standing_search_query_row.dart`) both surfaces
/// render — the settings screen keeps its header wiring here only.
class _SearchQueryRow extends ConsumerWidget {
  const _SearchQueryRow({required this.entry});

  final SearchStandingEntry entry;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return StandingSearchQueryRow(entry: entry);
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader(this.title);

  final String title;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space1,
        HyfaeTokens.space2,
        HyfaeTokens.space1,
        HyfaeTokens.space2,
      ),
      child: Text(
        title,
        style: HyfaeText.label.copyWith(color: HyfaeColors.textDim),
      ),
    );
  }
}

class _Message extends StatelessWidget {
  const _Message({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space5),
        child: Text(
          text,
          textAlign: TextAlign.center,
          style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textDim),
        ),
      ),
    );
  }
}
