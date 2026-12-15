/// URL shape checks for the transport settings' user-supplied endpoints
/// (relays, Blossom, TURN). The regex is the "did you paste a shape the
/// engine can use" gate — the ping half lives in url_check_ping.dart, the
/// tier seam that picks a socket probe on native and a fetch probe on the
/// browser; re-exported here so every probe caller imports one module.
library;

export 'url_check_ping.dart' show PingResult, ping;

class UrlCheck {
  UrlCheck._();

  /// relay: ws:// or wss:// + a host (path optional)
  static final RegExp relay = RegExp(
    r'^wss?://[A-Za-z0-9._-]+(:[0-9]{1,5})?(/[\w\-./?%&=]*)?$',
  );

  /// blossom: http(s):// + a host
  static final RegExp blossom = RegExp(
    r'^https?://[A-Za-z0-9._-]+(:[0-9]{1,5})?(/[\w\-./?%&=]*)?$',
  );

  /// turn: turn:/turns: + host:port (+ optional ?transport=udp|tcp)
  static final RegExp turn = RegExp(
    r'^turns?:[A-Za-z0-9._-]+:[0-9]{1,5}(\?transport=(udp|tcp))?$',
  );

  /// The TCP port a scheme implies, for the reachability dial.
  static int portFor(String url) {
    final RegExpMatch? port = RegExp(r':([0-9]{1,5})').firstMatch(url);
    if (port != null) return int.parse(port.group(1)!);
    if (url.startsWith('wss://') || url.startsWith('https://')) return 443;
    if (url.startsWith('turns:')) return 5349;
    if (url.startsWith('turn:')) return 3478;
    return 80; // ws:// and http://
  }

  /// The host part, for the dial.
  static String hostFor(String url) {
    final String noScheme = url.substring(url.indexOf('://') + 3);
    final String hostPort = noScheme.split('/').first;
    return hostPort.split(':').first;
  }

  /// One entry per line, comment/blank lines skipped — the TURN field's
  /// multi-line shape.
  static List<String> splitLines(String raw) => raw
      .split(RegExp(r'[\n,]'))
      .map((l) => l.trim())
      .where((l) => l.isNotEmpty)
      .toList(growable: false);

  /// True when every line matches [pattern].
  static bool allValid(String raw, RegExp pattern) =>
      splitLines(raw).every((l) => pattern.hasMatch(l));

  /// The first invalid line, for the field's error text; null when valid.
  static String? firstInvalid(String raw, RegExp pattern) {
    for (final String line in splitLines(raw)) {
      if (!pattern.hasMatch(line)) return line;
    }
    return null;
  }
}

/// One probe's outcome: reachable + the round-trip, or the error.
class PingResult {
  const PingResult({required this.reachable, required this.ms, this.error});

  final bool reachable;
  final int ms;
  final Object? error;
}
