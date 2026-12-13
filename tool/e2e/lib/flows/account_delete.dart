import 'dart:convert';
import 'dart:io';

import 'package:puppeteer/puppeteer.dart';

import '../wasm_e2e.dart';

Future<List<dynamic>> _slots(Page page) async {
  return page.evaluate<List<dynamic>>(
    'async () => await window.hyfaeWorkerBridge.slots()',
  );
}

Future<List<dynamic>> _opfsNames(Page page) async {
  return page.evaluate<List<dynamic>>('''
    async () => {
      const root = await navigator.storage.getDirectory();
      const names = [];
      for await (const name of root.keys()) names.push(name);
      return names;
    }
  ''');
}

Future<List<dynamic>> _resumeKeys(Page page) async {
  return page.evaluate<List<dynamic>>('''
    async () => {
      const db = await new Promise((resolve, reject) => {
        const open = indexedDB.open('hyfae-identity', 1);
        open.onsuccess = () => resolve(open.result);
        open.onerror = () => reject(open.error);
      });
      const tx = db.transaction('kv', 'readonly');
      const req = tx.objectStore('kv').getAllKeys();
      const keys = await new Promise((resolve, reject) => {
        req.onsuccess = () => resolve(req.result || []);
        req.onerror = () => reject(req.error);
      });
      db.close();
      return keys.filter((key) => typeof key === 'string' && key.startsWith('resume:'));
    }
  ''');
}

Future<void> _delete(Driver d, Page page, String pubkey) async {
  final literal = jsonEncode(pubkey);
  final deleted = await page.evaluate<bool>('''
    async () => await window.hyfaeWorkerBridge.deleteAccount($literal)
  ''');
  if (!deleted) throw StateError('deleteAccount returned false for $pubkey');
}

Future<void> runAccountDelete(
  Driver d,
  FlowContext ctx, {
  required bool create,
}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: true);
  final whoA = await d.op(page, 'identity', 'whoami');
  final pubkeyA = (whoA['pubkey'] ?? '').toString();
  if (pubkeyA.length != 64) throw StateError('A has no full pubkey: $whoA');

  // A second account in the same browser profile. Explicit create starts a
  // fresh engine after A's shutdown, leaving both slot records in IndexedDB.
  await page.evaluate('async () => await window.hyfaeWorkerBridge.shutdown()');
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: true);
  final whoB = await d.op(page, 'identity', 'whoami');
  final pubkeyB = (whoB['pubkey'] ?? '').toString();
  if (pubkeyB.length != 64 || pubkeyB == pubkeyA) {
    throw StateError('B was not a distinct account: $whoB');
  }
  if ((await _slots(page)).length != 2) {
    throw StateError('expected two account slots before deletion');
  }

  // B is active while A is deleted. The bridge must stop B's worker before
  // touching A's OPFS files, preserve B's slot, and revoke only A's resume row.
  await _delete(d, page, pubkeyA);
  final remaining = await _slots(page);
  if (remaining.length != 1 || remaining.single['pubkey'] != pubkeyB) {
    throw StateError('deleting A did not preserve only B: $remaining');
  }
  final afterA = await _opfsNames(page);
  if (afterA.any((name) => name.toString().contains(pubkeyA.substring(0, 8)))) {
    throw StateError('A OPFS artifacts survived deletion: $afterA');
  }
  if (!afterA.any(
    (name) => name.toString().contains(pubkeyB.substring(0, 8)),
  )) {
    throw StateError('B OPFS database was removed with A: $afterA');
  }
  if ((await _resumeKeys(
    page,
  )).any((key) => key.toString() == 'resume:${pubkeyA.substring(0, 8)}')) {
    throw StateError('A saved sign-in survived deletion');
  }

  // The survivor still opens after the deletion-induced worker shutdown.
  await d.unlockOrCreate(page, passphrase: ctx.passphrase);
  final reopened = await d.op(page, 'identity', 'whoami');
  if (reopened['pubkey'] != pubkeyB) {
    throw StateError('B did not reopen after deleting A: $reopened');
  }

  // Deleting the active account uses the same hold → shutdown → delete path.
  await _delete(d, page, pubkeyB);
  if ((await _slots(page)).isNotEmpty) {
    throw StateError('active account B remained listed after deletion');
  }
  final afterB = await _opfsNames(page);
  if (afterB.any((name) => name.toString().contains(pubkeyB.substring(0, 8)))) {
    throw StateError('B OPFS artifacts survived active deletion: $afterB');
  }
  if ((await _resumeKeys(
    page,
  )).any((key) => key.toString() == 'resume:${pubkeyB.substring(0, 8)}')) {
    throw StateError('B saved sign-in survived active deletion');
  }
  stdout.writeln(
    '  deleted inactive A, preserved and reopened B, then deleted active B',
  );
}
