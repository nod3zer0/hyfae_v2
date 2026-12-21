// Encrypted QR enrollment: the devices screen's QR action seals the key under
// a NEW backup password and renders the ncryptsec as a QR; the other device's
// import form scans it and the raw blob lands in the same field a paste fills.
// What is pinned here is the seam, not the camera: the export request the QR
// screen sends, what is inside the QR payload, and that the gate's import
// treats a scanned paste exactly like a typed one.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/devices/device_qr_screen.dart';
import 'package:frontend/modules/devices/devices_screen.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/shared/widgets/qr_image_safe.dart';

import 'localized_app_harness.dart';

const String blob =
    'ncryptsec1qg9z8v3c6x2k9m4t7p1r5s0y6h3j4f2d8b0n1q7w3e5r9t2y6u';
const String longEnough = 'correct horse battery staple';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(
          const MethodChannel('plugins.flutter.io/path_provider'),
          (MethodCall call) async => '',
        );
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(
            const MethodChannel('plugins.flutter.io/path_provider'),
            null,
          );
    });
  });

  testWidgets('the QR payload is the ncryptsec and nothing else', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const DevicesScreen(),
      responses: {
        'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
        'identity.exportEncrypted': {'ncryptsec': blob},
        'sync.device': {'deviceId': 'installation-123'},
        'sync.list': {'records': <Object>[], 'conflicts': <Object>[]},
        'circle.list': {'circles': <Object>[]},
      },
      onSend: sent.add,
    );
    await tester.pumpAndSettle();

    await tester.ensureVisible(find.text(l10n.devicesShowQrAction));
    await tester.pump();
    await tester.tap(find.text(l10n.devicesShowQrAction));
    await tester.pumpAndSettle();
    expect(find.text(l10n.deviceQrTitle), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'backup password');
    await tester.tap(find.text(l10n.deviceQrShowAction));
    await tester.pumpAndSettle();

    // The export asked the engine with exactly the chosen password.
    final EngineRequest export = sent.singleWhere(
      (EngineRequest r) =>
          r.module == BackendEndpoints.identityModule &&
          r.operation == BackendEndpoints.identityExportEncrypted,
    );
    expect(export.payload['password'], 'backup password');

    // The QR is on screen, and its matrix encodes exactly the ncryptsec —
    // no plaintext social key, no password, no envelope of our own around
    // the blob the gate already validates.
    final QrImageSafe qr = tester.widget<QrImageSafe>(find.byType(QrImageSafe));
    expect(qr.data, blob);
    expect(qr.data, isNot(contains('backup password')));

    // The instructions name the other device's path, including that the
    // backup password is typed there and a passphrase is chosen there.
    expect(find.text(l10n.deviceQrInstructionsTitle), findsOneWidget);
    expect(find.text(l10n.deviceQrInstructionsBody), findsOneWidget);
    expect(find.text(l10n.deviceQrWarning), findsOneWidget);
  });

  testWidgets(
    'an empty password does not call the engine; a refusal shows inline',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const DeviceQrScreen(),
        responses: {
          'identity.exportEncrypted': {'reason': AccountReasons.weakPassphrase},
        },
        onSend: sent.add,
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text(l10n.deviceQrShowAction));
      await tester.pump();
      // The disabled-button guard: nothing goes to the engine with no password.
      expect(sent, isEmpty);

      await tester.enterText(find.byType(TextField), 'backup password');
      await tester.tap(find.text(l10n.deviceQrShowAction));
      await tester.pumpAndSettle();

      // The engine's reason is read through the same form copy the import
      // form uses, and no QR exists to scan.
      expect(sent, hasLength(1));
      expect(find.byType(QrImageSafe), findsNothing);
      expect(
        find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
        findsOneWidget,
      );
    },
  );

  testWidgets('an engine failure is reported honestly, no QR is shown', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const DeviceQrScreen(),
      failures: {
        'identity.exportEncrypted': {'reason': 'engine-down'},
      },
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'backup password');
    await tester.tap(find.text(l10n.deviceQrShowAction));
    await tester.pumpAndSettle();
    expect(find.byType(QrImageSafe), findsNothing);
    expect(find.textContaining('engine-down'), findsOneWidget);
  });

  testWidgets('a scanned blob fills the backup field and boots unchanged', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final List<BootRequest> booted = <BootRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountGate(
        failure: EngineInitException(
          stage: 'identity',
          reason: AccountReasons.noAccount,
          message: 'engine prose for a bug report',
        ),
        onBoot: (BootRequest request) async {
          booted.add(request);
          return true;
        },
      ),
      appTheme: true,
    );
    await tester.pump();
    await tester.pump();

    await tester.tap(find.text(l10n.accountGateActionHaveBackup));
    await tester.pump();

    final originalScanner = AccountGate.backupQrScanner;
    AccountGate.backupQrScanner = (_) async => '  $blob \n';
    addTearDown(() => AccountGate.backupQrScanner = originalScanner);

    // The scan action fills the same field a paste fills.
    expect(find.text(l10n.accountGateScanQrAction), findsOneWidget);
    await tester.tap(find.text(l10n.accountGateScanQrAction));
    await tester.pumpAndSettle();

    // The field shows what the scan handed back, trimmed by nothing yet —
    // the same field a paste fills, so its own validation still applies.
    final TextFormField field = tester.widget<TextFormField>(
      find.byType(TextFormField).first,
    );
    expect(field.controller!.text, '  $blob \n');

    await tester.enterText(find.byType(TextFormField).at(0), blob);
    await tester.enterText(find.byType(TextFormField).at(1), 'backup password');
    await tester.enterText(find.byType(TextFormField).at(2), longEnough);
    await tester.enterText(find.byType(TextFormField).at(3), longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    expect(booted, hasLength(1));
    expect(booted.single.ncryptsec, blob);
    expect(booted.single.ncryptsecPassword, 'backup password');
    expect(booted.single.passphrase, longEnough);
    expect(booted.single.createAccount, isFalse);
  });

  testWidgets('a scanned non-ncryptsec payload is refused like a bad paste', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final List<BootRequest> booted = <BootRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountGate(
        failure: EngineInitException(
          stage: 'identity',
          reason: AccountReasons.noAccount,
          message: 'engine prose for a bug report',
        ),
        onBoot: (BootRequest request) async {
          booted.add(request);
          return true;
        },
      ),
      appTheme: true,
    );
    await tester.pump();
    await tester.pump();

    await tester.tap(find.text(l10n.accountGateActionHaveBackup));
    await tester.pump();
    final originalScanner = AccountGate.backupQrScanner;
    AccountGate.backupQrScanner = (_) async => 'npub1notakey';
    addTearDown(() => AccountGate.backupQrScanner = originalScanner);
    await tester.tap(find.text(l10n.accountGateScanQrAction));
    await tester.pumpAndSettle();

    // Fill the remaining secrets and submit: the blob is wrong, and the
    // form must refuse without booting.
    await tester.enterText(find.byType(TextFormField).at(1), 'backup password');
    await tester.enterText(find.byType(TextFormField).at(2), longEnough);
    await tester.enterText(find.byType(TextFormField).at(3), longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    expect(booted, isEmpty);
    expect(find.text(l10n.accountGateErrorBackupMissing), findsOneWidget);
  });
}
