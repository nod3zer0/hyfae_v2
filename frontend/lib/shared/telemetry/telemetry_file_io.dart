import 'dart:io';

import 'package:path_provider/path_provider.dart';

/// Native half of the telemetry pending-file pair (ticket 08's "bounded
/// local file"): one NDJSON file in the app's support directory holding the
/// batch that has not reached the collector yet. Written whole at each flush
/// attempt rather than appended per event - the file mirrors the in-memory
/// pending list at that instant, so its size is bounded by the same
/// [pendingCapacity] the list is, with no per-event write amplification.
///
/// The path is derived lazily: [TelemetryFileStore.open] must not throw on a
/// tier where path_provider has no implementation (the browser build gets
/// the stub instead, but Android without a ready support dir still must not
/// take the app down over its telemetry).
class TelemetryFileStore {
  const TelemetryFileStore._(this._path);

  final String? _path;

  /// [overridePath] is the test seam [TelemetryService.testPendingPath]:
  /// a suite observing the carry-on-start behavior against a real file
  /// passes an absolute path here instead of letting path_provider name the
  /// app's real support directory.
  static Future<TelemetryFileStore> open({String? overridePath}) async {
    if (overridePath != null) return TelemetryFileStore._(overridePath);
    try {
      final Directory base = await getApplicationSupportDirectory();
      return TelemetryFileStore._('${base.path}/telemetry_pending.ndjson');
    } on Object {
      return const TelemetryFileStore._(null);
    }
  }

  File get _file => File(_path!);

  /// The previous run's unsent batch, if any. A missing file is the normal
  /// answer (first run, or a collector that has never been unreachable).
  Future<List<String>> readPendingLines() async {
    if (_path == null) return const <String>[];
    try {
      if (!await _file.exists()) return const <String>[];
      final List<String> lines = await _file.readAsLines();
      return lines.where((String l) => l.trim().isNotEmpty).toList();
    } on Object {
      return const <String>[];
    }
  }

  Future<void> writePendingLines(List<String> lines) async {
    if (_path == null) return;
    try {
      await _file.writeAsString(
        lines.isEmpty ? '' : '${lines.join('\n')}\n',
        flush: true,
      );
    } on Object {
      // Telemetry that cannot persist is telemetry, not correctness: the
      // in-memory batch still flushes, and a failing app support dir is
      // already its own incident elsewhere.
    }
  }

  Future<void> clear() async {
    if (_path == null) return;
    try {
      if (await _file.exists()) await _file.delete();
    } on Object {
      // see writePendingLines
    }
  }
}
