import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../../../shared/widgets/feed_video_player.dart';

/// Lazy player for decrypted circle video bytes. Native media_kit needs a
/// seekable file; the web tier uses an equivalent data URI. No plaintext is
/// written until the recipient has already decrypted the attachment.
class CirclePrivateVideo extends StatefulWidget {
  const CirclePrivateVideo({
    super.key,
    required this.bytes,
    required this.mimeType,
    this.width,
    this.height,
  });

  final Uint8List bytes;
  final String mimeType;
  final double? width;
  final double? height;

  @override
  State<CirclePrivateVideo> createState() => _CirclePrivateVideoState();
}

class _CirclePrivateVideoState extends State<CirclePrivateVideo> {
  late final Future<String> _url = _prepare();
  File? _temporary;

  Future<String> _prepare() async {
    if (kIsWeb) {
      return 'data:${widget.mimeType};base64,${base64Encode(widget.bytes)}';
    }
    final directory = await Directory.systemTemp.createTemp(
      'hyfae-circle-video',
    );
    final file = File('${directory.path}/attachment');
    await file.writeAsBytes(widget.bytes, flush: true);
    _temporary = file;
    return file.uri.toString();
  }

  @override
  void dispose() {
    final file = _temporary;
    if (file != null) {
      file.parent.delete(recursive: true).catchError((_) => file.parent);
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<String>(
      future: _url,
      builder: (context, snapshot) {
        if (!snapshot.hasData) {
          return SizedBox(
            width: widget.width,
            height: widget.height,
            child: const Center(child: CircularProgressIndicator()),
          );
        }
        return FeedVideoPlayer(
          url: snapshot.data!,
          width: widget.width,
          height: widget.height,
        );
      },
    );
  }
}
