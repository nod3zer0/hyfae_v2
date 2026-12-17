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
class ProfileActivityTab extends ConsumerWidget {
  const ProfileActivityTab({super.key, this.authorPubkey});

  final String? authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String pubkey =
        authorPubkey ??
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
    final int mutuals = followingSet.intersection(followerSet).length;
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
                ),
                _ActivityStat(
                  label: l10n.profileFollowersLabel,
                  value: followers.length,
                  icon: Icons.people_alt_outlined,
                ),
                _ActivityStat(
                  label: l10n.profileMutualsLabel,
                  value: mutuals,
                  icon: Icons.swap_horiz,
                ),
                _ActivityStat(
                  label: l10n.profileRecentPostsLabel,
                  value: posts.length,
                  icon: Icons.article_outlined,
                ),
                _ActivityStat(
                  label: l10n.profileRecentRepliesLabel,
                  value: replies.length,
                  icon: Icons.reply_outlined,
                ),
              ],
            ),
          ),
        ),
        _SectionHeader(l10n.profileFollowingLabel),
        _PeopleList(
          pubkeys: following,
          mutuals: followingSet.intersection(followerSet),
          emptyText: l10n.profileNoConnections,
        ),
        _SectionHeader(l10n.profileFollowersLabel),
        _PeopleList(
          pubkeys: followers,
          mutuals: followingSet.intersection(followerSet),
          emptyText: l10n.profileNoFollowers,
        ),
        _SectionHeader(l10n.profileRecentRepliesLabel),
        if (replies.isEmpty)
          SliverPadding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            sliver: SliverToBoxAdapter(
              child: Text(l10n.profileNoReplies, style: HyfaeText.bodySmall),
            ),
          )
        else
          SliverList.builder(
            itemCount: replies.length,
            itemBuilder: (BuildContext context, int index) {
              final Post post = replies[index];
              return _ReplyTile(post: post);
            },
          ),
        const SliverToBoxAdapter(child: SizedBox(height: 80)),
      ],
    );
  }
}

class _ReplyTile extends StatelessWidget {
  const _ReplyTile({required this.post});

  final Post post;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: Material(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        child: ListTile(
          leading: const Icon(Icons.reply_outlined, color: HyfaeColors.accent),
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
  });

  final String label;
  final int value;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 104,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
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
