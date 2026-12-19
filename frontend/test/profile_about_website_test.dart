import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('profile header renders the author about and website', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(authorPubkey: 'artist-key'),
      responses: {
        'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
        'follow.list': {'pubkeys': <Object?>[]},
        'post.feed': {'posts': <Object?>[]},
        'profile.get': {
          'name': 'Artist',
          'avatarUrl': '',
          'about': 'Trail photos from Jeseníky',
          'website': 'https://trails.example',
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Trail photos from Jeseníky'), findsOneWidget);
    expect(find.text('https://trails.example'), findsOneWidget);
  });
}
