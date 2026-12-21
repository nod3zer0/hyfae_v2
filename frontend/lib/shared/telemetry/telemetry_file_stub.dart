import 'package:shared_preferences/shared_preferences.dart';

/// Browser half of the pending-store pair. SharedPreferences is backed by
/// local storage on the web, so an unsent batch survives reloads and browser
/// restarts without adding a second storage convention to the native tiers.
/// The service still bounds and serializes every snapshot before it reaches
/// this class; storage failures degrade to memory-only telemetry and must
/// never prevent the app from starting or running.
class TelemetryFileStore {
  const TelemetryFileStore._(this._prefs);

  final SharedPreferences? _prefs;

  static const String _pendingKey = 'telemetry_pending_lines_v1';

  static Future<TelemetryFileStore> open({String? overridePath}) async {
    try {
      return TelemetryFileStore._(await SharedPreferences.getInstance());
    } on Object {
      return const TelemetryFileStore._(null);
    }
  }

  Future<List<String>> readPendingLines() async {
    try {
      return _prefs?.getStringList(_pendingKey) ?? const <String>[];
    } on Object {
      return const <String>[];
    }
  }

  Future<void> writePendingLines(List<String> lines) async {
    try {
      await _prefs?.setStringList(_pendingKey, lines);
    } on Object {
      // The in-memory queue remains authoritative for this session.
    }
  }

  Future<void> clear() async {
    try {
      await _prefs?.remove(_pendingKey);
    } on Object {
      // See writePendingLines.
    }
  }
}
