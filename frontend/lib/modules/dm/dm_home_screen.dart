import 'package:flutter/material.dart';

import '../../shared/widgets/empty_state_placeholder.dart';

/// Honest placeholder (ticket 31, phase 1).
///
/// The v3 engine has no chat module: every `chat.*` call the old screens made
/// hit an unknown module and failed. The tab stays mounted (batch decision),
/// but the screen says so instead of rendering a chat UI that cannot send,
/// receive, or list anything. Phase 2 ports DM properly (NIP-59 or P2P,
/// pending ticket 32's push transport) and replaces this placeholder.
class DmHomeScreen extends StatelessWidget {
  const DmHomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('chat'),
      ),
      body: const EmptyStatePlaceholder(
        message:
            'Direct messages are not yet available on the new engine.\n'
            'They will return in a future update.',
        icon: Icons.chat_bubble_outline,
      ),
    );
  }
}
