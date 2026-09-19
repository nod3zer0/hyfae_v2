import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import 'dm_provider.dart';

class DmChatScreen extends ConsumerStatefulWidget {
  const DmChatScreen({
    super.key,
    required this.peer,
    required this.initial,
  });

  final String peer;
  final String initial;

  @override
  ConsumerState<DmChatScreen> createState() => _DmChatScreenState();
}

// No push listener: v3 emits no delivery for module-initiated events
// (module.MemoryNotifier is an unwired placeholder; the FFI shim sends only
// result/ack/error), so the old 'chat_update' listener was dead code. Refresh
// happens explicitly after sends, and incoming messages need ticket 32.
class _DmChatScreenState extends ConsumerState<DmChatScreen> {
  final TextEditingController _msgController = TextEditingController();
  final ScrollController _scrollController = ScrollController();

  @override
  void dispose() {
    _msgController.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _sendMessage() async {
    final text = _msgController.text.trim();
    if (text.isEmpty) return;

    try {
      // Awaited: a `chat` module that doesn't exist must fail visibly, not
      // after a 4 s wait on a response whose 'ack' type this waiter used to
      // omit — which timed out successfully and refreshed to nothing.
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: 'chat',
        operation: 'send',
        payload: {'pubkey': widget.peer, 'content': text},
      );
      _msgController.clear();
      ref.invalidate(dmMessagesProvider(widget.peer));
      ref.invalidate(dmListProvider);
      _scrollToBottom();
    } on Object catch (e) {
      // Keep the draft in the field; a message that never left the device
      // should not look like one that did.
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Message not sent: $e')),
      );
    }
  }
  
  void _scrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_scrollController.hasClients) {
        _scrollController.animateTo(
          _scrollController.position.maxScrollExtent,
          duration: const Duration(milliseconds: 300),
          curve: Curves.easeOut,
        );
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final messagesAsync = ref.watch(dmMessagesProvider(widget.peer));
    final myNpub = ref.watch(identityProvider).value?['nostrNpub'];

    return Scaffold(
      appBar: AppBar(
        title: Row(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            AvatarWidget(radius: 14, initials: widget.initial),
            const SizedBox(width: 8),
            Text(widget.peer.length > 15 ? '${widget.peer.substring(0, 12)}...' : widget.peer),
          ],
        ),
        actions: const <Widget>[
          Padding(
            padding: EdgeInsets.only(right: 16),
            child: Icon(Icons.lock_outline, size: 16, color: HyfaeColors.accent),
          )
        ],
      ),
      body: Column(
        children: <Widget>[
          Expanded(
            child: messagesAsync.when(
              data: (messages) {
                if (messages.isEmpty) {
                  return const Center(child: Text("Say hi securely!", style: TextStyle(color: HyfaeColors.textMuted)));
                }
                
                // Keep auto-scrolled
                WidgetsBinding.instance.addPostFrameCallback((_) {
                   if (_scrollController.hasClients && _scrollController.position.pixels == 0) {
                     _scrollController.jumpTo(_scrollController.position.maxScrollExtent);
                   }
                });

                return ListView.builder(
                  controller: _scrollController,
                  padding: const EdgeInsets.all(16),
                  itemCount: messages.length,
                  itemBuilder: (context, index) {
                    final msg = messages[index];
                    final bool isMe = msg.senderPub == myNpub;
                    
                    return Align(
                      alignment: isMe ? Alignment.centerRight : Alignment.centerLeft,
                      child: Container(
                        margin: const EdgeInsets.only(bottom: 8),
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                        decoration: BoxDecoration(
                          color: isMe ? HyfaeColors.spore : HyfaeColors.card,
                          borderRadius: BorderRadius.circular(12),
                          border: Border.all(
                            color: isMe ? HyfaeColors.accentDim : HyfaeColors.border,
                            width: 0.5,
                          ),
                        ),
                        child: Text(
                          msg.content,
                          style: const TextStyle(
                            color: HyfaeColors.text,
                            fontSize: 13,
                          ),
                        ),
                      ),
                    );
                  },
                );
              },
              loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
              error: (e, st) => Center(
                child: Text(
                  'Error: $e',
                  style: const TextStyle(color: HyfaeColors.red),
                ),
              ),
            ),
          ),
          Container(
            padding: const EdgeInsets.all(12),
            decoration: const BoxDecoration(
              border: Border(top: BorderSide(color: HyfaeColors.border, width: 0.5)),
            ),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: TextField(
                    controller: _msgController,
                    decoration: const InputDecoration(
                      hintText: 'End-to-end encrypted message',
                      isDense: true,
                    ),
                    onSubmitted: (_) => _sendMessage(),
                  ),
                ),
                const SizedBox(width: 8),
                IconButton(
                  icon: const Icon(Icons.send, color: HyfaeColors.accent),
                  onPressed: _sendMessage,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
