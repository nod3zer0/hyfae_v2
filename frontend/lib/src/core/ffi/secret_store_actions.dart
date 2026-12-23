// The screen-facing handle on the secret-store seam (ticket 02).
//
// The seam is a set of top-level functions, which is right for what a seam is and
// wrong for what a widget test needs: the arm `flutter test` selects is the
// desktop one, so a screen that calls `saveVaultSecret` directly cannot be tapped
// in a test without writing to whoever runs the test's own keyring. The two
// functions that reach outside the process therefore travel together as one
// swappable object. The two that do not (`vaultSupported`,
// `vaultBackupDownloadable`) are compile-time tier facts and stay direct calls:
// wrapping them would only give a test a second way to say something the build
// already decided.
//
// What this does NOT hold is a secret. Four functions and no fields beside them,
// and it says so here because this file is the one place the rule could be
// misread: the recovery screen keeps the phrase in widget state that dies with the
// widget precisely because a provider would keep it alive past every screen that
// was allowed to see it. A provider of *capabilities* is not a provider of
// secrets, and this is only ever the first.
import 'package:frontend/src/core/ffi/secret_store_seam.dart';

/// Writes a secret to the vault and reports which of the three things happened.
typedef VaultSave =
    Future<VaultWrite> Function({
      required VaultEntry entry,
      required String account,
      required String secret,
      required String label,
    });

/// Hands a file to the tier that can hand out files.
typedef VaultDownload =
    Future<bool> Function({required String filename, required String contents});

/// Whether the passkey vault could take [entry] — asked of the browser, so it
/// travels with the swappable object like every other function here.
typedef PasskeyVaultProbe = Future<bool> Function(VaultEntry entry);

/// Files the account key into the passkey vault. Only ever reached where the
/// probe said yes, which is why it takes no entry: the screen already decided
/// what goes into this vault and the passphrase never does.
typedef PasskeyVaultSave =
    Future<PasskeyWrite> Function({
      required String account,
      required String secret,
    });

/// Reads the account key back out of the passkey vault (the gate's import
/// form). Null is "nothing here", not an error.
typedef PasskeyVaultRead = Future<String?> Function();

/// The vault and the download, as far as a widget is concerned.
class SecretVaultActions {
  const SecretVaultActions({
    required this.save,
    required this.download,
    required this.passkeyProbe,
    required this.passkeySave,
    required this.passkeyRead,
  });

  final VaultSave save;
  final VaultDownload download;

  /// The passkey vault's three functions (ADR 0040 amendment), reached only
  /// where the probe said yes. Same swappable-object discipline as [save]: a
  /// widget test pins fakes rather than standing up a platform credential
  /// store, and the probe is swappable for the same reason the save is — it
  /// asks the browser, and a test's build answers for the desktop it runs on.
  final PasskeyVaultProbe passkeyProbe;
  final PasskeyVaultSave passkeySave;
  final PasskeyVaultRead passkeyRead;

  /// What the screens use.
  ///
  /// A settable static rather than a Provider for the reason
  /// `model_download_provider.dart` gives for `modelStatusProbe`: the app mounted
  /// in a widget test builds its OWN `ProviderScope` (`HyfaeApp`), so an override
  /// passed to a harness has nowhere to be attached. A test assigns its own and
  /// restores this one in `addTearDown`, which is the discipline that makes a
  /// global survivable here: the window in which it is not the platform's is one
  /// test body long.
  static SecretVaultActions current = const SecretVaultActions(
    save: saveVaultSecret,
    download: downloadVaultBackup,
    passkeyProbe: passkeyVaultTakes,
    passkeySave: savePasskeyVaultSecret,
    passkeyRead: passkeyVaultReadAccountKey,
  );
}
