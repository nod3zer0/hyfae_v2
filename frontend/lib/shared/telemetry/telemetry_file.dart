/// Conditional export so the WASM build never compiles `dart:io` or the
/// plugin lookup: native tiers get the real pending file, the browser tier
/// gets the memory-only stub. What each of them promises is written in the
/// two implementation files.
library;

export 'telemetry_file_stub.dart' if (dart.library.io) 'telemetry_file_io.dart';
