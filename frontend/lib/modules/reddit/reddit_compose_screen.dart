import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/topic_autocomplete_overlay.dart';
import 'reddit_providers.dart';

class RedditComposeScreen extends ConsumerStatefulWidget {
  const RedditComposeScreen({super.key});

  @override
  ConsumerState<RedditComposeScreen> createState() => _RedditComposeScreenState();
}

class _RedditComposeScreenState extends ConsumerState<RedditComposeScreen> {
  final TextEditingController _titleController = TextEditingController();
  final TextEditingController _contentController = TextEditingController();
  final TextEditingController _linkController = TextEditingController();
  bool _posting = false;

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

  @override
  void dispose() {
    _titleController.dispose();
    _contentController.dispose();
    _linkController.dispose();
    _hideOverlay();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Create post'),
        actions: [
          TextButton(
            onPressed: _posting ? null : _submit,
            child: _posting
                ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
                : const Text('Post'),
          ),
        ],
      ),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16.0),
        child: Column(
          children: <Widget>[
            TextField(
              controller: _titleController,
              decoration: const InputDecoration(labelText: 'Title'),
            ),
            const SizedBox(height: 12),
            CompositedTransformTarget(
              link: _layerLink,
              child: TextField(
                controller: _contentController,
                maxLines: 8,
                decoration: const InputDecoration(
                  labelText: 'Body',
                  hintText: 'Use # to tag topics',
                ),
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _linkController,
              decoration: const InputDecoration(labelText: 'Link (optional)'),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _submit() async {
    if (_titleController.text.isEmpty || _contentController.text.isEmpty) return;
    
    setState(() => _posting = true);
    try {
      // Logic for submitting reddit post would go here, 
      // but matching the existing Twitter pattern:
      // await ref.read(redditFeedProvider(community).notifier).createPost(...);
      
      if (mounted) Navigator.of(context).pop();
    } finally {
      if (mounted) setState(() => _posting = false);
    }
  }
}
