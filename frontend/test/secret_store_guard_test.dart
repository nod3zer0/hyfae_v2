// Ticket 02's guards: the properties of the secret store that a passing test with
// a fake cannot establish, read off the sources instead.
//
// The widget tests in recovery_vault_test.dart can only ever ask the app what it
// believes it did. What is pinned here is the shape of the code that produces those
// beliefs, over every tier at once, including the one this machine cannot compile:
//
//  * the seam names all three arms, and the arm a new platform falls into is the
//    one that keeps nothing (secret_store_none.dart) rather than the one nobody
//    tested;
//  * each tier's capability answers, so a browser never reports a vault and a
//    desktop never offers a download — assertions about `_web.dart` are read from
//    its text because `dart:js_interop` does not compile on the test VM;
//  * no secret is ever written to a file, a preference store or the diagnostics
//    buffer by any of this code, which is the exposure ADR 0040 exists to close and
//    is not observable from a test that mocks the store away;
//  * nothing logs one either — the same rule reveal already holds;
//  * `SecretVaultActions` holds functions and no strings, so the object a widget
//    can reach is not a cache for the thing the widget was not allowed to keep;
//  * the recovery screen is the ONLY caller: no boot path files a copy on someone's
//    behalf, which is the "never pre-ticked, never automatic" rule in structural
//    form — a screen that saves without being asked is a screen that cannot be
//    tested for having asked;
//  * the browser's save goes through the bridge, because the Dart half of this app
//    runs in a Worker with no DOM;
//  * and the copy exists in Czech, for every key this ticket added, with the
//    English-only remainder pinned to a named list so a new untranslated string
//    fails something.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const List<String> _seamFiles = <String>[
  'lib/src/core/ffi/secret_store_seam.dart',
  'lib/src/core/ffi/secret_store_types.dart',
  'lib/src/core/ffi/secret_store_actions.dart',
  'lib/src/core/ffi/secret_store_io.dart',
  'lib/src/core/ffi/secret_store_android.dart',
  'lib/src/core/ffi/secret_store_web.dart',
  'lib/src/core/ffi/secret_store_none.dart',
];

/// Everything in the secret-store path plus the one screen that drives it.
const List<String> _secretSurface = <String>[
  ..._seamFiles,
  'lib/src/app/recovery_phrase_screen.dart',
];

String _read(String path) {
  final File f = File(path);
  expect(f.existsSync(), isTrue, reason: '$path should exist');
  return f.readAsStringSync();
}

/// [src] with its comments removed, for the checks that look for a call.
///
/// Not cosmetic: `secret_store_io.dart` spends a paragraph explaining why
/// `flutter_secure_storage` is NOT a dependency, and a substring scan over whole
/// sources reads that paragraph as a use. Comments stay readable because the rules
/// here are about code; a name in prose is not a call site. (The limitation is the
/// mirror image - a call hidden inside a block comment would also pass, which is not
/// a thing anyone does by accident.)
String _code(String src) => src
    .split('\n')
    .map((String line) {
      final String trimmed = line.trimLeft();
      if (trimmed.startsWith('//') || trimmed.startsWith('///')) return '';
      final int slash = line.indexOf('//');
      return slash < 0 ? line : line.substring(0, slash);
    })
    .join('\n');

/// Every Dart file under lib/ that is not a definition of the seam itself.
List<File> _callers() => Directory('lib')
    .listSync(recursive: true)
    .whereType<File>()
    .where((File f) {
      final String p = f.path;
      return p.endsWith('.dart') &&
          !p.contains('secret_store_') &&
          !p.endsWith('recovery_phrase_screen.dart');
    })
    .toList();

/// Whether [src] contains [needle] as the start of an identifier, not as the tail
/// of one.
///
/// A word boundary rather than a substring, because the naive version flags
/// `saveFile(` for the rule about `File(` - and `secret_store_web.dart` legitimately
/// calls the bridge's `saveFile` as its whole job. The boundary keeps the rule
/// pointed at the constructor call, which is the thing that touches disk.
bool _mentions(String src, String needle) =>
    RegExp('\\b${RegExp.escape(needle)}').hasMatch(src);

/// The strings that would put a secret where a backup job, a bug report or a
/// support export can find it. Each one is named rather than pattern-matched
/// because the point of the rule is that these paths are not incidental: writing a
/// key file needs a decision, a review, and an ADR that has already said no once.
// flutter_secure_storage is deliberately not on this list: ADR 0040's
// 2026-11-04 update names it as the reviewed Android vault backend
// (secret_store_android.dart), the Keystore-backed write this list exists
// to distinguish from — not an incidental leak path. Everything else here
// is still forbidden exactly as before, android.dart included.
const List<String> _noDiskPaths = <String>[
  'File(',
  'writeAsString',
  'openWrite',
  'Directory.systemTemp',
  'path_provider',
  'getApplicationDocuments',
  'SharedPreferences',
  'Hive',
  'sqflite',
];

/// The strings that would put a secret in a log. `debugPrint` and `print` reach
/// stdout, `developer.log` reaches the observatory and a connected DevTools
/// session, and the diagnostics buffer is shown back to the user on the
/// diagnostics screen and offered as a report.
const List<String> _noLogPaths = <String>[
  'debugPrint(',
  'print(',
  'developer.log',
  'DiagnosticsStore',
  'TelemetryService',
];

/// The English strings with no Czech translation as ticket 02 landed.
///
/// Not a claim that these are fine: `gen-l10n` falls back to English for a missing
/// key, so an untranslated Czech user sees English mid-sentence and no test notices.
/// This list is the debt, named. A new English-only string fails the test below and
/// the fix is the translation, not a line added here.
const List<String> _knownCsGaps = <String>[
  // Auth-login ticket 03: the gate's fourth way in and the sentence it answers
  // with when the extension stays quiet, English-only until the Czech pass it
  // shares with lib/l10n/untranslated.json.
  'accountGateActionSignWithExtension',
  // Multi-account ticket 04: the picker's copy, English-only until the Czech
  // pass it shares with lib/l10n/untranslated.json.
  'accountGateAddAccount',
  'accountGateAddAccountHint',
  'accountGateBackToAccounts',
  'accountGateCreateAnotherBody',
  'accountGateCreateAnotherTitle',
  // Auth-login ticket 03 again: these two sort in among the picker's strings,
  // which is where a sorted list puts a row and a refusal of the same verb.
  'accountGateErrorExtensionRefused',
  // Auth-login ticket 02: the ask beside a passphrase, the cost under it, and
  // the sentence for a saved sign-in that could not be opened. Same three-way
  // sort as above: these land between the extension's row and the picker's copy.
  'accountGateErrorResumeFailed',
  'accountGateExtensionRow',
  'accountGateKeepSignedIn',
  'accountGateKeepSignedInNote',
  'accountGatePickerBody',
  'accountGatePickerExtensionNote',
  'accountGatePickerTitle',
  'checkTierHidden',
  'checkTierPlain',
  'checkTierProminent',
  'checkVoteFailed',
  'checkVoteInvalid',
  'checkVoteQuestion',
  'checkVoteRecordedInvalid',
  'checkVoteRecordedValid',
  'checkVoteValid',
  // Post-improve-flow ticket 03: the Improve sheet's copy, English-only until
  // the Czech pass it shares with lib/l10n/untranslated.json.
  'improveAttach',
  'improveCommunityEmpty',
  'improveCommunitySection',
  'improveDraftFailed',
  'improveFork',
  'improveForkUnavailable',
  'improveNewFromPost',
  'improveNoMine',
  'improveReplaceSentence',
  'improveRowMeta',
  'improveSearchMineHint',
  'improveSheetTitle',
  'improveUnnamedRevision',
  'improveYoursEmpty',
  'improveYoursSection',
  'notificationsWikiRevised',
  'postAttachedCheckLabel',
  'postAttachedCheckUpdated',
  // Post-improve-flow ticket 04: the fork editor's attach-back copy,
  // English-only until the Czech pass.
  'wikiAttachBackFailed',
  'wikiAttachBackToPost',
  'wikiAttachBackToPostReplacing',
  'wikiChangedSinceRead',
  'wikiChangedSinceReadAction',
  'wikiDagHonoredBy',
  'wikiDagHonoredByCount',
  'wikiDagLegendResolutions',
  'wikiLastReadLabel',
  'wikiMuteFailed',
  'wikiMuteHideAttachments',
  'wikiMuteRevisions',
  'wikiMuteTitle',
  'wikiMuteTooltip',
  'wikiResolveBasisGlobal',
  'wikiResolveBasisNewest',
  'wikiResolveBasisTrusted',
];

void main() {
  test('the seam names three arms and defaults to the one that keeps nothing', () {
    final String seam = _read('lib/src/core/ffi/secret_store_seam.dart');
    // The default arm is the first name in the conditional import — the one used
    // when no `if` matches. It has to be `none`: a platform nobody thought of
    // should keep nothing and say so, rather than reach for a keyring untested.
    expect(seam, contains("import 'secret_store_none.dart'"));
    expect(
      seam,
      contains('if (dart.library.js_interop) \'secret_store_web.dart\''),
    );
    expect(seam, contains('if (dart.library.io) \'secret_store_io.dart\''));
    final RegExp order = RegExp(
      r"import 'secret_store_none\.dart'.*?secret_store_web\.dart'.*?secret_store_io\.dart'",
      dotAll: true,
    );
    expect(
      order.hasMatch(seam),
      isTrue,
      reason: 'none must be the default arm',
    );
    for (final String path in _seamFiles) {
      expect(
        File(path).existsSync(),
        isTrue,
        reason: '$path is part of the seam',
      );
    }
  });

  test('each tier says what it can do, and no tier claims what it cannot', () {
    // Read from source, not imported: `dart:js_interop` does not compile on the
    // test VM, so the browser arm can be run nowhere here. Reading it is weaker
    // than running it and stronger than nothing — which is what the browser tier's
    // copy is asserted against.
    final String io = _read('lib/src/core/ffi/secret_store_io.dart');
    // Dispatches to secret_store_android.dart on Android (Platform.isAndroid),
    // and is unconditionally true/false for every other dart:io platform
    // otherwise — the two branches checked separately below, since this
    // tier no longer answers with one literal line for both.
    expect(
      io,
      contains(
        'bool vaultSupported() => Platform.isAndroid ? android.vaultSupported() : true;',
      ),
    );
    expect(
      io,
      contains(
        'Platform.isAndroid ? android.vaultBackupDownloadable() : false;',
      ),
    );

    final String android = _read('lib/src/core/ffi/secret_store_android.dart');
    expect(android, contains('bool vaultSupported() => true;'));
    expect(android, contains('bool vaultBackupDownloadable() => false;'));

    final String web = _read('lib/src/core/ffi/secret_store_web.dart');
    expect(web, contains('bool vaultSupported() => false;'));
    expect(web, contains('bool vaultBackupDownloadable() => true;'));
    // The one artifact the browser tier can produce is a file; it must not be
    // reachable as a "vault" answer, and the function that would say so returns
    // the refusal.
    expect(web, contains('return VaultWrite.refused;'));

    final String none = _read('lib/src/core/ffi/secret_store_none.dart');
    expect(none, contains('bool vaultSupported() => false;'));
    expect(none, contains('bool vaultBackupDownloadable() => false;'));
    expect(none, contains('VaultWrite.refused'));
  });

  test(
    'the secret never reaches a file, a preference store or an analytics path',
    () {
      for (final String path in _secretSurface) {
        final String src = _code(_read(path));
        for (final String forbidden in _noDiskPaths) {
          expect(
            _mentions(src, forbidden),
            isFalse,
            reason:
                '$path mentions "$forbidden". A plaintext key, phrase or passphrase '
                'written into a file is the exposure ADR 0040 is written against - '
                'and a dotfiles or home-directory sync carries it off unnoticed.',
          );
        }
      }
    },
  );

  test('the secret never reaches a log, the diagnostics buffer or telemetry', () {
    for (final String path in _secretSurface) {
      final String src = _code(_read(path));
      for (final String forbidden in _noLogPaths) {
        expect(
          _mentions(src, forbidden),
          isFalse,
          reason:
              '$path mentions "$forbidden". The phrase, the backup password and the '
              'startup passphrase must not reach anything a person exports as a bug '
              'report; identity.reveal holds the same line for the same reason.',
        );
      }
    }
  });

  test('the actions object carries functions and holds no string', () {
    final String src = _read('lib/src/core/ffi/secret_store_actions.dart');
    // The doc claim, checked: what a widget can reach globally must not be a place
    // a secret can live past the dialog that collected it.
    expect(
      RegExp(r'final\s+String\b').hasMatch(src),
      isFalse,
      reason:
          'SecretVaultActions gained a string field. It is the one object on this '
          'path that a widget can reach from outside its own lifetime.',
    );
    expect(src, contains('static SecretVaultActions current'));
  });

  test('the recovery screen is the only caller, so nothing saves unasked', () {
    final List<String> offenders = <String>[];
    for (final File f in _callers()) {
      final String src = _code(f.readAsStringSync());
      for (final String entry in <String>[
        'saveVaultSecret(',
        'downloadVaultBackup(',
        'SecretVaultActions',
      ]) {
        if (_mentions(src, entry)) {
          offenders.add('${f.path} mentions $entry');
        }
      }
    }
    // A boot path, a settings toggle or an "encrypted backup" switch that files a
    // copy without being asked is the failure this pins: ADR 0040's UI rule is
    // that the offer is never pre-ticked, and the cheapest way to break that is to
    // make the save automatic somewhere the reader never looks.
    expect(offenders, isEmpty, reason: offenders.join('\n'));
  });

  test('the browser save is a bridge call, because the Dart half has no DOM', () {
    final String web = _read('lib/src/core/ffi/secret_store_web.dart');
    // `dart:html` (and `package:web` + `document`) do not exist inside the engine's
    // Worker: an anchor element built here would be a compile error on nothing and
    // a null reference at runtime.
    expect(web, isNot(contains('dart:html')));
    expect(web, isNot(contains('dart:js ')));
    expect(web, contains('hyfaeWorkerBridge'));

    final String bridge = _read('lib/src/core/ffi/hyfae_worker_bridge.dart');
    expect(bridge, contains('saveFile'));

    final String js = _read('web/hyfae_bridge.js');
    expect(js, contains('saveFile'));
    // The object URL outlives the click and is revoked: an unreleased blob URL per
    // export is a slow leak of the ciphertext's own bytes in the page's memory.
    expect(js, contains('revokeObjectURL'));
  });

  test('every recovery string exists in Czech too', () {
    final Map<String, Object?> en =
        jsonDecode(_read('lib/l10n/app_en.arb')) as Map<String, Object?>;
    final Map<String, Object?> cs =
        jsonDecode(_read('lib/l10n/app_cs.arb')) as Map<String, Object?>;
    final Set<String> enKeys = en.keys
        .where((String k) => !k.startsWith('@'))
        .toSet();
    final Set<String> csKeys = cs.keys
        .where((String k) => !k.startsWith('@'))
        .toSet();

    final List<String> missing =
        enKeys
            .where(
              (String k) => k.startsWith('recovery') && !csKeys.contains(k),
            )
            .toList()
          ..sort();
    expect(
      missing,
      isEmpty,
      reason:
          'gen-l10n falls back to English silently, so an untranslated Czech '
          'speaker would read these in English: $missing',
    );

    // The ratchet: anything English-only must be one of the known debts above.
    final List<String> newGaps = enKeys.difference(csKeys).toList()..sort();
    expect(
      newGaps,
      equals(_knownCsGaps),
      reason:
          'new English-only strings need Czech in the same change, not a line added '
          'to _knownCsGaps (which is a record of a debt, not a place to put one)',
    );
  });

  test('every recovery string says what it is for', () {
    final Map<String, Object?> en =
        jsonDecode(_read('lib/l10n/app_en.arb')) as Map<String, Object?>;
    final List<String> thin = <String>[];
    for (final String key in en.keys.where(
      (String k) => k.startsWith('recovery'),
    )) {
      final Object? meta = en['@$key'];
      // The descriptions here are the reason a translator can render "vault" as
      // "trezor" rather than "sejf": a one-word description is not enough for copy
      // whose job is to be understood correctly at 3 a.m.
      final String description = meta is Map
          ? '${meta['description'] ?? ''}'.trim()
          : '';
      if (description.length < 40) {
        thin.add('$key (${description.length} chars)');
      }
    }
    expect(thin, isEmpty, reason: thin.join('\n'));
  });

  test('the screen never offers the passphrase as a backup', () {
    final String src = _read('lib/src/app/recovery_phrase_screen.dart');
    // Two artifacts, two prompts, two sets of words: ADR 0040 keeps the backup
    // password and the sealing passphrase apart because they fail differently, so a
    // single "save these" action is not a simplification, it is the confusion.
    expect(src, contains('VaultEntry.accountKey'));
    expect(src, contains('VaultEntry.devicePassphrase'));
    expect(src, contains('recoveryKeyPromptBody'));
    expect(src, contains('recoveryPassphrasePromptBody'));
    // The plaintext half is never downloadable, on any tier: the only path to a
    // file is the one guarded by vaultBackupDownloadable, and only the encrypted
    // blob reaches it.
    final RegExp download = RegExp(
      r'download\(\s*filename:[^;]*?contents:\s*([^;),]+)',
      dotAll: true,
    );
    final Match? m = download.firstMatch(src);
    expect(m, isNotNull, reason: 'the download path should still exist');
    expect(
      m!.group(1)!.trim(),
      'blob',
      reason:
          'the artifact handed to a file must be the encrypted key; a startup '
          'passphrase written to a downloads folder is plaintext key material',
    );
  });
}
