import '../../l10n/generated/app_localizations.dart';
import '../core/contracts/account_reasons.dart';
import 'account_gate.dart' show kMinPassphraseLength;

/// The sentence for an account refusal that a FORM has to show inline.
///
/// One table for the two forms that can be refused the same way - the account
/// gate (a passphrase typed before any node exists) and the account sheet's
/// change-passphrase form (the same passphrase typed after one does). The Go
/// side says as much in its own doc: `identity.changePassword` answers with
/// "the boot vocabulary, so the same wrong passphrase produces the same word
/// whether it was typed at a lock screen before the engine existed or into this
/// form after it". Two copies of that mapping is where the two screens would
/// drift, and a wrong passphrase reading differently in the two places is how a
/// user concludes the app is lying about one of them.
///
/// Returns null for a reason with no copy here, including the empty reason of a
/// refusal the vocabulary has no word for: the caller shows its own generic
/// sentence rather than a confident wrong one.
///
/// [forBackup] says the refusal answered the import form, where the same reason
/// is about a different object. Only [AccountReasons.corruptKey] changes
/// reading: a corrupt *stored* key and an unreadable *pasted backup* are the same
/// engine answer about two different things, and the sentence that sends somebody
/// to their recovery phrase is a wrong instruction when they are standing in the
/// form that just took a backup in. It is a parameter and not a fourth screen for
/// the same reason the table exists at all: one refusal must not read two ways
/// depending on which widget happened to catch it, so the difference is declared
/// at the call site rather than guessed downstream.
String? accountFormCopy(
  AppLocalizations l10n,
  String reason, {
  bool forBackup = false,
}) => switch (reason) {
  AccountReasons.wrongPassphrase => l10n.accountGateErrorWrongPassphrase,
  AccountReasons.weakPassphrase => l10n.accountGateErrorWeakPassphrase(
    kMinPassphraseLength,
  ),
  AccountReasons.badMnemonic => l10n.accountGateErrorBadMnemonic,
  AccountReasons.accountExists => l10n.accountGateErrorAccountExists,
  AccountReasons.corruptKey =>
    forBackup
        ? l10n.accountGateErrorBackupUnreadable
        : l10n.accountGateErrorCorruptKey,
  AccountReasons.wrongExportPassword =>
    l10n.accountGateErrorWrongExportPassword,
  AccountReasons.storage => l10n.accountGateErrorStorage,
  _ => null,
};
