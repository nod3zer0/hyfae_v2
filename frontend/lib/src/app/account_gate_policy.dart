// The pure decision half of account_gate.dart, split out so the state
// class holds lifecycle/async logic and widget-building only (code-quality
// review 2026-11-04: _AccountGateState had grown to ~1160 lines across six
// modes in one file). Every function here is a plain function of its
// arguments — no setState, no BuildContext, no engine calls — which is
// exactly what made it safe to move: account_gate_test.dart already
// exercises these through the rendered title/body/error text in every
// mode, so a behavior change here would fail the existing suite rather
// than needing a new one.
import '../../l10n/generated/app_localizations.dart';
import '../core/contracts/account_reasons.dart';
import 'account_form_copy.dart';

/// The shortest sealing passphrase, mirroring
/// `backend/pkg/sealedkey`'s `MinPasswordLength`.
///
/// The Go side states the rule and expects the UI to check it locally
/// (`sealedkey.ValidatePassword`'s comment says so in as many words), because a
/// refusal that arrives after a 150 ms Argon2 derivation is a worse reading of
/// the same sentence than one that arrives before the field loses focus. The
/// screen still handles the engine's `weak-passphrase` answer: this constant
/// makes the message early, not exclusive.
const int kMinPassphraseLength = 8;

/// Which of the account states the gate is showing.
///
/// Spelled [backup] where the screen says "open an encrypted backup": `import` is
/// a reserved word in Dart and cannot name an enum value, and the shorter name is
/// also the one the reader was given when the backup was made (the save screen
/// calls it a backup, never an import).
///
/// [picker] is the device's account list (multi-account ticket 04): the state
/// the gate opens on whenever the listing answers at least one account, and
/// nothing else. It carries a narrowing - tapping a local slot turns the state
/// into that slot's passphrase form without leaving the mode, so a refused
/// passphrase keeps the reader exactly where they typed it.
enum AccountGateMode { create, unlock, restore, backup, legacy, picker }

/// The known mode a gate [reason] names outright, or null when the reason
/// does not decide the mode by itself (see [accountGateModeFor] for the
/// fallback). Split from it because `_maybeReadLegacyKey` and other callers
/// only ever want the "do we already know" half.
AccountGateMode? accountGateListingKnownModeFor(String reason) => switch (reason) {
  AccountReasons.noAccount => AccountGateMode.create,
  AccountReasons.legacyPlaintext => AccountGateMode.legacy,
  AccountReasons.chooseAccount ||
  AccountReasons.noSuchAccount => AccountGateMode.picker,
  _ => null,
};

/// The mode a gate [reason] puts the screen in, given whether any account
/// is already listed ([hasSlots]).
///
/// `locked` and `wrong-passphrase` (the latter is the same screen with the
/// field re-asked), `account-exists`, and anything unrecognised: with
/// accounts listed, the list is the screen; without them (an unreadable
/// store degrades to none), a passphrase is the one thing that can be typed
/// at a sealed key, so the fallback asks for it rather than guessing at a
/// state the engine did not report.
AccountGateMode accountGateModeFor(String reason, {required bool hasSlots}) {
  final AccountGateMode? known = accountGateListingKnownModeFor(reason);
  if (known != null) return known;
  return hasSlots ? AccountGateMode.picker : AccountGateMode.unlock;
}

/// The screen title for [mode]. [addingToList] distinguishes a fresh device
/// create from "add another account"; [hasPickedSlot] narrows the picker
/// into that slot's unlock form, which shares the unlock title.
String accountGateTitle(
  AccountGateMode mode, {
  required bool addingToList,
  required bool hasPickedSlot,
  required AppLocalizations l10n,
}) => switch (mode) {
  AccountGateMode.create =>
    addingToList ? l10n.accountGateCreateAnotherTitle : l10n.accountGateCreateTitle,
  AccountGateMode.unlock => l10n.accountGateUnlockTitle,
  AccountGateMode.picker =>
    hasPickedSlot ? l10n.accountGateUnlockTitle : l10n.accountGatePickerTitle,
  AccountGateMode.restore => l10n.accountGateRestoreTitle,
  AccountGateMode.backup => l10n.accountGateImportTitle,
  AccountGateMode.legacy => l10n.accountGateLegacyTitle,
};

/// The screen body for [mode]. Same parameters and the same reasoning as
/// [accountGateTitle].
String accountGateBody(
  AccountGateMode mode, {
  required bool addingToList,
  required bool hasPickedSlot,
  required AppLocalizations l10n,
}) => switch (mode) {
  AccountGateMode.create =>
    addingToList ? l10n.accountGateCreateAnotherBody : l10n.accountGateCreateBody,
  AccountGateMode.unlock => l10n.accountGateUnlockBody,
  AccountGateMode.picker =>
    hasPickedSlot ? l10n.accountGateUnlockBody : l10n.accountGatePickerBody,
  AccountGateMode.restore => l10n.accountGateRestoreBody,
  AccountGateMode.backup => l10n.accountGateImportBody,
  AccountGateMode.legacy => l10n.accountGateLegacyBody,
};

/// The sentence under the fields, or null for none. A gate reason renders
/// nothing here — it already moved the mode, and its explanation *is* the
/// body above, so repeating it would be two sentences saying one thing.
///
/// Checked in the order a reader's own action outranks state from before
/// the screen existed: the two field-specific failures first, then the
/// engine's own form-error table, then the two sentences that are about
/// neither box (a stale resume, an extension refusal) and are checked last
/// because nothing that happened before the reader arrived should outvote
/// a refusal of the tap they just took.
String? accountGateErrorText(
  AppLocalizations l10n, {
  required bool lengthShort,
  required bool confirmMismatch,
  required bool backupMissing,
  required bool backupPasswordMissing,
  required String? formError,
  required bool forBackup,
  required bool resumeNoted,
  required bool extensionRefused,
  required bool demoFailed,
}) {
  if (lengthShort) {
    return l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength);
  }
  if (confirmMismatch) return l10n.accountGateErrorPassphrasesDiffer;
  if (backupMissing) return l10n.accountGateErrorBackupMissing;
  if (backupPasswordMissing) return l10n.accountGateErrorBackupPasswordMissing;
  if (formError != null) {
    return accountFormCopy(l10n, formError, forBackup: forBackup);
  }
  if (resumeNoted) return l10n.accountGateErrorResumeFailed;
  if (extensionRefused) return l10n.accountGateErrorExtensionRefused;
  if (demoFailed) return l10n.accountGateDemoFailed;
  return null;
}
