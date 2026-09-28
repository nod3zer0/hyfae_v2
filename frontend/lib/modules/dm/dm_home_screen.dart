import 'package:flutter/material.dart';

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

    Widget body;
    if (state.loading && state.conversations.isEmpty) {
      body = const Center(child: CircularProgressIndicator(color: HyfaeColors.accent));
    } else if (state.error != null && state.conversations.isEmpty) {
      body = Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('Error: ${state.error}',
                style: const TextStyle(color: HyfaeColors.red)),
            const SizedBox(height: 8),
            TextButton(
              onPressed: () => ref.invalidate(dmConversationsProvider),
              child: const Text('Retry'),
            ),
          ],
        ),
      );
    } else if (state.conversations.isEmpty) {
      body = const EmptyStatePlaceholder(
        message: 'No conversations yet.\n'
            'Start one from a profile or a friend request.',
        icon: Icons.chat_bubble_outline,
      );
    } else {
      body = ListView.builder(
        itemCount: state.conversations.length,
        itemBuilder: (context, index) {
          final conversation = state.conversations[index];
          return ListTile(
            leading: AvatarWidget(initials: _shortPubkey(conversation.peer), radius: 24),
            title: Text(
              conversation.peer,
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
      appBar: AppBar(title: const Text('chat')),
      body: body,
    );
  }

  // The npub spelling (kind-0-profiles ticket 03), not raw hex stubs.
  static String _shortPubkey(String pubkey) => npub.shortPubkey(pubkey);
}
