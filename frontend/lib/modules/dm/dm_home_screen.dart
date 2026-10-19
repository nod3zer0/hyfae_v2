import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/utils/npub.dart' as npub;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/empty_state_placeholder.dart';
import 'dm_chat_screen.dart';
import 'dm_provider.dart';

/// The DM tab (ticket 31 phase 2): the derived conversation list — one
/// entry per peer, their most recent message, newest first. Tapping one
/// opens the thread.
class DmHomeScreen extends ConsumerWidget {
  const DmHomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(dmConversationsProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    Widget body;
    if (state.loading && state.conversations.isEmpty) {
      body = const Center(child: CircularProgressIndicator(color: HyfaeColors.accent));
    } else if (state.error != null && state.conversations.isEmpty) {
      body = Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(l10n.dmListLoadFailed(state.error.toString()),
                style: const TextStyle(color: HyfaeColors.red)),
            const SizedBox(height: 8),
            TextButton(
              onPressed: () => ref.invalidate(dmConversationsProvider),
              child: Text(l10n.commonRetry),
            ),
          ],
        ),
      );
    } else if (state.conversations.isEmpty) {
      body = EmptyStatePlaceholder(
        message: l10n.dmNoConversations,
        icon: Icons.chat_bubble_outline,
      );
    } else {
      body = ListView.builder(
        itemCount: state.conversations.length,
        itemBuilder: (context, index) {
          final conversation = state.conversations[index];
          return ListTile(
            // No name is available for a peer at this layer, so the circle
            // carries no name and draws the app's "no identity here" glyph. It
            // used to draw a fragment of the key — the same fact as the title,
            // wearing an initial's clothes.
            leading: AvatarWidget(radius: 24),
            title: Text(
              // The npub spelling, in the one row of this screen that has to
              // show a key. The helper below existed for exactly this and had
              // only ever been wired into the AVATAR, where a key is unreadable
              // by construction; the title — the row's actual identity slot —
              // was left as 64 characters of raw hex, ellipsised to a prefix
              // that cannot be compared with anything.
              _shortPubkey(conversation.peer),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontFamily: 'monospace', fontSize: 13),
            ),
            subtitle: Text(
              conversation.lastMessage.content,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => DmChatScreen(peerPubkey: conversation.peer),
              ),
            ),
          );
        },
      );
    }

    return Scaffold(
      appBar: AppBar(title: Text(l10n.dmHomeTitle)),
      body: body,
    );
  }

  // The npub spelling (kind-0-profiles ticket 03), not raw hex stubs.
  static String _shortPubkey(String pubkey) => npub.shortPubkey(pubkey);
}
