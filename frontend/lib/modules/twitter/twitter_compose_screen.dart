import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/providers/topic_provider.dart';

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

  @override
  void dispose() {
    _contentController.dispose();
    _tagSearchController.dispose();
    super.dispose();
  }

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
                          await ref
                              .read(twitterFeedProvider.notifier)
                              .createPost(
                                content: text,
                                tags: _selectedTags.isNotEmpty ? _selectedTags : null,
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
