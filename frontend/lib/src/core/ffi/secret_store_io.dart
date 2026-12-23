// The native (non-web) tier of the secret-store seam. Selected by
// secret_store_seam.dart's conditional import; do not import directly.
// dart.library.io is true on every native platform, so this file cannot
// itself distinguish Android from Linux at compile time — it tries Android
// first (secret_store_android.dart, Keystore-backed) and falls through to
// the freedesktop Secret Service below for everything else dart:io's
// Platform.isAndroid says no to. The rest of this doc comment, and
// everything below Platform.isAndroid's checks, is specifically the
// libsecret path.
//
// Why the CLI and not a dependency, since a dependency is the obvious answer to
// "talk to the keyring" and this one was written down to avoid it:
//
//   - The C entry point that would be needed is `secret_password_store_sync`, and
//     it is variadic (attribute/value pairs terminated by a NULL). dart:ffi cannot
//     call a variadic function at all. The non-variadic form takes a `SecretSchema`
//     struct, a GHashTable and a GAsyncReadyCallback, and calls back on a GLib main
//     context that the Dart thread it was called from does not run. In other words
//     the C API is the wrong shape for this process, and the CLI is that same API
//     with the awkward parts already done by a program built for it.
//   - A plugin (`flutter_secure_storage` and kin) would mean libsecret headers in
//     every build of this app, including the web and test builds that never touch a
//     keyring, and plugin registration in the Linux embedder. What it would buy -
//     a read gated on fresh authentication - its Linux backend does not have
//     either, because libsecret has no per-item access control to gate on. So it is
//     a build dependency priced against nothing.
//
// What the vault here is and is not, since the copy has to be honest about it: an
// entry lands in the session keyring, which is unlocked whenever the user is logged
// in. It is not a plaintext file that a dotfiles sync, a disk image or a
// "back up my home directory" job carries off unnoticed, which is the exposure
// ADR 0040 is writing against. It is not a second factor: a process running as
// this user, in this session, can ask for it. That is why the consent sentence in
// the dialog talks about a compromised password manager rather than offering
// comfort.
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:frontend/src/core/ffi/secret_store_android.dart' as android;
import 'package:frontend/src/core/ffi/secret_store_types.dart';

/// The service attribute every entry this app writes carries, so the entries can
/// be recognised (and removed) by a person looking at their own keyring, without
/// anything of theirs being touched.
const String _service = 'hyfae';

/// libsecret's CLI. Resolved through PATH by the OS, which is also how a missing
/// `secret-tool` arrives: a `ProcessException` on spawn, which every caller below
/// reads as "no vault here" rather than as an error to show the user.
const String _tool = 'secret-tool';

/// This tier is the one with a keyring on it, which is true whether or not this
/// particular session has a daemon answering: the button is offered, and the
/// refusal, if it comes, comes from the write, where it is reported. The
/// alternative, probing at render time, is discussed on the seam's own
/// `vaultSupported`.
bool vaultSupported() => Platform.isAndroid ? android.vaultSupported() : true;

Future<VaultWrite> saveVaultSecret({
  required VaultEntry entry,
  required String account,
  required String secret,
  required String label,
}) async {
  if (Platform.isAndroid) {
    return android.saveVaultSecret(
      entry: entry,
      account: account,
      secret: secret,
      label: label,
    );
  }

  final List<String> attrs = _attributes(entry: entry, account: account);

  // Clear first, then store. libsecret's own replace-on-matching-attributes is
  // specified for the C call, not guaranteed for the CLI's, and two items with the
  // same attributes would make the read-back below answer for whichever one the
  // service happens to return - possibly the previous backup, which is the failure
  // this ordering prevents. Clearing nothing is normal (first save) and is not
  // consulted.
  await _run(<String>['clear', ...attrs]);

  final _Run wrote = await _write(<String>[
    'store',
    '--label=$label',
    ...attrs,
  ], secret);
  if (!wrote.ok) {
    // Includes the tool not existing: on a desktop with no libsecret this tier
    // does not have a vault, which the capability question said and the refusal
    // here confirms. Not an error to report - the screen keeps the copy and paper
    // paths on screen either way.
    return VaultWrite.refused;
  }

  final _Run read = await _run(<String>['lookup', ...attrs]);
  if (!read.ok) {
    // The write went in and the confirmation could not be had. Which of the two
    // honest neighbours that is depends on whether the service answered at all:
    // "not found" immediately after a stored write means the item is not there;
    // anything else (a D-Bus error, a timeout, the daemon dying mid-call) means we
    // never learned.
    return read.isNotFound ? VaultWrite.refused : VaultWrite.unconfirmed;
  }
  return _matches(read.out, secret) ? VaultWrite.kept : VaultWrite.refused;
}

bool vaultBackupDownloadable() =>
    Platform.isAndroid ? android.vaultBackupDownloadable() : false;

Future<bool> downloadVaultBackup({
  required String filename,
  required String contents,
}) async {
  if (Platform.isAndroid) {
    return android.downloadVaultBackup(filename: filename, contents: contents);
  }
  // No download on this tier, and no substitute for one. The honest alternatives
  // are a file written into a directory the user never chose - which is how an
  // encrypted key ends up inside a home-directory backup nobody knew about, the
  // exact exposure the vault exists to reduce - or a save dialog bought with a
  // dependency this ticket does not have. So the answer is the button is not
  // offered, and the tier that can download says it is the one doing so.
  return false;
}

/// The attributes an entry is filed under, always four of them.
///
/// `account` is what keeps two accounts on one machine from sharing an entry, and
/// it was verified rather than assumed: storing under `account=aaa` and
/// `account=bbb` leaves two items, each found by its own lookup. A stale entry is
/// harmless in a way a replaced one is not - it still recovers the account it was
/// written for - which is the asymmetry that decides the preference.
///
/// The attribute is never *dropped*, which is the part that came out of measuring
/// instead of out of design. `secret-tool lookup` matches on a subset: given fewer
/// attributes than an item carries, it returns the secret of whichever matching
/// item the service hands back first. So a short attribute list would not narrow
/// the search, it would randomise it, and the read-back that decides kept-versus-
/// refused could compare against another account's secret and report a write that
/// landed as one that did not. An unknown account therefore gets the literal
/// `unknown`, which no npub can be, rather than no attribute at all.
List<String> _attributes({
  required VaultEntry entry,
  required String account,
}) => <String>[
  'service',
  _service,
  'type',
  entry.attribute,
  'account',
  account.isEmpty ? 'unknown' : account,
];

/// Whether a read-back is byte-for-byte the secret that was written.
///
/// Strict, on a measurement rather than on a hunch: a value written to stdin
/// without a terminator came back from `lookup` without one (11 bytes in, 11
/// bytes out, no trailing 0x0a), so there is no line-ending etiquette to tolerate
/// here. Tolerance would not be harmless either - it would quietly accept a
/// service that *did* start appending something, and a secret stored mangled is a
/// secret that fails at 3 a.m. and reports itself as a wrong password.
bool _matches(String readBack, String secret) => readBack == secret;

/// The outcome of one `secret-tool` invocation.
class _Run {
  const _Run({required this.exitCode, required this.out, required this.err});

  /// Null when the program could not be run at all.
  final int? exitCode;
  final String out;
  final String err;

  bool get ok => exitCode == 0;

  /// The service answered and says there is no such item: exit 1 with nothing on
  /// stderr. A failure that printed something is a different failure - a refused
  /// connection, a bad argument, a daemon that is not there - and the caller must
  /// not read it as an empty result.
  bool get isNotFound => exitCode == 1 && err.trim().isEmpty;
}

Future<_Run> _run(List<String> args) async {
  try {
    final ProcessResult res = await Process.run(
      _tool,
      args,
      stdoutEncoding: utf8,
      stderrEncoding: utf8,
    );
    return _Run(
      exitCode: res.exitCode,
      out: '${res.stdout}',
      err: '${res.stderr}',
    );
  } on ProcessException {
    return const _Run(exitCode: null, out: '', err: '');
  }
}

/// Runs [args] with [secret] on stdin.
///
/// stdin and not argv, which is the entire reason this function is longer than
/// the one above: a secret in the argument vector is readable by any process as
/// any user through `/proc/<pid>/cmdline` for as long as the process lives, and
/// `secret-tool store` takes the secret from standard input precisely so it does
/// not have to. The label is not a secret (it names the account, which is public)
/// and rides in argv with the rest.
Future<_Run> _write(List<String> args, String secret) async {
  final Process process;
  try {
    process = await Process.start(_tool, args);
  } on ProcessException {
    return const _Run(exitCode: null, out: '', err: '');
  }
  final StringBuffer out = StringBuffer();
  final StringBuffer err = StringBuffer();
  final List<Future<void>> drained = <Future<void>>[
    process.stdout.transform(utf8.decoder).forEach(out.write),
    process.stderr.transform(utf8.decoder).forEach(err.write),
  ];
  process.stdin.write(secret);
  await process.stdin.close();
  final int exitCode = await process.exitCode;
  await Future.wait(drained);
  return _Run(exitCode: exitCode, out: out.toString(), err: err.toString());
}

// The passkey vault is the browser tier's ride (ADR 0040 amendment,
// 2026-12-19): this tier has the OS keyring the passkey provider imitates,
// reached through saveVaultSecret above. Both answers are tier facts rather
// than stubs — the same "the tier cannot, said plainly" rule the Android
// branch of vaultSupported follows.

Future<bool> passkeyVaultTakesAccountKey() async => false;

Future<String?> passkeyVaultReadAccountKey() async => null;

Future<PasskeyWrite> savePasskeyVaultSecret({
  required String account,
  required String secret,
}) async => PasskeyWrite.unavailable;
