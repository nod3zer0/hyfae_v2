import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/widgets/network_ask_consent.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/identity/identity_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

class _ConsentHarness extends StatelessWidget {
  const _ConsentHarness();

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Column(
        children: <Widget>[
          for (final NetworkAskAction action in NetworkAskAction.values)
            _ConsentProbe(action: action),
        ],
      ),
    );
  }
}

class _ConsentProbe extends ConsumerWidget {
  const _ConsentProbe({required this.action});

  final NetworkAskAction action;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return TextButton(
      onPressed: () async {
        final bool granted = await confirmNetworkAsk(
          context,
          ref,
          action: action,
        );
        if (!granted || !context.mounted) return;
        await EngineHelper.sendQuery(
          engine: ref.read(engineProvider),
          module: 'rendezvous',
          operation: 'wantlist.broadcast',
          payload: <String, Object?>{'type': action.name},
        );
      },
      child: Text('Ask ${action.name}'),
    );
  }
}

class _MutableIdentityNotifier extends IdentityNotifier {
  _MutableIdentityNotifier(this.pubkey);

  String pubkey;

  Map<String, dynamic> _identity() => <String, dynamic>{
    'pubkey': pubkey,
    'nostrNpub': 'npub1$pubkey',
  };

  @override
  Future<Map<String, dynamic>> build() async => _identity();

  void setIdentity(String nextPubkey) {
    pubkey = nextPubkey;
    state = AsyncData<Map<String, dynamic>>(_identity());
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  Future<List<EngineRequest>> pumpConsentHarness(
    WidgetTester tester, {
    List<Override> overrides = const <Override>[],
  }) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const _ConsentHarness(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'alice',
          'npub': 'npub1alice',
        },
        'rendezvous.wantlist.broadcast': <String, Object?>{
          'queryId': 'query-1',
          'handle': 'handle-1',
        },
      },
      onSend: sent.add,
      overrides: overrides,
    );
    return sent;
  }

  int publishedWants(List<EngineRequest> sent) => sent
      .where(
        (EngineRequest request) =>
            request.module == 'rendezvous' &&
            request.operation == 'wantlist.broadcast',
      )
      .length;

  test(
    'grants are scoped by action and identity and never survive a restart',
    () async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'network_ask_consent_given': true,
      });
      final ProviderContainer first = ProviderContainer();
      addTearDown(first.dispose);
      final NetworkAskConsentController controller = first.read(
        networkAskConsentProvider.notifier,
      );

      expect(first.read(networkAskConsentProvider), isEmpty);
      expect(
        controller.isGranted(
          identityPubkey: 'alice',
          action: NetworkAskAction.search,
        ),
        isFalse,
        reason: 'the legacy affirmative is not session consent',
      );

      controller.accept(
        identityPubkey: 'alice',
        action: NetworkAskAction.search,
      );
      expect(
        controller.isGranted(
          identityPubkey: 'alice',
          action: NetworkAskAction.search,
        ),
        isTrue,
      );
      for (final NetworkAskAction action in NetworkAskAction.values.where(
        (NetworkAskAction action) => action != NetworkAskAction.search,
      )) {
        expect(
          controller.isGranted(identityPubkey: 'alice', action: action),
          isFalse,
        );
      }
      expect(
        controller.isGranted(
          identityPubkey: 'bob',
          action: NetworkAskAction.search,
        ),
        isFalse,
      );

      final ProviderContainer reboot = ProviderContainer();
      addTearDown(reboot.dispose);
      expect(reboot.read(networkAskConsentProvider), isEmpty);
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(
        prefs.getKeys(),
        <String>{'network_ask_consent_given'},
        reason: 'session consent neither adds nor changes persisted state',
      );
    },
  );

  testWidgets(
    'cancel and dismissal publish nothing and approval is action-scoped',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = await pumpConsentHarness(tester);

      await tester.tap(find.text('Ask search'));
      await tester.pumpAndSettle();
      expect(find.text('Send this public request?'), findsOneWidget);
      await tester.tap(find.text('No'));
      await tester.pumpAndSettle();
      expect(publishedWants(sent), 0);

      await tester.tap(find.text('Ask search'));
      await tester.pumpAndSettle();
      await tester.tapAt(Offset.zero);
      await tester.pumpAndSettle();
      expect(find.text('Send this public request?'), findsNothing);
      expect(publishedWants(sent), 0);

      await tester.tap(find.text('Ask search'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Yes'));
      await tester.pumpAndSettle();
      expect(publishedWants(sent), 1);

      await tester.tap(find.text('Ask search'));
      await tester.pumpAndSettle();
      expect(find.text('Send this public request?'), findsNothing);
      expect(publishedWants(sent), 2);

      await tester.tap(find.text('Ask comments'));
      await tester.pumpAndSettle();
      expect(find.text('Send this public request?'), findsOneWidget);
      await tester.tap(find.text('No'));
      await tester.pumpAndSettle();
      expect(publishedWants(sent), 2);
    },
  );

  testWidgets('identity switches cannot reuse grants in the same runtime', (
    WidgetTester tester,
  ) async {
    final _MutableIdentityNotifier identity = _MutableIdentityNotifier('alice');
    final List<EngineRequest> sent = await pumpConsentHarness(
      tester,
      overrides: <Override>[identityProvider.overrideWith(() => identity)],
    );

    await tester.tap(find.text('Ask search'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Yes'));
    await tester.pumpAndSettle();
    expect(publishedWants(sent), 1);

    identity.setIdentity('bob');
    await tester.pump();
    await tester.tap(find.text('Ask search'));
    await tester.pumpAndSettle();
    expect(find.text('Send this public request?'), findsOneWidget);
    await tester.tap(find.text('Yes'));
    await tester.pumpAndSettle();
    expect(publishedWants(sent), 2);

    identity.setIdentity('alice');
    await tester.pump();
    await tester.tap(find.text('Ask search'));
    await tester.pumpAndSettle();
    expect(find.text('Send this public request?'), findsNothing);
    expect(publishedWants(sent), 3);
  });

  testWidgets('an identity switch during the dialog refuses publication', (
    WidgetTester tester,
  ) async {
    final _MutableIdentityNotifier identity = _MutableIdentityNotifier('alice');
    final List<EngineRequest> sent = await pumpConsentHarness(
      tester,
      overrides: <Override>[identityProvider.overrideWith(() => identity)],
    );

    await tester.tap(find.text('Ask wiki'));
    await tester.pumpAndSettle();
    expect(find.text('Send this public request?'), findsOneWidget);
    identity.setIdentity('bob');
    await tester.pump();
    await tester.tap(find.text('Yes'));
    await tester.pumpAndSettle();
    expect(publishedWants(sent), 0);

    await tester.tap(find.text('Ask wiki'));
    await tester.pumpAndSettle();
    expect(find.text('Send this public request?'), findsOneWidget);
    await tester.tap(find.text('No'));
    await tester.pumpAndSettle();
  });
}
