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
/// wasteful. Ships its own compact control bar (play/pause, seek, mute)
/// rather than media_kit's built-in overlay (`controls: null`), matching
/// how the rest of this app favors small custom controls.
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
  bool _muted = false;
  double _volumeBeforeMute = 100;
  Duration _position = Duration.zero;
  Duration _duration = Duration.zero;
  String? _error;

  @override
  void initState() {
    super.initState();
    _player = Player();
    _controller = VideoController(
      _player,
      // media_kit's default GPU texture path renders a black frame (audio
      // still plays fine) with the Impeller renderer on some Linux/Android
      // GPU drivers — this is a known media_kit/Impeller interaction, not a
      // codec or networking problem. Routing frames through a CPU copy
      // instead of a zero-copy GPU texture avoids it at some extra CPU cost,
      // which is an acceptable trade for "video is visible at all" here.
      configuration: const VideoControllerConfiguration(
        enableHardwareAcceleration: false,
      ),
    );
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
      _player.stream.position.listen((v) {
        if (mounted) setState(() => _position = v);
      }),
      _player.stream.duration.listen((v) {
        if (mounted) setState(() => _duration = v);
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
  void didUpdateWidget(covariant FeedVideoPlayer oldWidget) {
    super.didUpdateWidget(oldWidget);
    // The feed's list builds without keys, so a recycled State can be
    // handed a different post's video (the _PlaneResolvedMedia rule for
    // images) — reopen the player on a url change rather than playing
    // the old video under the new post's card.
    if (oldWidget.url != widget.url) {
      setState(() {
        _error = null;
        _position = Duration.zero;
        _duration = Duration.zero;
      });
      _player.open(Media(widget.url), play: false);
    }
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

  void _toggleMute() {
    if (_muted) {
      _player.setVolume(_volumeBeforeMute);
    } else {
      _volumeBeforeMute = _volumeBeforeMute > 0 ? _volumeBeforeMute : 100;
      _player.setVolume(0);
    }
    setState(() => _muted = !_muted);
  }

  String _formatDuration(Duration d) {
    final minutes = d.inMinutes.remainder(60).toString().padLeft(2, '0');
    final seconds = d.inSeconds.remainder(60).toString().padLeft(2, '0');
    final hours = d.inHours;
    return hours > 0 ? '$hours:$minutes:$seconds' : '$minutes:$seconds';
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
    return Stack(
      alignment: Alignment.center,
      fit: StackFit.expand,
      children: [
        GestureDetector(
          onTap: _togglePlayback,
          child: Video(controller: _controller, controls: NoVideoControls, fit: BoxFit.cover),
        ),
        if (_buffering)
          _buildBufferingIndicator()
        else if (!_playing)
          IgnorePointer(child: _buildPlayOverlay()),
        Positioned(left: 0, right: 0, bottom: 0, child: _buildControlBar()),
      ],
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

  Widget _buildControlBar() {
    final seekable = _duration > Duration.zero;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.bottomCenter,
          end: Alignment.topCenter,
          colors: [Colors.black.withValues(alpha: 0.65), Colors.transparent],
        ),
      ),
      child: Row(
        children: [
          IconButton(
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(),
            iconSize: 18,
            color: Colors.white,
            icon: Icon(_playing ? Icons.pause : Icons.play_arrow),
            onPressed: _togglePlayback,
          ),
          const SizedBox(width: 2),
          Text(
            _formatDuration(_position),
            style: const TextStyle(color: Colors.white, fontSize: 9),
          ),
          Expanded(
            child: SliderTheme(
              data: SliderTheme.of(context).copyWith(
                trackHeight: 2,
                thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 5),
                overlayShape: const RoundSliderOverlayShape(overlayRadius: 10),
                activeTrackColor: HyfaeColors.accent,
                inactiveTrackColor: Colors.white24,
                thumbColor: HyfaeColors.accent,
              ),
              child: Slider(
                value: seekable
                    ? _position.inMilliseconds
                        .clamp(0, _duration.inMilliseconds)
                        .toDouble()
                    : 0,
                max: seekable ? _duration.inMilliseconds.toDouble() : 1,
                onChanged: seekable
                    ? (v) => _player.seek(Duration(milliseconds: v.round()))
                    : null,
              ),
            ),
          ),
          Text(
            _formatDuration(_duration),
            style: const TextStyle(color: Colors.white, fontSize: 9),
          ),
          IconButton(
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(),
            iconSize: 16,
            color: Colors.white,
            icon: Icon(_muted ? Icons.volume_off : Icons.volume_up),
            onPressed: _toggleMute,
          ),
        ],
      ),
    );
  }
}
