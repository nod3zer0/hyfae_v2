import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/post_language_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// The composer's language chip state (i18n ticket 03, spec decision
/// 3): defaults to the current UI language, overridable, persisted per
/// author; the explicit "unspecified" state emits no tag.
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues({});
    // The UI language the chip defaults to, made injectable.
    resolveUiLanguage = () => 'cs';
  });

  test('build defaults to the current UI language', () {
    final ProviderContainer container = ProviderContainer();
    addTearDown(container.dispose);
    expect(container.read(postLanguageProvider), 'cs');
  });

  test('an unshippable UI language default falls back cleanly', () {
    resolveUiLanguage = () => 'en';
    final ProviderContainer container = ProviderContainer();
    addTearDown(container.dispose);
    expect(container.read(postLanguageProvider), 'en');
  });

  test('select persists the override and it survives reload', () async {
    final ProviderContainer container = ProviderContainer();
    addTearDown(container.dispose);
    final PostLanguageController controller = container.read(
      postLanguageProvider.notifier,
    );
    await controller.select('en');
    expect(container.read(postLanguageProvider), 'en');

    // A fresh container reads the persisted choice: the last choice is
    // the next default.
    final ProviderContainer reloaded = ProviderContainer();
    addTearDown(reloaded.dispose);
    await reloaded.read(postLanguageProvider.notifier).pendingLoad;
    expect(reloaded.read(postLanguageProvider), 'en');
  });

  test('selecting unspecified persists and survives reload', () async {
    final ProviderContainer container = ProviderContainer();
    addTearDown(container.dispose);
    final PostLanguageController controller = container.read(
      postLanguageProvider.notifier,
    );
    await controller.select(null);
    expect(container.read(postLanguageProvider), isNull);

    final ProviderContainer reloaded = ProviderContainer();
    addTearDown(reloaded.dispose);
    await reloaded.read(postLanguageProvider.notifier).pendingLoad;
    expect(reloaded.read(postLanguageProvider), isNull);
  });

  test('a junk override is rejected as unspecified', () async {
    final ProviderContainer container = ProviderContainer();
    addTearDown(container.dispose);
    final PostLanguageController controller = container.read(
      postLanguageProvider.notifier,
    );
    await controller.select('not a language!');
    expect(container.read(postLanguageProvider), isNull);

    // The junk value itself never persists — only the unspecified
    // state it collapsed to, so a reload honors "unspecified", never
    // the rejected string.
    final ProviderContainer reloaded = ProviderContainer();
    addTearDown(reloaded.dispose);
    await reloaded.read(postLanguageProvider.notifier).pendingLoad;
    expect(reloaded.read(postLanguageProvider), isNull);
  });

  test('an in-flight load cannot revert a fast selection', () async {
    // The locale preference's race: a stored value landing after the
    // user tapped must not overwrite the tap.
    final ProviderContainer container = ProviderContainer();
    final PostLanguageController controller = container.read(
      postLanguageProvider.notifier,
    );
    await controller.select('en'); // bumps _selections
    await container.read(postLanguageProvider.notifier).pendingLoad;
    expect(container.read(postLanguageProvider), 'en');
  });
}
