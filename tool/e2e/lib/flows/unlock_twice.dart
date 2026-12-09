// The unlock-persists-twice flow (wasm-e2e ticket 06): boot → create →
// reload → unlock → same pubkey → reload again → same assertions. The
// two persistence planes the tier leans on (OPFS sqlite, IndexedDB
// envelope) both exercised; a regression in either goes red.
//
// The driver drives the boot through the bridge's own init (the same
// credential half the gate screen passes — ticket 06 proved the path),
// then asserts identity through ops. The page itself must reach the
// app shell (flutter-view up), which is the "the site loaded at all"
// gate every later flow reuses.
import 'dart:io';

import 'package:puppeteer/puppeteer.dart';

import '../wasm_e2e.dart';

Future<void> runUnlockTwice(Driver d, FlowContext ctx, {required bool create}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);

  // Phase 1: create. The engine refuses a second create with
  // account-exists, so this arm only ever runs on a fresh profile.
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);

  final who1 = await _whoami(d, page);
  if (who1['pubkey'] == null || (who1['pubkey'] as String).isEmpty) {
    throw StateError('create produced no pubkey: $who1');
  }
  final pubkey = who1['pubkey'] as String;

  // The name rides profile.set — the op the ticket-06 smoke used, and
  // the marker the reload phase reads back.
  await d.op(page, 'profile', 'set', payload: {'name': ctx.marker}, type: 'command');

  // The mirror's pagehide flush: the browser fires pagehide when
  // Puppeteer reloads, and the bridge forwards it to the worker's
  // hy_checkpoint. This explicit post through the same door makes the
  // flush deterministic for the harness (and exercises the identical
  // message the pagehide listener sends).
  await page.evaluate(
      '() => window.hyfaeWorkerPost({t: "checkpoint"})');

  // Phase 2: reload — the browser's own, not a state reset.
  await page.reload(wait: Until.networkIdle, timeout: Duration(seconds: 60));
  await page.waitForFunction('() => !!window.hyfaeWorkerBridge', timeout: const Duration(seconds: 60));
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: false);

  final who2 = await _whoami(d, page);
  if (who2['pubkey'] != pubkey) {
    throw StateError('after reload pubkey ${who2['pubkey']} != $pubkey '
        '(identity plane broken)');
  }
  final prof = await d.op(page, 'profile', 'get', payload: {'pubkey': pubkey});
  final name = prof['name']?.toString() ?? '';
  if (name != ctx.marker) {
    throw StateError('profile.get name=$name != ${ctx.marker} '
        '(OPFS persistence broken)');
  }

  // Phase 3: the twice-in-a-row the ticket is named for.
  await page.reload(wait: Until.networkIdle, timeout: Duration(seconds: 60));
  await page.waitForFunction('() => !!window.hyfaeWorkerBridge', timeout: const Duration(seconds: 60));
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: false);

  final who3 = await _whoami(d, page);
  if (who3['pubkey'] != pubkey) {
    throw StateError('second reload pubkey drifted: ${who3['pubkey']} != $pubkey');
  }
  stdout.writeln('  pubkey=$pubkey persisted across two reloads');
}

Future<Map<String, dynamic>> _whoami(Driver d, Page page) async {
  final r = await d.op(page, 'identity', 'whoami');
  // The op answers {pubkey: ...} (identity.go's WhoamiResponse) — but
  // older shapes nested it; be tolerant in the assertion, strict in the
  // failure message.
  if (r['pubkey'] == null && r['identity'] is Map) {
    return (r['identity'] as Map).cast<String, dynamic>();
  }
  return r;
}
