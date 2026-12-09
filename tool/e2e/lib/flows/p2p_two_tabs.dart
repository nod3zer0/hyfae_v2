// The P2P two-tab flow (wasm-e2e ticket 08, the stretch): two isolated
// browser contexts — two identities, two OPFS stores, two engine
// workers — against ONE localrelay hub. Tab A seeds a blob through
// media.put; tab B resolves the same blob through media.get with the
// author hint, riding the relay-signaled WebRTC handshake (who-has →
// have → choose → data channel). source:webrtc in the answer is the
// proof the bytes crossed peer-to-peer.
//
// Why contexts, not tabs: a tab shares the profile's IndexedDB and
// OPFS — two tabs would be ONE node reading its own bytes. Incognito
// contexts are separate origins' storage, so these are genuinely two
// nodes.
import 'dart:convert';
import 'dart:typed_data';

import 'dart:io';

import 'package:crypto/crypto.dart';

import '../wasm_e2e.dart';

Future<void> runP2PTwoTabs(Driver d, FlowContext ctx, {required bool create}) async {
  // The hub URL the ops wire in through relay.add — the same hub the
  // harness stands; both engines dial it after their relay.add lands.
  final hubWs = d.hubUrl;

  // --- Node A: seed -----------------------------------------------------
  final ctxA = await d.browser.createIncognitoBrowserContext();
  final pageA = await d.openAppIn(ctxA, userDataMarker: '${ctx.marker}-a');
  await d.unlockOrCreate(pageA, passphrase: ctx.passphrase, create: true);
  final addA = await d.op(pageA, 'relay', 'list');
  stdout.writeln('  [p2p] A relays before add: $addA');
  await d.addRelay(pageA, hubWs);
  final listA = await d.op(pageA, 'relay', 'list');
  stdout.writeln('  [p2p] A relays after add: $listA');
  final whoA = await d.op(pageA, 'identity', 'whoami');
  final pubkeyA = (whoA['pubkey'] ?? '') as String;

  final bytes = _jpeg(96 * 1024);
  final sha = sha256.convert(bytes).toString();
  final b64 = base64Encode(bytes);
  final putA = await d.op(pageA, 'media', 'put',
      payload: {'dataBase64': b64, 'mimeType': 'image/jpeg'},
      type: 'command');
  if ((putA['cid'] ?? '').toString().isEmpty) {
    throw StateError('A media.put returned no cid');
  }
  stdout.writeln('  A seeded cid=${putA['cid']} sha=$sha');

  // --- Node B: resolve --------------------------------------------------
  // B boots AFTER A so A's capability document (kind-11004, published at
  // boot once the relay.add landed) has crossed the hub before B's
  // candidate view builds.
  final ctxB = await d.browser.createIncognitoBrowserContext();
  final pageB = await d.openAppIn(ctxB, userDataMarker: '${ctx.marker}-b');
  await d.unlockOrCreate(pageB, passphrase: '${ctx.passphrase}-b', create: true);
  await d.addRelay(pageB, hubWs);

  // The signaling handshake is asynchronous (who-has → have → ICE →
  // channel). Bounded, page-side: the op runs with its own deadline and
  // reports which source answered.
  final get = await d.p2pGet(pageB, cid: putA['cid'] as String, sha256: sha, author: pubkeyA,
      wait: const Duration(seconds: 60));
  final source = get['source']?.toString() ?? '';
  final path = get['path']?.toString() ?? '';
  if (source != 'webrtc') {
    throw StateError(
        'B media.get answered source="$source" (path=$path), want webrtc — '
        'the bytes did not cross peer-to-peer');
  }
  if (path.isEmpty) {
    throw StateError('B media.get answered webrtc with no path');
  }
  stdout.writeln('  B resolved source=webrtc path=$path');

  // The bytes B holds verify against the sha (the plane's own gate ran;
  // this is the reader-visible proof).
  final verified = await d.readBlobVerified(pageB, path);
  if (verified['miss'] == true || verified['len'] != bytes.length) {
    throw StateError(
        'B readBlob miss:$verified B, want ${bytes.length} B');
  }
  if (verified['sha256'] != sha) {
    throw StateError(
        'B bytes fail their own sha256 — the transfer corrupted: ${verified['sha256']}');
  }

  await ctxA.close();
  await ctxB.close();
  stdout.writeln('  P2P transfer verified: A seeded, B resolved source=webrtc');
}

Uint8List _jpeg(int size) {
  final bytes = Uint8List(size);
  bytes[0] = 0xFF;
  bytes[1] = 0xD8;
  bytes[2] = 0xFF;
  bytes[3] = 0xE0;
  var seed = 0x1234567;
  for (var i = 4; i < size; i++) {
    seed = (seed * 1103515245 + 12345) & 0x7FFFFFFF;
    bytes[i] = seed & 0xFF;
  }
  return bytes;
}
