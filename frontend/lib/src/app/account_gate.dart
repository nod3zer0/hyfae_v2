import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../core/contracts/account_reasons.dart';
import '../core/ffi/account_store_seam.dart';
import '../core/ffi/hyfae_engine.dart';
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

/// Which of the five account states the gate is showing.
///
/// Spelled [backup] where the screen says "open an encrypted backup": `import` is
/// a reserved word in Dart and cannot name an enum value, and the shorter name is
/// also the one the reader was given when the backup was made (the save screen
/// calls it a backup, never an import).
enum AccountGateMode { create, unlock, restore, backup, legacy }

/// The screen in front of an app whose account is not open
/// (user-testing ticket 05).
///
/// It replaces the app rather than covering it, for the reason ticket 01
/// established for [EngineInitFailedScreen]: there is no node under it, so a
/// shell would be a feed that renders nothing. What is new here is that the
/// blocker is a *state of the device* rather than a fault - an account that has
/// not been created, or one that is sealed - so the screen is a form, and its
/// primary action is a boot rather than a retry.
///
/// The state it shows comes from the boot that failed
/// ([EngineInitException.reason]), never from a query: a locked device has no
/// engine to ask, which is the consequence ADR 0037 accepts and this widget is
/// the reason for. So the app boots once with no credentials on its own
/// initiative and reads the answer - `no-account` and `locked` are two
/// different screens, and inventing a way to tell them apart without booting
/// would be a second answer to the same question.
///
/// Five states, one widget: they are the same form with different sentences and
/// different fields, and the affordance a reader needs must not move between
/// them. The two states where something arrives from outside this device
/// ([AccountGateMode.restore] and [AccountGateMode.backup]) add their field
/// *above* the passphrase instead of replacing it, because in both of them a
/// passphrase is still being chosen for this device; the thing that arrives only
/// has to be adopted.
class AccountGate extends StatefulWidget {
  const AccountGate({
    super.key,
    required this.failure,
    required this.onBoot,
    this.busy = false,
  });

  /// The boot that put the app here. Its [EngineInitException.reason] picks the
  /// state; the message is shown only as a copyable detail, because it is the
  /// engine's prose for a bug report, not a sentence to read.
  final EngineInitException failure;

  /// Boots the engine with these credentials.
  ///
  /// The caller owns the engine object and swaps it for whatever the boot
  /// returns (the same reason the retry lives in `HyfaeApp`: a fresh boot is a
  /// fresh object, and the ProviderScope is rebuilt around it), so this widget
  /// never holds one and never sees the result. What it does wait for is the
  /// `busy` flag coming back: the failure that follows a refused passphrase
  /// arrives as a new [failure], through didUpdateWidget.
  final Future<void> Function(BootRequest account) onBoot;

  /// True while a boot is in flight. A boot now includes an Argon2id
  /// derivation (137-169 ms, measured), so the primary action is briefly
  /// unresponsive on purpose and has to look that way.
  final bool busy;

  @override
  State<AccountGate> createState() => _AccountGateState();
}

class _AccountGateState extends State<AccountGate> {
  final TextEditingController _passphrase = TextEditingController();
  final TextEditingController _confirm = TextEditingController();
  final TextEditingController _phrase = TextEditingController();

  /// The pasted NIP-49 backup and the password that opens it. Two controllers
  /// because they are two secrets (ADR 0040): the backup's password was chosen
  /// once, when the backup was made, and this device's passphrase is chosen here
  /// and changes afterwards. A single field would quietly offer the wrong one.
  final TextEditingController _backup = TextEditingController();
  final TextEditingController _backupPassword = TextEditingController();

  late AccountGateMode _mode = _modeFor(widget.failure.reason);

  /// The reason the last boot answered with, when the form should keep showing
  /// it: `weak-passphrase` and `bad-mnemonic` belong to the field the reader is
  /// standing in, so the state stays put and the sentence appears under it.
  String? _formError;

  /// Set when the passphrase fields disagree locally. Checked here rather than
  /// paid for in a boot: the engine has no idea what was typed twice, and by the
  /// time it answers, the sealing has already happened.
  bool _confirmMismatch = false;

  /// Set when the passphrase is shorter than [kMinPassphraseLength]. Its own
  /// flag rather than a shared "the form is wrong" one, because the two
  /// failures read the same field and say different things: agreeing on six
  /// characters is not the same mistake as disagreeing on twelve, and telling
  /// somebody their two fields differ when they do not is how a form loses
  /// trust.
  bool _lengthShort = false;

  /// The import form's blob field is empty, or holds something that is not a
  /// backup at all. Checked before the boot for a reason that is not impatience:
  /// an *empty* `ncryptsec` field is indistinguishable, to `hy_init`, from a boot
  /// that is not importing anything, so the paste that was forgotten mid-copy
  /// would come back as `locked` or `no-account` and move the reader to a screen
  /// that never asks for the thing they were holding.
  bool _backupMissing = false;

  /// The import form's password field is empty. NIP-49 allows an empty password
  /// and this app does not, so the engine would refuse it too, after spending a
  /// scrypt derivation to do so; and the sentence it answers with ("that password
  /// does not open it") is a worse reading of an empty box than this one.
  bool _backupPasswordMissing = false;

  /// The refusals that mean *a different state of this device*, as opposed to
  /// "what you typed did not work": only these move the form to another state.
  /// [AccountReasons.gateReasons] is wider on purpose - it decides that the
  /// reader is at a gate and not at a bug screen - and `wrong-passphrase` or
  /// `account-exists` are answers to the form in front of them, so acting on
  /// them as state changes would throw away the sentence they carry.
  static const Set<String> _stateReasons = <String>{
    AccountReasons.noAccount,
    AccountReasons.locked,
    AccountReasons.legacyPlaintext,
  };

  /// Whether this browser still holds a pre-ticket-05 plaintext key. Read once
  /// on the state's first frame, and null until then - the legacy state's
  /// "use the key this browser holds" button is only offered when it is true,
  /// because on the native tiers (and on any browser that never had one) the
  /// sentence would be a promise with nothing behind it.
  bool? _storedLegacyKey;

  @override
  void initState() {
    super.initState();
    // The refusal that put this screen here is already an answer, when it is one
    // about the form rather than about the device. `corrupt-key` arrives as the
    // FIRST failure (a sealed envelope that does not parse, so there was no
    // earlier form), and its advice has nowhere to appear if the first frame
    // waits for a didUpdateWidget that will never come.
    final String reason = widget.failure.reason;
    if (!_stateReasons.contains(reason) &&
        AccountReasons.all.contains(reason)) {
      _formError = reason;
    }
    _maybeReadLegacyKey();
  }

  @override
  void dispose() {
    _passphrase.dispose();
    _confirm.dispose();
    _phrase.dispose();
    _backup.dispose();
    _backupPassword.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(AccountGate oldWidget) {
    super.didUpdateWidget(oldWidget);
    final String reason = widget.failure.reason;
    if (reason == oldWidget.failure.reason) {
      // The same refusal twice: the sentence is already on the screen, and the
      // local checks are stale by construction, since a boot is only attempted
      // when every one of them passed.
      if (_confirmMismatch || _backupMissing || _backupPasswordMissing) {
        setState(() {
          _confirmMismatch = false;
          _backupMissing = false;
          _backupPasswordMissing = false;
        });
      }
      return;
    }
    final AccountGateMode target = _modeFor(reason);
    // A different state of the device: move to that state's sentences and let
    // it explain itself. A refusal about what was typed: stay exactly where the
    // reader is, keep what they typed, and put the sentence under the field.
    // Throwing away a mistyped passphrase because it was mistyped is the trick
    // this screen must not play.
    if (target != _mode && _stateReasons.contains(reason)) {
      setState(() {
        _mode = target;
        _formError = null;
        _confirmMismatch = false;
        _lengthShort = false;
        _backupMissing = false;
        _backupPasswordMissing = false;
        _maybeReadLegacyKey();
      });
      return;
    }
    setState(() {
      _formError = AccountReasons.all.contains(reason) ? reason : null;
      _confirmMismatch = false;
      _lengthShort = false;
      // The two local import checks answer a paste that never left this widget,
      // so an answer from the engine supersedes them: the blob did leave, and
      // whatever came back is about it.
      _backupMissing = false;
      _backupPasswordMissing = false;
    });
  }

  /// Asks the browser whether it still holds a pre-ticket-05 plaintext key,
  /// once, and only where the answer is used. The native tiers answer null
  /// without asking anything (account_store_seam's none-tier file).
  void _maybeReadLegacyKey() {
    if (_mode != AccountGateMode.legacy || _storedLegacyKey != null) return;
    readLegacyMnemonic().then((String? stored) {
      if (mounted) setState(() => _storedLegacyKey = stored != null);
    });
  }

  static AccountGateMode _modeFor(String reason) => switch (reason) {
    AccountReasons.noAccount => AccountGateMode.create,
    AccountReasons.accountExists => AccountGateMode.unlock,
    AccountReasons.legacyPlaintext => AccountGateMode.legacy,
    // `locked` and `wrong-passphrase` (the latter is the same screen with
    // the field re-asked), and anything unrecognised: a passphrase is the
    // one thing that can be typed at a sealed key, so the fallback asks for
    // it rather than guessing at a state the engine did not report.
    _ => AccountGateMode.unlock,
  };

  Future<void> _boot(BootRequest account) async {
    await widget.onBoot(account);
    // Nothing to clear on success (this widget is gone with the old engine) and
    // nothing to clear on failure either: the passphrase stays typed so a
    // misread word can be fixed rather than retyped, and the fields of a boot
    // that *succeeded* are wiped with the state that held them.
  }

  /// Checks the two passphrase fields the way the engine will, and shows the
  /// sentence that belongs to whichever failed. Returns true when the boot must
  /// not happen.
  ///
  /// Used by the two states where a passphrase is being *chosen* (create, and
  /// the import form sealing a pasted key), not by the ones where it is only
  /// being typed. Checked here so a short passphrase is refused before it is paid
  /// for in an Argon2id derivation, and so the two failures keep their own
  /// sentences. The engine still gets the chance to refuse on the same rule (it
  /// owns the rule); this only makes the answer arrive sooner.
  bool _passphraseFieldsFail() {
    final String passphrase = _passphrase.text;
    final bool short = passphrase.length < kMinPassphraseLength;
    final bool differ = passphrase != _confirm.text;
    if (short || differ) {
      setState(() {
        _lengthShort = short;
        _confirmMismatch = differ;
      });
      return true;
    }
    return false;
  }

  void _submitCreate() {
    if (_passphraseFieldsFail()) return;
    _boot(BootRequest(passphrase: _passphrase.text, createAccount: true));
  }

  /// The import form's boot: the backup, the password that opens it, and the
  /// passphrase this device will seal it under.
  ///
  /// The blob goes in trimmed and otherwise untouched. Trailing whitespace is
  /// what a paste from a password manager or a text file brings, and bech32
  /// refuses it; case is left exactly as pasted because bech32 is case-insensitive
  /// by spec and silently rewriting key material to normalise it is not this
  /// screen's business. Everything else about the blob is the engine's judgement,
  /// which is why there is no checksum here: a shape check that passed would
  /// still not tell the reader whether the file opens.
  void _submitBackup() {
    final String blob = _backup.text.trim();
    if (blob.isEmpty || !blob.toLowerCase().startsWith(_ncryptsecPrefix)) {
      setState(() {
        _backupMissing = true;
        _backupPasswordMissing = false;
      });
      return;
    }
    if (_backupPassword.text.isEmpty) {
      setState(() {
        _backupMissing = false;
        _backupPasswordMissing = true;
      });
      return;
    }
    if (_passphraseFieldsFail()) return;
    _boot(
      BootRequest(
        passphrase: _passphrase.text,
        ncryptsec: blob,
        ncryptsecPassword: _backupPassword.text,
      ),
    );
  }

  /// The bech32 human-readable part NIP-49 reserves for this format, spelled here
  /// rather than imported because the Dart side never parses the blob - it hands
  /// the whole string to `hy_init` (ADR 0040 puts the key bytes behind Go). This
  /// is a "did you paste the right thing" check and nothing more.
  static const String _ncryptsecPrefix = 'ncryptsec1';

  void _submitRestore() => _boot(
    BootRequest(
      passphrase: _passphrase.text,
      restoreMnemonic: _phrase.text.trim(),
    ),
  );

  void _submitUnlock() => _boot(BootRequest(passphrase: _passphrase.text));

  /// Leaves the legacy state for the restore form, with the words this browser
  /// is holding already filled in when it holds any.
  ///
  /// This is the only route a pre-ticket-05 plaintext key has into a sealed
  /// account: the engine refuses to read that entry as a key (the
  /// `legacy-plaintext` refusal *is* that refusal, and it names the store rather
  /// than the contents), so the words have to arrive the way a stranger's words
  /// arrive - typed into the restore field. Nothing here deletes the entry: the
  /// app that moves a key is allowed to read it, and the app that deletes the
  /// last copy of one is not, so the copy stays until its owner decides
  /// otherwise, which the debug screen can show them.
  Future<void> _enterRestorePath() async {
    final String? stored = await readLegacyMnemonic();
    if (!mounted) return;
    setState(() {
      _mode = AccountGateMode.restore;
      _storedLegacyKey = stored != null;
      if (stored != null) _phrase.text = stored;
      _formError = null;
      _lengthShort = false;
      _confirmMismatch = false;
    });
  }

  /// Moves between the create and restore forms by the reader's own hand. What
  /// was typed is kept (the passphrase belongs to the person, not to the
  /// state); only the answers a different state could not have given are
  /// cleared, so a refusal from the create form cannot follow the reader into
  /// the restore form and vice versa.
  void _goTo(AccountGateMode mode) => setState(() {
    _mode = mode;
    _formError = null;
    _lengthShort = false;
    _confirmMismatch = false;
    _backupMissing = false;
    _backupPasswordMissing = false;
  });

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space5,
              vertical: HyfaeTokens.space6,
            ),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 460),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(_title(l10n), style: HyfaeText.display),
                  const SizedBox(height: HyfaeTokens.space3),
                  Text(_body(l10n), style: HyfaeText.body),
                  const SizedBox(height: HyfaeTokens.space5),
                  // The legacy state asks for nothing: no passphrase can open a
                  // key that was never sealed, so a field there would be an
                  // invitation to type the thing the answer refuses.
                  if (_mode != AccountGateMode.legacy) ...<Widget>[
                    if (_mode == AccountGateMode.restore) ...<Widget>[
                      _phraseField(l10n),
                      const SizedBox(height: HyfaeTokens.space3),
                    ],
                    if (_mode == AccountGateMode.backup) ...<Widget>[
                      _backupField(l10n),
                      const SizedBox(height: HyfaeTokens.space3),
                      _backupPasswordField(l10n),
                      const SizedBox(height: HyfaeTokens.space3),
                    ],
                    _passphraseField(l10n),
                    if (_choosingPassphrase) ...<Widget>[
                      const SizedBox(height: HyfaeTokens.space3),
                      _confirmField(l10n),
                    ],
                  ],
                  if (_errorText(l10n) != null) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space3),
                    // The red rides the icon, not the words: red at text weight
                    // fails contrast, and the sentence is the part that has to
                    // be read (design doctrine).
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        const Padding(
                          padding: EdgeInsets.only(top: 2),
                          child: Icon(
                            Icons.info_outline,
                            size: 16,
                            color: HyfaeTokens.red,
                          ),
                        ),
                        const SizedBox(width: HyfaeTokens.space2),
                        Expanded(
                          child: Text(
                            _errorText(l10n)!,
                            style: HyfaeText.bodySmall.copyWith(
                              color: HyfaeTokens.textPrimary,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                  const SizedBox(height: HyfaeTokens.space5),
                  _actions(l10n),
                  // Only the unlock state needs "nobody can reset this": on the
                  // create state the sentence belongs where the choice is being
                  // made, not under the button, and the two other states *are*
                  // the recovery path, so it would read as an accusation.
                  if (_mode == AccountGateMode.unlock) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space4),
                    Text(l10n.accountGateNoRecovery, style: HyfaeText.caption),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  String _title(AppLocalizations l10n) => switch (_mode) {
    AccountGateMode.create => l10n.accountGateCreateTitle,
    AccountGateMode.unlock => l10n.accountGateUnlockTitle,
    AccountGateMode.restore => l10n.accountGateRestoreTitle,
    AccountGateMode.backup => l10n.accountGateImportTitle,
    AccountGateMode.legacy => l10n.accountGateLegacyTitle,
  };

  String _body(AppLocalizations l10n) => switch (_mode) {
    AccountGateMode.create => l10n.accountGateCreateBody,
    AccountGateMode.unlock => l10n.accountGateUnlockBody,
    AccountGateMode.restore => l10n.accountGateRestoreBody,
    AccountGateMode.backup => l10n.accountGateImportBody,
    AccountGateMode.legacy => l10n.accountGateLegacyBody,
  };

  /// Whether this state is *choosing* a passphrase (create, import) rather than
  /// typing one that already exists. It decides two things: the length rule is
  /// the reader's problem, and the field has to be typed twice.
  bool get _choosingPassphrase =>
      _mode == AccountGateMode.create || _mode == AccountGateMode.backup;

  /// The sentence under the fields, or null for none. A gate reason renders
  /// nothing here - it already moved the state, and its explanation *is* the
  /// body above, so repeating it would be two sentences saying one thing.
  String? _errorText(AppLocalizations l10n) {
    if (_lengthShort) {
      return l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength);
    }
    if (_confirmMismatch) return l10n.accountGateErrorPassphrasesDiffer;
    if (_backupMissing) return l10n.accountGateErrorBackupMissing;
    if (_backupPasswordMissing) {
      return l10n.accountGateErrorBackupPasswordMissing;
    }
    final String? reason = _formError;
    // The same table the account sheet's change-passphrase form reads, so one
    // refusal cannot read differently on the two sides of a boot. The import form
    // says which of its two boxes a refusal is about, because `corrupt-key` means
    // the pasted backup there and the stored key everywhere else.
    return reason == null
        ? null
        : accountFormCopy(
            l10n,
            reason,
            forBackup: _mode == AccountGateMode.backup,
          );
  }

  Widget _passphraseField(AppLocalizations l10n) => _PasswordField(
    controller: _passphrase,
    label: l10n.accountGatePassphraseLabel,
    rule: _choosingPassphrase
        ? l10n.accountGatePassphraseRule(kMinPassphraseLength)
        : null,
    // In the import form this is the third field down, and the reader arrives at
    // the first one, so the focus must not be claimed from above it.
    autofocus: _mode != AccountGateMode.backup,
    onSubmitted: switch (_mode) {
      AccountGateMode.create => _submitCreate,
      AccountGateMode.backup => _submitBackup,
      AccountGateMode.restore => _submitRestore,
      _ => _submitUnlock,
    },
    enabled: !widget.busy,
  );

  /// The pasted backup. In the clear, and with every correction the platform
  /// might offer switched off: this is ciphertext, so nothing about it is a
  /// secret from its owner, and a single character the keyboard changed on the way
  /// in is a backup that will not open. Multiline because the artifact is 91
  /// bytes of bech32 (roughly 140 characters), which is a wrapped paste rather
  /// than a word.
  Widget _backupField(AppLocalizations l10n) => TextFormField(
    controller: _backup,
    enabled: !widget.busy,
    minLines: 3,
    maxLines: 4,
    autocorrect: false,
    enableSuggestions: false,
    decoration: InputDecoration(
      labelText: l10n.accountGateBackupLabel,
      helperText: l10n.accountGateBackupHelper,
      helperMaxLines: 2,
      border: const OutlineInputBorder(),
    ),
    style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
  );

  /// The backup's own password, kept visibly apart from the passphrase field
  /// below it by its helper text rather than by placement alone: these are two
  /// secrets, and the day they are treated as one is the day every saved backup
  /// stops opening (ADR 0040).
  Widget _backupPasswordField(AppLocalizations l10n) => _PasswordField(
    controller: _backupPassword,
    label: l10n.accountGateBackupPasswordLabel,
    rule: l10n.accountGateBackupPasswordRule,
    autofocus: false,
    onSubmitted: _submitBackup,
    enabled: !widget.busy,
  );

  Widget _confirmField(AppLocalizations l10n) => _PasswordField(
    controller: _confirm,
    label: l10n.accountGatePassphraseConfirmLabel,
    onSubmitted: _submitCreate,
    enabled: !widget.busy,
  );

  Widget _phraseField(AppLocalizations l10n) => TextFormField(
    controller: _phrase,
    enabled: !widget.busy,
    minLines: 2,
    maxLines: 3,
    // The words are not a secret from the person who owns them, and every
    // mistake in them costs an account: shown in the clear, so a transposed
    // pair is visible before the boot that would refuse it.
    decoration: InputDecoration(
      labelText: l10n.accountGateRecoveryPhraseLabel,
      helperText: l10n.accountGateRecoveryPhraseHelper,
      helperMaxLines: 3,
      border: const OutlineInputBorder(),
    ),
    style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
  );

  Widget _actions(AppLocalizations l10n) {
    // One primary action per state, disabled while a boot runs rather than
    // hidden: the reader should be able to see the thing they pressed.
    final (VoidCallback, String) primary = switch (_mode) {
      AccountGateMode.create => (_submitCreate, l10n.accountGateActionCreate),
      AccountGateMode.restore => (
        _submitRestore,
        l10n.accountGateActionRestore,
      ),
      AccountGateMode.backup => (_submitBackup, l10n.accountGateActionImport),
      AccountGateMode.unlock => (_submitUnlock, l10n.accountGateActionUnlock),
      // The legacy state's action is not a boot: it walks the reader into the
      // restore form, with the browser's own words filled in when it has them.
      // Until the storage read answers, neither label would be true, so the
      // button says what it is doing.
      AccountGateMode.legacy => (
        _enterRestorePath,
        switch (_storedLegacyKey) {
          null => l10n.accountGateWorking,
          true => l10n.accountGateActionUseStoredKey,
          false => l10n.accountGateActionHavePhrase,
        },
      ),
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        FilledButton(
          onPressed: widget.busy ? null : primary.$1,
          child: Text(
            widget.busy && _mode != AccountGateMode.legacy
                ? l10n.accountGateWorking
                : primary.$2,
          ),
        ),
        // Only the create screen offers a way in from outside: `restore` and
        // `ncryptsec` onto a device that already has an account are both refused
        // with `account-exists`, so offering either on the unlock screen would be
        // a button whose only outcome is an error. A device with no account is
        // exactly where both would work, which is why they sit here and nowhere
        // else. The two are peers, not an order: the words and the encrypted
        // backup recover the same account, and only the reader knows which they
        // were given, so neither is offered as the other's fallback.
        if (_mode == AccountGateMode.create) ...<Widget>[
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: widget.busy
                  ? null
                  : () => _goTo(AccountGateMode.restore),
              child: Text(l10n.accountGateActionHavePhrase),
            ),
          ),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: widget.busy
                  ? null
                  : () => _goTo(AccountGateMode.backup),
              child: Text(l10n.accountGateActionHaveBackup),
            ),
          ),
        ],
        if ((_mode == AccountGateMode.restore ||
                _mode == AccountGateMode.backup) &&
            _isCreatePath)
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: widget.busy
                  ? null
                  : () => _goTo(AccountGateMode.create),
              child: Text(l10n.accountGateActionCreateInstead),
            ),
          ),
      ],
    );
  }

  /// The restore form came from the create screen (a cold device), not from the
  /// legacy screen - which is the only case where going back to "make a new
  /// account instead" is something the engine will do.
  bool get _isCreatePath => widget.failure.reason == AccountReasons.noAccount;
}

/// One passphrase field with its own visibility toggle: a passphrase nobody can
/// check they typed correctly is a passphrase that will be typed again.
class _PasswordField extends StatefulWidget {
  const _PasswordField({
    required this.controller,
    required this.label,
    this.rule,
    this.onSubmitted,
    this.enabled = true,
    this.autofocus = true,
  });

  final TextEditingController controller;
  final String label;

  /// The length rule, shown as helper text where one is being asked for. Null
  /// when the field is only opening a key (the rule is not the reader's problem
  /// then, and a hint about it under an unlock field is noise).
  final String? rule;
  final VoidCallback? onSubmitted;
  final bool enabled;

  /// False below a field the reader has to fill first. The single-field states
  /// want focus on arrival; the import form does not, because the thing to paste
  /// sits above this.
  final bool autofocus;

  @override
  State<_PasswordField> createState() => _PasswordFieldState();
}

class _PasswordFieldState extends State<_PasswordField> {
  bool _visible = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return TextFormField(
      controller: widget.controller,
      obscureText: !_visible,
      enabled: widget.enabled,
      autofocus: widget.autofocus,
      // Passphrases are typed, not guessed; the platform's autocorrect is a
      // source of wrong ones.
      autocorrect: false,
      enableSuggestions: false,
      decoration: InputDecoration(
        labelText: widget.label,
        helperText: widget.rule,
        helperMaxLines: 2,
        border: const OutlineInputBorder(),
        suffixIcon: IconButton(
          // Material icons rather than the two lookalike characters a
          // hand-rolled toggle would need (and the emoji rule beside it).
          icon: Icon(
            _visible
                ? Icons.visibility_off_outlined
                : Icons.visibility_outlined,
          ),
          onPressed: () => setState(() => _visible = !_visible),
          tooltip: _visible
              ? l10n.accountGateHidePassphrase
              : l10n.accountGateShowPassphrase,
        ),
      ),
      style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
      onFieldSubmitted: (_) => widget.onSubmitted?.call(),
    );
  }
}
