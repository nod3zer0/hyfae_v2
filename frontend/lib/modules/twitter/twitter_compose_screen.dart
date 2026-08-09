import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../shared/models/post.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/providers/topic_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/engine_provider.dart';

import '../../shared/providers/swarm_provider.dart';
import 'twitter_feed_provider.dart';

class TwitterComposeScreen extends ConsumerStatefulWidget {
  const TwitterComposeScreen({super.key});

  @override
  ConsumerState<TwitterComposeScreen> createState() =>
      _TwitterComposeScreenState();
}

class _TwitterComposeScreenState extends ConsumerState<TwitterComposeScreen> {
  final TextEditingController _contentController = TextEditingController();
  final TextEditingController _tagSearchController = TextEditingController();
  bool _posting = false;
  bool _showIntent = false;
  double _intentX = 0.0;
  double _intentY = 0.0;
  final List<String> _selectedTags = [];
  bool _showTagSearch = false;

  final List<XFile> _selectedMedia = [];
  final ImagePicker _picker = ImagePicker();
  StreamSubscription<EngineEvent>? _uploadSub;
  final Map<int, Completer<MediaAttachment?>> _uploadCompleters = {};
  int _requestCounter = 0;

  @override
  void dispose() {
    _contentController.dispose();
    _tagSearchController.dispose();
    _uploadSub?.cancel();
    super.dispose();
  }

  int _nextRequestId() => ++_requestCounter + DateTime.now().millisecondsSinceEpoch;

  void _addTag(String tag) {
    final normalized = tag.trim().toLowerCase();
    if (normalized.isNotEmpty && !_selectedTags.contains(normalized)) {
      setState(() {
        _selectedTags.add(normalized);
        _tagSearchController.clear();
        _showTagSearch = false;
      });
    }
  }

  void _removeTag(String tag) {
    setState(() => _selectedTags.remove(tag));
  }

  Future<void> _pickImages() async {
    final images = await _picker.pickMultiImage(
      maxWidth: 2048,
      maxHeight: 2048,
      imageQuality: 85,
    );
    if (images.isNotEmpty) {
      setState(() => _selectedMedia.addAll(images));
    }
  }

  Future<void> _takePhoto() async {
    final photo = await _picker.pickImage(
      source: ImageSource.camera,
      maxWidth: 2048,
      maxHeight: 2048,
      imageQuality: 85,
    );
    if (photo != null) {
      setState(() => _selectedMedia.add(photo));
    }
  }

  Future<void> _pickVideo() async {
    final video = await _picker.pickVideo(source: ImageSource.gallery);
    if (video != null) {
      setState(() => _selectedMedia.add(video));
    }
  }

  static const _videoExtensions = <String>{
    '.mp4', '.mov', '.webm', '.mkv', '.avi', '.m4v',
  };

  bool _isVideoFile(XFile file) {
    final path = file.path.toLowerCase();
    return _videoExtensions.any(path.endsWith);
  }

  void _removeMedia(int index) {
    setState(() => _selectedMedia.removeAt(index));
  }

  Future<List<MediaAttachment>> _uploadMedia() async {
    if (_selectedMedia.isEmpty) return [];

    final engine = ref.read(engineProvider);

    _uploadSub ??= engine.events.listen((event) {
      if (event.module == 'media' && event.operation == 'upload' && event.type == 'result') {
        final reqId = event.requestId;
        if (reqId != null && _uploadCompleters.containsKey(reqId)) {
          final url = event.payload['url']?.toString();
          final cid = event.payload['cid']?.toString();
          // Blossom may be disabled, in which case upload only returns a
          // cid/sha256 (the file is still stored locally and postable via
          // P2P) — only treat it as failed if neither is present.
          if ((url != null && url.isNotEmpty) || (cid != null && cid.isNotEmpty)) {
            _uploadCompleters[reqId]!.complete(MediaAttachment(
              url: (url != null && url.isNotEmpty) ? url : null,
              cid: (cid != null && cid.isNotEmpty) ? cid : null,
              sha256: event.payload['sha256']?.toString(),
              mimeType: event.payload['mimeType']?.toString(),
              width: event.payload['width'] is num ? (event.payload['width'] as num).toInt() : null,
              height: event.payload['height'] is num ? (event.payload['height'] as num).toInt() : null,
            ));
          } else {
            _uploadCompleters[reqId]!.complete(null);
          }
        }
      }
      if (event.module == 'media' && event.operation == 'upload' && event.type == 'error') {
        final reqId = event.requestId;
        if (reqId != null && _uploadCompleters.containsKey(reqId)) {
          _uploadCompleters[reqId]!.complete(null);
        }
      }
    });

    bool useP2P = false;
    try {
      final swarmState = await ref.read(swarmProvider.future);
      useP2P = swarmState.enabled == 'true';
    } catch (_) {}

    final results = <MediaAttachment>[];
    for (final file in _selectedMedia) {
      final reqId = _nextRequestId();
      final completer = Completer<MediaAttachment?>();
      _uploadCompleters[reqId] = completer;

      await engine.send(EngineRequest(
        requestId: reqId,
        module: 'media',
        operation: 'upload',
        type: EngineOperationType.command,
        payload: {'filePath': file.path, 'useP2P': useP2P},
      ));

      final attachment = await completer.future.timeout(
        const Duration(seconds: 30),
        onTimeout: () => null,
      );
      _uploadCompleters.remove(reqId);

      if (attachment != null) {
        results.add(attachment);
      }
    }

    return results;
  }

  Future<void> _submitPost() async {
    final String text = _contentController.text.trim();
    if (text.isEmpty && _selectedMedia.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Write something or attach media')),
      );
      return;
    }

    setState(() => _posting = true);

    try {
      final media = await _uploadMedia();

      await ref.read(twitterFeedProvider.notifier).createPost(
        content: text,
        tags: _selectedTags.isNotEmpty ? _selectedTags : null,
        intentX: _showIntent ? _intentX : null,
        intentY: _showIntent ? _intentY : null,
        media: media.isNotEmpty ? media : null,
      );

      if (mounted) {
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (mounted) {
        setState(() => _posting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Failed: $e'), backgroundColor: HyfaeColors.red),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final topics = ref.watch(topicTreeProvider);
    final query = _tagSearchController.text.toLowerCase();
    final filtered = query.isEmpty
        ? topics
        : topics.where((t) => t.contains(query)).toList();

    return Scaffold(
      appBar: AppBar(title: const Text('compose')),
      body: Padding(
        padding: const EdgeInsets.all(16.0),
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Container(
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(
                    color: HyfaeColors.borderActive,
                    width: 0.5,
                  ),
                ),
                child: TextField(
                  controller: _contentController,
                  maxLines: 6,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 12,
                    height: 1.5,
                  ),
                  decoration: const InputDecoration(
                    hintText: "What's growing?",
                    border: InputBorder.none,
                    enabledBorder: InputBorder.none,
                    focusedBorder: InputBorder.none,
                    filled: false,
                    contentPadding: EdgeInsets.zero,
                  ),
                ),
              ),

              // Media preview strip
              if (_selectedMedia.isNotEmpty) ...[
                const SizedBox(height: 8),
                SizedBox(
                  height: 80,
                  child: ListView.separated(
                    scrollDirection: Axis.horizontal,
                    itemCount: _selectedMedia.length,
                    separatorBuilder: (_, __) => const SizedBox(width: 6),
                    itemBuilder: (ctx, i) => Stack(
                      children: [
                        ClipRRect(
                          borderRadius: BorderRadius.circular(8),
                          child: _isVideoFile(_selectedMedia[i])
                              ? Container(
                                  width: 80,
                                  height: 80,
                                  color: HyfaeColors.card,
                                  alignment: Alignment.center,
                                  child: const Icon(
                                    Icons.videocam_outlined,
                                    color: HyfaeColors.textMuted,
                                  ),
                                )
                              : Image.file(
                                  File(_selectedMedia[i].path),
                                  width: 80,
                                  height: 80,
                                  fit: BoxFit.cover,
                                ),
                        ),
                        Positioned(
                          top: 2,
                          right: 2,
                          child: GestureDetector(
                            onTap: () => _removeMedia(i),
                            child: Container(
                              padding: const EdgeInsets.all(2),
                              decoration: const BoxDecoration(
                                color: Colors.black54,
                                shape: BoxShape.circle,
                              ),
                              child: const Icon(Icons.close, size: 14, color: Colors.white),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],

              // Media attach buttons
              const SizedBox(height: 8),
              Row(
                children: [
                  InkWell(
                    onTap: _pickImages,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.image_outlined, size: 14, color: HyfaeColors.textMuted),
                          SizedBox(width: 4),
                          Text('Gallery', style: TextStyle(fontSize: 11, color: HyfaeColors.textMuted)),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  InkWell(
                    onTap: _takePhoto,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.camera_alt_outlined, size: 14, color: HyfaeColors.textMuted),
                          SizedBox(width: 4),
                          Text('Camera', style: TextStyle(fontSize: 11, color: HyfaeColors.textMuted)),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  InkWell(
                    onTap: _pickVideo,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.videocam_outlined, size: 14, color: HyfaeColors.textMuted),
                          SizedBox(width: 4),
                          Text('Video', style: TextStyle(fontSize: 11, color: HyfaeColors.textMuted)),
                        ],
                      ),
                    ),
                  ),
                  if (_selectedMedia.isNotEmpty) ...[
                    const SizedBox(width: 8),
                    Text(
                      '${_selectedMedia.length} attached',
                      style: const TextStyle(fontSize: 11, color: HyfaeColors.accent),
                    ),
                  ],
                ],
              ),

              const SizedBox(height: 12),

              // Selected tags as chips
              if (_selectedTags.isNotEmpty) ...[
                Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: _selectedTags.map((tag) {
                    return Chip(
                      label: Text(
                        '#$tag',
                        style: const TextStyle(
                          color: HyfaeColors.accent,
                          fontSize: 11,
                        ),
                      ),
                      deleteIcon: const Icon(Icons.close, size: 14),
                      deleteIconColor: HyfaeColors.textMuted,
                      onDeleted: () => _removeTag(tag),
                      backgroundColor: HyfaeColors.accentDim,
                      side: BorderSide(
                        color: HyfaeColors.accent.withValues(alpha: 0.3),
                      ),
                      visualDensity: VisualDensity.compact,
                    );
                  }).toList(),
                ),
                const SizedBox(height: 8),
              ],

              // Tag search / add
              if (_showTagSearch) ...[
                TextField(
                  controller: _tagSearchController,
                  autofocus: true,
                  onChanged: (_) => setState(() {}),
                  onSubmitted: (value) {
                    if (value.trim().isNotEmpty) {
                      final normalized = value.trim().toLowerCase();
                      if (!topics.contains(normalized)) {
                        ref.read(topicTreeProvider.notifier).createTag(normalized);
                      }
                      _addTag(normalized);
                    }
                  },
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 12,
                  ),
                  decoration: InputDecoration(
                    hintText: 'Search or create tag...',
                    hintStyle: TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 12,
                    ),
                    prefixIcon: const Icon(Icons.tag, size: 16, color: HyfaeColors.textMuted),
                    suffixIcon: IconButton(
                      icon: const Icon(Icons.close, size: 16),
                      onPressed: () => setState(() {
                        _showTagSearch = false;
                        _tagSearchController.clear();
                      }),
                    ),
                    isDense: true,
                    contentPadding: const EdgeInsets.symmetric(vertical: 8, horizontal: 12),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: BorderSide(color: HyfaeColors.border),
                    ),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: BorderSide(color: HyfaeColors.border),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: BorderSide(color: HyfaeColors.accent),
                    ),
                  ),
                ),
                if (filtered.isNotEmpty || query.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Container(
                    constraints: const BoxConstraints(maxHeight: 150),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Material(
                      color: Colors.transparent,
                      child: ListView(
                        shrinkWrap: true,
                        padding: EdgeInsets.zero,
                        children: [
                          ...filtered
                              .where((t) => !_selectedTags.contains(t))
                              .take(8)
                              .map((tag) => ListTile(
                                    dense: true,
                                    visualDensity: VisualDensity.compact,
                                    title: Text(
                                      '#$tag',
                                      style: const TextStyle(
                                        color: HyfaeColors.text,
                                        fontSize: 12,
                                      ),
                                    ),
                                    onTap: () => _addTag(tag),
                                  )),
                          if (query.isNotEmpty && !topics.contains(query))
                            ListTile(
                              dense: true,
                              visualDensity: VisualDensity.compact,
                              leading: const Icon(Icons.add, size: 14, color: HyfaeColors.accent),
                              title: Text(
                                'Create #$query',
                                style: const TextStyle(
                                  color: HyfaeColors.accent,
                                  fontSize: 12,
                                ),
                              ),
                              onTap: () {
                                ref.read(topicTreeProvider.notifier).createTag(query);
                                _addTag(query);
                              },
                            ),
                        ],
                      ),
                    ),
                  ),
                ],
                const SizedBox(height: 8),
              ] else
                InkWell(
                  onTap: () => setState(() => _showTagSearch = true),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: const [
                        Icon(Icons.tag, size: 14, color: HyfaeColors.textMuted),
                        SizedBox(width: 6),
                        Text(
                          'Add tags',
                          style: TextStyle(
                            fontSize: 11,
                            color: HyfaeColors.textMuted,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),

              const SizedBox(height: 12),

              // Intent toggle
              InkWell(
                onTap: () => setState(() => _showIntent = !_showIntent),
                borderRadius: BorderRadius.circular(8),
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                  decoration: BoxDecoration(
                    color: _showIntent ? HyfaeColors.accentDim : HyfaeColors.card,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                      color: _showIntent ? HyfaeColors.accent : HyfaeColors.border,
                      width: 0.5,
                    ),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        _showIntent ? Icons.compass_calibration : Icons.compass_calibration_outlined,
                        size: 16,
                        color: _showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                      ),
                      const SizedBox(width: 6),
                      Text(
                        _showIntent ? 'Intent set' : 'Add intent',
                        style: TextStyle(
                          fontSize: 11,
                          color: _showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
              ),

              // Compass grid
              if (_showIntent) ...[
                const SizedBox(height: 12),
                CompassGrid(
                  x: _intentX,
                  y: _intentY,
                  size: 200,
                  onPositionChanged: (x, y) => setState(() {
                    _intentX = x;
                    _intentY = y;
                  }),
                ),
                const SizedBox(height: 4),
                Text(
                  'Signal your intent: playful/serious, constructive/destructive',
                  style: TextStyle(
                    fontSize: 9,
                    color: HyfaeColors.textMuted,
                  ),
                ),
              ],

              const SizedBox(height: 16),
              Align(
                alignment: Alignment.centerRight,
                child: GestureDetector(
                  onTap: _posting ? null : _submitPost,
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 5,
                    ),
                    decoration: BoxDecoration(
                      color: HyfaeColors.accentDim,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: HyfaeColors.accent,
                        width: 0.5,
                      ),
                    ),
                    child: _posting
                        ? Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              const SizedBox(
                                width: 14,
                                height: 14,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                  color: HyfaeColors.accent,
                                ),
                              ),
                              if (_selectedMedia.isNotEmpty) ...[
                                const SizedBox(width: 6),
                                Text(
                                  'Uploading...',
                                  style: TextStyle(
                                    color: HyfaeColors.accent,
                                    fontSize: 11,
                                  ),
                                ),
                              ],
                            ],
                          )
                        : const Text(
                            'Sprout',
                            style: TextStyle(
                              color: HyfaeColors.accent,
                              fontSize: 11,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
