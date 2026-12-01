// The Dart contract's literal-scan gate — the test backend_endpoints.dart's
// header has promised since ticket 33 ("a conformance test both checks every
// pair against BACKEND_API.json AND fails on any literal module:/operation:
// string found outside this file"). The pairing half lives in
// backend_contract_test.dart; this file is the half that never existed, which
// is why the freehand sites it now flushes out could drift while every suite
// stayed green.
//
// What counts as a violation: a `module:` or `operation:` named argument
// whose value is a string literal, anywhere in lib/ outside
// backend_endpoints.dart itself. A constant reference
// (`module: BackendEndpoints.postModule`) passes; `module: 'media'` fails.
// A variable (`operation: op`) passes the regex — the gate cannot read
// through indirection — but every call site that hands one in passes
// constants too, which review keeps honest.
//
// Allowlist: none for sends. The only tolerated near-misses are RECEIVED-op
// labels (diagnostics_store records the engine's log events with
// operation: 'log' — a string that names what arrived, never something the
// app sends), and they are listed here with the reason so a future real
// violation cannot hide behind them.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test(
    'no freehand module:/operation: literals outside the contract file',
    () {
      final List<String> violations = <String>[];
      final List<String> allowlistReasons = <String>[
        // Received-op label, not a sent request: the entry records what the
        // engine's log event carried (see diagnostics_store's own comment).
        'lib/shared/diagnostics/diagnostics_store.dart',
      ];

      final Directory lib = Directory('lib');
      final List<File> files = lib
          .listSync(recursive: true)
          .whereType<File>()
          .where(
            (FileSystemEntity f) =>
                f.path.endsWith('.dart') &&
                !f.path.endsWith('backend_endpoints.dart'),
          )
          .toList(growable: false);

      final RegExp literal = RegExp(
        "(module|operation):\\s*(['\"])(.*?)\\2",
      );
      for (final File file in files) {
        final String normalized = file.path.replaceAll('\\', '/');
        final List<String> lines = file.readAsLinesSync();
        for (int i = 0; i < lines.length; i++) {
          final RegExpMatch? match = literal.firstMatch(lines[i]);
          if (match == null) continue;
          if (allowlistReasons.contains(normalized)) continue;
          violations.add('$normalized:${i + 1}: ${lines[i].trim()}');
        }
      }

      expect(
        violations,
        isEmpty,
        reason:
            'Freehand module/operation strings defeat the one-home contract: '
            'the old engine drifted 70 ops from the backend with every suite '
            'green. Send through the BackendEndpoints constants instead — '
            'add the missing op there (and to moduleOps), not here:\n'
            '${violations.join('\n')}',
      );
    },
  );
}
