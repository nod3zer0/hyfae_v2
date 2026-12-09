// The harness's entrypoint: argument parsing and orchestration live in
// the library; this file is the `dart run` handle (tool/e2e:
//   dart run bin/wasm_e2e.dart --flow unlock_twice [--no-build] [--keep]
// ).

import 'package:wasm_e2e/wasm_e2e.dart' as harness;

Future<void> main(List<String> args) async => harness.runHarness(args);
