// i18n ticket 07, seam 1: the understood-languages preference —
// persisted per device (SharedPreferences), normalized to primary
// subtags, empty by default (no filtering).
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/understood_languages_provider.dart';

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  group('UnderstoodLanguagesController', () {
    test('defaults to empty — the filter never engages unbidden', () {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      expect(container.read(understoodLanguagesProvider), isEmpty);
    });

    test('add normalizes to a lowercase primary subtag', () async {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      final UnderstoodLanguagesController controller =
          container.read(understoodLanguagesProvider.notifier);
      await controller.add(' cs-CZ ');
      expect(container.read(understoodLanguagesProvider), <String>['cs']);
    });

    test('add rejects junk with false rather than storing it', () async {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      final UnderstoodLanguagesController controller =
          container.read(understoodLanguagesProvider.notifier);
      expect(await controller.add('not a lang!'), isFalse);
      expect(container.read(understoodLanguagesProvider), isEmpty);
    });

    test('add of a language already understood is a no-op', () async {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      final UnderstoodLanguagesController controller =
          container.read(understoodLanguagesProvider.notifier);
      await controller.add('cs');
      await controller.add('cs');
      expect(container.read(understoodLanguagesProvider), <String>['cs']);
    });

    test('remove drops one language, keeping the rest', () async {
      final ProviderContainer container = ProviderContainer();
      addTearDown(container.dispose);
      final UnderstoodLanguagesController controller =
          container.read(understoodLanguagesProvider.notifier);
      await controller.add('cs');
      await controller.add('en');
      await controller.remove('cs');
      expect(container.read(understoodLanguagesProvider), <String>['en']);
    });

    test('the preference survives a fresh container (persistence)',
        () async {
      {
        final ProviderContainer container = ProviderContainer();
        addTearDown(container.dispose);
        await container
            .read(understoodLanguagesProvider.notifier)
            .add('cs');
        await container
            .read(understoodLanguagesProvider.notifier)
            .add('en');
      }
      final ProviderContainer second = ProviderContainer();
      addTearDown(second.dispose);
      // The load is async; await the controller's own pending read.
      await second
          .read(understoodLanguagesProvider.notifier)
          .pendingLoad;
      expect(second.read(understoodLanguagesProvider), <String>['cs', 'en']);
    });
  });
}
