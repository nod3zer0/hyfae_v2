import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'story_action_provider.dart';

class StoryViewScreen extends ConsumerStatefulWidget {
  const StoryViewScreen({super.key, required this.storyId});

  final String storyId;

  @override
  ConsumerState<StoryViewScreen> createState() => _StoryViewScreenState();
}

class _StoryViewScreenState extends ConsumerState<StoryViewScreen> {
  final TextEditingController _replyController = TextEditingController();

  @override
  void dispose() {
    _replyController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final bool loading = ref.watch(storyActionProvider);
    final StoryActionController controller = ref.read(
      storyActionProvider.notifier,
    );

    return Scaffold(
      backgroundColor: Colors.black,
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            children: <Widget>[
              LinearProgressIndicator(
                value: 0.35,
                backgroundColor: Colors.white.withValues(alpha: 0.2),
                color: Colors.white,
              ),
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerRight,
                child: IconButton(
                  icon: const Icon(Icons.close, color: Colors.white),
                  onPressed: () => Navigator.of(context).pop(),
                ),
              ),
              Expanded(
                child: Center(
                  child: Text(
                    'Story ${widget.storyId}',
                    style: const TextStyle(color: Colors.white),
                  ),
                ),
              ),
              Row(
                children: <Widget>[
                  Expanded(
                    child: TextField(
                      controller: _replyController,
                      style: const TextStyle(color: Colors.white),
                      decoration: InputDecoration(
                        hintText: 'Reply to story',
                        hintStyle: TextStyle(
                          color: Colors.white.withValues(alpha: 0.7),
                        ),
                        filled: true,
                        fillColor: Colors.white.withValues(alpha: 0.1),
                        border: const OutlineInputBorder(),
                      ),
                    ),
                  ),
                  IconButton(
                    color: Colors.white,
                    icon: const Icon(Icons.send_outlined),
                    onPressed: loading
                        ? null
                        : () => controller.reply(
                            storyId: widget.storyId,
                            message: _replyController.text,
                          ),
                  ),
                  IconButton(
                    color: Colors.white70,
                    icon: const Icon(Icons.thumbs_up_down_outlined),
                    onPressed: loading
                        ? null
                        : () async {
                            final WotRatingValue? rating =
                                await WotRatingSheet.show(
                                  context,
                                  action: WotAction.like,
                                  targetPreview: PostPreviewWidget(
                                    nickname: 'Story author',
                                    contentSnippet: 'Story ${widget.storyId}',
                                  ),
                                );
                            if (!context.mounted) {
                              return;
                            }
                            await controller.react(
                              storyId: widget.storyId,
                              rating: rating?.score,
                            );
                          },
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
