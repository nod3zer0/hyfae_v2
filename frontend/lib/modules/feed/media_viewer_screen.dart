import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/providers/media_provider.dart';
import '../../src/core/ffi/media_bytes_seam.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/media_downloader.dart';
import '../../shared/widgets/feed_video_player.dart';
import 'trending_objects_provider.dart';

/// Fullscreen viewer for a post's media — pinch-zoom for images, the same
/// FeedVideoPlayer (with its controls) at full size for videos, and a
/// download action for whichever is currently shown. Opened explicitly
/// (tap on an image, or a dedicated expand icon on a video, since the video
/// tile's own tap already means play/pause) rather than reusing the small
/// feed tile's gestures.
class MediaViewerScreen extends StatefulWidget {
  const MediaViewerScreen({
    super.key,
    required this.media,
    this.initialIndex = 0,
    this.authorPubkey,
    this.onOpenObject,
    this.ephemeralHashes = const <String>{},
  });

  final List<MediaAttachment> media;
  final int initialIndex;
  final Set<String> ephemeralHashes;

  /// The post's author key, passed to the media plane as the strongest
  /// P2P holder hint. The backend still verifies the returned bytes.
  final String? authorPubkey;

  /// The objects feature's doorway (grilling Q13): when set, the
  /// toolbar gains the "More in network" action for the shown
  /// attachment's hash, popping the viewer and opening that object's
  /// feed slice in the host.
  final void Function(ObjectRef target)? onOpenObject;

  @override
  State<MediaViewerScreen> createState() => _MediaViewerScreenState();
}

class _MediaViewerScreenState extends State<MediaViewerScreen> {
  late final PageController _pageController;
  late int _index;
  bool _downloading = false;

  /// The shown attachment's hash (the objects feature's doorway
  /// operand): null when the attachment carries none — a url-only
  /// attachment is not a media object yet.
  String? get _currentHash {
    if (_index < 0 || _index >= widget.media.length) return null;
    final String? hash = widget.media[_index].sha256;
    return hash == null || hash.isEmpty ? null : hash;
  }

  @override
  void initState() {
    super.initState();
    _index = widget.initialIndex;
    _pageController = PageController(initialPage: _index);
  }

  @override
  void dispose() {
    _pageController.dispose();
    super.dispose();
  }

  Future<void> _download(MediaAttachment media) async {
    // Captured before the awaits below: the snack-bars show after them,
    // and the context would be stale by then (lint).
    final AppLocalizations l10n = AppLocalizations.of(context);
    final url = media.primaryHttpUrl;
    if (url == null || _downloading) return;

    setState(() => _downloading = true);
    try {
      final path = await downloadMediaToDisk(
        url,
        suggestedMediaFileName(sha256: media.sha256, mimeType: media.mimeType),
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            path != null ? l10n.mediaSavedTo(path) : l10n.mediaDownloadFailed,
          ),
          backgroundColor: path != null
              ? HyfaeColors.accentDim
              : HyfaeColors.red,
        ),
      );
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.mediaDownloadFailedWithReason('$e')),
          backgroundColor: HyfaeColors.red,
        ),
      );
    } finally {
      if (mounted) setState(() => _downloading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final current = widget.media[_index];
    final ephemeral = widget.ephemeralHashes.contains(current.sha256);
    final canDownload = !ephemeral && current.primaryHttpUrl != null;

    return Scaffold(
      backgroundColor: Colors.black,
      body: SafeArea(
        child: Stack(
          children: [
            PageView.builder(
              controller: _pageController,
              itemCount: widget.media.length,
              onPageChanged: (i) => setState(() => _index = i),
              itemBuilder: (context, i) => _MediaPage(
                media: widget.media[i],
                authorPubkey: widget.authorPubkey,
                ephemeral: widget.ephemeralHashes.contains(
                  widget.media[i].sha256,
                ),
              ),
            ),
            Positioned(
              top: 8,
              left: 8,
              right: 8,
              child: Row(
                children: [
                  IconButton(
                    icon: const Icon(Icons.close, color: Colors.white),
                    onPressed: () => Navigator.of(context).pop(),
                  ),
                  // The objects feature's second entry point (grilling
                  // Q13): the currently shown attachment's hash is an
                  // object, and its feed slice is one tap away. Shown
                  // only when the attachment carries a hash AND the host
                  // passed a slice opener — the viewer has no context
                  // about where to navigate on its own.
                  if (_currentHash != null && widget.onOpenObject != null)
                    IconButton(
                      tooltip: AppLocalizations.of(context).moreInNetwork,
                      icon: const Icon(
                        Icons.travel_explore,
                        color: Colors.white,
                      ),
                      onPressed: () {
                        Navigator.of(context).pop();
                        widget.onOpenObject!(
                          ObjectRef(kind: 'sha256', value: _currentHash!),
                        );
                      },
                    ),
                  if (widget.media.length > 1) ...[
                    const Spacer(),
                    Text(
                      '${_index + 1} / ${widget.media.length}',
                      style: const TextStyle(color: Colors.white, fontSize: 12),
                    ),
                  ],
                  const Spacer(),
                  IconButton(
                    icon: _downloading
                        ? const SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: Colors.white,
                            ),
                          )
                        : const Icon(
                            Icons.download_outlined,
                            color: Colors.white,
                          ),
                    onPressed: canDownload ? () => _download(current) : null,
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MediaPage extends ConsumerStatefulWidget {
  const _MediaPage({
    required this.media,
    this.authorPubkey,
    this.ephemeral = false,
  });

  final MediaAttachment media;
  final bool ephemeral;

  /// The post's author key, passed to the media plane as the strongest
  /// P2P holder hint. The backend still verifies the returned bytes.
  final String? authorPubkey;

  @override
  ConsumerState<_MediaPage> createState() => _MediaPageState();
}

class _MediaPageState extends ConsumerState<_MediaPage> {
  // Resolved once, not per rebuild: swiping pages rebuilds the page
  // children, and a fresh FutureBuilder future would re-run the plane's
  // source walk (up to the 30 s HTTP tier) on every swipe.
  late final Future<ResolvedMedia?> _resolveFuture = Future<ResolvedMedia?>(
    () async {
      final String? url = widget.media.primaryHttpUrl;
      if (url != null && !widget.ephemeral) return null;
      return ref
          .read(mediaPlaneProvider)
          .resolveRenderable(
            widget.media,
            author: widget.authorPubkey,
            ephemeral: widget.ephemeral,
          );
    },
  );

  @override
  Widget build(BuildContext context) {
    final media = widget.media;
    final primaryUrl = media.primaryHttpUrl;
    if (primaryUrl != null && !widget.ephemeral) {
      if (media.isVideo) {
        return FeedVideoPlayer(
          url: primaryUrl,
          width: double.infinity,
          height: double.infinity,
        );
      }
      return InteractiveViewer(
        minScale: 1,
        maxScale: 5,
        child: Center(
          child: Image.network(
            primaryUrl,
            fit: BoxFit.contain,
            // CORS-blocked hosts (no Access-Control-Allow-Origin) fail the
            // byte fetch; the <img> element fallback still renders them.
            webHtmlElementStrategy: WebHtmlElementStrategy.fallback,
            loadingBuilder: (context, child, progress) {
              if (progress == null) return child;
              return const Center(
                child: CircularProgressIndicator(color: HyfaeColors.accent),
              );
            },
            errorBuilder: (_, __, ___) => const Center(
              child: Icon(
                Icons.broken_image_outlined,
                color: HyfaeColors.textMuted,
                size: 40,
              ),
            ),
          ),
        ),
      );
    }

    // No url: resolve through the media plane's fixed-priority source
    // walk (local store, P2P, HTTP hints) before giving up.
    return FutureBuilder<ResolvedMedia?>(
      future: _resolveFuture,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return const Center(
            child: CircularProgressIndicator(color: HyfaeColors.accent),
          );
        }
        final ResolvedMedia? resolved = snapshot.data;
        if (resolved == null) {
          return const Center(
            child: Icon(
              Icons.cloud_off_outlined,
              color: HyfaeColors.textMuted,
              size: 40,
            ),
          );
        }
        if (media.isVideo) {
          // Bytes with no file to name play only via a blob: URL the
          // player cannot revoke — the recorded follow-up (same arm as
          // the feed card), so this tier's video miss shows the same
          // honest icon as any other miss.
          if (resolved.bytes != null) {
            return const Center(
              child: Icon(
                Icons.cloud_off_outlined,
                color: HyfaeColors.textMuted,
                size: 40,
              ),
            );
          }
          return FeedVideoPlayer(
            url: 'file://${resolved.path}',
            width: double.infinity,
            height: double.infinity,
          );
        }
        return InteractiveViewer(
          minScale: 1,
          maxScale: 5,
          child: Center(
            // The browser tier resolves to bytes, not a path (ADR 0038
            // byte door); native keeps reading the file directly.
            child: resolved.bytes != null
                ? Image.memory(
                    resolved.bytes!,
                    fit: BoxFit.contain,
                    errorBuilder: (_, __, ___) => const Center(
                      child: Icon(
                        Icons.broken_image_outlined,
                        color: HyfaeColors.textMuted,
                        size: 40,
                      ),
                    ),
                  )
                : Image.file(
                    File(resolved.path!),
                    fit: BoxFit.contain,
                    errorBuilder: (_, __, ___) => const Center(
                      child: Icon(
                        Icons.broken_image_outlined,
                        color: HyfaeColors.textMuted,
                        size: 40,
                      ),
                    ),
                  ),
          ),
        );
      },
    );
  }
}
