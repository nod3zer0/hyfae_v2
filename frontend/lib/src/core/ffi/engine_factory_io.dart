// Native (linux/android/macos/windows/ios): load the cgo library and
// drive it through dart:ffi. Selected by engine_factory_stub.dart's
// conditional import; do not import directly.

import 'package:frontend/src/core/ffi/ffi_hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_loader.dart';

Future<HyfaeEngine> createEngine({BootRequest account = BootRequest.unlockExisting}) async {
  final HyfaeLibraryLoader loader = const HyfaeLibraryLoader();
  final HyfaeBindings bindings = HyfaeBindings(loader.load());
  final FfiHyfaeEngine ffiEngine = FfiHyfaeEngine(
    bindings: bindings,
    account: account,
  );
  await ffiEngine.initialize();
  return ffiEngine;
}
