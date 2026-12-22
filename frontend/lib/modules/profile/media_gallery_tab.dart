import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/providers/media_labels_provider.dart';
import '../../shared/providers/media_provider.dart';
import '../../shared/providers/post_labels_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/network_ask_consent.dart';
import '../../src/core/ffi/media_bytes_seam.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/friends_feed_provider.dart';
import '../feed/media_viewer_screen.dart';
import '../moderation/content_warning_vocabulary.dart';

class MediaGalleryTab extends ConsumerWidget {
  const MediaGalleryTab({super.key, this.authorPubkey});

  final String? authorPubkey;

  AuthorPostsQuery get _query =>
      (author: authorPubkey, tag: null, mediaOnly: true);

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final posts = ref.watch(authorPostsProvider(_query));
    final l10n = AppLocalizations.of(context);
    if (posts.loading && posts.posts.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }
    return CustomScrollView(
      slivers: [
        if (posts.posts.isEmpty)
          SliverFillRemaining(
            hasScrollBody: false,
            child: Center(child: Text(l10n.profileMediaEmpty)),
          )
        else
          SliverPadding(
            padding: const EdgeInsets.all(HyfaeTokens.space2),
            sliver: SliverGrid(
              gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
                crossAxisCount: 3,
                mainAxisSpacing: HyfaeTokens.space2,
                crossAxisSpacing: HyfaeTokens.space2,
              ),
              delegate: SliverChildBuilderDelegate((context, index) {
                final post = posts.posts[index];
                return _MediaGridTile(post: post);
              }, childCount: posts.posts.length),
            ),
          ),
        if (posts.shelf.hasMore || posts.shelf.nextCursor != null)
          SliverToBoxAdapter(
            child: TextButton(
              onPressed: posts.loading ? null : () => _loadOlder(context, ref),
              child: Text(l10n.networkLoadOlderPosts),
            ),
          ),
      ],
    );
  }

  Future<void> _loadOlder(BuildContext context, WidgetRef ref) async {
    final identity = ref.read(identityProvider).value?['pubkey'] as String?;
    if (identity == null || identity.isEmpty) return;
    await ref
        .read(authorPostsProvider(_query).notifier)
        .loadMore(
          signedInPubkey: identity,
          confirm: () => confirmNetworkAsk(context, ref),
        );
  }
}

class _MediaGridTile extends ConsumerStatefulWidget {
  const _MediaGridTile({required this.post});
  final Post post;

  @override
  ConsumerState<_MediaGridTile> createState() => _MediaGridTileState();
}

class _MediaGridTileState extends ConsumerState<_MediaGridTile> {
  bool _resolveThroughPlane = false;

  @override
  Widget build(BuildContext context) {
    if (widget.post.media.isEmpty) return const SizedBox.shrink();
    final media = widget.post.media.first;
    final url = media.primaryHttpUrl;
    final hash = media.sha256;
    final asyncFlags = hash == null || hash.isEmpty
        ? null
        : ref.watch(mediaFlagsProvider(hash));
    final flags = asyncFlags?.value;
    final labelView = ref.watch(postLabelsCardProvider(widget.post.id)).value;
    final effectsEnabled = labelView?.effectsEnabled ?? true;
    final severe =
        effectsEnabled &&
        (flags?.trusted.any((label) => requiresMediaReviewValue(label.value)) ??
            false);
    final nativeHide =
        effectsEnabled &&
        labelView != null &&
        widget.post.contentWarnings.any(
          (category) => labelView.cwActionFor('cw-$category') == 'hide',
        );
    final reviewRequired =
        severe ||
        nativeHide ||
        (effectsEnabled && flags != null && flags.trusted.any(flags.hides));
    final count = widget.post.media.length;
    return InkWell(
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => MediaViewerScreen(
            media: widget.post.media,
            authorPubkey: widget.post.author.pubkey,
            ephemeralHashes: reviewRequired && hash != null && hash.isNotEmpty
                ? <String>{hash}
                : const <String>{},
          ),
        ),
      ),
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (reviewRequired ||
              (hash != null && asyncFlags?.isLoading == true && flags == null))
            Tooltip(
              message: reviewRequired
                  ? AppLocalizations.of(context).mediaReviewRequired
                  : '',
              child: ColoredBox(
                color: HyfaeTokens.surfaceHigh,
                child: Center(
                  child: Icon(
                    reviewRequired
                        ? Icons.visibility_outlined
                        : Icons.image_outlined,
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ),
            )
          else if (url != null && !_resolveThroughPlane)
            Image.network(
              url,
              fit: BoxFit.cover,
              errorBuilder: (_, __, ___) {
                WidgetsBinding.instance.addPostFrameCallback((_) {
                  if (mounted) setState(() => _resolveThroughPlane = true);
                });
                return const _MediaPlaceholder();
              },
            )
          else
            _PlaneThumb(media: media, authorPubkey: widget.post.author.pubkey),
          if (count > 1)
            Positioned(
              right: 6,
              top: 6,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: HyfaeTokens.surface.withValues(alpha: 0.9),
                  borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                ),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 6,
                    vertical: 2,
                  ),
                  child: Text('+$count', style: HyfaeText.caption),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _PlaneThumb extends ConsumerWidget {
  const _PlaneThumb({required this.media, required this.authorPubkey});
  final MediaAttachment media;
  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return FutureBuilder<ResolvedMedia?>(
      future: ref
          .read(mediaPlaneProvider)
          .resolveRenderable(media, author: authorPubkey),
      builder: (context, snapshot) {
        final resolved = snapshot.data;
        if (resolved?.path != null) {
          return Image.file(File(resolved!.path!), fit: BoxFit.cover);
        }
        if (resolved?.bytes != null) {
          return Image.memory(resolved!.bytes!, fit: BoxFit.cover);
        }
        if (snapshot.connectionState != ConnectionState.done) {
          return const Center(
            child: SizedBox(
              width: 18,
              height: 18,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          );
        }
        return const _MediaPlaceholder();
      },
    );
  }
}

class _MediaPlaceholder extends StatelessWidget {
  const _MediaPlaceholder();

  @override
  Widget build(BuildContext context) {
    return const ColoredBox(
      color: HyfaeTokens.surfaceHigh,
      child: Icon(Icons.image_outlined, color: HyfaeTokens.textSecondary),
    );
  }
}
