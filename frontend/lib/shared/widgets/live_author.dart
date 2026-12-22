import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../models/profile.dart';
import '../providers/author_profiles_provider.dart';
import '../theme/app_theme.dart';
import 'avatar_widget.dart';

/// Avatar patched live from the shared author-profile cache. The fetched
/// profile wins; the content row's embedded profile is the warm fallback.
class LiveAuthorAvatar extends ConsumerWidget {
  const LiveAuthorAvatar({required this.author, super.key});

  final Profile author;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AuthorProfile profile = ref.watch(
      avatarAwareAuthorProvider(author.pubkey),
    );
    return AvatarWidget(
      url: profile.avatarUrl ?? author.avatarUrl,
      avatarCid: profile.avatarCid ?? author.avatarCid,
      avatarSha256: profile.avatarSha256 ?? author.avatarSha256,
      radius: 14,
      name: profile.name ?? author.nickname,
    );
  }
}

/// Author name patched by the same live profile events as the avatar.
class LiveAuthorName extends ConsumerWidget {
  const LiveAuthorName({required this.author, super.key});

  final Profile author;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AuthorProfile profile = ref.watch(
      authorProfileProvider(author.pubkey),
    );
    final Widget? issueMark = (profile.failed && (profile.name ?? '').isEmpty)
        ? Padding(
            padding: const EdgeInsets.only(left: 6),
            child: Text(
              AppLocalizations.of(context).networkIssueLabel,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          )
        : null;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Flexible(
          child: Text(
            profile.name ?? author.nickname ?? 'anon',
            style: HyfaeText.heading.copyWith(height: 1.2),
            overflow: TextOverflow.ellipsis,
          ),
        ),
        if (issueMark != null) issueMark,
      ],
    );
  }
}
