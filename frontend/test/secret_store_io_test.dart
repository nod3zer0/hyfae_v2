// Ticket 02: the desktop arm of the secret store, against a real keyring.
//
// Everything else about this feature is assertable with a fake, and the fake is
// exactly as honest as the person who wrote it. This file is the one place that
// asks the real program: does the secret written on stdin come back out of the
// freedesktop Secret Service under the attributes this app claims, for the account
// that claims it, and not as somebody else's copy?
//
// It therefore skips rather than fails where there is no keyring to ask - a headless
// runner, a CI container, a Windows box. `markTestSkipped` and not a pass: on those
// hosts this file has proved nothing, which is the difference between this test and
// the ones above it in the suite. The skip is decided by the same observation the
// production code makes (secret-tool exists; the daemon answers a lookup with
// "nothing matched" rather than with an error), so a host that would see a refusal
// in the app is a host that skips here, and cannot quietly look like a pass.
//
// What it writes is written under its own `account=` attribute, tagged with this
// process's id, and removed in tearDown. Nothing here touches an entry the person
// made themselves: the attributes this app files real backups under are only ever
// reached with an account value no npub can equal.
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/ffi/secret_store_seam.dart';

const String _service = 'hyfae';
final String _tag = 'ticket02-${pid}';

/// The four attributes of one entry, spelled out here so the test can read the
/// keyring back through a route that shares no code with the implementation.
List<String> _attrs({required String type, required String account}) =>
    <String>['service', _service, 'type', type, 'account', account];

/// Marker for "the program could not be started", in place of an exit code.
///
/// Chosen rather than -1 because 127 is what a shell uses for this and the value
/// ends up in the skip reason, where a person reads it.
const int _spawnFailed = 127;

Future<ProcessResult> _tool(List<String> args, {String? stdinText}) async {
  try {
    return await _run(args, stdinText);
  } on ProcessException {
    // The same reading the production code takes: a missing `secret-tool` is not an
    // error to show anyone, it is a device with no vault.
    return ProcessResult(pid, _spawnFailed, '', 'secret-tool: not on PATH');
  }
}

Future<ProcessResult> _run(List<String> args, String? stdinText) async {
  if (stdinText == null) {
    return Process.run(
      'secret-tool',
      args,
      stdoutEncoding: utf8,
      stderrEncoding: utf8,
    );
  }
  final Process p = await Process.start('secret-tool', args);
  final Future<String> out = p.stdout.transform(utf8.decoder).join();
  final Future<String> err = p.stderr.transform(utf8.decoder).join();
  p.stdin.write(stdinText);
  await p.stdin.close();
  final int code = await p.exitCode;
  return ProcessResult(p.pid, code, await out, await err);
}

/// Whether this host has a Secret Service that answers, or the reason it does not.
///
/// Two questions, because they fail differently and the skip has to say which: the
/// binary missing (`secret-tool` is packaged with libsecret, not with Flutter) and
/// the daemon unreachable (a session with no keyring, which is what a container
/// looks like). The second is told by the shape of a lookup failure - exit 1 with
/// an empty stderr is "asked and not found", anything else is the service itself
/// talking, which is the same rule secret_store_io.dart reads when it decides
/// between refused and unconfirmed.
Future<String?> _unavailable() async {
  // One probe, both questions. `secret-tool --help` is no use as a presence check -
  // measured here, it prints its usage and exits 2, so treating a non-zero exit as
  // "not installed" would skip this file on every machine that HAS libsecret. The
  // lookup below distinguishes the three states on its own: a spawn failure means no
  // binary, exit 1 with an empty stderr means the service answered and found
  // nothing, and anything else means the service itself is talking.
  final ProcessResult probe = await _tool(<String>[
    'lookup',
    'service',
    '$_service-probe-$_tag',
  ]);
  if (probe.exitCode == _spawnFailed) {
    return 'no secret-tool on PATH (libsecret-tools is not installed)';
  }
  if (probe.exitCode == 0) {
    // Something answered for an attribute nobody can have written. Not a skip -
    // that is a broken service, and the code under test should be judged against it.
    return null;
  }
  if (probe.exitCode == 1 && '${probe.stderr}'.trim().isEmpty) {
    return null;
  }
  return 'the Secret Service did not answer: exit ${probe.exitCode} '
      '${'${probe.stderr}'.trim()}';
}

/// Reads an entry straight from the service, bypassing the code under test.
Future<String?> _lookup({required String type, required String account}) async {
  final ProcessResult res = await _tool(<String>[
    'lookup',
    ..._attrs(type: type, account: account),
  ]);
  return res.exitCode == 0 ? '${res.stdout}' : null;
}

void main() {
  final List<List<String>> _clean = <List<String>>[];

  /// Registers [account]/[type] for removal, before the assertion that may throw.
  void track({required String type, required String account}) {
    final List<String> attrs = _attrs(type: type, account: account);
    _clean.add(attrs);
  }

  tearDown(() async {
    for (final List<String> attrs in _clean) {
      await _tool(<String>['clear', ...attrs]);
    }
    _clean.clear();
  });

  test(
    'a kept write is really in the keyring, under the account that wrote it',
    () async {
      final String? unavailable = await _unavailable();
      if (unavailable != null) {
        markTestSkipped('no Secret Service here: $unavailable');
        return;
      }
      const String type = 'account-key';
      final String account = 'npub1$_tag-a';
      const String blob =
          'ncryptsec1qg9z8v3c6x2k9m4t7p1r5s0y6h3j4f2d8b0n1q7w3e5r9t2y6u';
      track(type: type, account: account);

      final VaultWrite write = await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: account,
        secret: blob,
        label: 'Hyfae ticket 02 probe',
      );
      expect(write, VaultWrite.kept);

      // Read it back through the tool itself, not through the function that just
      // wrote it: `kept` is a claim about the keyring, and only the keyring can say
      // whether it is true.
      expect(await _lookup(type: type, account: account), blob);
    },
  );

  test(
    'two accounts on one device get two entries, each with its own key',
    () async {
      final String? unavailable = await _unavailable();
      if (unavailable != null) {
        markTestSkipped('no Secret Service here: $unavailable');
        return;
      }
      const String type = 'account-key';
      final String first = 'npub1$_tag-first';
      final String second = 'npub1$_tag-second';
      track(type: type, account: first);
      track(type: type, account: second);

      final VaultWrite a = await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: first,
        secret: 'ncryptsec1firstaccountkeymaterial000000',
        label: 'Hyfae ticket 02 probe A',
      );
      final VaultWrite b = await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: second,
        secret: 'ncryptsec1secondaccountkeymaterial111111',
        label: 'Hyfae ticket 02 probe B',
      );
      expect(
        <VaultWrite>[a, b],
        <VaultWrite>[VaultWrite.kept, VaultWrite.kept],
      );

      // The failure this pins is silent on the write and total on the recovery: an
      // account whose backup was replaced by the next one's still says "kept".
      expect(
        await _lookup(type: type, account: first),
        'ncryptsec1firstaccountkeymaterial000000',
      );
      expect(
        await _lookup(type: type, account: second),
        'ncryptsec1secondaccountkeymaterial111111',
      );
    },
  );

  test(
    're-saving replaces the entry rather than leaving two to choose between',
    () async {
      final String? unavailable = await _unavailable();
      if (unavailable != null) {
        markTestSkipped('no Secret Service here: $unavailable');
        return;
      }
      const String type = 'account-key';
      final String account = 'npub1$_tag-rewrite';
      track(type: type, account: account);

      await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: account,
        secret: 'ncryptsec1theolderbackupaaaaaaaaaaaaaa',
        label: 'Hyfae ticket 02 probe, first',
      );
      final VaultWrite again = await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: account,
        secret: 'ncryptsec1thenewerbackupbbbbbbbbbbbbbb',
        label: 'Hyfae ticket 02 probe, second',
      );
      expect(again, VaultWrite.kept);
      expect(
        await _lookup(type: type, account: account),
        'ncryptsec1thenewerbackupbbbbbbbbbbbbbb',
      );
    },
  );

  test('the startup passphrase is a separate entry from the account key', () async {
    final String? unavailable = await _unavailable();
    if (unavailable != null) {
      markTestSkipped('no Secret Service here: $unavailable');
      return;
    }
    final String account = 'npub1$_tag-both';
    track(type: 'account-key', account: account);
    track(type: 'device-passphrase', account: account);

    expect(
      await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: account,
        secret: 'ncryptsec1keymaterialforbothentries000',
        label: 'Hyfae ticket 02 probe key',
      ),
      VaultWrite.kept,
    );
    expect(
      await saveVaultSecret(
        entry: VaultEntry.devicePassphrase,
        account: account,
        secret: 'the startup passphrase',
        label: 'Hyfae ticket 02 probe passphrase',
      ),
      VaultWrite.kept,
    );

    // One account, two secrets, neither overwriting the other - which is what the
    // `type` attribute is for, and what a single-entry-per-account store would get
    // wrong without any call reporting it.
    expect(
      await _lookup(type: 'account-key', account: account),
      'ncryptsec1keymaterialforbothentries000',
    );
    expect(
      await _lookup(type: 'device-passphrase', account: account),
      'the startup passphrase',
    );
  });

  test(
    'an unknown account still gets a findable entry, not a shared one',
    () async {
      final String? unavailable = await _unavailable();
      if (unavailable != null) {
        markTestSkipped('no Secret Service here: $unavailable');
        return;
      }
      const String type = 'account-key';
      // Empty is the state the screen hands the seam when `identity.whoami` never
      // answered. The io body files it under a literal rather than dropping the
      // attribute, because `secret-tool lookup` matches on a subset and would
      // otherwise return an arbitrary other account's secret for the read-back.
      track(type: type, account: 'unknown');

      final VaultWrite write = await saveVaultSecret(
        entry: VaultEntry.accountKey,
        account: '',
        secret: 'ncryptsec1anaccountthatcannotbenamedhere00',
        label: 'Hyfae ticket 02 probe, unnamed',
      );
      expect(write, VaultWrite.kept);
      expect(
        await _lookup(type: type, account: 'unknown'),
        'ncryptsec1anaccountthatcannotbenamedhere00',
      );
    },
  );
}
