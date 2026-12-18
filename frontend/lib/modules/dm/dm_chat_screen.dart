import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/utils/nostr_event_link.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/widgets/quoted_post_block.dart';
import 'dm_provider.dart';

/// One direct-message thread (ticket 31 phase 2): the full history with
/// one peer, newest at the bottom, plus the composer. No local echo:
/// a message appears when the engine has stored it — a send that failed
/// never looks delivered (ticket 22's honesty rule).
class DmChatScreen extends ConsumerStatefulWidget {
  const DmChatScreen({super.key, required this.peerPubkey, this.shareRef});

  final String peerPubkey;

  /// Optional NIP-19 event pointer staged by the post share sheet.
  final String? shareRef;

  @override
  ConsumerState<DmChatScreen> createState() => _DmChatScreenState();
}

class _DmChatScreenState extends ConsumerState<DmChatScreen> {
  final _controller = TextEditingController();
  final _scrollController = ScrollController();
  late String? _pendingRef = widget.shareRef;
  bool _sending = false;

  @override
  void dispose() {
    _controller.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    // Captured before the awaits below (context use after an un-awaited
    // failure is a lint).
    final AppLocalizations l10n = AppLocalizations.of(context);
    final text = _controller.text.trim();
    final pendingRef = _pendingRef;
    if ((text.isEmpty && pendingRef == null) || _sending) {
      return;
    }
    setState(() => _sending = true);
    try {
      await ref
          .read(dmThreadProvider(widget.peerPubkey).notifier)
          .send(
            text.isEmpty ? l10n.dmSharedPost : text,
            refs: pendingRef == null ? const [] : [pendingRef],
          );
      _controller.clear();
      setState(() => _pendingRef = null);
      _jumpToBottom();
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: CopyableErrorText(l10n.dmSendFailed(e.toString()))),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _sending = false);
      }
    }
  }

  void _jumpToBottom() {
    if (!_scrollController.hasClients) {
      return;
    }
    _scrollController.animateTo(
      _scrollController.position.maxScrollExtent,
      duration: const Duration(milliseconds: 200),
      curve: Curves.easeOut,
    );
  }

  @override
  Widget build(BuildContext context) {
    final state = ref.watch(dmThreadProvider(widget.peerPubkey));
    final AppLocalizations l10n = AppLocalizations.of(context);
    // identity.whoami always resolves (the engine provisions an identity
    // at init); the AsyncValue wrapper is just the provider's shape.
    final identity = ref.watch(identityProvider).value;
    final identityPubkey = (identity?['pubkey'] as String?) ?? '';

    return Scaffold(
      appBar: AppBar(
        title: Text(
          widget.peerPubkey,
          style: const TextStyle(fontFamily: 'monospace', fontSize: 13),
        ),
      ),
      body: Column(
        children: [
          Expanded(
            child: state.loading && state.messages.isEmpty
                ? const Center(
                    child: CircularProgressIndicator(color: HyfaeColors.accent),
                  )
                : state.messages.isEmpty
                ? Center(
                    child: Text(
                      l10n.dmNoMessages,
                      style: const TextStyle(color: HyfaeColors.textDim),
                    ),
                  )
                : ListView.builder(
                    controller: _scrollController,
                    itemCount: state.messages.length,
                    itemBuilder: (context, index) {
                      final message = state.messages[index];
                      final mine = message.author == identityPubkey;
                      return _MessageBubble(message: message, mine: mine);
                    },
                  ),
          ),
          if (_pendingRef != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 8, 12, 0),
              child: Row(
                children: [
                  Expanded(child: _ReferencePreview(reference: _pendingRef!)),
                  IconButton(
                    tooltip: l10n.dmRemoveAttachment,
                    onPressed: _sending
                        ? null
                        : () => setState(() => _pendingRef = null),
                    icon: const Icon(Icons.close),
                  ),
                ],
              ),
            ),
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(12, 4, 12, 8),
              child: Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _controller,
                      enabled: !_sending,
                      minLines: 1,
                      maxLines: 4,
                      textInputAction: TextInputAction.send,
                      onSubmitted: (_) => _send(),
                      decoration: InputDecoration(
                        hintText: l10n.dmMessageHint,
                        isDense: true,
                        filled: true,
                        fillColor: HyfaeColors.spore,
                        border: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(18),
                          borderSide: BorderSide.none,
                        ),
                      ),
                    ),
                  ),
                  IconButton(
                    onPressed: _sending ? null : _send,
                    icon: _sending
                        ? const SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _MessageBubble extends StatelessWidget {
  const _MessageBubble({required this.message, required this.mine});

  final DmMessage message;
  final bool mine;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
        constraints: const BoxConstraints(maxWidth: 320),
        decoration: BoxDecoration(
          color: mine ? HyfaeColors.accent : HyfaeColors.spore,
          borderRadius: BorderRadius.circular(16),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(message.content),
            for (final ref in message.refs) _ReferencePreview(reference: ref),
          ],
        ),
      ),
    );
  }
}

class _ReferencePreview extends StatelessWidget {
  const _ReferencePreview({required this.reference});

  final String reference;

  @override
  Widget build(BuildContext context) {
    final link = decodeNevent(reference);
    if (link == null) {
      return Text(
        AppLocalizations.of(context).dmInvalidReference,
        style: HyfaeText.caption,
      );
    }
    return QuotedPostBlock(quoteId: link.id, relayHints: link.relays);
  }
}
