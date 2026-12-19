import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../core/contracts/backend_endpoints.dart';
import '../core/ffi/account_store_seam.dart';
import '../core/ffi/secret_store_actions.dart';
import '../core/ffi/secret_store_seam.dart';
import 'account_form_copy.dart';
import 'account_gate.dart' show kMinPassphraseLength;

/// Shows the account's recovery phrase (user-testing ticket 05), and offers the
/// two ways to keep something that survives the screen (ticket 02).
///
/// Two ways to arrive, and the difference is why the words are here at all. As
/// the one-time screen after a create, the app brought the reader here because the
/// phrase exists and has never been seen; as the account sheet's row, the reader
/// came looking for it. The screen does not pretend those are the same visit: the
/// first one has a way out ("I saved it"), the second is dismissed like any other
/// screen.
///
/// The words are fetched here and held here, in state that dies with the widget.
/// They are not put in a provider: a provider would keep the phrase alive for the
/// life of the process, in a cache that outlives every screen that was allowed to
/// look at it, which is the shape this ticket exists to avoid. Everything ticket 02
/// adds obeys the same rule, including the artifacts that leave: the NIP-49 blob is
/// derived inside one action, handed to the vault or the browser or the clipboard,
/// and never stored in a field. The backup password and the startup passphrase are
/// collected in a dialog that pops them straight back to that action, which is why
/// [_prompt] returns a string instead of holding a controller.
///
/// Three ways out, in the order the reader meets them, because the order is the
/// message. Paper first: it is the one that survives a dead password manager. The
/// vault second. And the two secrets the vault can be given are offered as two
/// buttons opening two prompts, never one "save these things" screen - ADR 0040
/// keeps the backup password and the sealing passphrase apart precisely because
/// they fail differently, and a person who confuses them finds that out on the day
/// the device does not boot, which is not a day the screen can still help with.
class RecoveryPhraseScreen extends ConsumerStatefulWidget {
  const RecoveryPhraseScreen({super.key, this.onDone});

  /// Called for the "I saved it" action, and only then. Null on the visit that
  /// started from the account sheet, where nobody is being waited for: the
  /// acknowledgement is a fact about the create flow, not about the phrase.
  final VoidCallback? onDone;

  @override
  ConsumerState<RecoveryPhraseScreen> createState() =>
      _RecoveryPhraseScreenState();
}

class _RecoveryPhraseScreenState extends ConsumerState<RecoveryPhraseScreen> {
  String? _phrase;
  Object? _loadError;
  bool _loading = true;

  /// This account's own identity, for the vault entry labels and nothing else -
  /// a keyring holds entries from every program the person uses, and two accounts
  /// on one machine have to arrive as two lines they can tell apart. Empty when
  /// `identity.whoami` did not answer, which costs the label its suffix and
  /// nothing else.
  String _pubkey = '';

  /// True while an export, a vault write or a download is in flight. One flag for
  /// all three because they are never concurrent: every entry point is a button
  /// that this flag disables.
  bool _busy = false;

  /// What the last action did, newest last. A list and not a string because the
  /// interesting case is two sentences: "the vault refused it" and "so here it is
  /// on the clipboard", which is a report a reader can act on and either one
  /// alone is not.
  final List<_Note> _notes = <_Note>[];

  /// Set when a vault write has refused, and kept. The buttons stay where they
  /// were - the next attempt may land, and a retry of a refusal that was really a
  /// flaky daemon is legitimate - but the screen now says what is still possible
  /// on a device with nowhere to write, which is the difference between a missing
  /// feature and a broken one.
  bool _vaultRefused = false;

  /// Whether this browser's passkey store can take the account key (ADR 0040
  /// amendment): the platform's answer, asked once in [initState] because it
  /// decides whether the passkey button exists at all. Null until it answers,
  /// which is one capability round trip on the way to the first frame of this
  /// screen - the same price the resume-note read pays, and a probe per build
  /// would be wrong the way a probe per frame would be wrong.
  ///
  /// The probe answers for the account key only; the passphrase button keeps
  /// its own gate (`vaultSupported()`), because a plaintext passphrase is the
  /// one artifact that must not ride a synced credential store.
  bool? _passkeyTakes;

  @override
  void initState() {
    super.initState();
    _reveal();
    _identify();
    _probePasskey();
  }

  Future<void> _probePasskey() async {
    try {
      final bool takes = await SecretVaultActions.current.passkeyProbe(
        VaultEntry.accountKey,
      );
      if (!mounted) return;
      setState(() => _passkeyTakes = takes);
    } on Object {
      // A probe that cannot run is a browser without the capability, which is
      // the false the row's absence already reads as.
      if (!mounted) return;
      setState(() => _passkeyTakes = false);
    }
  }

  Future<void> _reveal() async {
    try {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityReveal,
        // Reads straight out of the freshly sealed custody — a keychain
        // read, not a store walk — but the account was created seconds
        // ago and the boot's backfill replay may still hold the single
        // OPFS connection (the name-screen timeout family, ticket 09).
        // Idempotent read; the log line it emits says "revealed" per
        // call, which is the honest record of a retry too.
        retries: 2,
      );
      final Object? mnemonic = payload['mnemonic'];
      if (!mounted) return;
      setState(() {
        _phrase = mnemonic is String && mnemonic.isNotEmpty ? mnemonic : null;
        _loadError = mnemonic is String && mnemonic.isNotEmpty
            ? null
            : Exception('identity.reveal answered with no phrase');
        _loading = false;
      });
    } on Object catch (err) {
      // The refusal is the interesting case, and it is a real one: the
      // extension identity has no phrase to show, and the module says so rather
      // than returning an empty string. The sentence the module chose is what
      // gets shown, because a screen that paraphrased "there is nothing to
      // write down" into "something went wrong" would send the reader to look
      // for a bug that does not exist.
      if (!mounted) return;
      setState(() {
        _loadError = err;
        _loading = false;
      });
    }
  }

  /// Which account this is, for the entry labels. Best effort by design: the
  /// phrase screen's job is the phrase, and a `whoami` that fails must not be
  /// allowed to look like one.
  Future<void> _identify() async {
    try {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityWhoami,
        // Pure memory read; retries cover the boot-window congestion
        // (ticket 09) the same way the reveal above them does.
        retries: 2,
      );
      final Object? pubkey = payload['pubkey'];
      if (!mounted || pubkey is! String || pubkey.isEmpty) return;
      setState(() => _pubkey = pubkey);
    } on Object {
      // Swallowed, and named: the label says "Hyfae account key" without the
      // npub, and every action on this screen still works.
    }
  }

  /// The account's short display form for a vault label, or '' - which the
  /// labels tolerate, because what follows the name is an identifier and not a
  /// sentence anyone has to translate.
  String get _shortAccount => _pubkey.isEmpty ? '' : shortPubkey(_pubkey);

  /// The account attribute a vault entry is filed under. The full npub, not the
  /// display form: this is a key, and two accounts whose short forms were
  /// truncated to the same characters must still not share an entry.
  String get _accountAttribute =>
      _pubkey.isEmpty ? '' : (encodeNpub(_pubkey) ?? '');

  Future<void> _saveAccountKey() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? password = await _prompt(
      title: l10n.recoveryKeyPromptTitle,
      body: l10n.recoveryKeyPromptBody,
      fieldLabel: l10n.recoveryKeyPasswordField,
    );
    // Null is "cancelled", and it is silent: nobody owes the screen an
    // explanation for closing a dialog that asks them to invent a password.
    if (password == null || !mounted) return;

    _begin();
    try {
      // The one request on this screen that carries a secret, which is why
      // nothing between here and the engine logs a payload (ticket 02's guard
      // test is what keeps that true after the next person adds a debug line).
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityExportEncrypted,
        payload: <String, Object?>{'password': password},
        // Same deterministic derivation of the same phrase under the same
        // password — the ciphertext is a pure function of its inputs, so
        // a re-issue cannot corrupt anything; retries cover the
        // boot-window congestion (ticket 09).
        retries: 2,
      );
      if (!mounted) return;

      final Object? reason = payload['reason'];
      if (reason is String && reason.isNotEmpty) {
        // A refusal in the payload rather than a transport error, same shape as
        // identity.changePassword, so it reads through the same table: a weak
        // password here and a weak passphrase at the gate must not be two
        // different sentences about one rule the backend owns.
        _note(
          Icons.info_outline,
          HyfaeTokens.red,
          accountFormCopy(l10n, reason) ?? l10n.recoveryKeyFailed,
        );
        return;
      }
      final Object? blob = payload['ncryptsec'];
      if (blob is! String || blob.isEmpty) {
        _note(Icons.info_outline, HyfaeTokens.red, l10n.recoveryKeyFailed);
        return;
      }
      await _fileAccountKey(l10n, blob);
    } on Object catch (err) {
      if (!mounted) return;
      _note(Icons.info_outline, HyfaeTokens.red, '$err');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// Where the encrypted key goes once it exists, which is the only thing the
  /// tiers disagree about. The artifact is identical everywhere; only the hand-off
  /// differs, and the sentence reported has to describe the hand-off that actually
  /// happened on this one.
  ///
  /// Order on a browser: passkey vault first (a platform store with the
  /// reader's own gate on it), then the OS-keyring vault where the build has
  /// one, then the download. A desktop build answers `_passkeyTakes` false
  /// without ever showing a prompt; a browser answers `vaultSupported()` false.
  /// Each stage falls through to the next on its own refusal — but a passkey
  /// refusal does not file a copy the reader never saw land anywhere else
  /// silently, it reports, and the clipboard stop only happens where the
  /// clipboard is already the tier's way.
  Future<void> _fileAccountKey(AppLocalizations l10n, String blob) async {
    final SecretVaultActions vault = SecretVaultActions.current;
    if (_passkeyTakes == true) {
      final PasskeyWrite wrote = await vault.passkeySave(
        account: _accountAttribute,
        secret: blob,
      );
      if (!mounted) return;
      switch (wrote) {
        case PasskeyWrite.kept:
          _note(Icons.vpn_key_outlined, HyfaeTokens.accent, l10n.recoveryPasskeyKept);
          return;
        case PasskeyWrite.unavailable:
          // The probe said yes and the ceremony disagreed (the platform
          // provider vanished mid-session, most plausibly). Fall through to
          // the ordinary arms rather than leaving the reader with nothing.
          break;
        case PasskeyWrite.refused:
          _note(
            Icons.info_outline,
            HyfaeTokens.red,
            l10n.recoveryPasskeyRefused,
          );
          // Deliberate return: a dismissed prompt is not consent to file the
          // key somewhere quieter. The buttons remain; the reader chooses.
          return;
      }
    }
    if (vaultSupported()) {
      final VaultWrite write = await vault.save(
        entry: VaultEntry.accountKey,
        account: _accountAttribute,
        secret: blob,
        label: l10n.recoveryVaultKeyLabel(_shortAccount).trim(),
      );
      if (!mounted) return;
      switch (write) {
        case VaultWrite.kept:
          _note(Icons.check, HyfaeTokens.accent, l10n.recoveryVaultKept);
        case VaultWrite.unconfirmed:
          _note(
            Icons.warning_amber_rounded,
            HyfaeTokens.amber,
            l10n.recoveryVaultUnconfirmed,
          );
        case VaultWrite.refused:
          // Refused, and then not left empty-handed: the ciphertext goes to the
          // clipboard in the same gesture, so "your device has nowhere to put
          // this" arrives with the thing itself rather than with a dead end.
          _vaultRefused = true;
          await Clipboard.setData(ClipboardData(text: blob));
          if (!mounted) return;
          _note(Icons.info_outline, HyfaeTokens.red, l10n.recoveryVaultRefused);
          _note(Icons.copy, HyfaeTokens.accent, l10n.recoveryKeyCopied);
      }
      return;
    }
    if (vaultBackupDownloadable()) {
      final bool took = await vault.download(
        filename: _backupFilename(),
        contents: blob,
      );
      if (!mounted) return;
      if (took) {
        _note(Icons.check, HyfaeTokens.accent, l10n.recoveryKeyDownloaded);
      } else {
        _note(
          Icons.info_outline,
          HyfaeTokens.red,
          l10n.recoveryDownloadRefused,
        );
      }
      return;
    }
    await Clipboard.setData(ClipboardData(text: blob));
    if (!mounted) return;
    _note(Icons.copy, HyfaeTokens.accent, l10n.recoveryKeyCopied);
  }

  Future<void> _saveDevicePassphrase() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? typed = await _prompt(
      title: l10n.recoveryPassphrasePromptTitle,
      body: l10n.recoveryPassphrasePromptBody,
      fieldLabel: l10n.recoveryPassphraseField,
    );
    if (typed == null || !mounted) return;

    _begin();
    try {
      final VaultWrite write = await SecretVaultActions.current.save(
        entry: VaultEntry.devicePassphrase,
        account: _accountAttribute,
        secret: typed,
        label: l10n.recoveryVaultPassphraseLabel(_shortAccount).trim(),
      );
      if (!mounted) return;
      switch (write) {
        case VaultWrite.kept:
          _note(Icons.check, HyfaeTokens.accent, l10n.recoveryVaultKept);
        case VaultWrite.unconfirmed:
          _note(
            Icons.warning_amber_rounded,
            HyfaeTokens.amber,
            l10n.recoveryVaultUnconfirmed,
          );
        case VaultWrite.refused:
          _vaultRefused = true;
          _note(Icons.info_outline, HyfaeTokens.red, l10n.recoveryVaultRefused);
      }
    } on Object catch (err) {
      // A keyring that answers with an error rather than a refusal, which the io
      // body does not produce (it turns every spawn failure into `refused`) but a
      // future tier might. Shown rather than swallowed: this button is the only
      // way to file this secret, so a silence here would read as a success.
      if (!mounted) return;
      _note(Icons.info_outline, HyfaeTokens.red, '$err');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _begin() {
    setState(() {
      _busy = true;
      _notes.clear();
    });
  }

  void _note(IconData icon, Color color, String text) {
    setState(() => _notes.add(_Note(icon: icon, color: color, text: text)));
  }

  /// The name the browser is offered. Unlocalized on purpose: it is a filename,
  /// and a person searching their downloads folder for a hyfae file should get
  /// the same string in every language, which is also the string a bug report can
  /// quote.
  String _backupFilename() {
    final String account = _accountAttribute;
    final String head = account.length > 16
        ? account.substring(0, 16)
        : account;
    return head.isEmpty
        ? 'hyfae-account-key.ncryptsec'
        : 'hyfae-account-key-$head.ncryptsec';
  }

  /// One prompt for one secret. Two fields, because a backup whose password was
  /// mistyped is indistinguishable from a lost one and nothing downstream can
  /// check it - not this app, not the vault, not the person, until the day they
  /// need it.
  ///
  /// The answer is returned to the caller and stored nowhere: no controller
  /// survives this dialog, which is the whole reason the dialog is a dialog and
  /// not a section of the screen with a field in it.
  Future<String?> _prompt({
    required String title,
    required String body,
    required String fieldLabel,
  }) {
    return showDialog<String>(
      context: context,
      builder: (BuildContext context) =>
          _SecretPrompt(title: title, body: body, fieldLabel: fieldLabel),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      appBar: AppBar(
        title: Text(l10n.recoveryTitle),
        automaticallyImplyLeading: widget.onDone == null,
      ),
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space5,
            vertical: HyfaeTokens.space4,
          ),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 560),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.recoveryBody, style: HyfaeText.body),
                const SizedBox(height: HyfaeTokens.space4),
                if (_loading)
                  Text(l10n.accountLoading, style: HyfaeText.bodySmall)
                else if (_loadError != null)
                  _notice(
                    icon: Icons.info_outline,
                    color: HyfaeTokens.red,
                    text: '$_loadError',
                  )
                else ...<Widget>[
                  _phraseBox(_phrase!, l10n),
                  const SizedBox(height: HyfaeTokens.space3),
                  // Standing advice, not a warning about this device: copying is
                  // the reasonable thing to do, and a clipboard is not a place a
                  // phrase should live. Saying so costs one caption and buys
                  // nothing except that the screen stops pretending.
                  Text(l10n.recoveryClipboardNote, style: HyfaeText.caption),
                  // Null means the question does not arise (the native tiers
                  // write the key file themselves and report nothing), so the
                  // warning is for the one tier that can answer false: a browser
                  // that sealed a key and then refused to keep it. Named by
                  // pubkey since ticket 03 — a browser holding several accounts
                  // must say which one it would forget on reload, and this
                  // screen is always about the account it just revealed.
                  if (lastBootKeyPersisted(_pubkey) == false) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space4),
                    _notice(
                      icon: Icons.warning_amber_rounded,
                      color: HyfaeTokens.amber,
                      text: l10n.recoveryNotPersisted,
                    ),
                  ],
                  const SizedBox(height: HyfaeTokens.space5),
                  // The clipboard stays, next to the thing it copies, and stays
                  // what it always was: a way to move the words once, not a way
                  // to keep them.
                  OutlinedButton.icon(
                    // The clipboard is a platform channel with no handler
                    // under test; the engine-init screen's test is where the
                    // call itself is pinned, so this one stays a button.
                    icon: const Icon(Icons.copy, size: 16),
                    label: Text(l10n.recoveryCopy),
                    onPressed: () {
                      Clipboard.setData(ClipboardData(text: _phrase!));
                    },
                  ),
                  const SizedBox(height: HyfaeTokens.space5),
                  _paperSection(l10n),
                  const SizedBox(height: HyfaeTokens.space5),
                  _keepSection(l10n),
                  if (_notes.isNotEmpty) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space4),
                    for (final _Note note in _notes)
                      Padding(
                        padding: const EdgeInsets.only(
                          bottom: HyfaeTokens.space2,
                        ),
                        child: _notice(
                          icon: note.icon,
                          color: note.color,
                          text: note.text,
                        ),
                      ),
                  ],
                  if (_vaultRefused) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space2),
                    Text(
                      l10n.recoveryVaultUnavailable,
                      style: HyfaeText.bodySmall.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ],
                ],
                const SizedBox(height: HyfaeTokens.space5),
                if (widget.onDone != null)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: FilledButton(
                      onPressed: widget.onDone,
                      child: Text(l10n.recoveryConfirm),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  /// Paper, first, and still on the screen after everything else arrived.
  Widget _paperSection(AppLocalizations l10n) => _section(
    title: l10n.recoveryPaperHeading,
    body: l10n.recoveryPaperBody,
    children: const <Widget>[],
  );

  /// The two vault actions, or the one this tier can do instead.
  ///
  /// The key button carries a different label per tier and exactly one action
  /// behind it, because the choice between a vault, a download and a clipboard is
  /// the app's to make and nobody else's - it is decided by which of the three
  /// exists on the build, not by a preference the screen would have to persist.
  /// The passphrase button only appears where there is a vault to put it in: a
  /// plaintext passphrase is the one artifact here that must not be downloaded or
  /// mailed anywhere, since it is the half of the pair that unlocks the key the
  /// other half already protects.
  Widget _keepSection(AppLocalizations l10n) {
    final List<Widget> actions = <Widget>[
      OutlinedButton.icon(
        icon: Icon(_keyActionIcon(), size: 16),
        label: Text(_keyActionLabel(l10n)),
        onPressed: _busy ? null : _saveAccountKey,
      ),
      if (vaultSupported())
        OutlinedButton.icon(
          icon: const Icon(Icons.lock_outline, size: 16),
          label: Text(l10n.recoverySavePassphraseAction),
          onPressed: _busy ? null : _saveDevicePassphrase,
        ),
    ];
    return _section(
      title: l10n.recoveryKeepHeading,
      body: null,
      children: <Widget>[
        Wrap(
          spacing: HyfaeTokens.space3,
          runSpacing: HyfaeTokens.space2,
          children: actions,
        ),
      ],
    );
  }

  IconData _keyActionIcon() {
    // The label and the icon wear the arm that will actually run first, which
    // is the whole contract: one button, one honest sentence about it.
    if (_passkeyTakes == true) return Icons.vpn_key_outlined;
    if (vaultSupported()) return Icons.save_outlined;
    return vaultBackupDownloadable()
        ? Icons.download_outlined
        : Icons.copy_outlined;
  }

  String _keyActionLabel(AppLocalizations l10n) {
    if (_passkeyTakes == true) return l10n.recoveryPasskeySaveAction;
    if (vaultSupported()) return l10n.recoverySaveKeyAction;
    return vaultBackupDownloadable()
        ? l10n.recoveryDownloadKeyAction
        : l10n.recoveryCopyKeyAction;
  }

  Widget _section({
    required String title,
    required String? body,
    required List<Widget> children,
  }) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: <Widget>[
      Text(title, style: HyfaeText.heading),
      if (body != null) ...<Widget>[
        const SizedBox(height: HyfaeTokens.space2),
        Text(body, style: HyfaeText.bodySmall),
      ],
      if (children.isNotEmpty) ...<Widget>[
        const SizedBox(height: HyfaeTokens.space3),
        ...children,
      ],
    ],
  );

  Widget _phraseBox(String phrase, AppLocalizations l10n) => Container(
    width: double.infinity,
    padding: const EdgeInsets.all(HyfaeTokens.space4),
    decoration: BoxDecoration(
      color: HyfaeTokens.surface,
      borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
      // A full hairline on all four sides: the box is the boundary of a secret,
      // so which edges it has is the point (design doctrine, no one-sided
      // borders).
      border: Border.all(color: HyfaeTokens.outline, width: 0.5),
    ),
    child: SelectableText(
      phrase,
      style: HyfaeText.body.copyWith(
        color: HyfaeTokens.textPrimary,
        letterSpacing: 0.4,
        height: 1.6,
      ),
    ),
  );

  Widget _notice({
    required IconData icon,
    required Color color,
    required String text,
  }) => Row(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: <Widget>[
      Padding(
        padding: const EdgeInsets.only(top: 2),
        child: Icon(icon, size: 16, color: color),
      ),
      const SizedBox(width: HyfaeTokens.space2),
      Expanded(
        child: Text(
          text,
          style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textPrimary),
        ),
      ),
    ],
  );
}

/// One note about what an action just did.
class _Note {
  const _Note({required this.icon, required this.color, required this.text});

  final IconData icon;
  final Color color;
  final String text;
}

/// A dialog that asks for one secret, twice.
///
/// Obscured, no autofill, no suggestions, no history - the field is a password
/// field in the browser sense as well as the app's, because this dialog can be
/// open in a browser where the password manager offers to file what is being
/// typed, and it is not the app's place to make that offer on someone's behalf by
/// tagging the field as a password the page can see.
///
/// The value leaves through [Navigator.pop] and nowhere else. Nothing here keeps
/// a copy: the controllers die in [dispose], which is the same property the
/// phrase screen holds its words by, applied one level down.
class _SecretPrompt extends StatefulWidget {
  const _SecretPrompt({
    required this.title,
    required this.body,
    required this.fieldLabel,
  });

  final String title;
  final String body;
  final String fieldLabel;

  @override
  State<_SecretPrompt> createState() => _SecretPromptState();
}

class _SecretPromptState extends State<_SecretPrompt> {
  final TextEditingController _value = TextEditingController();
  final TextEditingController _repeat = TextEditingController();

  String? _error;

  @override
  void dispose() {
    _value.dispose();
    _repeat.dispose();
    super.dispose();
  }

  void _submit() {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The order is the gate's own (changeAccountPassphrase gives the reason):
    // the field that has to be right before anything else matters is the one
    // worth failing on, and "the two do not match" is answerable while "too
    // short" would send the reader back to a field they may already have right.
    if (_value.text != _repeat.text) {
      setState(() => _error = l10n.accountGateErrorPassphrasesDiffer);
      return;
    }
    if (_value.text.length < kMinPassphraseLength) {
      setState(
        () =>
            _error = l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength),
      );
      return;
    }
    Navigator.of(context).pop(_value.text);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(widget.title, style: HyfaeText.heading),
      content: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(widget.body, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space4),
            _field(_value, widget.fieldLabel),
            const SizedBox(height: HyfaeTokens.space3),
            _field(_repeat, l10n.recoveryPromptRepeatField),
            if (_error != null) ...<Widget>[
              const SizedBox(height: HyfaeTokens.space3),
              Text(
                _error!,
                style: HyfaeText.bodySmall.copyWith(
                  color: HyfaeTokens.textPrimary,
                ),
              ),
            ],
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.commonCancel),
        ),
        FilledButton(
          onPressed: _submit,
          child: Text(l10n.recoveryPromptAction),
        ),
      ],
    );
  }

  Widget _field(TextEditingController controller, String label) =>
      TextFormField(
        controller: controller,
        obscureText: true,
        autocorrect: false,
        enableSuggestions: false,
        decoration: InputDecoration(
          labelText: label,
          border: const OutlineInputBorder(),
        ),
        style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
        onFieldSubmitted: (_) => _submit(),
      );
}
