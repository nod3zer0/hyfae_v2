import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/l10n/language_choice_row.dart';
import '../../modules/profile/qr_scan_screen.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../core/contracts/account_reasons.dart';
import '../core/ffi/account_store_seam.dart';
import '../core/ffi/hyfae_engine.dart';
import '../core/ffi/secret_store_actions.dart';
import '../core/ffi/secret_store_seam.dart';
import 'account_gate_policy.dart';
import 'account_slots_provider.dart';
import 'keep_signed_in_provider.dart';
import 'nip07_provider.dart';

export 'account_gate_policy.dart' show AccountGateMode, kMinPassphraseLength;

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
class AccountGate extends ConsumerStatefulWidget {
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

  /// Boots the engine with these credentials, and answers whether an account
  /// opened.
  ///
  /// The caller owns the engine object and swaps it for whatever the boot
  /// returns (the same reason the retry lives in `HyfaeApp`: a fresh boot is a
  /// fresh object, and the ProviderScope is rebuilt around it), so this widget
  /// never holds one. What it sees is the answer plus the `busy` flag coming
  /// back: a refusal about the device or about a field arrives as a new
  /// [failure] through didUpdateWidget and moves or annotates the form.
  ///
  /// The bool exists for the one refusal that is neither - a browser extension
  /// that stayed quiet, or that the reader refused at its own prompt. It changes
  /// no state of the device, so it names no reason, so there is no new [failure]
  /// sentence to show; and the gate is the only party that knows which verb was
  /// tapped. `_askExtension` is the one caller that reads it (auth-login
  /// ticket 03).
  final Future<bool> Function(BootRequest account) onBoot;

  /// True while a boot is in flight. A boot now includes an Argon2id
  /// derivation (137-169 ms, measured), so the primary action is briefly
  /// unresponsive on purpose and has to look that way.
  final bool busy;

  /// Overridable in widget tests; production opens the app's real scanner.
  static Future<String?> Function(BuildContext context) backupQrScanner =
      (context) => Navigator.of(context).push<String>(
        MaterialPageRoute<String>(builder: (_) => const QrScanScreen()),
      );

  @override
  ConsumerState<AccountGate> createState() => _AccountGateState();
}

class _AccountGateState extends ConsumerState<AccountGate> {
  final TextEditingController _passphrase = TextEditingController();
  final TextEditingController _confirm = TextEditingController();
  final TextEditingController _phrase = TextEditingController();

  /// The pasted NIP-49 backup and the password that opens it. Two controllers
  /// because they are two secrets (ADR 0040): the backup's password was chosen
  /// once, when the backup was made, and this device's passphrase is chosen here
  /// and changes afterwards. A single field would quietly offer the wrong one.
  final TextEditingController _backup = TextEditingController();
  final TextEditingController _backupPassword = TextEditingController();

  late AccountGateMode _mode;

  /// The device's account records, once [accountSlotsProvider] has answered.
  /// The state that depends on the listing (the picker, and every reason whose
  /// screen changes with the account count) waits for this instead of flashing
  /// a bare passphrase form underneath it.
  List<AccountSlot> _slots = const <AccountSlot>[];
  bool _listingLoaded = false;

  /// Whether [_mode] has been decided. The `no-account` and legacy refusals
  /// decide from the reason alone (their screens do not change with the count);
  /// `locked` and its kin wait for the listing, because one account is a
  /// passphrase form and several is a picker (multi-account ticket 04).
  bool _modeReady = false;

  /// The picker row the reader tapped, narrowing the picker state to that
  /// slot's passphrase form. Null in the list itself, and after a marker slot
  /// (an extension account has no passphrase to ask for - its tap boots
  /// straight into the handshake).
  AccountSlot? _picked;

  /// Set when the reader asked for their browser extension's key and the boot
  /// that followed opened nothing (auth-login ticket 03).
  ///
  /// A flag of this widget rather than a reason on the failure, because the
  /// failure carries nothing to sort by: a NIP-07 provider that is absent, or
  /// that the reader just refused at its own prompt, rejects before the engine
  /// exists, so there is no account-state refusal to name and no state to move
  /// to. The gate knows what it asked for, which is the whole of what is known.
  /// Set only after a boot of the extension's key, cleared by any other move the
  /// reader makes, so the sentence never outlives the tap it describes.
  bool _extensionRefused = false;

  /// Whether this tier offers the one-tap demo account (demo-account
  /// ticket 04). Null until the seam answers: the row is a promise that a
  /// seed can run, so it waits for the answer rather than flashing in and
  /// out on a slow lookup.
  bool? _demoOffered;

  /// True while the demo seed (or reseed) runs. The gate's own flag rather
  /// than [AccountGate.busy], because that one belongs to a boot - the seed
  /// happens before any boot exists, on the tap that is about to ask for
  /// one, and the row's disabled state plus its seeding note are the whole
  /// of what the reader should see meanwhile.
  bool _demoSeeding = false;
  bool _deleting = false;

  /// Set when a demo seed was asked for and answered with a failure. Same
  /// shape as [_extensionRefused] for the same reason: nothing about the
  /// device's accounts changed, so there is no reason to name and no state
  /// to move to - just the sentence under the row that says the tap did not
  /// work, cleared by the reader's next move.
  bool _demoFailed = false;

  /// Whether the reader asked this browser to keep them signed in (ADR 0044).
  ///
  /// False until they tick it, in every state, on every load: ADR 0040's rule
  /// that a consent this wide is never pre-ticked and never automatic, in the
  /// form the web tier needs. It is asked beside the passphrase because that is
  /// the secret being kept, and it is kept across the moves between the add
  /// forms for the reason the typed passphrase is kept - it is the reader's
  /// answer about this browser, not an answer about which form they are on.
  ///
  /// One ask per boot, carried by [BootRequest.keepSignedIn], and never sent on
  /// a boot that has no passphrase to keep: the extension's key is not this
  /// browser's to remember, which is why [_askExtension] builds its request
  /// without this field.
  bool _keepSignedIn = false;

  /// Set when this browser threw away a saved sign-in it could not open, read
  /// once from the web glue as this state builds (ADR 0044).
  ///
  /// Read in [initState] rather than watched, because the answer is a one-shot:
  /// the glue forgets it the moment it is given, since the sentence is about the
  /// load that just happened. A gate the reader reaches later in the same
  /// session - after a log out, say - must not be told the news a second time,
  /// by which point it would be a lie: a log out revokes the saved sign-ins on
  /// purpose, and nothing was thrown away there.
  bool _resumeNoted = false;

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

  /// Whether this browser's passkey store could hand the import form the
  /// backup it asks for (ADR 0040 amendment): asked once in [initState], and
  /// null until it answers, the same settle-once shape [_storedLegacyKey]
  /// below takes. True adds one TextButton to the backup form — "use the
  /// backup this browser's passkey holds" — which fills the same field a
  /// paste would, and then the ordinary submit (password, passphrase, boot)
  /// does the rest, so the import path gains no second boot shape.
  bool? _passkeyOffered;

  /// The refusals that mean *a different state of this device*, as opposed to
  /// "what you typed did not work": only these move the form to another state.
  /// [AccountReasons.gateReasons] is wider on purpose - it decides that the
  /// reader is at a gate and not at a bug screen - and `wrong-passphrase` or
  /// `account-exists` are answers to the form in front of them, so acting on
  /// them as state changes would throw away the sentence they carry.
  ///
  /// `choose-account` and `no-such-account` belong here: both are the engine
  /// saying "ask the list", which is a state (the picker), not a field's
  /// sentence.
  static const Set<String> _stateReasons = <String>{
    AccountReasons.noAccount,
    AccountReasons.locked,
    AccountReasons.legacyPlaintext,
    AccountReasons.chooseAccount,
    AccountReasons.noSuchAccount,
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
    final String reason = widget.failure.reason;
    // The two refusals whose screen is independent of the account count decide
    // immediately. Everything else (`locked`, the picker's own reasons) waits
    // for the listing in build() rather than guessing.
    if (reason == AccountReasons.noAccount ||
        reason == AccountReasons.legacyPlaintext) {
      _mode = _modeFor(reason);
      _modeReady = true;
    }
    // The refusal that put this screen here is already an answer, when it is one
    // about the form rather than about the device. `corrupt-key` arrives as the
    // FIRST failure (a sealed envelope that does not parse, so there was no
    // earlier form), and its advice has nowhere to appear if the first frame
    // waits for a didUpdateWidget that will never come.
    if (!_stateReasons.contains(reason) &&
        AccountReasons.all.contains(reason)) {
      _formError = reason;
    }
    // The one-shot from the glue, taken here rather than in build because build
    // runs again on every frame this state lives through, and a read-once answer
    // spent on a repaint is a sentence that vanishes for no reason the reader
    // could follow. On the native tiers, and in every widget test that does not
    // assign over the seam, this is simply false.
    _resumeNoted = takeResumeNote();
    _maybeReadLegacyKey();
    _resolveDemoOffered();
    _resolvePasskeyOffered();
  }

  /// Asks the seam, once, whether the passkey row belongs on the backup form
  /// (ADR 0040 amendment). A capability question like [_resolveDemoOffered]'s,
  /// one level out: the browser answers for this page load, the platform's
  /// answer rides in the seam's own probe. False on every tier without the
  /// passkey vault, so the row simply does not render there — the paste field
  /// is the same field it ever was.
  void _resolvePasskeyOffered() {
    () async {
      final bool offered = await SecretVaultActions.current.passkeyProbe(
        VaultEntry.accountKey,
      );
      if (!mounted) return;
      setState(() => _passkeyOffered = offered);
    }();
  }

  /// Fills the backup field from the passkey vault, after one platform prompt
  /// the reader answers themselves. The field is filled, not submitted: the
  /// password and the passphrase still come from the reader, which keeps this
  /// row a convenience beside the paste field rather than a second import
  /// flow. An empty answer (nothing here, prompt dismissed) leaves the form
  /// exactly as it was — there is no error state for "the vault had nothing",
  /// because the paste field is the answer to that and it is still on screen.
  Future<void> _fillBackupFromPasskey() async {
    final String? secret = await SecretVaultActions.current.passkeyRead();
    if (!mounted || secret == null) return;
    setState(() {
      _backup.text = secret;
      _backupMissing = false;
    });
  }

  /// Asks the seam, once, whether the demo row belongs on this picker. The
  /// answer is a tier fact (native library exports the symbol, or not), so
  /// it cannot change while this gate lives - and a reader who never scrolls
  /// to the row still pays nothing for the question being asked.
  void _resolveDemoOffered() {
    () async {
      final bool offered = await demoAccountAvailable();
      if (!mounted) return;
      setState(() {
        _demoOffered = offered;
        // A demo is a selectable account even though no stored slot
        // exists yet. Do not force a fresh device through account
        // creation first just because the initial `no-account` reason
        // chose create. The listing gate matters only for the locked
        // case: there an in-flight listing makes empty _slots a lie, and
        // pinning the picker on it raced the listing — the reader saw a
        // rowless picker with no passphrase form. For noAccount the
        // empty listing IS the truth (a fresh device has no slots), and
        // the probe legitimately overrides the create mode build()
        // settled while the probe was still in flight.
        if (offered &&
            (widget.failure.reason == AccountReasons.noAccount ||
                (widget.failure.reason == AccountReasons.locked &&
                    _listingLoaded &&
                    _slots.isEmpty))) {
          _mode = AccountGateMode.picker;
          _modeReady = true;
        }
      });
    }();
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
    // A different state of the device: move to that state's sentences and let
    // it explain itself. A refusal about what was typed: stay exactly where the
    // reader is, keep what they typed, and put the sentence under the field.
    // Throwing away a mistyped passphrase because it was mistyped is the trick
    // this screen must not play.
    if (_stateReasons.contains(reason)) {
      // The reasons that ask for the list also RE-ASK it: `no-such-account`
      // means the name the boot carried names nothing any more, so the records
      // this state was built from are stale by construction.
      final bool relist =
          reason == AccountReasons.chooseAccount ||
          reason == AccountReasons.noSuchAccount;
      setState(() {
        _picked = null;
        if (relist) _listingLoaded = false;
        final AccountGateMode? known = _listingKnownModeFor(reason);
        if (known != null) {
          _mode = known;
          _modeReady = true;
        } else if (_listingLoaded) {
          _mode = _modeFor(reason);
          _modeReady = true;
        } else {
          // The reason needs the account count and the listing has not landed
          // (or was just invalidated): leave the mode undecided and let
          // build() settle it when the records arrive.
          _modeReady = false;
        }
        _formError = null;
        _extensionRefused = false;
        _confirmMismatch = false;
        _lengthShort = false;
        _backupMissing = false;
        _backupPasswordMissing = false;
      });
      _maybeReadLegacyKey();
      if (relist) {
        // Post-frame, not inline: didUpdateWidget runs inside the
        // parent's build, and riverpod 3.3.2 marks a provider
        // invalidated during a build phase as the build-phase
        // setState error it always semantically was. The listing
        // re-read belongs after the frame lands.
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) ref.invalidate(accountSlotsProvider);
        });
      }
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
    if (_modeReady && _mode != AccountGateMode.legacy) return;
    if (!_modeReady || _storedLegacyKey != null) return;
    readLegacyMnemonic().then((String? stored) {
      if (mounted) setState(() => _storedLegacyKey = stored != null);
    });
  }

  /// The mode a reason picks where the listing cannot change the answer, or
  /// null where it can (`locked` with one account is the passphrase form, with
  /// several the picker - so those wait for the records). Delegates to
  /// account_gate_policy.dart (code-quality review 2026-11-04): pure
  /// decision logic, moved out so this class holds lifecycle/async/widget
  /// code only.
  AccountGateMode? _listingKnownModeFor(String reason) =>
      accountGateListingKnownModeFor(reason);

  AccountGateMode _modeFor(String reason) =>
      accountGateModeFor(reason, hasSlots: _slots.isNotEmpty);

  Future<bool> _boot(BootRequest account) async {
    // The bool travels: _askExtension turns a refusal into a visible
    // sentence, and the picker's extension row needs the same. Nothing to
    // clear on success (this widget is gone with the old engine) and
    // nothing to clear on failure either: the passphrase stays typed so a
    // misread word can be fixed rather than retyped, and the fields of a
    // boot that *succeeded* are wiped with the state that held them.
    return widget.onBoot(account);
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

  /// The picker's extension row boots with no secret typed (multi-account
  /// ticket 01, decision 4), and its refusal has to land visibly — the
  /// same sentence _askExtension shows — instead of vanishing into a tap
  /// that did nothing the reader can see.
  Future<void> _bootExtension(String pubkey) async {
    if (widget.busy || _demoSeeding) return;
    setState(() => _extensionRefused = false);
    final bool opened = await _boot(BootRequest(accountPubkey: pubkey));
    if (!opened && mounted) setState(() => _extensionRefused = true);
  }

  /// The explicit-create submissions' shared guard (the 21:38 session's
  /// fix): a create, restore, or import that lands on a device that already
  /// lists accounts is confirmed first. The session logs show the shape that
  /// hurts — a picker with rows above it, the add-account row opening the
  /// create form, and an Enter into the autofocused passphrase field minting
  /// a fresh empty account with no word said — and a reader who wanted one of
  /// the twelve rows they were scrolling past loses nothing by a confirm.
  /// The cold-device create (the engine answered `no-account`) skips the
  /// dialog: there the create IS the way forward, and asking would be noise.
  ///
  /// Returns true when the submit was cancelled; callers bail before booting.
  Future<bool> _confirmExplicitCreate() async {
    if (!_addingToList) return false;
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) {
        final AppLocalizations l10n = AppLocalizations.of(dialogContext);
        return AlertDialog(
          title: Text(l10n.accountGateCreateConfirmTitle),
          content: Text(l10n.accountGateCreateConfirmBody(_slots.length)),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: Text(l10n.commonCancel),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: Text(l10n.accountGateCreateConfirmAction),
            ),
          ],
        );
      },
    );
    return !(confirmed ?? false);
  }

  void _submitCreate() async {
    if (_passphraseFieldsFail()) return;
    if (await _confirmExplicitCreate()) return;
    _boot(
      BootRequest(
        passphrase: _passphrase.text,
        createAccount: true,
        keepSignedIn: _keepSignedIn,
      ),
    );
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
  ///
  /// The scanned backup. The raw string the scanner hands back is dropped
  /// into the same field a paste fills, and the rest of the flow — the
  /// prefix check, the backup password, the passphrase — is _submitBackup's
  /// judgment alone: a scan is another way to type, not a second validator
  /// (a payload the scanner misread fails the same prefix check a mistyped
  /// paste does, and nothing here trusts the camera more than the keyboard).
  Future<void> _scanBackupQr() async {
    final String? raw = await AccountGate.backupQrScanner(context);
    if (raw == null || raw.isEmpty) return;
    if (!mounted) return;
    setState(() {
      _backup.text = raw;
      _backupMissing = false;
    });
  }

  Future<void> _submitBackup() async {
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
    if (await _confirmExplicitCreate()) return;
    _boot(
      BootRequest(
        passphrase: _passphrase.text,
        ncryptsec: blob,
        ncryptsecPassword: _backupPassword.text,
        keepSignedIn: _keepSignedIn,
      ),
    );
  }

  /// The bech32 human-readable part NIP-49 reserves for this format, spelled here
  /// rather than imported because the Dart side never parses the blob - it hands
  /// the whole string to `hy_init` (ADR 0040 puts the key bytes behind Go). This
  /// is a "did you paste the right thing" check and nothing more.
  static const String _ncryptsecPrefix = 'ncryptsec1';

  Future<void> _submitRestore() async {
    // _submitBackup's local half: an empty paste must not boot. The
    // engine answers a boot with no restore phrase as a plain unlock of
    // nothing — no such slot — and the gate lands on the picker/create
    // path the reader never asked for. badMnemonic is the engine's own
    // vocabulary for unusable words; an empty paste is one, so the
    // refusal reuses that sentence instead of inventing a second one.
    if (_phrase.text.trim().isEmpty) {
      setState(() {
        _formError = AccountReasons.badMnemonic;
      });
      return;
    }
    if (_passphraseFieldsFail()) return;
    if (await _confirmExplicitCreate()) return;
    _boot(
      BootRequest(
        passphrase: _passphrase.text,
        restoreMnemonic: _phrase.text.trim(),
        keepSignedIn: _keepSignedIn,
      ),
    );
  }

  void _submitUnlock() => _boot(
    // A narrowed boot names its account (multi-account ticket 02/04): the
    // passphrase opens exactly the slot the reader tapped, and the engine
    // answers `no-such-account` rather than opening nothing if the record
    // went away under them.
    BootRequest(
      passphrase: _passphrase.text,
      accountPubkey: _picked?.pubkey ?? '',
      keepSignedIn: _keepSignedIn,
    ),
  );

  /// The picker's tap. A local slot narrows the list to its passphrase form
  /// (a passphrase belongs to one key, so another row's text never follows
  /// the tap); a marker slot has no passphrase to ask, so the tap IS the
  /// boot - the bridge re-runs the extension handshake and the engine opens
  /// with no secret typed at all (multi-account ticket 01, decision 4).
  void _pick(AccountSlot slot) {
    if (widget.busy || _demoSeeding || _deleting) return;
    // The demo slot boots on the tap alone, like the extension's marker: its
    // passphrase is a published constant (spec.md's threat-model note), so a
    // form asking for it would be theater - the one account whose secret is
    // not a secret has no secret to ask for.
    if (slot.isDemo) {
      _boot(
        // No live relays exist anywhere in the scripted world the demo is
        // seeded from (ticket 07): the boot says so upfront, or every feed
        // widen and boot fetch leg pays a futile dead-relay dial.
        BootRequest(
          passphrase: kDemoPassphrase,
          accountPubkey: slot.pubkey,
          disableBootstrapRelays: true,
        ),
      );
      return;
    }
    if (slot.isExtension) {
      _bootExtension(slot.pubkey);
      return;
    }
    setState(() {
      _picked = slot;
      _passphrase.clear();
      _formError = null;
      _extensionRefused = false;
      _demoFailed = false;
      _lengthShort = false;
      _confirmMismatch = false;
    });
  }

  /// Seeds the demo account, then boots it with the one passphrase it is
  /// allowed to open with. The seed runs on the row's own tap (nothing about
  /// the device's other accounts changes, so nothing else needs guarding),
  /// and a failure is a sentence under the row rather than a new gate state:
  /// no boot was sent, so there is no refusal to name.
  ///
  /// [force] is the reset path (the seeded slot already exists and the
  /// reader asked for a fresh scripted copy): the engine deletes only the
  /// proven demo slot and re-seeds, so a confirmation is all the ceremony
  /// the destructive half needs - and it happens in [_confirmDemoReset],
  /// before this runs.
  Future<void> _seedDemo({required bool force}) async {
    if (widget.busy || _demoSeeding) return;
    setState(() {
      _demoSeeding = true;
      _demoFailed = false;
    });
    final DemoSeedOutcome? outcome = await seedDemoAccount(force: force);
    // A success that boots unmounts this widget with the old engine, so a
    // mounted state past the boot means the boot itself did not open - which
    // the gate already knows how to say through its own failure paths.
    if (outcome != null && outcome.pubkey != null) {
      await _boot(
        BootRequest(
          passphrase: kDemoPassphrase,
          accountPubkey: outcome.pubkey!,
          createAccount: false,
          // Same as the listed-demo boot above: the seeded world has no
          // relays, so the boot must not rediscover that by dialing.
          disableBootstrapRelays: true,
          // The demo signs in for keeps too: its passphrase is public
          // (the seed's own constant), so wrapping it buys back a picker
          // tap on every cold start at zero secrecy cost.
          keepSignedIn: true,
        ),
      );
      if (mounted) setState(() => _demoSeeding = false);
      return;
    }
    // Loud, not silent: the engine's prose is what a developer reads in the
    // logs; the sentence the reader gets is the localized one, below.
    if (outcome != null) {
      debugPrint('hyfae: demo seed failed: ${outcome.error}');
    }
    if (mounted) {
      setState(() {
        _demoSeeding = false;
        _demoFailed = true;
      });
    }
  }

  /// The reset ask: long-press on the demo slot's row, then a plain confirm
  /// before the one destructive act the demo row can perform. The confirm
  /// button wears red at both sites (the doctrine's rule for destructive
  /// verbs), and the sentence names what is deleted - the demo's data, and
  /// only the demo's.
  Future<void> _confirmDemoReset(AccountSlot slot) async {
    if (widget.busy || _demoSeeding) return;
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) {
        final AppLocalizations l10n = AppLocalizations.of(dialogContext);
        return AlertDialog(
          title: Text(l10n.accountGateDemoResetTitle),
          content: Text(l10n.accountGateDemoResetBody),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: Text(l10n.commonCancel),
            ),
            FilledButton(
              // The theme's own onError pairing (text on red): the one
              // red the palette ledger sanctions for words.
              style: FilledButton.styleFrom(
                backgroundColor: HyfaeTokens.red,
                foregroundColor: HyfaeTokens.textPrimary,
              ),
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: Text(l10n.accountGateDemoResetAction),
            ),
          ],
        );
      },
    );
    if (confirmed ?? false) await _seedDemo(force: true);
  }

  Future<void> _confirmDeleteAccount(AccountSlot slot) async {
    if (widget.busy || _demoSeeding || _deleting) return;
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String accountName = slot.displayName ?? shortPubkey(slot.pubkey);
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(l10n.accountDeleteConfirmTitle),
        content: Text(l10n.accountDeleteConfirmBody(accountName)),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: HyfaeTokens.red,
              foregroundColor: HyfaeTokens.textPrimary,
            ),
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.accountDeleteRow),
          ),
        ],
      ),
    );
    if (!(confirmed ?? false) || !mounted) return;
    setState(() => _deleting = true);
    try {
      await deleteAccountSlot(slot.pubkey);
      ref.read(accountDeletionFailedProvider.notifier).setFailed(false);
      if (mounted && _picked?.pubkey == slot.pubkey) {
        setState(() {
          _picked = null;
          _mode = AccountGateMode.picker;
        });
      }
      ref.invalidate(accountSlotsProvider);
    } on Object catch (error) {
      debugPrint('hyfae: account deletion failed: $error');
      ref.read(accountDeletionFailedProvider.notifier).setFailed(true);
    } finally {
      if (mounted) setState(() => _deleting = false);
    }
  }

  /// The browser extension's key, asked for by name (auth-login ticket 03).
  ///
  /// One tap, no form, and the same shape on both surfaces: a row in the picker
  /// and the link beside the other ways in. There is nothing to type because
  /// there is nothing this device holds - the key lives behind `window.nostr`,
  /// and what the extension signs with is the account (which is the owner's
  /// report this closes: the extension was never a second login layered on
  /// "the" account, it is one more account among the ones listed).
  ///
  /// On a refusal the gate stays exactly where it is and says so under the
  /// fields. That is not the usual path here: every other refusal arrives as a
  /// new [AccountGate.failure] whose reason moves the form, because a wrong
  /// passphrase really is a different state of the device. An extension that
  /// never answers really is not - the device is the same, only the key still
  /// absent - so the sentence has to come from the side that remembers what was
  /// asked. See [AccountGate.onBoot] for why the answer travels as a bool.
  Future<void> _askExtension() async {
    if (widget.busy) return;
    setState(() => _extensionRefused = false);
    final bool opened = await widget.onBoot(
      const BootRequest(extensionAccount: true),
    );
    // A boot that opened something unmounts this widget with the engine it
    // replaced, so a mounted state here means no account opened. Said out loud
    // because `mounted` is doing real work in this method rather than the
    // usual defensive round.
    if (!opened && mounted) setState(() => _extensionRefused = true);
  }

  /// Back to the list from a narrowed form, or from the add flows the reader
  /// opened by mistake. What was typed stays typed (the passphrase belongs to
  /// the person), same rule [_goTo] keeps between the add forms.
  void _backToList() => setState(() {
    _picked = null;
    _mode = AccountGateMode.picker;
    _formError = null;
    _extensionRefused = false;
    _demoFailed = false;
    _lengthShort = false;
    _confirmMismatch = false;
    _backupMissing = false;
    _backupPasswordMissing = false;
  });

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
    _extensionRefused = false;
    _demoFailed = false;
    _lengthShort = false;
    _confirmMismatch = false;
    _backupMissing = false;
    _backupPasswordMissing = false;
  });

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Settle the listing once it lands. This writes fields without setState
    // on purpose: the provider's rebuild IS this frame's recompute, and a
    // setState here would only schedule a second, identical build. The
    // isRefreshing guard matters on a re-list: an invalidated provider keeps
    // vending its OLD data while it refetches, and settling on that value
    // would pin the stale list the re-listing exists to replace.
    final AsyncValue<List<AccountSlot>> slotsAsync = ref.watch(
      accountSlotsProvider,
    );
    // Whether this browser can reach a NIP-07 key at all, which decides whether
    // the extension's key is offered as a way in anywhere on this screen
    // (auth-login ticket 03). Absent rather than disabled: with no provider
    // there is nothing for the row to do, and the reader who needs it is the one
    // who installed an extension, so a row explaining that none is present
    // explains something they already know. While the probe is still answering
    // it reads false, which is the same face a native tier shows.
    final bool extensionOffered =
        ref.watch(nip07AvailableProvider).value ?? false;
    // Whether this browser could keep a passphrase if the reader asked it to
    // (ADR 0044). Same rule one ticket over: where it cannot, the row is absent
    // rather than greyed out, because a checkbox that changes nothing on every
    // native tier is a question with nobody behind it.
    final bool keepOffered = ref.watch(keepSignedInProvider);
    if (!slotsAsync.isRefreshing) {
      if (slotsAsync is AsyncData<List<AccountSlot>>) {
        _slots = slotsAsync.value;
        _listingLoaded = true;
      } else if (slotsAsync is AsyncError) {
        // The seam itself swallows storage failures into an empty list, so an
        // error here is a test's override or a bug: treat it like the empty
        // answer either way, never like a reason to hang the gate.
        _slots = const <AccountSlot>[];
        _listingLoaded = true;
      }
    }
    if (_listingLoaded && !_modeReady) {
      _mode = _modeFor(widget.failure.reason);
      // A demo is a selectable account even though no stored slot exists
      // yet — a fresh device must not be forced through account creation
      // just because the initial `no-account` reason chose create, and a
      // locked-empty device has the demo row as its only way in. Same
      // condition _resolveDemoOffered pins when its answer arrives after
      // the listing; this is the settle point for the reverse race.
      if ((_demoOffered ?? false) &&
          (widget.failure.reason == AccountReasons.noAccount ||
              (widget.failure.reason == AccountReasons.locked &&
                  _slots.isEmpty))) {
        _mode = AccountGateMode.picker;
      }
      _modeReady = true;
    }
    if (!_modeReady) {
      // The listing's answer picks between a passphrase form and the picker,
      // so the frame that does not know yet shows nothing it would have to
      // take back. One word and no spinner: a settled pump in a test must not
      // hang on this gate.
      return Scaffold(
        backgroundColor: HyfaeTokens.bg,
        body: SafeArea(
          child: Center(
            child: Text(l10n.accountGateWorking, style: HyfaeText.body),
          ),
        ),
      );
    }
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
                  // The language choice, in every state and above every form:
                  // the gate is the app's first screen, and for a reader who
                  // cannot read this screen it is also the only one that can
                  // offer the switch - Settings sits behind the account this
                  // screen is still asking for (auth-login ticket 04).
                  Align(
                    alignment: Alignment.centerRight,
                    child: const LanguageChoiceRow(),
                  ),
                  const SizedBox(height: HyfaeTokens.space3),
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
                      Align(
                        alignment: Alignment.centerLeft,
                        child: TextButton.icon(
                          onPressed: widget.busy ? null : _scanBackupQr,
                          icon: const Icon(Icons.qr_code_scanner),
                          label: Text(l10n.accountGateScanQrAction),
                        ),
                      ),
                      // The passkey row fills this same field through the
                      // platform prompt; it does not replace the QR path or
                      // submit a second import flow.
                      if (_passkeyOffered == true)
                        Align(
                          alignment: Alignment.centerLeft,
                          child: TextButton.icon(
                            onPressed: widget.busy
                                ? null
                                : _fillBackupFromPasskey,
                            icon: const Icon(Icons.vpn_key_outlined, size: 16),
                            label: Text(l10n.accountGateBackupFromPasskey),
                          ),
                        ),
                      const SizedBox(height: HyfaeTokens.space3),
                      _backupPasswordField(l10n),
                      const SizedBox(height: HyfaeTokens.space3),
                    ],
                    // The picker list stands where a form stands: it is the
                    // question this state asks, and the narrowed form below it
                    // is the same state one tap deeper.
                    if (_mode == AccountGateMode.picker &&
                        _picked == null) ...<Widget>[
                      _accountList(l10n, extensionOffered: extensionOffered),
                    ] else ...<Widget>[
                      // A narrowed form names its account in full sight of the
                      // field: "unlock your account" with an unnamed one of
                      // several is a passphrase typed into the wrong key
                      // waiting to happen.
                      if (_mode == AccountGateMode.picker) ...<Widget>[
                        _PickedAccountLine(slot: _picked!),
                        const SizedBox(height: HyfaeTokens.space3),
                      ],
                      _passphraseField(l10n),
                      if (_choosingPassphrase) ...<Widget>[
                        const SizedBox(height: HyfaeTokens.space3),
                        _confirmField(l10n),
                      ],
                      // The ask belongs under the secret it is about, in every
                      // state that asks for one - create, unlock, restore,
                      // import. Offering it in only some of them would mean a
                      // reader who ticked it once and then restored their
                      // account got a different arrangement than the box said,
                      // which is the shape of complaint this batch started with.
                      if (keepOffered) ...<Widget>[
                        const SizedBox(height: HyfaeTokens.space2),
                        _KeepSignedInRow(
                          checked: _keepSignedIn,
                          enabled: !widget.busy,
                          onChanged: (bool value) =>
                              setState(() => _keepSignedIn = value),
                        ),
                      ],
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
                  _actions(l10n, extensionOffered: extensionOffered),
                  // Only the unlock states need "nobody can reset this": on the
                  // create state the sentence belongs where the choice is being
                  // made, not under the button, and the two other states *are*
                  // the recovery path, so it would read as an accusation.
                  if (_mode == AccountGateMode.unlock ||
                      (_mode == AccountGateMode.picker &&
                          _picked != null)) ...<Widget>[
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

  /// Whether the create form is adding to a device that already lists
  /// accounts. The distinction picks the title and body: the cold-device copy
  /// ("this device has no account yet") would be a lie in the add flow the
  /// picker opens (multi-account ticket 04).
  bool get _addingToList => _slots.isNotEmpty;

  // _title, _body and _errorText delegate to account_gate_policy.dart
  // (code-quality review 2026-11-04): pure functions of mode/flags/l10n,
  // moved out so this class holds lifecycle/async/widget code only. See
  // that file for the per-mode copy and the error-precedence reasoning.

  String _title(AppLocalizations l10n) => accountGateTitle(
    _mode,
    addingToList: _addingToList,
    hasPickedSlot: _picked != null,
    l10n: l10n,
  );

  String _body(AppLocalizations l10n) => accountGateBody(
    _mode,
    addingToList: _addingToList,
    hasPickedSlot: _picked != null,
    l10n: l10n,
  );

  /// Whether this state is *choosing* a passphrase (create, import, restore)
  /// rather than typing one that already exists. It decides two things: the
  /// length rule is the reader's problem, and the field has to be typed
  /// twice. Restore belongs here: its passphrase seals the restored key on
  /// this device — a brand-new secret the reader is choosing, not an
  /// existing one — and excluding it meant a weak sealing passphrase was
  /// caught only after it had paid for an Argon2id round trip.
  bool get _choosingPassphrase =>
      _mode == AccountGateMode.create ||
      _mode == AccountGateMode.backup ||
      _mode == AccountGateMode.restore;

  String? _errorText(AppLocalizations l10n) => accountGateErrorText(
    l10n,
    lengthShort: _lengthShort,
    confirmMismatch: _confirmMismatch,
    backupMissing: _backupMissing,
    backupPasswordMissing: _backupPasswordMissing,
    formError: _formError,
    forBackup: _mode == AccountGateMode.backup,
    resumeNoted: _resumeNoted,
    extensionRefused: _extensionRefused,
    demoFailed: _demoFailed,
  );

  Widget _passphraseField(AppLocalizations l10n) => _PasswordField(
    controller: _passphrase,
    label: l10n.accountGatePassphraseLabel,
    rule: _choosingPassphrase
        ? l10n.accountGatePassphraseRule(kMinPassphraseLength)
        : null,
    // In the import form this is the third field down, and the reader arrives at
    // the first one, so the focus must not be claimed from above it. The add
    // flows (create/restore/backup reached through the picker's add row) claim
    // no focus either: an autofocused field converts an Enter the reader aimed
    // at nothing into the form's submit, and the session logs show that Enter
    // minting a fresh account on a twelve-account device. Cold-device create
    // keeps the focus: there the field is the only thing on the screen.
    autofocus:
        _mode != AccountGateMode.backup &&
        !(_addingToList && _choosingPassphrase),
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
    // The confirm field renders in create AND backup (import) mode —
    // _choosingPassphrase covers both — but it used to hardcode the
    // create submit: pressing enter/done on an import form ignored
    // the pasted ncryptsec and created a fresh empty account instead.
    onSubmitted: _mode == AccountGateMode.create
        ? _submitCreate
        : _submitBackup,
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

  Widget _actions(AppLocalizations l10n, {required bool extensionOffered}) {
    // The picker's list has no action row: the rows ARE the affordances, and
    // a button beneath them would offer to act on a selection that does not
    // exist. The narrowed form keeps the unlock primary, with the way back
    // to the list beside it.
    if (_mode == AccountGateMode.picker) {
      if (_picked == null) return const SizedBox.shrink();
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          FilledButton(
            onPressed: widget.busy ? null : _submitUnlock,
            child: Text(
              widget.busy
                  ? l10n.accountGateWorking
                  : l10n.accountGateActionUnlock,
            ),
          ),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: widget.busy ? null : _backToList,
              child: Text(l10n.accountGateBackToAccounts),
            ),
          ),
        ],
      );
    }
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
      AccountGateMode.picker => (
        _submitUnlock,
        l10n.accountGateActionUnlock,
      ), // unreachable: narrowed handled above; the switch must be total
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
        // Only the create form offers the other two ways in. Until ticket 04
        // this was also the ONLY screen that could reach them: a restore onto
        // a device that already had an account was refused with
        // account-exists, so the button would have been a promise the engine
        // breaks. Multi-account removed that refusal for a NEW phrase (the
        // account joins the device rather than replacing one), so the links
        // stay what they always were and are now simply reachable from the
        // picker's add row as well. The two are peers, not an order: the words
        // and the encrypted backup recover the same account, and only the
        // reader knows which they were given.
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
          // The fourth way in, and the only one of the four that is a boot
          // rather than another form: the extension's key needs nothing typed,
          // because nothing here holds it (auth-login ticket 03, the owner's
          // "the key saved there IS the account"). Offered here as well as in
          // the picker because this is the screen a cold device opens on, and a
          // reader who came to install an extension arrived wanting exactly
          // this.
          if (extensionOffered)
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: widget.busy ? null : _askExtension,
                child: Text(l10n.accountGateActionSignWithExtension),
              ),
            ),
        ],
        if ((_mode == AccountGateMode.restore ||
                _mode == AccountGateMode.backup) &&
            _canSwapAddFlows)
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: widget.busy
                  ? null
                  : () => _goTo(AccountGateMode.create),
              child: Text(l10n.accountGateActionCreateInstead),
            ),
          ),
        // The add flows opened from the picker close back to it. A cold
        // device (no-account, empty list) has no list to go back to, so the
        // link names its destination only when one exists.
        if ((_mode == AccountGateMode.create ||
                _mode == AccountGateMode.restore ||
                _mode == AccountGateMode.backup) &&
            _slots.isNotEmpty)
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: widget.busy ? null : _backToList,
              child: Text(l10n.accountGateBackToAccounts),
            ),
          ),
      ],
    );
  }

  /// Restore and backup may offer "create a new account instead" whenever
  /// creating is something the engine will actually do: on a cold device (the
  /// classic path), or on a listed device, where a new account joins instead
  /// of replacing (multi-account ticket 02). The legacy state's restore keeps
  /// its single forward road.
  bool get _canSwapAddFlows =>
      widget.failure.reason == AccountReasons.noAccount || _slots.isNotEmpty;

  /// The picker's list: one row per account the device holds, then the add
  /// row the gate's three entry forms live behind (multi-account ticket 01,
  /// decision 3 - unlocking is the everyday act, so the everyday act is the
  /// screen).
  Widget _accountList(AppLocalizations l10n, {required bool extensionOffered}) {
    // Once the extension's account is a row above, it is one account among the
    // rows and its own row opens it; offering to add the same key a second time
    // on the same screen is the habit the Settings toggle had, and the reason
    // this ticket retires it. The row therefore appears exactly in the gap: this
    // browser can reach an extension key, and no record names it yet.
    final bool extensionListed = _slots.any(
      (AccountSlot slot) => slot.isExtension,
    );
    // The demo row's own gap rule: once the seeded slot is listed, the row
    // that creates it is gone (the same habit the extension's row retired),
    // and the slot's own row is where the demo lives - tap to open,
    // long-press to reset.
    final bool demoListed = _slots.any((AccountSlot slot) => slot.isDemo);
    final bool deletionFailed = ref.watch(accountDeletionFailedProvider);
    return AbsorbPointer(
      absorbing: _deleting,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          for (final AccountSlot slot in _slots) ...<Widget>[
            _AccountRow(
              slot: slot,
              onTap: () => _pick(slot),
              onDelete: () => _confirmDeleteAccount(slot),
              onLongPress: slot.isDemo ? () => _confirmDemoReset(slot) : null,
            ),
            const SizedBox(height: HyfaeTokens.space2),
          ],
          if (extensionOffered && !extensionListed) ...<Widget>[
            _ExtensionAccountRow(onTap: _askExtension),
            const SizedBox(height: HyfaeTokens.space2),
          ],
          if (_demoOffered == true && !demoListed) ...<Widget>[
            _DemoAccountRow(
              onTap: _demoSeeding || widget.busy
                  ? null
                  : () => _seedDemo(force: false),
              seeding: _demoSeeding,
            ),
            const SizedBox(height: HyfaeTokens.space2),
          ],
          // The list's last row stays last: adding is the rare act, and a row
          // that opens an account belongs with the accounts.
          _AddAccountRow(onTap: () => _goTo(AccountGateMode.create)),
          if (deletionFailed) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              l10n.accountDeleteFailed,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            ),
          ],
          if (_deleting) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space3),
            Text(l10n.accountDeleteWorking, style: HyfaeText.caption),
          ],
          if (widget.busy) ...<Widget>[
            // A marker slot's tap boots without a form to disable, so the working
            // state belongs to the list as a whole.
            const SizedBox(height: HyfaeTokens.space3),
            Text(l10n.accountGateWorking, style: HyfaeText.caption),
          ],
        ],
      ),
    );
  }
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

/// The consent row beside a passphrase: keep this browser signed in (ADR 0044).
///
/// A checkbox rather than a switch, and unticked, in the app's existing checkbox
/// idiom (`wiki_edit_screen.dart`): a switch reads as a setting that is already
/// working, and this one starts out not working until the reader says it may.
///
/// The second line is the cost, said plainly rather than the reassuring half
/// alone. What the box buys is that this browser stops asking; what it gives is
/// that this browser can be opened by whoever has it. ADR 0044 refuses to call
/// that security, and a row that only said "stay signed in" would be implying the
/// stronger property in the one sentence anybody reads. Both lines are
/// textPrimary rather than the dimmed tier: this is copy the reader has to weigh,
/// the same rule the picker rows' notes follow.
class _KeepSignedInRow extends StatelessWidget {
  const _KeepSignedInRow({
    required this.checked,
    required this.enabled,
    required this.onChanged,
  });

  final bool checked;

  /// False while a boot runs: the answer is an input to that boot, so a tick
  /// landing after it left would be a change to a request already sent.
  final bool enabled;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return CheckboxListTile(
      value: checked,
      // null while busy rather than a callback that ignores the tap: the
      // doctrine's rule is that a disabled control says so by having no handler,
      // which is also what stops the box flipping under a boot already sent.
      onChanged: enabled ? (bool? value) => onChanged(value ?? false) : null,
      contentPadding: EdgeInsets.zero,
      dense: true,
      controlAffinity: ListTileControlAffinity.leading,
      title: Text(
        l10n.accountGateKeepSignedIn,
        style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
      ),
      // The cost, in the tile's own subtitle slot rather than a paragraph under
      // it: Material aligns a subtitle with its label, which is the alignment
      // this wants and a hand-set indent would only approximate.
      subtitle: Text(
        l10n.accountGateKeepSignedInNote,
        style: HyfaeText.caption.copyWith(color: HyfaeTokens.textPrimary),
      ),
    );
  }
}

/// The picker's visual idiom, shared by the account and add rows: the menu
/// tile's recipe (surfaceHigh fill, outline hairline, accent heading),
/// because "a thing you tap that opens a screen" already has one look in
/// this app and the gate is not a second design language.
class _PickerRowFrame extends StatelessWidget {
  const _PickerRowFrame({
    required this.leading,
    required this.title,
    this.note,
    this.onTap,
    this.onLongPress,
    this.trailing,
  });

  final Widget leading;
  final String title;

  /// The second line, when the row must say more than a name: the custody
  /// sentence on a marker slot, the ways-in on the add row. Primary text tier,
  /// not a dimmed one: it is copy the reader needs, and surfaceHigh's own
  /// subtitle rule (menu_sheet.dart) settled which tier holds there.
  final String? note;
  final VoidCallback? onTap;

  /// The row's second gesture, for the one row that has one: the demo
  /// slot's reset. Null everywhere else, so a long-press on an ordinary
  /// account row does nothing rather than discovering a hidden verb.
  final VoidCallback? onLongPress;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
      child: Container(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surfaceHigh,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
          border: Border.all(color: HyfaeTokens.outline),
        ),
        child: Row(
          children: <Widget>[
            leading,
            const SizedBox(width: HyfaeTokens.space3),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    title,
                    style: HyfaeText.heading.copyWith(
                      color: HyfaeTokens.accent,
                    ),
                  ),
                  if (note != null)
                    Text(
                      note!,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textPrimary,
                      ),
                    ),
                ],
              ),
            ),
            trailing ??
                const Icon(
                  Icons.chevron_right,
                  size: 16,
                  color: HyfaeTokens.textTertiary,
                ),
          ],
        ),
      ),
    );
  }
}

/// One account in the picker's list. The face is the app's one avatar
/// component fed the cached (public) halves only - the ticket-01 decision
/// pins what a row may know while locked, and a marker slot's custody
/// sentence is the row saying which half it does NOT hold.
class _AccountRow extends StatelessWidget {
  const _AccountRow({
    required this.slot,
    required this.onTap,
    required this.onDelete,
    this.onLongPress,
  });

  final AccountSlot slot;
  final VoidCallback onTap;
  final VoidCallback onDelete;

  /// Carried only for the demo slot, whose long-press is the reset ask.
  final VoidCallback? onLongPress;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? name = slot.displayName;
    return _PickerRowFrame(
      onTap: onTap,
      onLongPress: onLongPress,
      trailing: IconButton(
        onPressed: onDelete,
        tooltip: l10n.accountDeleteRow,
        icon: const Icon(Icons.delete_outline, color: HyfaeTokens.red),
      ),
      leading: AvatarWidget(url: slot.avatarUrl, name: name, radius: 20),
      // The name when the account ever published one; the truncated npub
      // otherwise - a key fragment is honest identification, a letter carved
      // out of it pretending to be an initial is not (avatar_widget's rule).
      title: name ?? shortPubkey(slot.pubkey),
      note: slot.isExtension ? l10n.accountGatePickerExtensionNote : null,
    );
  }
}

/// The narrowed form's identity line: the row the reader tapped, repeated
/// above the field as a label rather than a link. Style mirrors [_AccountRow]
/// minus the tappable cues (no fill, no chevron), because this is who the
/// form is ABOUT, not a second way to pick.
class _PickedAccountLine extends StatelessWidget {
  const _PickedAccountLine({required this.slot});

  final AccountSlot slot;

  @override
  Widget build(BuildContext context) {
    final String? name = slot.displayName;
    return Row(
      children: <Widget>[
        AvatarWidget(url: slot.avatarUrl, name: name, radius: 14),
        const SizedBox(width: HyfaeTokens.space2),
        Expanded(
          child: Text(
            name ?? shortPubkey(slot.pubkey),
            style: HyfaeText.heading.copyWith(color: HyfaeTokens.textPrimary),
          ),
        ),
      ],
    );
  }
}

/// The picker's row for the account this browser does not hold: the key a
/// NIP-07 extension signs with (auth-login ticket 03). Shaped like the account
/// rows because it IS one - the owner's report this closes is that the extension
/// was treated as a second login layered over "the" account when the key it
/// holds is simply an account, and a list of accounts is where it belongs. The
/// note is the custody sentence a marker slot's row already uses, so the same
/// fact is stated once in the app's one wording for it.
///
/// Absent, not disabled, when no provider is present, and absent once a marker
/// slot is listed (`_accountList`'s rule) so the same verb never appears twice
/// on one screen.
class _ExtensionAccountRow extends StatelessWidget {
  const _ExtensionAccountRow({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _PickerRowFrame(
      onTap: onTap,
      leading: Container(
        width: 40,
        height: 40,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: HyfaeTokens.spore,
          border: Border.all(color: HyfaeTokens.outlineActive),
        ),
        child: const Icon(
          Icons.extension_outlined,
          size: 20,
          color: HyfaeTokens.accent,
        ),
      ),
      title: l10n.accountGateExtensionRow,
      note: l10n.accountGatePickerExtensionNote,
    );
  }
}

/// The list's last row: where a new account enters the device. It reveals the
/// gate's existing create/restore/import forms, unchanged inside (the ticket's
/// words), so the row's note is the list of ways in - the one summary those
/// forms' own sentences do not give until reached.
class _AddAccountRow extends StatelessWidget {
  const _AddAccountRow({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _PickerRowFrame(
      onTap: onTap,
      leading: Container(
        width: 40,
        height: 40,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: HyfaeColors.spore,
          border: Border.all(color: HyfaeColors.borderActive),
        ),
        child: const Icon(Icons.add, size: 20, color: HyfaeColors.accent),
      ),
      title: l10n.accountGateAddAccount,
      note: l10n.accountGateAddAccountHint,
    );
  }
}

/// The one-tap demo account's invitation row, shown when no demo slot exists
/// yet (demo-account ticket 04). One tap seeds the scripted account and boots
/// it - no form, because the passphrase it opens with is a published constant
/// and the row says so in its note: the demo is a tour of the app, not a
/// second login, and a reader deciding whether to take it needs to know both
/// halves of that (what it is, and that it touches nothing of theirs).
///
/// The note line is replaced, not appended, while the seed runs: the row is
/// the one thing happening, so its own second line is the honest busy state -
/// the working sentence the list shows under itself when a boot runs, said in
/// the row's own voice. The tap goes null then (the disabled rule), so the
/// verb a reader cannot take right now is not one they can press.
class _DemoAccountRow extends StatelessWidget {
  const _DemoAccountRow({required this.onTap, required this.seeding});

  final VoidCallback? onTap;
  final bool seeding;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return _PickerRowFrame(
      onTap: onTap,
      leading: Container(
        width: 40,
        height: 40,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: HyfaeTokens.spore,
          border: Border.all(color: HyfaeTokens.outlineActive),
        ),
        child: const Icon(
          Icons.explore_outlined,
          size: 20,
          color: HyfaeTokens.accent,
        ),
      ),
      title: l10n.accountGateDemoRow,
      note: seeding
          ? l10n.accountGateDemoSeeding
          : l10n.accountGateDemoOpenNote,
    );
  }
}
