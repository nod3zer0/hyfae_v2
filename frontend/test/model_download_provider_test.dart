import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/model_download_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// The browser tier's download state machine (tag-suggestion ticket
/// 02, spec decision 4): every platform touchpoint is an injected
/// seam, so these tests pin the policy, not the browser.
void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues({});
    ModelDownloadController.isBrowser = () => true;
    ModelDownloadController.modelStatusProbe = () async => false;
    ModelDownloadController.fetchArtifact = () async => null;
    ModelDownloadController.deliverBytes = (_) async {};
  });

  tearDown(() {
    ModelDownloadController.isBrowser = () => kIsWeb;
    ModelDownloadController.modelStatusProbe = _failProbe;
    ModelDownloadController.fetchArtifact = _failFetch;
    ModelDownloadController.deliverBytes = _failDeliver;
  });

  ProviderContainer makeContainer() {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    return container;
  }

  test('native tier stays idle (delivery is the app bundle there)', () async {
    ModelDownloadController.isBrowser = () => false;
    final container = makeContainer();
    await container.read(modelDownloadProvider.notifier).checkOffer();
    expect(container.read(modelDownloadProvider), ModelDownloadPhase.idle);
  });

  test('model already present -> present, no prompt', () async {
    ModelDownloadController.modelStatusProbe = () async => true;
    final container = makeContainer();
    await container.read(modelDownloadProvider.notifier).checkOffer();
    expect(container.read(modelDownloadProvider), ModelDownloadPhase.present);
  });

  test('absent model -> offering, and skip persists', () async {
    final container = makeContainer();
    final controller = container.read(modelDownloadProvider.notifier);
    await controller.checkOffer();
    expect(container.read(modelDownloadProvider), ModelDownloadPhase.offering);

    await controller.skip();
    expect(container.read(modelDownloadProvider), ModelDownloadPhase.skipped);

    // A fresh container over the same (mock) prefs stays skipped —
    // the one-time prompt never re-offers itself after skip.
    final container2 = makeContainer();
    await container2.read(modelDownloadProvider.notifier).checkOffer();
    expect(container2.read(modelDownloadProvider), ModelDownloadPhase.skipped);
  });

  test('download success -> present, bytes delivered to the seam', () async {
    final List<Uint8List> delivered = [];
    ModelDownloadController.fetchArtifact = () async =>
        Uint8List.fromList([1, 2, 3]);
    ModelDownloadController.deliverBytes = (bytes) async =>
        delivered.add(bytes);

    final container = makeContainer();
    final controller = container.read(modelDownloadProvider.notifier);
    await controller.checkOffer();
    await controller.download();

    expect(container.read(modelDownloadProvider), ModelDownloadPhase.present);
    expect(delivered, hasLength(1));
    expect(delivered.single, [1, 2, 3]);
  });

  test('fetch failure -> failed, re-offerable', () async {
    ModelDownloadController.fetchArtifact = () async => null;

    final container = makeContainer();
    final controller = container.read(modelDownloadProvider.notifier);
    await controller.checkOffer();
    await controller.download();
    expect(container.read(modelDownloadProvider), ModelDownloadPhase.failed);

    controller.reoffer();
    expect(container.read(modelDownloadProvider), ModelDownloadPhase.offering);
  });

  test(
    'delivery throw -> failed (loud state, not stuck downloading)',
    () async {
      ModelDownloadController.fetchArtifact = () async =>
          Uint8List.fromList([9]);
      ModelDownloadController.deliverBytes = (_) async =>
          throw Exception('worker gone');

      final container = makeContainer();
      final controller = container.read(modelDownloadProvider.notifier);
      await controller.checkOffer();
      await controller.download();
      expect(container.read(modelDownloadProvider), ModelDownloadPhase.failed);
    },
  );
}

Future<bool> _failProbe() async => fail('probe must be injected in tests');
Future<Uint8List?> _failFetch() async =>
    fail('fetch must be injected in tests');
Future<void> _failDeliver(_) async => fail('deliver must be injected in tests');
