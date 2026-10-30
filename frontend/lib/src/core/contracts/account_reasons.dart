/// The account-refusal vocabulary, mirroring `backend/pkg/v3/account`.
///
/// These strings cross the Go/Dart boundary twice: on `hy_last_error_json`'s
/// `reason` field when a boot produced no engine, and on
/// `identity.changePassword`'s payload when a change was refused inside a
/// running one. The Go constants are the source of truth and
/// `pkg/v3/account/account_test.go` pins their values; this is the app's copy,
/// written by hand for the same reason `BackendEndpoints` spells the module and
/// operation names by hand — the app must compile and run against a library it
/// cannot introspect. A rename on either side is therefore a deliberate two-
/// file edit, and `test/account_gate_test.dart` asserts this app still handles
/// every value the gate can be handed.
///
/// What they are NOT is error codes for everything that can go wrong at boot:
/// a store the engine cannot open, or a module that failed to provision, has no
/// reason here, and lands on the generic failure screen instead. The list is
/// exactly the conditions where a human has a choice to make.
abstract final class AccountReasons {
  /// Nothing on this device to open: the create screen, not a passphrase field.
  static const String noAccount = 'no-account';

  /// A key exists and stays sealed until somebody types the passphrase: the
  /// unlock screen.
  static const String locked = 'locked';

  /// The passphrase was wrong. The unlock screen again, with the field
  /// re-asked — the distinction that keeps a wrong guess from looking like an
  /// empty device.
  static const String wrongPassphrase = 'wrong-passphrase';

  /// An unencrypted key from before ticket 05 is where the app can see it. The
  /// engine will not read it, so this is a screen about that key, not a
  /// passphrase field.
  static const String legacyPlaintext = 'legacy-plaintext';

  /// A create (or restore) was attempted on a device that already has an
  /// account. The app never offers that — it only shows the create screen
  /// after a `no-account` boot — so reaching it means two boots raced, and the
  /// honest answer is to unlock instead of to retry.
  static const String accountExists = 'account-exists';

  /// The boot named no account and this device holds more than one: the
  /// picker's cue to open on the list (multi-account ticket 02). Distinct from
  /// [locked], which is the same question when there is exactly one answer.
  static const String chooseAccount = 'choose-account';

  /// The boot named an account this device does not hold. Also the picker's
  /// cue: the name came from a stale record or a second process's change, and
  /// the list is what the reader can actually act on.
  static const String noSuchAccount = 'no-such-account';

  /// The passphrase the form collected is below the engine's rule. The form's
  /// problem, not a screen of its own.
  static const String weakPassphrase = 'weak-passphrase';

  /// The recovery phrase typed is not a valid one. Also the form's problem,
  /// and the one worth wording carefully: the words may be nearly right, and
  /// "invalid mnemonic" tells nobody which.
  static const String badMnemonic = 'bad-mnemonic';

  /// What is stored is not a readable envelope. Not the user's fault and not
  /// re-askable: reporting it beats sending them to a passphrase field forever.
  static const String corruptKey = 'corrupt-key';

  /// A NIP-49 backup that is well formed but does not open with the password
  /// offered at boot. Spelled apart from [wrongPassphrase] on purpose, by the
  /// backend and here: the backup's password and this device's sealing passphrase
  /// are two secrets by design (ADR 0040), so a screen that conflates them re-asks
  /// the wrong box.
  ///
  /// It entered [all] together with the gate's import form, the change that sends
  /// a `ncryptsec` field to `hy_init` at all. Until that form existed this was the
  /// one value in the vocabulary the app could never be handed, and it was left
  /// out of `all` for that reason: `all` is what a screen must be able to render,
  /// and a reason in it that no screen renders is a hole the coverage test cannot
  /// see. The same rule applies to the next reason the backend mints — add it when
  /// the field that can answer with it exists, not before.
  static const String wrongExportPassword = 'wrong-export-password';

  /// The key store itself failed (or a failure this vocabulary has no word
  /// for, which is the default). Also not re-askable.
  static const String storage = 'storage';

  /// Every value the engine can answer with.
  static const Set<String> all = <String>{
    noAccount,
    locked,
    wrongPassphrase,
    legacyPlaintext,
    accountExists,
    chooseAccount,
    noSuchAccount,
    weakPassphrase,
    badMnemonic,
    corruptKey,
    wrongExportPassword,
    storage,
  };

  /// Whether a boot failure with this reason is something the account gate has
  /// a screen for. Anything else — including the empty reason of a library that
  /// predates the field — goes to the generic failure screen, because
  /// inventing a state the engine never reported is how a screen that cannot
  /// be escaped gets shipped.
  static bool isGateReason(String reason) => gateReasons.contains(reason);

  /// The reasons that mean "a boot was refused and a screen can act on it".
  /// [weakPassphrase], [badMnemonic] and [wrongExportPassword] are deliberately
  /// absent: each one answers a field the user is standing in front of, so the
  /// form keeps showing it inline rather than moving them somewhere that cannot
  /// fix it. This is also why a form refusal leaves the paste in place: the reader
  /// is told which box was wrong, not handed a different screen.
  static const Set<String> gateReasons = <String>{
    noAccount,
    locked,
    wrongPassphrase,
    legacyPlaintext,
    accountExists,
    chooseAccount,
    noSuchAccount,
  };
}
