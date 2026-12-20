import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';
import 'curated_list_detail_screen.dart';
import 'report_detail_screen.dart';

class NetworkContextSection extends ConsumerWidget {
  const NetworkContextSection({super.key, required this.authorPubkey});
  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final async = ref.watch(networkContextProvider(authorPubkey));
    final l10n = AppLocalizations.of(context);
    return async.when(
      loading: () => const Padding(
        padding: EdgeInsets.all(HyfaeTokens.space3),
        child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
      ),
      error: (error, _) => Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: TextButton(
          onPressed: () => ref.invalidate(networkContextProvider(authorPubkey)),
          child: Text(l10n.commonRetry),
        ),
      ),
      data: (contextView) {
        final disagreements = contextView.trustedReports.fold<int>(
          0,
          (sum, report) => sum + report.disagreeVoters.length,
        );
        final lines = <Widget>[
          if (contextView.followers.isNotEmpty)
            Text(
              l10n.networkContextFollows(contextView.followers.length),
              style: HyfaeText.bodySmall,
            ),
          if (contextView.vouchers.isNotEmpty)
            Text(
              l10n.networkContextVouches(contextView.vouchers.length),
              style: HyfaeText.bodySmall,
            ),
          if (contextView.observedAttestationCount > 0)
            Text(
              l10n.networkContextAttestations(
                contextView.observedAttestationCount,
                contextView.trustedAttestationCount,
              ),
              style: HyfaeText.bodySmall,
            ),
          if (contextView.trustedReports.isNotEmpty)
            Text(
              l10n.networkContextReports(contextView.trustedReports.length),
              style: HyfaeText.bodySmall,
            ),
          if (disagreements > 0)
            Text(
              l10n.networkContextDisagreements(disagreements),
              style: HyfaeText.bodySmall,
            ),
          if (contextView.subscribedCitations.isNotEmpty)
            Text(
              l10n.networkContextLists(contextView.subscribedCitations.length),
              style: HyfaeText.bodySmall,
            ),
        ];
        return Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
          child: ConnectedSection(
            title: l10n.networkContextTitle,
            subtitle: contextView.hasEvidence
                ? l10n.networkContextOpen
                : l10n.networkContextNone,
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => NetworkContextScreen(pubkey: authorPubkey),
              ),
            ),
            children: [
              if (lines.isNotEmpty) const SizedBox(height: HyfaeTokens.space2),
              for (final line in lines)
                Padding(
                  padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                  child: line,
                ),
            ],
          ),
        );
      },
    );
  }
}

class NetworkContextScreen extends ConsumerWidget {
  const NetworkContextScreen({super.key, required this.pubkey});
  final String pubkey;

  Future<void> _setException(
    BuildContext context,
    WidgetRef ref,
    bool except,
  ) async {
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationCuratedListException,
        payload: {'pubkey': pubkey, 'except': except},
      );
      ref.invalidate(networkContextProvider(pubkey));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final async = ref.watch(networkContextProvider(pubkey));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.networkContextTitle)),
      body: async.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: TextButton(
            onPressed: () => ref.invalidate(networkContextProvider(pubkey)),
            child: Text(l10n.commonRetry),
          ),
        ),
        data: (view) => ListView(
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          children: [
            ConnectedSection(
              title: l10n.networkPositiveConnections,
              children: [
                const SizedBox(height: HyfaeTokens.space2),
                Text(
                  view.firstSeen > 0
                      ? l10n.networkContextFirstSeen(
                          MaterialLocalizations.of(context).formatMediumDate(
                            DateTime.fromMillisecondsSinceEpoch(
                              view.firstSeen * 1000,
                            ),
                          ),
                        )
                      : l10n.networkContextFirstSeenUnknown,
                  style: HyfaeText.bodySmall,
                ),
                if (view.followers.isNotEmpty) ...[
                  const SizedBox(height: HyfaeTokens.space3),
                  Text(
                    l10n.networkContextFollows(view.followers.length),
                    style: HyfaeText.heading,
                  ),
                  for (final person in view.followers)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                      child: ConnectedPersonName(
                        person: person,
                        showDistance: true,
                      ),
                    ),
                ],
                if (view.vouchers.isNotEmpty) ...[
                  const SizedBox(height: HyfaeTokens.space3),
                  Text(
                    l10n.networkContextVouches(view.vouchers.length),
                    style: HyfaeText.heading,
                  ),
                  for (final person in view.vouchers)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                      child: ConnectedPersonName(
                        person: person,
                        showDistance: true,
                      ),
                    ),
                ],
                if (view.observedAttestationCount > 0) ...[
                  const SizedBox(height: HyfaeTokens.space3),
                  Text(
                    l10n.networkContextAttestations(
                      view.observedAttestationCount,
                      view.trustedAttestationCount,
                    ),
                    style: HyfaeText.heading,
                  ),
                  for (final person in view.trustedAttesters)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                      child: ConnectedPersonName(
                        person: person,
                        showDistance: true,
                      ),
                    ),
                ],
              ],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            ConnectedSection(
              title: l10n.networkDirectReports,
              subtitle: l10n.networkReportsNotEndorsements,
              children: [
                if (view.trustedReports.isEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                    child: Text(
                      l10n.networkNoTrustedReports,
                      style: HyfaeText.bodySmall,
                    ),
                  ),
                for (final report in view.trustedReports)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text(report.label.value),
                    subtitle: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        ConnectedPersonName(
                          person: NetworkPerson(
                            pubkey: report.label.labelerPubkey,
                            distance: 0,
                          ),
                        ),
                        Text(
                          l10n.networkReportVotes(
                            report.agreeVoters.length,
                            report.disagreeVoters.length,
                          ),
                        ),
                        if (report.label.reason.isNotEmpty)
                          Text(report.label.reason),
                      ],
                    ),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => ReportDetailScreen(
                          reportEventId: report.label.eventId,
                        ),
                      ),
                    ),
                  ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            ConnectedSection(
              title: l10n.networkListEndorsements,
              subtitle: l10n.networkEndorsementsSeparate,
              children: [
                if (view.listCitations.isEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                    child: Text(
                      l10n.networkNoListEndorsements,
                      style: HyfaeText.bodySmall,
                    ),
                  ),
                for (final citation in view.listCitations)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text(
                      citation.listName.isEmpty
                          ? citation.listId
                          : citation.listName,
                    ),
                    subtitle: Text(
                      '${citation.value} · ${citation.subscribed ? l10n.networkListSubscribed : l10n.networkListObserved}',
                    ),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => CuratedListDetailScreen(
                          listRef: CuratedListRef(
                            author: citation.author,
                            listId: citation.listId,
                          ),
                        ),
                      ),
                    ),
                  ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            ConnectedSection(
              title: l10n.networkLocalListRules,
              children: [
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.networkListException),
                  subtitle: Text(l10n.networkListExceptionExplainer),
                  value: view.listException,
                  onChanged: (value) => _setException(context, ref, value),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
