import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../providers/standing_requests_provider.dart';
import '../engine_provider.dart';
import '../theme/app_theme.dart';
import '../utils/npub.dart' as npub;
import 'relative_timestamp.dart';

/// One standing search query, rendered (the search-visibility ticket):
/// the query the user asked the network, how long it has been out, who
/// has answered (short npub chips — the same rendering every other
/// surface uses), what it has gathered, and the cancel that retracts
/// the want. The gathered list is lazy: expanding asks
/// `search.standingQueries` once, keyed by the handle, so a screen of
/// rows costs no FTS query until opened.
///
/// Shared by the search screen (quick visibility while searching) and
/// the standing-requests screen (the full lifecycle detail) — one row
/// widget, two surfaces, the drift a second copy would breed never
/// starts. Both surfaces invalidate [standingRequestsProvider] through
/// the cancel callback, so the two stay in sync by construction.
class StandingSearchQueryRow extends ConsumerStatefulWidget {
  const StandingSearchQueryRow({super.key, required this.entry});

  final SearchStandingEntry entry;

  @override
  ConsumerState<StandingSearchQueryRow> createState() =>
      _StandingSearchQueryRowState();
}

class _StandingSearchQueryRowState
    extends ConsumerState<StandingSearchQueryRow> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TextStyle captionStyle = HyfaeText.caption.copyWith(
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
          Text(widget.entry.query ?? '', style: HyfaeText.body),
          const SizedBox(height: HyfaeTokens.space1),
          RelativeTimestamp(when: widget.entry.publishedAt, style: captionStyle),
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            l10n.standingRequestsSearchResponders(
              widget.entry.responderCount,
            ),
            style: captionStyle,
          ),
          if (widget.entry.responders.isNotEmpty) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Wrap(
              spacing: HyfaeTokens.space1,
              runSpacing: HyfaeTokens.space1,
              children: <Widget>[
                for (final String pubkey in widget.entry.responders)
                  Text(
                    npub.shortPubkey(pubkey),
                    style: HyfaeText.label.copyWith(
                      color: HyfaeColors.textDim,
                    ),
                  ),
              ],
            ),
          ],
          const SizedBox(height: HyfaeTokens.space2),
          Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  l10n.standingRequestsSearchGathered(
                    widget.entry.haveCount,
                  ),
                  style: captionStyle,
                ),
              ),
              TextButton(
                onPressed: () => setState(() => _expanded = !_expanded),
                child: Text(l10n.standingRequestsSearchShowGathered),
              ),
              TextButton(
                onPressed: () async {
                  final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
                    context,
                  );
                  await cancelSearchStandingQuery(
                    engine: ref.read(engineProvider),
                    entry: widget.entry,
                    onCancelled: () => ref.invalidate(
                      standingRequestsProvider,
                    ),
                  );
                  if (!context.mounted) return;
                  messenger.showSnackBar(
                    SnackBar(
                      content: Text(l10n.standingRequestsCancelled),
                    ),
                  );
                },
                child: Text(l10n.standingRequestsCancel),
              ),
            ],
          ),
          if (_expanded)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space2),
              child: ref
                  .watch(
                    searchStandingGatheredProvider(widget.entry.handle),
                  )
                  .when(
                    loading: () => const Padding(
                      padding: EdgeInsets.symmetric(
                        vertical: HyfaeTokens.space2,
                      ),
                      child: Center(
                        child: CircularProgressIndicator(
                          color: HyfaeColors.accent,
                        ),
                      ),
                    ),
                    error: (Object error, StackTrace _) => Text(
                      '$error',
                      style: captionStyle,
                    ),
                    data: (StandingQueryGathered gathered) =>
                        StandingGatheredList(gathered: gathered),
                  ),
            ),
        ],
      ),
    );
  }
}

/// The expanded gathered list: the row's own work product. The count is the
/// real answer; the samples are the top posts the ordinary search page's
/// row shape would show, rendered compactly here.
class StandingGatheredList extends StatelessWidget {
  const StandingGatheredList({super.key, required this.gathered});

  final StandingQueryGathered gathered;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (gathered.samples.isEmpty) {
      return Text(
        l10n.standingRequestsSearchGatheredEmpty,
        style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textDim),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        for (final PostHitShape sample in gathered.samples) ...<Widget>[
          Padding(
            padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
            child: Text(
              sample.content,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.bodySmall,
            ),
          ),
        ],
      ],
    );
  }
}
