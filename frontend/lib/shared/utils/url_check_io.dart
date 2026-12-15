import 'dart:io';

import 'url_check.dart' show UrlCheck;
import 'url_check_ping.dart';

/// The native half of the reachability probe pair: a plain TCP dial to the
/// URL's implied port with a short timeout. Native tiers own sockets, so
/// the original probe stays exactly as it was.
Future<PingResult> pingUrl(String url, {Duration timeout = const Duration(seconds: 3)}) async {
  final Stopwatch sw = Stopwatch()..start();
  try {
    final Socket socket = await Socket.connect(
      UrlCheck.hostFor(url),
      UrlCheck.portFor(url),
      timeout: timeout,
    );
    sw.stop();
    socket.destroy();
    return PingResult(reachable: true, ms: sw.elapsedMilliseconds);
  } on Object catch (e) {
    sw.stop();
    return PingResult(reachable: false, ms: sw.elapsedMilliseconds, error: e);
  }
}
