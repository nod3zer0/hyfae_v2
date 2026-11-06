import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/widgets/network_ask_consent.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('only affirmative network-ask consent survives a reload', () async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final ProviderContainer first = ProviderContainer();
    addTearDown(first.dispose);
    final NetworkAskConsentController controller = first.read(
      networkAskConsentProvider.notifier,
    );
    await controller.pendingLoad;
    expect(
      first.read(networkAskConsentProvider),
      isFalse,
      reason: 'an absent preference never authorizes publication',
    );

    controller.accept();
    await Future<void>.delayed(Duration.zero);
    final ProviderContainer reboot = ProviderContainer();
    addTearDown(reboot.dispose);
    final NetworkAskConsentController reloaded = reboot.read(
      networkAskConsentProvider.notifier,
    );
    await reloaded.pendingLoad;
    expect(reboot.read(networkAskConsentProvider), isTrue);
  });
}
