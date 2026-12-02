import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/theme/hyfae_tokens.dart';
import '../../trust/rating_service.dart';

/// The friend-split badge's data for one post (rating.friendAgreements
/// — subjective-logic ticket 09). The operation name is a retained wire
/// compatibility name; its rows are the people this reader follows.
/// autoDispose: the badge is read-context only, nothing here is worth
/// caching across screens.
final friendSplitProvider = FutureProvider.autoDispose
    .family<FriendSplit?, String>((ref, postId) {
      return RatingService.friendSplit(
        engine: ref.read(engineProvider),
        postId: postId,
      );
    });

/// The friend-split badge under a post (subjective-logic ticket 09):
/// one quiet line reporting THIS READER's own perception of conflict
/// among followed people's real stated stances — split / consensus / thin
/// — plus, when the (self, rater) legs say so, the flavor line naming
/// a usual dissenter on the reader's side.
///
/// Placement is the thread view under the post card, deliberately not
/// the rating sheet: surfacing "people you follow think X" while the user
/// is mid-rating would bias the very stance the badge reports on
/// (anchoring). The ADR 0009 rule holds for the badge as for the list
/// it explains: it aggregates the reader's perception, never predicts
/// anyone. Loading and error render nothing — an auxiliary signal,
/// never a blocking state.
class FriendSplitBadge extends ConsumerWidget {
  const FriendSplitBadge({super.key, required this.postId});

  final String postId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<FriendSplit?> split = ref.watch(
      friendSplitProvider(postId),
    );
    return split.maybeWhen(
      data: (FriendSplit? data) => data == null
          ? const SizedBox.shrink()
          : _FriendSplitLine(split: data),
      orElse: () => const SizedBox.shrink(),
    );
  }
}

class _FriendSplitLine extends StatelessWidget {
  const _FriendSplitLine({required this.split});

  final FriendSplit split;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final (IconData icon, String line) = switch (split.state) {
      FriendSplit.stateSplit => (Icons.balance, l10n.friendSplitSplit),
      FriendSplit.stateConsensus => (
        Icons.people_alt_outlined,
        l10n.friendSplitConsensus,
      ),
      _ => (Icons.forum_outlined, l10n.friendSplitThin),
    };
    final String? flavor = split.dissentersApproving.isEmpty
        ? null
        : l10n.friendSplitDissenterApproves(split.dissentersApproving.length);

    return Container(
      width: double.infinity,
      margin: const EdgeInsets.fromLTRB(16, 8, 16, 0),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Semantics(
        container: true,
        label: flavor == null ? line : '$line $flavor',
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(icon, size: 16, color: HyfaeTokens.textSecondary),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    line,
                    style: HyfaeText.body.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                ),
              ],
            ),
            if (flavor != null) ...[
              const SizedBox(height: 4),
              Text(flavor, style: HyfaeText.caption),
            ],
          ],
        ),
      ),
    );
  }
}
