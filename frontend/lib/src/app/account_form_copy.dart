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
String? accountFormCopy(AppLocalizations l10n, String reason) =>
    switch (reason) {
      AccountReasons.wrongPassphrase => l10n.accountGateErrorWrongPassphrase,
      AccountReasons.weakPassphrase => l10n.accountGateErrorWeakPassphrase(
        kMinPassphraseLength,
      ),
      AccountReasons.badMnemonic => l10n.accountGateErrorBadMnemonic,
      AccountReasons.accountExists => l10n.accountGateErrorAccountExists,
      AccountReasons.corruptKey => l10n.accountGateErrorCorruptKey,
      AccountReasons.storage => l10n.accountGateErrorStorage,
      _ => null,
    };
