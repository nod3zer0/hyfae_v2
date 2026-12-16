/// Web/stub half of the telemetry pending-file pair: a browser tab has no
/// filesystem the app owns, so the pending batch lives in memory only. The
/// honest wording for the settings screen and this comment is the same: the
/// browser tier remembers the unsent batch for the session, not across a
/// reload. The collector receives what the session produced; nothing beyond
/// that is promised, and a buffer that flushes about every minute has little
/// to lose either way.
class TelemetryFileStore {
  const TelemetryFileStore();

  static Future<TelemetryFileStore> open({String? overridePath}) async =>
      const TelemetryFileStore();

  /// The previous run's unsent batch, if any. Never, on this tier.
  Future<List<String>> readPendingLines() async => const <String>[];

  Future<void> writePendingLines(List<String> lines) async {}

  Future<void> clear() async {}
}
