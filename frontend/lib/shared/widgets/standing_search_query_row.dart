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

  /// A people ask (user-search ledger fix, 2026-12-09): a query row
  /// whose kinds carry no content-search kind (1 posts, 8818 wiki
  /// revisions) selects the profile-name index — the same discriminator
  /// the standing-queries read branches on (search.isNameShapedWant).
  /// Its gather is profiles; the posts-gathered expansion has nothing
  /// honest to render under it, so the row shows only its responders
  /// and the cancel.
  bool get _isPeopleAsk =>
      (widget.entry.query != null) &&
      !widget.entry.kinds.any(
        (int k) => k == 1 || k == 8818,
      );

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
          // A people ask gathers profiles, not posts: the row's evidence
          // is the responder chips above, and the lazy posts-gathered
          // expansion has nothing honest to show under it (the gather
          // read answers people wants with a count, no post samples).
          // The posts leg keeps the full row; the people leg keeps the
          // cancel only.
          if (!_isPeopleAsk) ...<Widget>[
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
                    final ScaffoldMessengerState messenger =
                        ScaffoldMessenger.of(context);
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
          ] else ...<Widget>[
            Row(
              children: <Widget>[
                Expanded(child: SizedBox.shrink()),
                TextButton(
                  onPressed: () async {
                    final ScaffoldMessengerState messenger =
                        ScaffoldMessenger.of(context);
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
          ],
          if (_expanded && !_isPeopleAsk)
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
/// row shape would show, rendered compactly here — each with its author's
/// short npub, because "answered by whom with what" is the row's whole
/// point (the owner's ask for the standing menu, 2026-12-09): a sample
/// without its author cannot be told apart from another hit of the same
/// text.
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
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  sample.content,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: HyfaeText.bodySmall,
                ),
                const SizedBox(height: 2),
                Text(
                  npub.shortPubkey(sample.authorPubkey),
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeColors.textDim,
                  ),
                ),
              ],
            ),
          ),
        ],
      ],
    );
  }
}
