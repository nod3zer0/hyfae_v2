import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../src/core/identity/identity_provider.dart';
import 'circle_models.dart';
import 'circle_activity_provider.dart';
import 'circle_providers.dart';
import '../feed/compose_screen.dart';
import 'circle_share_sheet.dart';
import 'widgets/circle_post_card.dart';

/// Shared-circle conversation used both by the full detail route and the
/// main-feed Circles slice. Same encrypted posts, threading, and interactions.
class SharedCircleFeedView extends ConsumerWidget {
  const SharedCircleFeedView({super.key, required this.circle});

  final CircleInfo circle;

  Future<void> _compose(
    BuildContext context,
    WidgetRef ref, {
    CirclePost? parent,
    CirclePost? boost,
  }) async {
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ComposeScreen(
          initialCircleId: circle.circleId,
          initialCircleName: circle.name,
          circleParentPost: parent,
          circleBoostPost: boost,
        ),
      ),
    );
    ref.invalidate(circleFeedProvider(circle.circleId));
    ref.invalidate(circleActivityBaseProvider);
  }

  Future<void> _boost(
    BuildContext context,
    WidgetRef ref,
    CirclePost post,
  ) async {
    try {
      await ref
          .read(circleServiceProvider)
          .boost(circleId: circle.circleId, postId: post.id);
      ref.invalidate(circleFeedProvider(circle.circleId));
      ref.invalidate(circleActivityBaseProvider);
    } catch (error) {
      if (context.mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(error.toString())));
      }
    }
  }

  Future<void> _share(
    BuildContext context,
    WidgetRef ref,
    CirclePost post,
  ) async {
    final result = await CircleShareSheet.show(
      context,
      sourceCircleId: circle.circleId,
      postId: post.id,
      outboundSharing: circle.isPublic ? 'public' : circle.outboundSharing,
    );
    if (result != null && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            result.published
                ? AppLocalizations.of(context).circlesShared
                : AppLocalizations.of(context).circlesShareOffline,
          ),
        ),
      );
    }
  }

  List<CirclePost> _descendants(
    String parentId,
    Map<String, List<CirclePost>> byParent,
  ) {
    return [
      for (final reply in byParent[parentId] ?? const <CirclePost>[]) ...[
        reply,
        ..._descendants(reply.id, byParent),
      ],
    ];
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final self = ref.watch(identityProvider).value?['pubkey'] as String? ?? '';
    final canWrite = circle.canWriteFor(self);
    final feed = ref.watch(circleFeedProvider(circle.circleId));
    return feed.when(
      skipError: feed.hasValue,
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (Object error, _) =>
          Center(child: CopyableErrorText(error.toString())),
      data: (List<CirclePost> posts) {
        if (posts.isEmpty) {
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space4),
              child: Text(l10n.circlesFeedEmpty, style: HyfaeText.bodySmall),
            ),
          );
        }
        final byId = {for (final post in posts) post.id: post};
        final byParent = <String, List<CirclePost>>{};
        for (final post in posts) {
          if (post.parentId.isNotEmpty) {
            byParent.putIfAbsent(post.parentId, () => []).add(post);
          }
        }
        final roots = posts.where(
          (post) => post.parentId.isEmpty || !byId.containsKey(post.parentId),
        );
        return Column(
          children: [
            for (final post in roots)
              CirclePostCard.fromPost(
                post,
                header: l10n.circlesPostTab,
                quotedPost:
                    byId[post.quoteId.isNotEmpty
                        ? post.quoteId
                        : post.repostOf],
                replies: _descendants(post.id, byParent),
                onReply: canWrite
                    ? (target) => _compose(context, ref, parent: target)
                    : null,
                onBoost: canWrite
                    ? (target) => _boost(context, ref, target)
                    : null,
                onQuote: canWrite
                    ? (target) => _compose(context, ref, boost: target)
                    : null,
                onShare: (target) => _share(context, ref, target),
                canRate: canWrite,
                isPublic: circle.isPublic,
              ),
          ],
        );
      },
    );
  }
}
