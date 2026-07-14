import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/topic_autocomplete_overlay.dart';

import 'twitter_feed_provider.dart';

class TwitterComposeScreen extends ConsumerStatefulWidget {
  const TwitterComposeScreen({super.key});

  @override
  ConsumerState<TwitterComposeScreen> createState() =>
      _TwitterComposeScreenState();
}

class _TwitterComposeScreenState extends ConsumerState<TwitterComposeScreen> {
  final TextEditingController _contentController = TextEditingController();
  final TextEditingController _tagsController = TextEditingController();
  bool _posting = false;
  bool _showIntent = false;
  double _intentX = 0.0;
  double _intentY = 0.0;

  OverlayEntry? _overlayEntry;
  final LayerLink _layerLink = LayerLink();
  String _currentQuery = '';

  @override
  void initState() {
    super.initState();
    _contentController.addListener(_onTextChanged);
  }

  void _onTextChanged() {
    final text = _contentController.text;
    final selection = _contentController.selection;
    if (selection.start < 0) return;

    final cursorPosition = selection.start;
    final textBeforeCursor = text.substring(0, cursorPosition);

    final hashtagIndex = textBeforeCursor.lastIndexOf('#');
    if (hashtagIndex != -1) {
      final query = textBeforeCursor.substring(hashtagIndex + 1);
      if (!query.contains(' ')) {
        _showOverlay(query);
        return;
      }
    }
    _hideOverlay();
  }

  void _showOverlay(String query) {
    _currentQuery = query;
    if (_overlayEntry == null) {
      _overlayEntry = OverlayEntry(
        builder: (context) => TopicAutocompleteOverlay(
          query: _currentQuery,
          layerLink: _layerLink,
          onSelected: _onTopicSelected,
        ),
      );
      Overlay.of(context).insert(_overlayEntry!);
    } else {
      _overlayEntry!.markNeedsBuild();
    }
  }

  void _hideOverlay() {
    _overlayEntry?.remove();
    _overlayEntry = null;
  }

  void _onTopicSelected(String topic) {
    final text = _contentController.text;
    final selection = _contentController.selection;
    final textBeforeCursor = text.substring(0, selection.start);
    final textAfterCursor = text.substring(selection.start);

    final hashtagIndex = textBeforeCursor.lastIndexOf('#');
    final newTextBeforeCursor = textBeforeCursor.substring(0, hashtagIndex + 1) + topic + ' ';

    _contentController.text = newTextBeforeCursor + textAfterCursor;
    _contentController.selection = TextSelection.fromPosition(
      TextPosition(offset: newTextBeforeCursor.length),
    );
    _hideOverlay();
  }

  List<String> _parseTags() {
    final raw = _tagsController.text.trim();
    if (raw.isEmpty) return [];
    return raw
        .split(',')
        .map((t) => t.trim().toLowerCase())
        .where((t) => t.isNotEmpty)
        .toList();
  }

  @override
  void dispose() {
    _contentController.dispose();
    _tagsController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('compose')),
      body: Padding(
        padding: const EdgeInsets.all(16.0),
        child: SingleChildScrollView(
          child: Column(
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
                child: CompositedTransformTarget(
                  link: _layerLink,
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
              ),
              const SizedBox(height: 12),
              TextField(
                controller: _tagsController,
                decoration: const InputDecoration(
                  hintText: 'Tags (comma separated)',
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
                  onTap: _posting
                      ? null
                      : () async {
                          final String text = _contentController.text.trim();
                          if (text.isEmpty) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              const SnackBar(
                                content: Text('Write something first'),
                              ),
                            );
                            return;
                          }

                          setState(() => _posting = true);
                          final tags = _parseTags();
                          await ref
                              .read(twitterFeedProvider.notifier)
                              .createPost(
                                content: text,
                                tags: tags.isNotEmpty ? tags : null,
                                intentX: _showIntent ? _intentX : null,
                                intentY: _showIntent ? _intentY : null,
                              );
                          if (context.mounted) {
                            Navigator.of(context).pop();
                          }
                        },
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
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: HyfaeColors.accent,
                            ),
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
