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

/// The vault and the download, as far as a widget is concerned.
class SecretVaultActions {
  const SecretVaultActions({required this.save, required this.download});

  final VaultSave save;
  final VaultDownload download;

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
  );
}
