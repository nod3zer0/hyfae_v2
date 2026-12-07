// The compose-image flow (wasm-e2e ticket 02): put an attachment, then
// post.create, then the feed answers with the post — timed. The
// ceiling asserts the live finding's regression shape ("took really
// long to post"): pre-fix, media.put awaited the Blossom upload (60s
// budget, dead DNS on this tier) BEFORE post.create ran.
//
// Driven through ops, not the composer UI: the under-test chain is
// put → create → feed, the exact calls _submitPost makes in order.
// The UI layer (pickers, buttons) is ticket 01's frame concern, and
// canvas-rendered buttons are not DOM-clickable anyway — the ops ARE
// the page's own bridge path.
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

import '../wasm_e2e.dart';

// The ceiling for pick→visible (put + create + feed answer). The
// pre-fix burn was ≥60s on a dead blossom; the fix's shape lands in
// single-digit seconds on the local hub. 15s leaves room for the wasm
// boot's first-op warmup on the runner, and stays far under the burn.
const Duration submitCeiling = Duration(seconds: 15);

Future<void> runComposeImage(Driver d, FlowContext ctx, {required bool create}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);

  // The attachment: a real JPEG-shaped byte set (large enough that
  // hashing is work, small enough that the run stays quick) — 512 KiB
  // of pseudorandom bytes behind a JPEG header.
  final bytes = _fakeJpeg(512 * 1024);
  final sha = sha256.convert(bytes).toString();
  final b64 = base64Encode(bytes);

  final sw = Stopwatch()..start();
  final put = await d.op(
    page,
    'media',
    'put',
    payload: {'dataBase64': b64, 'mimeType': 'image/jpeg'},
    type: 'command',
  );
  final putMs = sw.elapsedMilliseconds;
  final cid = put['cid']?.toString() ?? '';
  final putSha = put['sha256']?.toString() ?? '';
  if (cid.isEmpty || putSha != sha) {
    throw StateError(
        'media.put identity mismatch: cid=$cid sha=$putSha want=$sha');
  }

  // The post folds the attachment the way _submitPost does: the
  // identity is the attachment, the URL only when a mirror took it.
  await d.op(
    page,
    'post',
    'create',
    payload: {
      'content': 'e2e image post ${ctx.marker}',
      'tags': ['e2e'],
      'media': [
        {
          'cid': cid,
          'sha256': sha,
          'mimeType': 'image/jpeg',
          if (put['url'] != null) 'url': put['url'],
        },
      ],
    },
    type: 'command',
  );
  final createMs = sw.elapsedMilliseconds - putMs;

  // The feed must answer with the post — the same op the home screen
  // drives. An author-scoped ask (my own feed) cannot miss it.
  final feed = await d.op(page, 'post', 'feed', payload: {
    'tag': 'e2e',
    'limit': 10,
  });
  final posts = (feed['posts'] as List?) ?? const [];
  final found = posts.any((p) =>
      (p is Map) &&
      ((p['note'] as Map?)?['Content']?.toString() ?? '').contains(ctx.marker));
  final feedMs = sw.elapsedMilliseconds - createMs - putMs;
  if (!found) {
    final contents = posts.map((p) => (p as Map)['note']?['content'] ?? p).take(3).join(' | ');
    throw StateError(
        'feed did not answer the new post (${posts.length} posts, marker ${ctx.marker}) — saw: $contents');
  }
  final total = sw.elapsed;
  if (total > submitCeiling) {
    throw StateError(
        'submit chain took $total — over the ${submitCeiling.inSeconds}s '
        'ceiling (put=${putMs}ms create=${createMs}ms feed=${feedMs}ms). '
        'The user waits this long: the latency regression is back.');
  }
  stdout.writeln(
      '  put=${putMs}ms create=${createMs}ms feed=${feedMs}ms total=${total.inMilliseconds}ms');
}

Uint8List _fakeJpeg(int size) {
  // SOI + APP0-ish header so any content-type sniff sees a JPEG, then
  // pseudorandom filler (deterministic: the same sha every run, which
  // keeps the assertion messages comparable across runs).
  final bytes = Uint8List(size);
  bytes[0] = 0xFF;
  bytes[1] = 0xD8; // SOI
  bytes[2] = 0xFF;
  bytes[3] = 0xE0;
  var seed = 0x1234567;
  for (var i = 4; i < size; i++) {
    seed = (seed * 1103515245 + 12345) & 0x7FFFFFFF;
    bytes[i] = seed & 0xFF;
  }
  return bytes;
}
