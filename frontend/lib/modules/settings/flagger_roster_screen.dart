import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/flagger_roster_provider.dart';
import '../../shared/theme/hyfae_tokens.dart';
import '../profile/profile_screen.dart';
import 'flagger_detail_screen.dart';
import 'flagger_widgets.dart';

class FlaggerRosterScreen extends ConsumerWidget {
  const FlaggerRosterScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final FlaggerRosterState roster = ref.watch(flaggerRosterProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.flaggerRosterTitle)),
      body: roster.loading && roster.items.isEmpty
          ? const Center(child: CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: () =>
                  ref.read(flaggerRosterProvider.notifier).refresh(),
              child: ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                children: <Widget>[
                  if (roster.error != null)
                    Padding(
                      padding: const EdgeInsets.only(
                        bottom: HyfaeTokens.space3,
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Text(roster.error!, style: HyfaeText.bodySmall),
                          TextButton(
                            onPressed: () => ref
                                .read(flaggerRosterProvider.notifier)
                                .refresh(),
                            child: Text(l10n.commonRetry),
                          ),
                        ],
                      ),
                    ),
                  if (roster.actingIncomplete)
                    Padding(
                      padding: const EdgeInsets.only(
                        bottom: HyfaeTokens.space3,
                      ),
                      child: Text(
                        l10n.flaggerActingIncomplete,
                        style: HyfaeText.bodySmall,
                      ),
                    ),
                  if (roster.items.isEmpty && roster.error == null)
                    Padding(
                      padding: const EdgeInsets.symmetric(
                        vertical: HyfaeTokens.space6,
                      ),
                      child: Text(
                        l10n.flaggerRosterEmpty,
                        textAlign: TextAlign.center,
                        style: HyfaeText.bodySmall,
                      ),
                    )
                  else
                    for (final FlaggerRosterItem item in roster.items)
                      _FlaggerRosterCard(
                        key: ValueKey<String>(item.labelerPubkey),
                        item: item,
                      ),
                ],
              ),
            ),
    );
  }
}

class _FlaggerRosterCard extends StatelessWidget {
  const _FlaggerRosterCard({super.key, required this.item});

  final FlaggerRosterItem item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              HyfaeTokens.space3,
              HyfaeTokens.space3,
              HyfaeTokens.space2,
              HyfaeTokens.space2,
            ),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: InkWell(
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) =>
                            ProfileScreen(authorPubkey: item.labelerPubkey),
                      ),
                    ),
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    child: Padding(
                      padding: const EdgeInsets.all(HyfaeTokens.space1),
                      child: FlaggerIdentity(labeler: item.labelerPubkey),
                    ),
                  ),
                ),
                FlaggerInfluenceSwitch(
                  labeler: item.labelerPubkey,
                  tag: '',
                  excluded: item.excludedTags.contains(''),
                  title: l10n.flaggerInfluenceEverywhere,
                  switchKey: ValueKey<String>(
                    'flagger-master-${item.labelerPubkey}',
                  ),
                  compact: true,
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space3),
            child: FlaggerTrustSummary(
              overallTrust: item.overallTrust,
              flagTrust: item.flagTrust,
              acting: item.actingPostFlags > 0,
            ),
          ),
          ExpansionTile(
            title: Text(l10n.flaggerTagScopes, style: HyfaeText.body),
            childrenPadding: const EdgeInsets.fromLTRB(
              HyfaeTokens.space3,
              0,
              HyfaeTokens.space3,
              HyfaeTokens.space2,
            ),
            children: <Widget>[
              FlaggerExclusionScopes(
                labeler: item.labelerPubkey,
                excludedTags: item.excludedTags,
                includeMaster: false,
              ),
              Align(
                alignment: Alignment.centerRight,
                child: TextButton.icon(
                  onPressed: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      settings: const RouteSettings(name: 'flagger-detail'),
                      builder: (_) =>
                          FlaggerDetailScreen(labeler: item.labelerPubkey),
                    ),
                  ),
                  icon: const Icon(Icons.fact_check_outlined),
                  label: Text(l10n.flaggerDetails),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
