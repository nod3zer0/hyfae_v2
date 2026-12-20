import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'circle_providers.dart';
import 'circle_share_sheet.dart';

/// Public-post author lens for a local contact group, reusable in a full
/// route or embedded in the main-feed Circles slice.
class LocalGroupLensView extends ConsumerStatefulWidget {
  const LocalGroupLensView({
    super.key,
    required this.members,
    this.shrinkWrap = false,
    this.outboundSharing = 'disabled',
  });

  final List<String> members;
  final bool shrinkWrap;
  final String outboundSharing;

  @override
  ConsumerState<LocalGroupLensView> createState() => _LocalGroupLensViewState();
}

class _LocalGroupLensViewState extends ConsumerState<LocalGroupLensView> {
  String? _tag;

  Future<void> _share(Post post) async {
    final result = await CircleShareSheet.show(
      context,
      postId: post.id,
      outboundSharing: widget.outboundSharing,
    );
    if (result != null && mounted) {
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

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final lens = ref.watch(
      localGroupAuthorLensProvider(
        LocalGroupLensQuery(authors: widget.members, tag: _tag),
      ),
    );
    return lens.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (Object error, _) =>
          Center(child: CopyableErrorText(error.toString())),
      data: (List<Post> posts) {
        final tagCounts = <String, int>{};
        for (final post in posts) {
          for (final tag in post.tags) {
            tagCounts[tag] = (tagCounts[tag] ?? 0) + 1;
          }
        }
        final chips = tagCounts.keys.toList()..sort();
        final list = posts.isEmpty
            ? Center(child: Text(l10n.circlesLensEmpty))
            : RefreshIndicator(
                onRefresh: () async {
                  ref.invalidate(
                    localGroupAuthorLensProvider(
                      LocalGroupLensQuery(authors: widget.members, tag: _tag),
                    ),
                  );
                },
                child: ListView.builder(
                  shrinkWrap: widget.shrinkWrap,
                  physics: widget.shrinkWrap
                      ? const NeverScrollableScrollPhysics()
                      : const AlwaysScrollableScrollPhysics(),
                  itemCount: posts.length,
                  itemBuilder: (context, index) {
                    final post = posts[index];
                    return Card(
                      margin: const EdgeInsets.symmetric(
                        horizontal: HyfaeTokens.space4,
                        vertical: HyfaeTokens.space2,
                      ),
                      color: HyfaeTokens.surfaceHigh,
                      elevation: 0,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(
                          HyfaeTokens.radiusMd,
                        ),
                        side: const BorderSide(color: HyfaeTokens.outline),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.all(HyfaeTokens.space3),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                AvatarWidget(
                                  radius: 14,
                                  name: post.author.nickname,
                                  url: post.author.avatarUrl,
                                ),
                                const SizedBox(width: HyfaeTokens.space2),
                                Expanded(
                                  child: Text(
                                    post.author.nickname ?? '',
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: HyfaeText.heading,
                                  ),
                                ),
                                IconButton(
                                  tooltip: AppLocalizations.of(
                                    context,
                                  ).circlesShareToCircle,
                                  onPressed: () => _share(post),
                                  icon: const Icon(Icons.share_outlined),
                                ),
                              ],
                            ),
                            const SizedBox(height: HyfaeTokens.space2),
                            Text(post.content, style: HyfaeText.body),
                          ],
                        ),
                      ),
                    );
                  },
                ),
              );
        return Column(
          children: [
            if (chips.isNotEmpty)
              SizedBox(
                height: 44,
                child: ListView(
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space4,
                  ),
                  children: [
                    for (final tag in chips)
                      Padding(
                        padding: const EdgeInsets.only(
                          right: HyfaeTokens.space2,
                        ),
                        child: FilterChip(
                          label: Text(tag),
                          selected: _tag == tag,
                          onSelected: (selected) =>
                              setState(() => _tag = selected ? tag : null),
                        ),
                      ),
                  ],
                ),
              ),
            if (widget.shrinkWrap) list else Expanded(child: list),
          ],
        );
      },
    );
  }
}
