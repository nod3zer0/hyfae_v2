// Lazy video (feed-integrity profile-crash report): a page with many
// video cards must not allocate a native media_kit output per card.
// The player starts only on the reader's explicit play tap.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/widgets/feed_video_player.dart';
import 'package:media_kit_video/media_kit_video.dart';

void main() {
  testWidgets('an unstarted video renders a placeholder, not a player', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: FeedVideoPlayer(url: 'https://example.invalid/video.mov'),
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(FeedVideoPlayer), findsOneWidget);
    expect(find.byIcon(Icons.play_arrow), findsOneWidget);
    expect(find.byType(Video), findsNothing);
  });
}
