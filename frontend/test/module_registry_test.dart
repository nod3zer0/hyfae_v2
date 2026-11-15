// Focus mode's registry introspection (`net.modules`) against a real
// engine: optional module disabling and the 2026-11-15 discontinuation
// of wiki and fact checks. The registry never advertises dead entries,
// and a direct backend call to such an entry must reject as unknown.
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
    if (tmpDir.existsSync()) tmpDir.deleteSync(recursive: true);
  });

  void boot([List<String>? disabled]) {
    _bridge = HyfaeEventBridge(_bindings);
    // Omitting disabled entirely is material: this is how the discontinued
    // modules can be proven unavailable independently of focus mode.
    final config = jsonEncode(<String, Object?>{
      'dataDir': tmpDir.path,
      'disableBootstrapRelays': true,
      'createAccount': true,
      'password': 'module-registry-test-passphrase',
      if (disabled != null) 'disabledModules': disabled,
    });
    _bindings.init(config);
    _bridge.start();
  }

  Future<EngineEvent> ask(
    String module,
    String operation,
    int requestId,
  ) async {
    _bindings.sendJson(
      jsonEncode(
        EngineRequest(
          requestId: requestId,
          module: module,
          operation: operation,
          type: EngineOperationType.query,
        ).toJson(),
      ),
    );
    return _bridge.stream
        .firstWhere((EngineEvent e) => e.requestId == requestId)
        .timeout(const Duration(seconds: 10));
  }

  Future<List<String>> _readModules() async {
    final event = await ask(
      BackendEndpoints.netModule,
      BackendEndpoints.netModules,
      1,
    );
    expect(event.type, 'result');
    final Object? raw = event.payload['result'];
    return (raw is List<Object?> ? raw : const <Object?>[])
        .map((Object? m) => m.toString())
        .toList(growable: false);
  }

  test(
    'net.modules omits disabled modules, keeps the microblog standing',
    () async {
      boot(<String>['wiki', 'community']);
      final List<String> modules = await _readModules();
      expect(modules, isNot(contains('wiki')));
      expect(modules, isNot(contains('community')));
      expect(modules, isNot(contains('swarm')));
      expect(modules, containsAll(<String>['post', 'moderation', 'profile']));
    },
  );

  test(
    'discontinued wiki/fact checks are unavailable with no disabled config',
    () async {
      boot();
      final List<String> modules = await _readModules();
      expect(modules, isNot(contains('wiki')));
      expect(modules, isNot(contains('community')));
      expect(modules, isNot(contains('swarm')));
      expect(modules, containsAll(<String>['post', 'moderation', 'profile']));

      // Absence in a list is not enough: a direct operation must fail rather
      // than remain reachable behind a hidden tab or an implicit fallback.
      final EngineEvent wiki = await ask('wiki', 'trending', 2);
      expect(wiki.type, 'error');
      expect(wiki.payload['message']?.toString(), contains('unknown module'));
      final EngineEvent swarm = await ask('swarm', 'status', 3);
      expect(swarm.type, 'error');
      expect(swarm.payload['message']?.toString(), contains('unknown module'));
    },
  );
}

late HyfaeEventBridge _bridge;
late HyfaeBindings _bindings;
