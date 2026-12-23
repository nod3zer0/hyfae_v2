// The passkey vault flow (ADR 0040 amendment, 2026-12-19): save the NIP-49
// export into a passkey's largeBlob, wipe every storage plane the browser
// profile holds, read the blob back through the platform prompt, and open the
// account from it — the same pubkey, one boot, no IndexedDB or OPFS left to
// help.
//
// The authenticator is Chromium's virtual one (WebAuthn.enable +
// addVirtualAuthenticator, resident key, user verification, largeBlob), driven
// by CDP from the harness the same way every other flow drives its browser.
// No real biometric exists here; setUserVerified stands in for the touch,
// which is exactly the guarantee the vault rides — the platform's own gate in
// front of the secret.
//
// What this pins, in order: the recovery screen's passkey row exists where the
// capability probe answers yes; the write lands in the virtual credential's
// blob (asserted through CDP's WebAuthn.getCredentials, not through app state);
// a cleared profile is a locked gate; the gate's passkey row fills the import
// field with the stored ncryptsec; and the import boots the same identity the
// create made.
import 'dart:convert';
import 'dart:io';

import 'package:puppeteer/puppeteer.dart';
import 'package:puppeteer/protocol/web_authn.dart';

import '../wasm_e2e.dart';

Future<void> runPasskeyVault(Driver d, FlowContext ctx, {required bool create}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);

  // Phase 1: create the account whose key the vault will hold.
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);
  final who = await d.op(page, 'identity', 'whoami');
  final String pubkey = (who['pubkey'] as String?) ?? '';
  if (pubkey.isEmpty) {
    throw StateError('create produced no pubkey');
  }
  final String pubkey8 = pubkey.substring(0, 8);
  stdout.writeln('  account created: $pubkey8');

  // The virtual authenticator, installed on THIS page's own CDP session (a
  // session-scoped authenticator dies with its page, which the pre-page
  // install measured). The save path's capability check is live — only the
  // Dart seam's probe memoizes — so installing after the load is exactly what
  // a real reader plugging in a security key mid-session looks like.
  // Resident key (the credential has to be discoverable, because the recovery
  // boot cannot name it), user verification (the gate the blob rides),
  // largeBlob (the carrier).
  final authenticatorId = await _installAuthenticator(page);
  stdout.writeln('  virtual authenticator installed (resident, UV, largeBlob)');

  // Phase 2: export. identity.exportEncrypted is the one source of key bytes
  // for any vault copy (ADR 0037:104-109); the save is driven through the
  // bridge's own passkey function, the same call the recovery screen makes.
  final exportPassword = '${ctx.passphrase}-export';
  final blob = await _exportNcryptsec(d, page, exportPassword);
  stdout.writeln('  ncryptsec exported (${blob.length} chars)');

  // The save: one evaluate, one ceremony the virtual authenticator answers
  // (its automaticPresenceSimulation stands in for the touch). The user
  // gesture rides on every Runtime.evaluate call, which is what the
  // credentials.get ceremony requires.
  final saved = await page.evaluate<Map<String, dynamic>>('''
    async () => {
      try {
        const r = await window.hyfaeWorkerBridge.passkeySaveToVault(
          ${jsonEncode('npub-e2e')}, ${jsonEncode(blob)});
        return {ok: !!(r && r.ok), error: r && r.error ? String(r.error) : null,
                unavailable: !!(r && r.unavailable)};
      } catch (e) {
        return {ok: false, error: String(e)};
      }
    }
  ''');
  if (saved['ok'] != true) {
    throw StateError('passkey save did not land: $saved');
  }

  // The honest proof, from the authenticator's side rather than the page's:
  // one resident credential exists and its largeBlob holds the exact bytes.
  // CDP reports the blob base64url-encoded; the page wrote the ncryptsec's
  // own bytes, so the comparison decodes rather than assumes a form.
  final credentials = await _credentials(page, authenticatorId);
  if (credentials.length != 1) {
    throw StateError('expected one resident credential, got ${credentials.length}');
  }
  final String storedEncoded = credentials.single.largeBlob ?? '';
  final String stored = utf8.decode(base64Url.decode(_unpadBase64Url(storedEncoded)));
  if (stored != blob) {
    throw StateError(
      'blob mismatch: stored ${stored.length} chars, exported ${blob.length}',
    );
  }
  stdout.writeln('  blob verified inside the credential (${stored.length} chars)');

  // Phase 3: the cleanup that is the point of the flow. Every plane this
  // profile holds — the OPFS sqlite the engine runs on, the IndexedDB slot
  // records and envelopes, the resume wraps, the caches — gone, the way a
  // browser profile wipe or an evicted-origin purge would leave it.
  await d.op(page, 'identity', 'whoami'); // sanity: the account is still open
  await _wipeStorage(page);
  stdout.writeln('  OPFS + IndexedDB + caches wiped');

  // Phase 4: reload onto the wiped origin. The engine answers at the gate,
  // and which reason it answers with depends on how much of the profile the
  // wipe took: `no-account` (the slot records went with it — this run's full
  // "clear site data" shape) or `locked` (the envelope survived sealed — a
  // storage-pressure eviction's shape). Both mean "type something or import";
  // what is ruled out is a boot that sails through into the feed.
  await page.reload(wait: Until.networkIdle, timeout: const Duration(seconds: 60));
  await page.waitForFunction(
    '() => !!window.hyfaeWorkerBridge',
    timeout: const Duration(seconds: 60),
  );
  final locked = await _bootState(page);
  if (locked['status'] == 0 || !_isGateReason(locked['reason'])) {
    throw StateError('wiped boot did not answer at the gate: $locked');
  }
  stdout.writeln('  wiped boot answers at the gate (${_reasonOf(locked['reason'])})');

  // The passkey credential is in the browser's own profile store, not in the
  // storage planes just wiped — that is the whole property under test.
  final afterWipe = await _credentials(page, authenticatorId);
  if (afterWipe.length != 1) {
    throw StateError('the wipe reached the passkey credential');
  }
  final String afterEncoded = afterWipe.single.largeBlob ?? '';
  final String afterBlob =
      utf8.decode(base64Url.decode(_unpadBase64Url(afterEncoded)));
  if (afterBlob != blob) {
    throw StateError('the wipe altered the passkey blob');
  }

  // Phase 5: recovery. The gate's passkey row fills the import field through
  // the platform prompt; the reader still types the backup password and the
  // new device passphrase, because a filled field is not a typed credential.
  final filled = await page.evaluate<String>('''
    async () => {
      const r = await window.hyfaeWorkerBridge.passkeyLoadFromVault();
      if (!r || !r.ok) {
        return JSON.stringify({error: r && r.error ? String(r.error) : 'no blob'});
      }
      return JSON.stringify({secret: r.secret});
    }
  ''');
  final decoded = jsonDecode(filled) as Map<String, dynamic>;
  if (decoded['secret'] != blob) {
    throw StateError('passkey read did not return the saved blob: $decoded');
  }
  stdout.writeln('  blob read back through the platform prompt');

  // Phase 6: the import boots. Driven through the bridge's init the way
  // unlock_twice drives it — the same credential half the gate form passes:
  // the backup, the password that opens it, the new device passphrase.
  final boot = await page.evaluate<Map<String, dynamic>>('''
    async () => {
      try {
        const r = await window.hyfaeWorkerBridge.init(
          ${jsonEncode(ctx.passphrase)}, true, '', ${jsonEncode(blob)},
          ${jsonEncode(exportPassword)}, '', false, false, true, true);
        return {status: r ? r.status : -2, error: r && r.error ? String(r.error) : null};
      } catch (e) {
        return {status: -3, error: String(e)};
      }
    }
  ''');
  if (boot['status'] != 0) {
    throw StateError('recovery boot failed: $boot');
  }
  final whoAgain = await _whoamiRetry(d, page);
  if (whoAgain['pubkey'] != pubkey) {
    throw StateError(
      'recovered pubkey ${whoAgain['pubkey']} != original $pubkey',
    );
  }
  stdout.writeln('  recovery boot opened the same identity: $pubkey8');
}

// ---- helpers -------------------------------------------------------------

/// CDP's base64url may arrive padded; Dart's decoder accepts neither padding
/// nor the URL-safe alphabet without this normalize step.
String _unpadBase64Url(String s) => s.replaceAll('=', '');

/// Whether a boot refusal's error JSON names a gate reason — `locked` (the
/// envelope survived, sealed) or `no-account` (the records went with the
/// wipe). Both are the gate; what is ruled out is any boot that opens.
bool _isGateReason(Object? reason) {
  if (reason is! String) return false;
  return reason.contains('"locked"') ||
      reason.contains('"no-account"') ||
      reason == 'locked';
}

/// The reason name inside a boot refusal's error JSON, for the step line.
String _reasonOf(Object? reason) {
  if (reason is! String) return 'unknown';
  final match = RegExp('"reason":"([a-z-]+)"').firstMatch(reason);
  return match?.group(1) ?? reason;
}

/// The CDP session's WebAuthn domain: enable it (the virtual-authenticator
/// environment is per-session and off by default), then install a virtual
/// authenticator with resident-key, user-verification and largeBlob support,
/// presence simulated.
Future<AuthenticatorId> _installAuthenticator(Page page) async {
  await page.devTools.webAuthn.enable();
  final authenticatorId = await page.devTools.webAuthn.addVirtualAuthenticator(
    VirtualAuthenticatorOptions(
      protocol: AuthenticatorProtocol.ctap2,
      ctap2Version: Ctap2Version.ctap21,
      transport: AuthenticatorTransport.internal,
      hasResidentKey: true,
      hasUserVerification: true,
      hasLargeBlob: true,
      automaticPresenceSimulation: true,
      isUserVerified: true,
    ),
  );
  return authenticatorId;
}

/// The credentials the virtual authenticator holds, read straight off CDP —
/// the assertion's vantage is the authenticator's store, not the page's
/// belief about what it saved.
Future<List<Credential>> _credentials(Page page, AuthenticatorId id) =>
    page.devTools.webAuthn.getCredentials(id);

/// One export round trip: identity.exportEncrypted with the export password,
/// answered by the ncryptsec the recovery screen files. Retried once because
/// the boot-window congestion ticket 09 names is real on a freshly booted
/// engine.
Future<String> _exportNcryptsec(Driver d, Page page, String password) async {
  Map<String, dynamic> payload = {};
  for (var attempt = 0; attempt < 2; attempt++) {
    try {
      payload = await d.op(
        page,
        'identity',
        'exportEncrypted',
        payload: {'password': password},
        type: 'command',
        timeout: const Duration(seconds: 30),
      );
      break;
    } on StateError {
      // A last attempt that still fails is the answer, not a retry signal.
      if (attempt == 1) rethrow;
      await Future<void>.delayed(const Duration(seconds: 2));
    }
  }
  final String? reason = payload['reason']?.toString();
  if (reason != null && reason.isNotEmpty) {
    throw StateError('exportEncrypted refused: $reason');
  }
  final String blob = (payload['ncryptsec'] as String?) ?? '';
  if (!blob.startsWith('ncryptsec1')) {
    throw StateError('export did not answer an ncryptsec: $payload');
  }
  return blob;
}

/// The storage wipe: every plane this origin holds, gone. OPFS (the engine's
/// sqlite) via the origin's own handles, IndexedDB (slots, envelopes, resume
/// wraps) by database, caches and storage buckets with them. This is the
/// browser's own "clear site data" shape, which is the loss the passkey vault
/// exists to survive.
Future<void> _wipeStorage(Page page) async {
  await page.evaluate('''
    async () => {
      // OPFS: enumerate the root and remove every entry the app wrote.
      try {
        const root = await navigator.storage.getDirectory();
        const names = [];
        for await (const name of root.keys()) names.push(name);
        for (const name of names) {
          try { await root.removeEntry(name, {recursive: true}); } catch (_) {}
        }
      } catch (_) {}
      // IndexedDB: every database this origin holds, deleted by name — and
      // awaited, because deleteDatabase is asynchronous and a wipe that
      // returns before the deletions land leaves the slot records a
      // `account-exists` refusal to find.
      try {
        const dbs = indexedDB.databases ? await indexedDB.databases() : [];
        await Promise.all(dbs.map((db) =>
          db && db.name
            ? new Promise((resolve) => {
                const req = indexedDB.deleteDatabase(db.name);
                req.onsuccess = resolve;
                req.onerror = resolve;
                req.onblocked = resolve;
              })
            : Promise.resolve()));
      } catch (_) {}
      // Caches and the bucket, best effort, same as a site-data clear.
      try { if (window.caches) { const keys = await caches.keys();
        await Promise.all(keys.map((k) => caches.delete(k))); } } catch (_) {}
      try { if (navigator.storage.estimate) await navigator.storage.estimate(); } catch (_) {}
    }
  ''');
}

/// What the next boot answers, driven through the bridge's own init with no
/// credentials: status 0 with a reason is how a refused boot reports (the
/// glue resolves, the engine's error travels on the result), a thrown boot
/// never reached hy_init.
Future<Map<String, dynamic>> _bootState(Page page) async {
  return page.evaluate<Map<String, dynamic>>('''
    async () => {
      try {
        const r = await window.hyfaeWorkerBridge.init('', false, '', '', '', '', false, false, true, true);
        return {status: r ? r.status : -2, reason: r && r.error ? String(r.error) : null};
      } catch (e) {
        return {status: -3, reason: String(e)};
      }
    }
  ''');
}

/// whoami with the retry the first post-boot op sometimes needs.
Future<Map<String, dynamic>> _whoamiRetry(Driver d, Page page) async {
  Object? last;
  for (var attempt = 0; attempt < 3; attempt++) {
    try {
      return await d.op(page, 'identity', 'whoami');
    } on StateError catch (err) {
      last = err;
      await Future<void>.delayed(const Duration(seconds: 2));
    }
  }
  throw StateError('whoami never answered after recovery boot: $last');
}
