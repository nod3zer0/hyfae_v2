import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'local_group_editor_screen.dart';

/// One local group's public author lens. The group is only a filter over
/// ordinary public posts; it has no private posting or recipient feed.
class LocalGroupDetailScreen extends ConsumerStatefulWidget {
  const LocalGroupDetailScreen({super.key, required this.groupId});

  final String groupId;

  @override
  ConsumerState<LocalGroupDetailScreen> createState() =>
      _LocalGroupDetailScreenState();
}

class _LocalGroupDetailScreenState
    extends ConsumerState<LocalGroupDetailScreen> {
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final groups = ref.watch(localGroupsProvider);
    final effectiveMembers = ref.watch(
      effectiveGroupMembersProvider(widget.groupId),
    );
    return groups.when(
      loading: () =>
          const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (Object error, _) => Scaffold(
        appBar: AppBar(),
        body: Center(child: CopyableErrorText(error.toString())),
      ),
      data: (List<LocalGroup> data) {
        LocalGroup? group;
        for (final LocalGroup candidate in data) {
          if (candidate.groupId == widget.groupId) group = candidate;
        }
        if (group == null) {
          return Scaffold(
            appBar: AppBar(),
            body: Center(child: Text(l10n.circlesLocalEmpty)),
          );
        }
        return Scaffold(
          appBar: AppBar(
            title: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(group.name),
                if (group.trustTag.isNotEmpty)
                  Text(
                    l10n.circlesSmartGroupSummary(
                      group.trustTag,
                      (group.minimumTrust * 100).round(),
                    ),
                    style: HyfaeText.caption,
                  ),
              ],
            ),
            actions: [
              IconButton(
                tooltip: l10n.circlesSave,
                icon: const Icon(Icons.edit_outlined),
                onPressed: () async {
                  final LocalGroup target = group!;
                  final saved = await Navigator.of(context).push<bool>(
                    MaterialPageRoute(
                      builder: (_) => LocalGroupEditorScreen(group: target),
                    ),
                  );
                  if (saved == true && mounted) {
                    ref.invalidate(localGroupsProvider);
                  }
                },
              ),
            ],
          ),
          body: effectiveMembers.isLoading
              ? const Center(child: CircularProgressIndicator())
              : effectiveMembers.hasError
              ? Center(
                  child: CopyableErrorText(effectiveMembers.error.toString()),
                )
              : _LensTab(members: effectiveMembers.value ?? const []),
        );
      },
    );
  }
}

/// The From group tab: the members' public posts through the ordinary
/// feed read. A tag chip row filters the read server-side by tag — the
/// filter is a public tag name, never group metadata.
class _LensTab extends ConsumerStatefulWidget {
  const _LensTab({required this.members});

  final List<String> members;

  @override
  ConsumerState<_LensTab> createState() => _LensTabState();
}

class _LensTabState extends ConsumerState<_LensTab> {
  String? _tag;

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
        final Map<String, int> tagCounts = <String, int>{};
        for (final Post post in posts) {
          for (final String tag in post.tags) {
            tagCounts[tag] = (tagCounts[tag] ?? 0) + 1;
          }
        }
        final List<String> chips = tagCounts.keys.toList()..sort();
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
                    for (final String tag in chips)
                      Padding(
                        padding: const EdgeInsets.only(
                          right: HyfaeTokens.space2,
                        ),
                        child: FilterChip(
                          label: Text(tag),
                          selected: _tag == tag,
                          onSelected: (bool selected) =>
                              setState(() => _tag = selected ? tag : null),
                        ),
                      ),
                  ],
                ),
              ),
            Expanded(
              child: posts.isEmpty
                  ? Center(child: Text(l10n.circlesLensEmpty))
                  : RefreshIndicator(
                      onRefresh: () async {
                        ref.invalidate(
                          localGroupAuthorLensProvider(
                            LocalGroupLensQuery(
                              authors: widget.members,
                              tag: _tag,
                            ),
                          ),
                        );
                      },
                      child: ListView.builder(
                        physics: const AlwaysScrollableScrollPhysics(),
                        itemCount: posts.length,
                        itemBuilder: (context, index) {
                          final Post post = posts[index];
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
                              side: const BorderSide(
                                color: HyfaeTokens.outline,
                              ),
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
                    ),
            ),
          ],
        );
      },
    );
  }
}

