import 'dart:async';

import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../theme/app_theme.dart';

/// Plays a single video attachment inline in the feed. Uses media_kit
/// (libmpv-backed) rather than the official video_player plugin because
/// video_player has no Linux/Windows desktop implementation at all — this
/// app targets desktop as a primary platform, not just Android. media_kit
/// also exposes buffering/error state directly, which video_player's
/// Android backend (ExoPlayer) only surfaces as opaque platform exceptions.
///
/// Never autoplays — a feed can have several of these built at once, and
/// unprompted audio/bandwidth use across all of them would be jarring and
/// wasteful. Tapping toggles play/pause directly, matching how the rest of
/// this app favors small custom controls over a generic pre-built player UI
/// (controls: null / NoVideoControls disables media_kit's own overlay).
class FeedVideoPlayer extends StatefulWidget {
  const FeedVideoPlayer({
    super.key,
    required this.url,
    this.width,
    this.height,
  });

  final String url;
  final double? width;
  final double? height;

  @override
  State<FeedVideoPlayer> createState() => _FeedVideoPlayerState();
}

class _FeedVideoPlayerState extends State<FeedVideoPlayer> {
  late final Player _player;
  late final VideoController _controller;
  late final List<StreamSubscription<Object?>> _subs;

  bool _buffering = true;
  double _bufferingPercentage = 0;
  bool _playing = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _player = Player();
    _controller = VideoController(_player);
    _subs = [
      _player.stream.buffering.listen((v) {
        if (mounted) setState(() => _buffering = v);
      }),
      _player.stream.bufferingPercentage.listen((v) {
        if (mounted) setState(() => _bufferingPercentage = v);
      }),
      _player.stream.playing.listen((v) {
        if (mounted) setState(() => _playing = v);
      }),
      // media_kit reports load failures (unreachable host, unsupported
      // codec, corrupt stream, ...) here rather than throwing — without
      // this, a broken video just looks identical to one stuck buffering
      // forever.
      _player.stream.error.listen((message) {
        if (mounted) setState(() => _error = message);
      }),
    ];
    _player.open(Media(widget.url), play: false);
  }

  @override
  void dispose() {
    for (final sub in _subs) {
      sub.cancel();
    }
    _player.dispose();
    super.dispose();
  }

  void _togglePlayback() {
    if (_error != null) return;
    _playing ? _player.pause() : _player.play();
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      width: widget.width ?? double.infinity,
      height: widget.height,
      color: HyfaeColors.card,
      alignment: Alignment.center,
      child: _error != null ? _buildError() : _buildPlayer(),
    );
  }

  Widget _buildError() {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.error_outline, color: HyfaeColors.red, size: 26),
          const SizedBox(height: 6),
          Text(
            _error!,
            textAlign: TextAlign.center,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
          ),
        ],
      ),
    );
  }

  Widget _buildPlayer() {
    return GestureDetector(
      onTap: _togglePlayback,
      child: Stack(
        alignment: Alignment.center,
        fit: StackFit.expand,
        children: [
          Video(controller: _controller, controls: NoVideoControls, fit: BoxFit.cover),
          if (_buffering) _buildBufferingIndicator() else if (!_playing) _buildPlayOverlay(),
        ],
      ),
    );
  }

  Widget _buildBufferingIndicator() {
    // media_kit only reports a meaningful (0, 100) percentage while the
    // demuxer is actively filling the buffer for progressive/chunked
    // sources — 0 or 100 (already resolved either way) falls back to an
    // indeterminate spinner rather than showing a misleading fixed number.
    final showPercentage = _bufferingPercentage > 0 && _bufferingPercentage < 100;
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SizedBox(
          width: 22,
          height: 22,
          child: CircularProgressIndicator(
            strokeWidth: 2,
            color: HyfaeColors.accent,
            value: showPercentage ? _bufferingPercentage / 100 : null,
          ),
        ),
        if (showPercentage) ...[
          const SizedBox(height: 4),
          Text(
            '${_bufferingPercentage.toStringAsFixed(0)}%',
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 9),
          ),
        ],
      ],
    );
  }

  Widget _buildPlayOverlay() {
    return Container(
      padding: const EdgeInsets.all(8),
      decoration: BoxDecoration(
        color: Colors.black.withValues(alpha: 0.45),
        shape: BoxShape.circle,
      ),
      child: const Icon(Icons.play_arrow, color: Colors.white, size: 28),
    );
  }
}
