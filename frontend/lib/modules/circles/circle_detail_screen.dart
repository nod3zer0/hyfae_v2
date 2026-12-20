import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import '../../src/core/identity/identity_provider.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'composer_screen.dart';
import 'widgets/circle_post_card.dart';
import 'widgets/member_picker_field.dart';

/// One shared circle's detail: the roster with its epochs, the
/// add/remove member actions for an admin, and the circle's decrypted
/// feed. The member rows show keys in the npub spelling and their
/// role; the founder row is never offered a remove.
class CircleDetailScreen extends ConsumerStatefulWidget {
  const CircleDetailScreen({super.key, required this.circleId});

  final String circleId;

  @override
  ConsumerState<CircleDetailScreen> createState() => _CircleDetailScreenState();
}

class _CircleDetailScreenState extends ConsumerState<CircleDetailScreen> {
  final _newMembers = PersonMentionsController();
  bool _addingMember = false;
  bool _mutating = false;
  String? _actionError;

  @override
  void dispose() {
    _newMembers.dispose();
    super.dispose();
  }

  bool get _isAdmin {
    final String? self =
        ref.watch(identityProvider).value?['pubkey'] as String?;
    if (self == null || self.isEmpty) return false;
    final circles = ref.watch(circlesProvider).value ?? const <CircleInfo>[];
    for (final CircleInfo circle in circles) {
      if (circle.circleId != widget.circleId) continue;
      final CircleMember? own = circle.member(self);
      return own?.isAdmin ?? false;
    }
    return false;
  }

  Future<void> _addMember(CircleInfo circle) async {
    final l10n = AppLocalizations.of(context);
    if (_newMembers.pubkeys.isEmpty) return;
    final key = _newMembers.pubkeys.single;
    setState(() {
      _mutating = true;
      _actionError = null;
    });
    try {
      await ref
          .read(circleServiceProvider)
          .addMember(circleId: circle.circleId, pubkey: key);
      ref.invalidate(circlesProvider);
      ref.invalidate(circleFeedProvider(circle.circleId));
      if (mounted) {
        setState(() {
          _addingMember = false;
          _newMembers.clear();
        });
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.circlesMemberAdded)));
      }
    } catch (error) {
      if (mounted) setState(() => _actionError = error.toString());
    } finally {
      if (mounted) setState(() => _mutating = false);
    }
  }

  Future<void> _removeMember(CircleInfo circle, CircleMember member) async {
    final l10n = AppLocalizations.of(context);
    setState(() {
      _mutating = true;
      _actionError = null;
    });
    try {
      await ref
          .read(circleServiceProvider)
          .removeMember(circleId: circle.circleId, pubkey: member.pubkey);
      ref.invalidate(circlesProvider);
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.circlesMemberRemoved)));
      }
    } catch (error) {
      if (mounted) setState(() => _actionError = error.toString());
    } finally {
      if (mounted) setState(() => _mutating = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final circles = ref.watch(circlesProvider);
    return circles.when(
      loading: () =>
          const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (Object error, _) => Scaffold(
        appBar: AppBar(),
        body: Center(child: CopyableErrorText(error.toString())),
      ),
      data: (List<CircleInfo> data) {
        CircleInfo? circle;
        for (final CircleInfo candidate in data) {
          if (candidate.circleId == widget.circleId) circle = candidate;
        }
        if (circle == null) {
          return Scaffold(
            appBar: AppBar(),
            body: Center(child: Text(l10n.circlesSharedEmpty)),
          );
        }
        final bool admin = _isAdmin;
        return Scaffold(
          appBar: AppBar(title: Text(circle.name)),
          floatingActionButton: FloatingActionButton.extended(
            onPressed: () async {
              await Navigator.of(context).push<void>(
                MaterialPageRoute(
                  builder: (_) => CircleComposerScreen.circle(
                    circleId: circle!.circleId,
                    circleName: circle.name,
                  ),
                ),
              );
              final String circleId = widget.circleId;
              if (mounted) {
                ref.invalidate(circleFeedProvider(circleId));
              }
            },
            icon: const Icon(Icons.lock_outline),
            label: Text(l10n.circlesPostToCircle),
          ),
          body: ListView(
            padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  HyfaeTokens.space4,
                  HyfaeTokens.space3,
                  HyfaeTokens.space4,
                  0,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      l10n.circlesEpochsLabel(
                        circle.keyEpoch,
                        circle.membershipEpoch,
                      ),
                      style: HyfaeText.caption,
                    ),
                    const SizedBox(height: HyfaeTokens.space1),
                    Text(
                      circle.publicMailbox
                          ? l10n.circlesPublicMailboxOn
                          : l10n.circlesPublicMailboxOff,
                      style: HyfaeText.caption,
                    ),
                    const SizedBox(height: HyfaeTokens.space1),
                    Text(
                      l10n.circlesPublicMailboxHint,
                      style: HyfaeText.caption,
                    ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  HyfaeTokens.space4,
                  HyfaeTokens.space3,
                  HyfaeTokens.space4,
                  HyfaeTokens.space1,
                ),
                child: Text(l10n.circlesMembersTitle, style: HyfaeText.heading),
              ),
              for (final CircleMember member in circle.members)
                ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space4,
                  ),
                  leading: const AvatarWidget(radius: 14),
                  title: Text(
                    npub.shortPubkey(member.pubkey),
                    style: const TextStyle(
                      fontFamily: 'monospace',
                      fontSize: 13,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  subtitle: Text(member.role, style: HyfaeText.caption),
                  // The founder is not removable by anyone, so the
                  // affordance is absent rather than failing at the
                  // engine.
                  trailing: admin && member.pubkey != circle.founder
                      ? IconButton(
                          tooltip: l10n.circlesRemoveMember,
                          onPressed: _mutating
                              ? null
                              : () => _removeMember(circle!, member),
                          icon: const Icon(Icons.person_remove_outlined),
                        )
                      : null,
                ),
              if (admin)
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    HyfaeTokens.space4,
                    HyfaeTokens.space2,
                    HyfaeTokens.space4,
                    0,
                  ),
                  child: _addingMember
                      ? Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            MemberPickerField(
                              controller: _newMembers,
                              maxMembers: 1,
                              onChanged: () => setState(() {}),
                            ),
                            const SizedBox(height: HyfaeTokens.space2),
                            FilledButton.icon(
                              onPressed:
                                  _mutating || _newMembers.pubkeys.isEmpty
                                  ? null
                                  : () => _addMember(circle!),
                              icon: const Icon(Icons.check),
                              label: Text(l10n.circlesAddMember),
                            ),
                          ],
                        )
                      : OutlinedButton.icon(
                          onPressed: () => setState(() => _addingMember = true),
                          icon: const Icon(Icons.person_add_alt_outlined),
                          label: Text(l10n.circlesAddMember),
                        ),
                ),
              if (_actionError != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    HyfaeTokens.space4,
                    HyfaeTokens.space2,
                    HyfaeTokens.space4,
                    0,
                  ),
                  child: CopyableErrorText(_actionError!),
                ),
              const SizedBox(height: HyfaeTokens.space4),
              _CircleFeedSection(circle: circle),
            ],
          ),
        );
      },
    );
  }
}

class _CircleFeedSection extends ConsumerWidget {
  const _CircleFeedSection({required this.circle});

  final CircleInfo circle;

  Future<void> _compose(
    BuildContext context,
    WidgetRef ref, {
    CirclePost? parent,
    CirclePost? boost,
  }) async {
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => CircleComposerScreen.circle(
          circleId: circle.circleId,
          circleName: circle.name,
          parentPost: parent,
          boostPost: boost,
        ),
      ),
    );
    ref.invalidate(circleFeedProvider(circle.circleId));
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
    } catch (error) {
      if (context.mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(error.toString())));
      }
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
    final feed = ref.watch(circleFeedProvider(circle.circleId));
    return feed.when(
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
                onReply: (target) => _compose(context, ref, parent: target),
                onBoost: (target) => _boost(context, ref, target),
                onQuote: (target) => _compose(context, ref, boost: target),
              ),
          ],
        );
      },
    );
  }
}
