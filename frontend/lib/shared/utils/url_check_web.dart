/// The web half of the reachability probe pair: a TCP dial is a `dart:io`
/// capability the browser build does not have — `Socket.connect` throws
/// `Unsupported operation: Socket constructor` on every call, which made
/// every transport-settings probe read "unreachable" regardless of what the
/// server was actually doing. The browser answer asks the same question
/// ("is anything answering there") with the primitives this tier has:
/// an HTTP HEAD/GET fetch to the URL's origin, judged by whether the
/// request *got an answer* — any HTTP status, or even a CORS refusal,
/// proves a host answered; only "fetch itself failed with no status"
/// (DNS, refused, offline) reads as unreachable.
///
/// `turn:`/`turns:` lines have no HTTP probe here, so the browser tier
/// reports them via the engine's own transport instead: a turn URL probes
/// through an https GET to the same host on the scheme-implied port is
/// wrong (3478 is not HTTP), so TURN probes answer "cannot probe from
/// the browser" as an explicit reachable-unknown rather than a red lie.
///
/// The conditional export (url_check_ping.dart) picks this file on the
/// browser tier and url_check_io.dart elsewhere.
library;

import 'dart:async';
import 'dart:js_interop';

import 'package:web/web.dart' as web;

import 'url_check_ping.dart';

/// The browser tier's probe. See the library comment for why it is a
/// fetch, not a socket.
Future<PingResult> pingUrl(String url, {Duration timeout = const Duration(seconds: 3)}) async {
  final Stopwatch sw = Stopwatch()..start();
  // Only http(s) targets answer this probe. A turn: line from a browser
  // is genuinely unprovable (its port speaks STUN/TURN, not HTTP), and
  // inventing a red "unreachable" for a server that may be fine is the
  // bug this seam exists to remove — so TURN answers as unknown, which
  // the settings screen renders as its own quiet state.
  final Uri? parsed = Uri.tryParse(url);
  final String scheme = (parsed?.scheme ?? '').toLowerCase();
  if (scheme != 'http' && scheme != 'https') {
    // A turn: line from a browser is genuinely unprovable (its port
    // speaks STUN/TURN, not HTTP), and inventing a red "unreachable"
    // for a server that may be fine is the bug this seam exists to
    // remove — so TURN answers as unknown, which the settings screen
    // renders as its own quiet state.
    return const PingResult(
      reachable: false,
      ms: 0,
      error: 'browser has no socket for turn: probes',
      unknown: true,
    );
  }
  final controller = web.AbortController();
  // A closure, not a tear-off: dart2wasm refuses tear-offs of external
  // extension-type members ("Tear-offs of external extension type
  // interop member 'abort' are disallowed").
  final timer = Timer(timeout, () => controller.abort());
  try {
    // mode:'no-cors' is the point: the question is "does a host answer",
    // not "will this page read the response". An opaque response (or a
    // CORS refusal surfaced as a TypeError with a made request) both
    // prove the host is up — the browser reached it and got an answer.
    await web.window
        .fetch(
          url.toJS,
          web.RequestInit(
            method: 'HEAD',
            mode: 'no-cors',
            signal: controller.signal,
          ),
        )
        .toDart;
    sw.stop();
    return PingResult(reachable: true, ms: sw.elapsedMilliseconds);
  } on Object catch (e) {
    sw.stop();
    final String text = '$e';
    // A CORS refusal is a host that answered. A bare network TypeError
    // with no answer is what unreachable looks like — but so is a server
    // that refuses HEAD. Neither is distinguishable here, so a TypeError
    // reads as unreachable only when nothing answered: keep it honest —
    // report the failure, and let the copy explain that the browser tier
    // cannot distinguish "down" from "refused this probe".
    final bool networkError =
        text.contains('AbortError') || text.contains('Failed to fetch');
    return PingResult(
      reachable: !networkError,
      ms: sw.elapsedMilliseconds,
      error: e,
    );
  } finally {
    timer.cancel();
  }
}
