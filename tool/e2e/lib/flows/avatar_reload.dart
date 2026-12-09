// The avatar-survives-reload flow (wasm-e2e ticket 03): the e2e pin for
// the 2026-12-06 pinned-row fix. The full recovery loop the fix
// enables: upload → the mirror (the harness's local Blossom, pointed at
// through the app's own transport.set) takes the bytes → reload (the
// js twin's memory dies; only the OPFS row and the mirror survive) →
// media.get → the HTTP rung fetches from the mirror → sha256-verified
// → the row re-lands → readBlob hands the bytes to the render path.
//
// Pre-fix, the dead-memory row was DELETED at the first get after
// reload and nothing could ever bring the avatar back; the wasmtest
// pins the Go half, this flow pins the whole loop.
import 'dart:convert';
import 'dart:typed_data';

import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:puppeteer/puppeteer.dart';

import '../wasm_e2e.dart';

Future<void> runAvatarReload(Driver d, FlowContext ctx, {required bool create}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);

  // Point the engine's mirror at the harness's local Blossom — the app's
  // own transport.set op, applied live (the put fan-out reads the field
  // on the next put).
  final blossom = d.extra['blossomOrigin'] as String;
  await d.op(
    page,
    'media',
    'transport.set',
    payload: {'blossomServer': blossom},
    type: 'command',
  );

  final bytes = _png(48 * 1024);
  final sha = sha256.convert(bytes).toString();
  final b64 = base64Encode(bytes);

  final put = await d.op(
    page,
    'media',
    'put',
    payload: {'dataBase64': b64, 'mimeType': 'image/png'},
    type: 'command',
  );
  final cid = put['cid']?.toString() ?? '';
  if (cid.isEmpty) throw StateError('avatar media.put returned no cid');

  // The mirror upload no longer holds the put hostage (ticket 02's
  // store->respond reorder): the put answers the identity at once and
  // the upload runs in the background, tracked in the outbox. Poll the
  // row to uploaded and take the URL from there — the reader-visible
  // contract the outbox screen rides.
  String url = '';
  for (var attempt = 0; attempt < 60; attempt++) {
    final row = await d.op(page, 'media', 'outbox.get',
        payload: {'cid': cid}, type: 'query');
    final state = (((row['row'] ?? const {}) as Map)['state'])?.toString() ?? '';
    if (state == 'uploaded') {
      url = (((row['row'] ?? const {}) as Map)['url'])?.toString() ?? '';
      break;
    }
    if (state == 'failed') {
      throw StateError('avatar mirror upload failed: '
          '${((row['row'] ?? const {}) as Map)['lastError']}');
    }
    await Future<void>.delayed(const Duration(milliseconds: 500));
  }
  if (!url.contains('127.0.0.1') && !url.contains('localhost')) {
    throw StateError(
        'avatar mirror url="$url" — the local mirror did not take the upload');
  }

  final who = await d.op(page, 'identity', 'whoami');
  final String pubkey = (who['pubkey'] ?? '') as String;

  // profile.set the P2P-resolvable-plus-mirror shape the editor writes.
  await d.op(
    page,
    'profile',
    'set',
    payload: {
      'name': ctx.marker,
      'avatarUrl': url,
      'avatarCid': cid,
      'avatarSha256': sha,
    },
    type: 'command',
  );

  // Reload — the browser's own. The js twin's memory dies here; the
  // OPFS row, the IndexedDB envelope, and the mirror's bytes survive.
  // The explicit post drives the same door the pagehide listener does;
  // CDP reload does not deterministically fire pagehide.
  await page.evaluate(
      '() => window.hyfaeWorkerPost({t: "checkpoint"})');
  await page.reload(wait: Until.networkIdle, timeout: Duration(seconds: 60));
  await page.waitForFunction(
      '() => !!window.hyfaeWorkerBridge',
      timeout: const Duration(seconds: 60));
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: false);

  // The recovered render path: media.get must answer (row intact
  // post-fix, mirror fetched, bytes verified and re-landed), and
  // readBlob must hand those bytes back — what Image.memory receives.
  // get + readBlob in ONE page evaluation: the exact sequence the
  // render path drives (resolve -> read the resolved path), no driver
  // gap between them.
  final roundtrip = await page.evaluate<Map<String, dynamic>>(
    '''
    async () => {
      const bridge = window.hyfaeWorkerBridge;
      const req = {requestId: Date.now() % 100000000, module: 'media',
                   operation: 'get', type: 'query',
                   payload: {cid: '$cid', sha256: '$sha', url: '$url', author: '$pubkey'}};
      const events = [];
      bridge.onEvent = (json) => { try { events.push(JSON.parse(json)); } catch (_) {} };
      await bridge.send(JSON.stringify(req));
      const deadline = Date.now() + 20000;
      let got = null;
      while (Date.now() < deadline) {
        const hit = events.find((e) => e.requestId === req.requestId &&
          (e.type === 'result' || e.type === 'error'));
        if (hit) { got = hit; break; }
        await new Promise((r) => setTimeout(r, 50));
      }
      bridge.onEvent = null;
      if (!got || got.type === 'error') {
        return {ok: false, error: got ? (got.payload?.error ?? JSON.stringify(got.payload)) : 'no answer'};
      }
      const path = got.payload?.path ?? '';
      const bytes = await bridge.readBlob(path);
      return {ok: true, source: got.payload?.source, path: path,
              miss: bytes == null, len: bytes ? bytes.length : 0};
    }
    ''',
  );
  if (roundtrip['ok'] != true) {
    throw StateError(
        'avatar media.get after reload failed: ${roundtrip['error']} (the '
        'pinned-row regression: the row was deleted or the walk found nothing)');
  }
  stdout.writeln('  [avatar] get source=${roundtrip['source']} path=${roundtrip['path']}');
  if (roundtrip['miss'] == true || (roundtrip['len'] as num) != bytes.length) {
    throw StateError(
        'avatar bytes after reload: readBlob ${roundtrip['miss'] == true ? 'MISSED' : 'got ${roundtrip['len']} B'}, '
        'want ${bytes.length} B');
  }
  stdout.writeln('  avatar cid=$cid url=$url survived reload through the mirror');
}

Uint8List _png(int size) {
  final bytes = Uint8List(size);
  bytes[0] = 0x89;
  bytes.setRange(1, 4, 'PNG'.codeUnits);
  var seed = 0x9e3779b9;
  for (var i = 4; i < size; i++) {
    seed = (seed * 1103515245 + 12345) & 0x7FFFFFFF;
    bytes[i] = seed & 0xFF;
  }
  return bytes;
}
