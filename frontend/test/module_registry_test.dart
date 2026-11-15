// Focus mode's registry introspection (`net.modules`): the engine's
// standing module IDs, the ONE source of truth the frontend consults
// to hide disabled modules' surfaces. Boots the REAL engine (the .so
// ffi_test loads) with wiki and community disabled — the owner's
// focus experiment — and the op must not name them while the
// microblog flow stands.
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

void main() {
  late Directory tmpDir;

  setUp(() {
    final dylib = DynamicLibrary.open(
      '${Directory.current.path}/linux/libhyfae.so',
    );
    _bindings = HyfaeBindings(dylib);
    tmpDir = Directory.systemTemp.createTempSync('module_registry_test_');
  });

  tearDown(() async {
    await _bridge.close();
    _bindings.shutdown();
    if (tmpDir.existsSync()) {
      tmpDir.deleteSync(recursive: true);
    }
  });

  test(
    'net.modules omits disabled modules, keeps the microblog standing',
    () async {
      _bridge = HyfaeEventBridge(_bindings);
      // The focus-mode gate (disabledModules): wiki and community (fact
      // checks) off — the owner's focus experiment. The same hermetic
      // flags ffi_test uses: no real relays, a provisioned account.
      final config = jsonEncode(<String, Object?>{
        'dataDir': tmpDir.path,
        'disableBootstrapRelays': true,
        'createAccount': true,
        'password': 'module-registry-test-passphrase',
        'disabledModules': <String>['wiki', 'community'],
      });
      _bindings.init(config);
      _bridge.start();

      const req = EngineRequest(
        requestId: 1,
        module: BackendEndpoints.netModule,
        operation: BackendEndpoints.netModules,
        type: EngineOperationType.query,
      );
      _bindings.sendJson(jsonEncode(req.toJson()));

      final event = await _bridge.stream
          .firstWhere((EngineEvent e) => e.requestId == 1)
          .timeout(const Duration(seconds: 10));

      expect(
        event.type,
        'result',
        reason: 'the modules op must answer, not error',
      );
      // The Go op returns a bare []string; the Dart event bridge wraps a
      // bare-list payload under 'result' (backend_contracts.dart:59 —
      // the same convention swarm's mediaCached/statsCommunity use).
      final Object? raw = event.payload['result'];
      final List<Object?> rows = raw is List ? raw : <Object?>[];
      final List<String> modules = rows
          .map((Object? m) => m.toString())
          .toList(growable: false);
      expect(
        modules,
        isNot(contains('wiki')),
        reason: 'the disabled wiki module must be absent from the registry',
      );
      expect(
        modules,
        isNot(contains('community')),
        reason: 'the disabled community (fact-check) module must be absent',
      );
      expect(
        modules,
        containsAll(<String>['post', 'moderation', 'profile']),
        reason: 'the microblog flow must stand alone',
      );
    },
  );
}

late HyfaeEventBridge _bridge;
late HyfaeBindings _bindings;
