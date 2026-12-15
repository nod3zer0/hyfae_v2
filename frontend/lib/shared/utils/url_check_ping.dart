/// The reachability probe's tier seam: the probe answers "is anything
/// answering there", and the two tiers own different primitives for
/// asking it. Native dials a TCP socket (url_check_io.dart); the browser
/// has no socket — its `Socket.connect` throws "Unsupported operation:
/// Socket constructor" on every call, which painted every probe
/// unreachable regardless of the server — so it asks with a fetch
/// (url_check_web.dart). The answer type is shared with url_check.dart.
library;

export 'url_check_io.dart' if (dart.library.js_interop) 'url_check_web.dart';

/// One probe's outcome: reachable + the round-trip, or the error. Lives
/// beside the seam (not in url_check.dart) because both tier halves
/// construct it and url_check.dart consumes it — a type both sides of a
/// conditional export name must live outside the pair.
///
/// [unknown] is the third answer the browser tier owns: a `turn:` line
/// has no HTTP surface to fetch (its port speaks STUN/TURN), so the web
/// probe can neither prove nor deny reachability. Reporting that as
/// "unreachable" was the red lie the transport screen showed for a
/// healthy open relay; reporting it as "reachable in 0 ms" would be a
/// green one. The screen renders unknown in its own quiet state.
class PingResult {
  const PingResult({
    required this.reachable,
    required this.ms,
    this.error,
    this.unknown = false,
  });

  final bool reachable;
  final int ms;
  final Object? error;

  /// True when this tier cannot ask the question at all — never a
  /// verdict about the server.
  final bool unknown;
}
