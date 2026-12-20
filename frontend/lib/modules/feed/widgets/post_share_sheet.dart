import 'package:flutter/material.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:share_plus/share_plus.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/models/post.dart';
import '../../../shared/providers/relay_map_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/nostr_event_link.dart';
import '../../../shared/utils/media_downloader.dart';
import '../../../shared/utils/shared_event_uri.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/widgets/person_mention_picker.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../../src/core/ffi/hyfae_engine.dart';
import '../../dm/dm_chat_screen.dart';
import '../../circles/circle_share_sheet.dart';

Future<String> createPostShareLink(HyfaeEngine engine, Post post) async {
  var hints = <String>[];
  try {
    final payload = await engine.query(
      module: BackendEndpoints.relayModule,
      operation: BackendEndpoints.relayMap,
      payload: const {'_priority': 'interactive'},
    );
    final map = RelayMapModel.fromJson(payload);
    hints = <String>{
      ...map.publishTargets,
      ...map.pins,
      for (final tag in map.tags)
        if (post.tags.contains(tag.tag))
          ...tag.sources.map((source) => source.relay),
    }.toList(growable: false);
  } on Exception {
    // An ID+author pointer remains useful when the relay view is unavailable.
  }
  final link = encodeNevent(post.id, author: post.author.pubkey, relays: hints);
  if (link == null) throw const FormatException('invalid post identity');
  return link;
}

String buildPostShareText(Post post, String eventLink) {
  final author = npub.encodeNpub(post.author.pubkey) ?? post.author.pubkey;
  final tags = post.tags.map((tag) => '#$tag').join(' ');
  return <String>[
    post.content.trim(),
    if (tags.isNotEmpty) tags,
    publicEventLocation(eventLink) ?? 'nostr:$eventLink',
    '— $author',
  ].where((line) => line.isNotEmpty).join('\n\n');
}

Future<void> showPostShareSheet(BuildContext context, Post post) {
  return showModalBottomSheet<void>(
    context: context,
    backgroundColor: HyfaeTokens.surface,
    isScrollControlled: true,
    builder: (_) => _PostShareSheet(post: post),
  );
}

class _PostShareSheet extends ConsumerStatefulWidget {
  const _PostShareSheet({required this.post});
  final Post post;

  @override
  ConsumerState<_PostShareSheet> createState() => _PostShareSheetState();
}

class _PostShareSheetState extends ConsumerState<_PostShareSheet> {
  late final Future<String> _link = createPostShareLink(
    ref.read(engineProvider),
    widget.post,
  );

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return SafeArea(
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.lock_outline),
              title: Text(l10n.circlesShareToCircle),
              onTap: _shareToCircle,
            ),
            ListTile(
              leading: const Icon(Icons.send_outlined),
              title: Text(l10n.postShareSendDm),
              onTap: _sendToDm,
            ),
            ListTile(
              leading: const Icon(Icons.link_outlined),
              title: Text(l10n.postShareCopyLink),
              onTap: _copyLink,
            ),
            ListTile(
              leading: const Icon(Icons.person_outline),
              title: Text(l10n.postShareCopyAuthor),
              onTap: _copyAuthor,
            ),
            ListTile(
              leading: const Icon(Icons.ios_share_outlined),
              title: Text(l10n.postShareSystem),
              subtitle: Text(l10n.postShareTextOnlyNotice),
              onTap: _shareExternally,
            ),
            if (!kIsWeb)
              for (var i = 0; i < widget.post.media.length; i++)
                if (widget.post.media[i].primaryHttpUrl != null)
                  ListTile(
                    leading: const Icon(Icons.download_outlined),
                    title: Text(l10n.postShareSaveMedia(i + 1)),
                    onTap: () => _saveMedia(i),
                  ),
          ],
        ),
      ),
    );
  }

  Future<void> _shareToCircle() async {
    final result = await CircleShareSheet.show(context, postId: widget.post.id);
    if (result == null || !mounted) return;
    Navigator.of(context).pop();
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          result.published
              ? AppLocalizations.of(context).circlesShared
              : AppLocalizations.of(context).circlesShareOffline,
        ),
      ),
    );
  }

  Future<void> _sendToDm() async {
    final link = await _link;
    if (!mounted) return;
    final person = await PersonMentionPicker.show(context);
    if (person == null || !mounted) return;
    Navigator.of(context).pop();
    await Navigator.of(context, rootNavigator: true).push(
      MaterialPageRoute<void>(
        builder: (_) => DmChatScreen(peerPubkey: person.pubkey, shareRef: link),
      ),
    );
  }

  Future<void> _copyLink() async {
    final link = await _link;
    await Clipboard.setData(
      ClipboardData(text: publicEventLocation(link) ?? 'nostr:$link'),
    );
    if (mounted) {
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context).postShareCopied)),
      );
    }
  }

  Future<void> _copyAuthor() async {
    final value =
        npub.encodeNpub(widget.post.author.pubkey) ?? widget.post.author.pubkey;
    await Clipboard.setData(ClipboardData(text: value));
    if (mounted) {
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context).postShareCopied)),
      );
    }
  }

  Future<void> _shareExternally() async {
    final link = await _link;
    await SharePlus.instance.share(
      ShareParams(text: buildPostShareText(widget.post, link)),
    );
  }

  Future<void> _saveMedia(int index) async {
    final media = widget.post.media[index];
    final url = media.primaryHttpUrl;
    if (url == null) return;
    final l10n = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final path = await downloadMediaToDisk(
      url,
      suggestedMediaFileName(sha256: media.sha256, mimeType: media.mimeType),
    );
    messenger.showSnackBar(
      SnackBar(
        content: Text(
          path == null ? l10n.mediaDownloadFailed : l10n.mediaSavedTo(path),
        ),
      ),
    );
  }
}
