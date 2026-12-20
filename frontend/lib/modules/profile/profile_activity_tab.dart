import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../shared/providers/saved_posts_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/post_screen.dart';
import 'network_provider.dart';
import 'profile_screen.dart';
import 'profile_service.dart';

/// The person-detail surface behind a network-map tap. Relationships
/// come from public NIP-02 lists held by this device; recent posts and
/// replies come from its note store. Neither is presented as a global
/// network census.
enum _ActivityFilter { all, following, followers, mutual, posts, replies }

class ProfileActivityTab extends ConsumerStatefulWidget {
  const ProfileActivityTab({super.key, this.authorPubkey});

  final String? authorPubkey;

  @override
  ConsumerState<ProfileActivityTab> createState() => _ProfileActivityTabState();
}

class _ProfileActivityTabState extends ConsumerState<ProfileActivityTab> {
  _ActivityFilter _filter = _ActivityFilter.all;

  void _select(_ActivityFilter filter) {
    setState(() {
      _filter = _filter == filter ? _ActivityFilter.all : filter;
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String pubkey =
        widget.authorPubkey ??
        ref.watch(identityProvider).value?['pubkey']?.toString() ??
        '';
    if (pubkey.isEmpty) {
      return const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      );
    }

    final AsyncValue<PersonFollowGraph> network = ref.watch(
      personFollowGraphProvider(pubkey),
    );
    final AsyncValue<({List<Post> posts, List<Post> comments})> content = ref
        .watch(personContentProvider(pubkey));

    final Object? error = network.error ?? content.error;
    if (error != null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text(
                l10n.profileActivityLoadFailed(error.toString()),
                style: HyfaeText.body,
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: HyfaeTokens.space3),
              TextButton.icon(
                onPressed: () {
                  ref.invalidate(personFollowGraphProvider(pubkey));
                  ref.invalidate(personContentProvider(pubkey));
                },
                icon: const Icon(Icons.refresh),
                label: Text(l10n.commonRetry),
              ),
            ],
          ),
        ),
      );
    }
    if (!network.hasValue || !content.hasValue) {
      return const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      );
    }

    final PersonFollowGraph relations = network.value!;
    final List<String> following = relations.following;
    final List<String> followers = relations.followers;
    final Set<String> followingSet = following.toSet();
    final Set<String> followerSet = followers.toSet();
    final Set<String> mutualSet = followingSet.intersection(followerSet);
    final List<Post> posts = content.value!.posts;
    final List<Post> replies = content.value!.comments;

    return CustomScrollView(
      key: PageStorageKey<String>('profile-activity-$pubkey'),
      slivers: <Widget>[
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
          sliver: SliverToBoxAdapter(
            child: Text(l10n.profileActivityScope, style: HyfaeText.caption),
          ),
        ),
        SliverPadding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          sliver: SliverToBoxAdapter(
            child: Wrap(
              spacing: 8,
              runSpacing: 8,
              children: <Widget>[
                _ActivityStat(
                  label: l10n.profileFollowingLabel,
                  value: following.length,
                  icon: Icons.person_add_alt_1_outlined,
                  selected: _filter == _ActivityFilter.following,
                  onTap: () => _select(_ActivityFilter.following),
                ),
                _ActivityStat(
                  label: l10n.profileFollowersLabel,
                  value: followers.length,
                  icon: Icons.people_alt_outlined,
                  selected: _filter == _ActivityFilter.followers,
                  onTap: () => _select(_ActivityFilter.followers),
                ),
                _ActivityStat(
                  label: l10n.profileMutualsLabel,
                  value: mutualSet.length,
                  icon: Icons.swap_horiz,
                  selected: _filter == _ActivityFilter.mutual,
                  onTap: () => _select(_ActivityFilter.mutual),
                ),
                _ActivityStat(
                  label: l10n.profileRecentPostsLabel,
                  value: posts.length,
                  icon: Icons.article_outlined,
                  selected: _filter == _ActivityFilter.posts,
                  onTap: () => _select(_ActivityFilter.posts),
                ),
                _ActivityStat(
                  label: l10n.profileRecentRepliesLabel,
                  value: replies.length,
                  icon: Icons.reply_outlined,
                  selected: _filter == _ActivityFilter.replies,
                  onTap: () => _select(_ActivityFilter.replies),
                ),
              ],
            ),
          ),
        ),
        if (_filter != _ActivityFilter.all)
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
            sliver: SliverToBoxAdapter(
              child: ActionChip(
                avatar: const Icon(Icons.close, size: 16),
                label: Text(l10n.profileActivityAll),
                onPressed: () => _select(_filter),
              ),
            ),
          ),
        ..._contentSlivers(
          l10n,
          following,
          followers,
          mutualSet,
          posts,
          replies,
        ),
        const SliverToBoxAdapter(child: SizedBox(height: 80)),
      ],
    );
  }

  List<Widget> _contentSlivers(
    AppLocalizations l10n,
    List<String> following,
    List<String> followers,
    Set<String> mutualSet,
    List<Post> posts,
    List<Post> replies,
  ) {
    switch (_filter) {
      case _ActivityFilter.following:
        return <Widget>[
          _SectionHeader(l10n.profileFollowingLabel),
          _PeopleList(
            pubkeys: following,
            mutuals: mutualSet,
            emptyText: l10n.profileNoConnections,
          ),
        ];
      case _ActivityFilter.followers:
        return <Widget>[
          _SectionHeader(l10n.profileFollowersLabel),
          _PeopleList(
            pubkeys: followers,
            mutuals: mutualSet,
            emptyText: l10n.profileNoFollowers,
          ),
        ];
      case _ActivityFilter.mutual:
        return <Widget>[
          _SectionHeader(l10n.profileMutualsLabel),
          _PeopleList(
            pubkeys: mutualSet.toList()..sort(),
            mutuals: mutualSet,
            emptyText: l10n.profileNoMutuals,
          ),
        ];
      case _ActivityFilter.posts:
        return <Widget>[
          _SectionHeader(l10n.profileRecentPostsLabel),
          ..._postSlivers(posts, l10n.profileNoPosts, Icons.article_outlined),
        ];
      case _ActivityFilter.replies:
        return <Widget>[
          _SectionHeader(l10n.profileRecentRepliesLabel),
          ..._postSlivers(replies, l10n.profileNoReplies, Icons.reply_outlined),
        ];
      case _ActivityFilter.all:
        return <Widget>[
          _SectionHeader(l10n.profileFollowingLabel),
          _PeopleList(
            pubkeys: following,
            mutuals: mutualSet,
            emptyText: l10n.profileNoConnections,
          ),
          _SectionHeader(l10n.profileFollowersLabel),
          _PeopleList(
            pubkeys: followers,
            mutuals: mutualSet,
            emptyText: l10n.profileNoFollowers,
          ),
          _SectionHeader(l10n.profileRecentRepliesLabel),
          ..._postSlivers(replies, l10n.profileNoReplies, Icons.reply_outlined),
        ];
    }
  }

  List<Widget> _postSlivers(List<Post> posts, String emptyText, IconData icon) {
    if (posts.isEmpty) {
      return <Widget>[_EmptyActivity(text: emptyText)];
    }
    return <Widget>[
      SliverList.builder(
        itemCount: posts.length,
        itemBuilder: (BuildContext context, int index) =>
            _ActivityPostTile(post: posts[index], icon: icon),
      ),
    ];
  }
}

class _EmptyActivity extends StatelessWidget {
  const _EmptyActivity({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    return SliverPadding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      sliver: SliverToBoxAdapter(child: Text(text, style: HyfaeText.bodySmall)),
    );
  }
}

class _ActivityPostTile extends StatelessWidget {
  const _ActivityPostTile({required this.post, required this.icon});

  final Post post;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: Material(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        child: ListTile(
          leading: Icon(icon, color: HyfaeColors.accent),
          title: Text(
            post.content,
            maxLines: 4,
            overflow: TextOverflow.ellipsis,
            style: HyfaeText.bodySmall,
          ),
          trailing: const Icon(Icons.chevron_right, color: HyfaeColors.textDim),
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => PostScreen(postId: post.id),
            ),
          ),
        ),
      ),
    );
  }
}

class _ActivityStat extends StatelessWidget {
  const _ActivityStat({
    required this.label,
    required this.value,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final int value;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Tooltip(
      message: l10n.profileActivityFilterTooltip(label),
      child: SizedBox(
        width: 104,
        child: Material(
          color: selected ? HyfaeColors.accentGlow : HyfaeColors.card,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(10),
            side: BorderSide(
              color: selected ? HyfaeColors.accent : HyfaeColors.border,
              width: selected ? 1 : 0.5,
            ),
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(10),
            onTap: onTap,
            child: Padding(
              padding: const EdgeInsets.all(10),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Icon(icon, size: 16, color: HyfaeColors.accent),
                  const SizedBox(height: 6),
                  Text('$value', style: HyfaeText.title),
                  const SizedBox(height: 2),
                  Text(label, style: HyfaeText.caption, maxLines: 2),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader(this.label);

  final String label;

  @override
  Widget build(BuildContext context) {
    return SliverPadding(
      padding: const EdgeInsets.fromLTRB(16, 20, 16, 8),
      sliver: SliverToBoxAdapter(child: Text(label, style: HyfaeText.label)),
    );
  }
}

class _PeopleList extends StatelessWidget {
  const _PeopleList({
    required this.pubkeys,
    required this.mutuals,
    required this.emptyText,
  });

  final List<String> pubkeys;
  final Set<String> mutuals;
  final String emptyText;

  @override
  Widget build(BuildContext context) {
    if (pubkeys.isEmpty) {
      return SliverPadding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        sliver: SliverToBoxAdapter(
          child: Text(emptyText, style: HyfaeText.bodySmall),
        ),
      );
    }
    return SliverList.builder(
      itemCount: pubkeys.length,
      itemBuilder: (BuildContext context, int index) {
        final String pubkey = pubkeys[index];
        return _PersonTile(pubkey: pubkey, mutual: mutuals.contains(pubkey));
      },
    );
  }
}

class _PersonTile extends ConsumerWidget {
  const _PersonTile({required this.pubkey, required this.mutual});

  final String pubkey;
  final bool mutual;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final Profile? profile = ref.watch(profileProvider(pubkey)).value;
    final String name = profile?.nickname ?? '';
    return ListTile(
      leading: AvatarWidget(
        url: profile?.avatarUrl?.isEmpty == false ? profile!.avatarUrl : null,
        avatarCid: profile?.avatarCid,
        avatarSha256: profile?.avatarSha256,
        radius: 20,
        name: name,
      ),
      title: Text(name.isEmpty ? npub.shortPubkey(pubkey) : name),
      subtitle: name.isEmpty ? null : Text(npub.shortPubkey(pubkey)),
      trailing: mutual
          ? Tooltip(
              message: l10n.profileMutualsLabel,
              child: const Icon(Icons.swap_horiz, color: HyfaeColors.accent),
            )
          : const Icon(Icons.chevron_right, color: HyfaeColors.textDim),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => ProfileScreen(authorPubkey: pubkey),
        ),
      ),
    );
  }
}
