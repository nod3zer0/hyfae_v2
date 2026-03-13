import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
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
            TextField(
              controller: _tagsController,
              decoration: const InputDecoration(
                hintText: 'Tags (comma separated)',
              ),
            ),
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
                            .createPost(content: text);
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
    );
  }
}
