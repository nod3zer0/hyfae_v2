// The transport-defaults flow (wasm-e2e ticket 04): the settings
// screen must show the resolved defaults on a fresh account, "off"
// must round-trip through the real UI path, and a cleared field must
// restore the default. Driven through the media module's transport
// ops — the exact calls media_transport_screen.dart makes — plus the
// OPFS persistence (reload in the middle).
import 'package:puppeteer/puppeteer.dart';
import 'dart:io';

import '../wasm_e2e.dart';

/// Runs the transport-defaults assertions. MUST be the first flow in a
/// shared-profile run: its step 1 ("a fresh account answers the
/// defaults") is only true while no earlier flow has stored an
/// override on this origin. The harness orders the CI set with this
/// first for exactly that reason.
Future<void> runTransportDefaults(Driver d, FlowContext ctx, {required bool create}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);

  // 1. Fresh account: transport.get answers the resolved defaults.
  final cfg = await d.op(page, 'media', 'transport.get');
  final blossom0 = cfg['blossomServer']?.toString() ?? '';
  // TURN entries are structured {url, username, credential} — the
  // browser's RTCPeerConnection constructor rejects credentials inside
  // the URL, so the old turnUrls string list is gone, not aliased.
  final turn0 = (cfg['turnServers'] as List?) ?? const [];
  if (blossom0 != 'https://cdn.hzrd149.com') {
    throw StateError('fresh-account blossom = "$blossom0", want the default');
  }
  if (turn0.length != 4 ||
      !(turn0.first['url'] as String? ?? '').contains('openrelay.metered.ca') ||
      (turn0.first['username'] as String? ?? '') == '' ||
      (turn0.first['credential'] as String? ?? '') == '') {
    throw StateError(
        'fresh-account turn = $turn0, want the 4-entry default with credentials');
  }

  // 2. "off" persists and reads verbatim.
  await d.op(
    page,
    'media',
    'transport.set',
    payload: {'blossomServer': 'off'},
    type: 'command',
  );
  final cfg2 = await d.op(page, 'media', 'transport.get');
  if (cfg2['blossomServer'] != 'off') {
    throw StateError('after set(off), get answered "${cfg2['blossomServer']}"');
  }

  // 3. Reload — the persisted verdict survives OPFS. The explicit
  // post drives the same door the browser's pagehide listener does;
  // reload() alone does not deterministically fire pagehide under
  // CDP before the worker is torn down.
  await page.evaluate(
      '() => window.hyfaeWorkerPost({t: "checkpoint"})');
  await page.reload(wait: Until.networkIdle, timeout: Duration(seconds: 60));
  await page.waitForFunction('() => !!window.hyfaeWorkerBridge', timeout: const Duration(seconds: 60));
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: false);
  final cfg3 = await d.op(page, 'media', 'transport.get');
  if (cfg3['blossomServer'] != 'off') {
    throw StateError('after reload, get answered "${cfg3['blossomServer']}", '
        'want off (the sentinel did not persist)');
  }

  // 4. Clearing restores the default.
  await d.op(
    page,
    'media',
    'transport.set',
    payload: {'blossomServer': ''},
    type: 'command',
  );
  final cfg4 = await d.op(page, 'media', 'transport.get');
  if (cfg4['blossomServer'] != 'https://cdn.hzrd149.com') {
    throw StateError(
        'after clear, get answered "${cfg4['blossomServer']}", want the default');
  }
  stdout.writeln('  defaults resolved, off persisted across reload, clear restores');
}
