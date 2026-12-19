import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/identity_status_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../core/contracts/backend_endpoints.dart';
import '../core/ffi/account_store_seam.dart';
import '../core/identity/identity_provider.dart';
import '../../modules/devices/devices_screen.dart';
import 'account_form_copy.dart';
import 'account_gate.dart' show kMinPassphraseLength;
import 'app_control.dart';
import 'logout_flow.dart';
import 'recovery_phrase_screen.dart';

/// What this device's account is, and the four things one can do about it
/// (user-testing ticket 05).
///
/// The screen exists because the ticket's other half - the passphrase, the
/// phrase, the log out - has nowhere else to live. It is deliberately not a
/// settings page: settings are perferences about how the node behaves, and every
/// row here is about the key the node signs with, which is the one thing in this
/// app that cannot be undone from a menu.
///
/// Which rows appear is read from `identity.state`, never inferred: the
/// recovery-phrase row follows the module's own `revealable`, so the row and the
/// op cannot disagree, and an extension-signed account (whose key lives in
/// window.nostr) gets a sentence instead of two rows that would both fail.
class AccountScreen extends ConsumerWidget {
  const AccountScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<AccountState> account = ref.watch(accountStateProvider);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      appBar: AppBar(
        title: Text(l10n.accountTitle),
        actions: <Widget>[
          if (account.value != null)
            _DeleteAccountAppBarAction(state: account.value!),
        ],
      ),
      body: SafeArea(
        child: account.when(
          loading: () => Center(
            child: Text(l10n.accountLoading, style: HyfaeText.bodySmall),
          ),
          error: (Object err, StackTrace _) => Center(
            child: SingleChildScrollView(
              padding: const EdgeInsets.all(HyfaeTokens.space5),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: <Widget>[
                  Text(
                    l10n.accountStateFailed,
                    style: HyfaeText.body.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  Text('$err', style: HyfaeText.caption),
                  const SizedBox(height: HyfaeTokens.space4),
                  OutlinedButton(
                    onPressed: () => ref.invalidate(accountStateProvider),
                    child: Text(l10n.commonRetry),
                  ),
                ],
              ),
            ),
          ),
          data: (AccountState state) => _AccountBody(state: state),
        ),
      ),
    );
  }
}

class _AccountBody extends ConsumerStatefulWidget {
  const _AccountBody({required this.state});

  final AccountState state;

  @override
  ConsumerState<_AccountBody> createState() => _AccountBodyState();
}

class _AccountBodyState extends ConsumerState<_AccountBody> {
  bool _loggingOut = false;
  bool _deleting = false;

  Future<void> _confirmLogOut() async {
    // Both of these are this side of the first await on purpose: the asking
    // and the closing live in logout_flow.dart shared with the menu, and the
    // two lookups have to happen while this element is still mounted, because
    // a real close swaps the shell for the gate and unmounts this very route.
    final AppControl control = ref.appControl;
    final NavigatorState navigator = Navigator.of(context);
    final bool confirmed = await askLogOut(context);
    if (!confirmed || !mounted) return;
    setState(() => _loggingOut = true);
    try {
      await closeSession(control, navigator);
    } on Object {
      // The action is app-level and can only fail before the app stops
      // (an unwired scope in a test tree). The reader stays exactly where they
      // were, with the button enabled again, rather than in a screen that looks
      // like it logged them out.
      if (mounted) setState(() => _loggingOut = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AccountState state = widget.state;
    return ListView(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space5,
        vertical: HyfaeTokens.space4,
      ),
      children: <Widget>[
        Text(l10n.accountNpubLabel, style: HyfaeText.caption),
        const SizedBox(height: HyfaeTokens.space2),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Expanded(
              child: SelectableText(
                state.npub,
                style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
              ),
            ),
            IconButton(
              icon: const Icon(Icons.copy, size: 16),
              tooltip: l10n.debugCopiedToClipboard,
              onPressed: () =>
                  Clipboard.setData(ClipboardData(text: state.npub)),
            ),
          ],
        ),
        const SizedBox(height: HyfaeTokens.space4),
        Text(
          state.isExtension
              ? l10n.accountCustodyExtension
              : l10n.accountCustodyLocal,
          style: HyfaeText.bodySmall,
        ),
        if (state.revealable) ...<Widget>[
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.devices_other, size: 18),
            title: Text(l10n.devicesTitle),
            subtitle: Text(l10n.devicesSyncTitle, style: HyfaeText.bodySmall),
            trailing: const Icon(Icons.chevron_right, size: 18),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(builder: (_) => const DevicesScreen()),
            ),
          ),
          const SizedBox(height: HyfaeTokens.space4),
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.key_outlined, size: 18),
            title: Text(l10n.accountRecoveryRow),
            subtitle: Text(
              l10n.accountRecoveryRowBody,
              style: HyfaeText.bodySmall,
            ),
            trailing: const Icon(Icons.chevron_right, size: 18),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => const RecoveryPhraseScreen(),
              ),
            ),
          ),
        ],
        const SizedBox(height: HyfaeTokens.space4),
        // Compromise and migration, in the same breath as the backup rows above
        // them (ticket 05). Whoever needs these two is reading this screen after
        // something went wrong, which is not a moment for three levels of menu -
        // and both are statements about the key the rows above describe, so
        // splitting them across the app would only split one story in two.
        _CompromisedSection(pubkey: state.pubkey),
        const SizedBox(height: HyfaeTokens.space5),
        _ClaimMigrationSection(pubkey: state.pubkey),
        if (!state.isExtension) _ChangePassphraseSection(pubkey: state.pubkey),
        if (state.legacyPlaintext.isNotEmpty) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space4),
          // Named, and left in place. The engine refuses to read that key and
          // the app has never deleted it, so the row is a fact about this device
          // until its owner makes it a fact about the past.
          _Notice(
            icon: Icons.warning_amber_rounded,
            color: HyfaeTokens.amber,
            title: l10n.accountLegacyRow,
            body: l10n.accountLegacyRowBody(state.legacyPlaintext),
          ),
        ],
        const Divider(height: HyfaeTokens.space6),
        // Last, behind a confirm, and worded so the confirm's answer is knowable
        // before pressing it: what log out does NOT do (delete anything) is the
        // thing a reader needs to hear before they will risk it.
        Align(
          alignment: Alignment.centerLeft,
          child: OutlinedButton.icon(
            onPressed: _loggingOut || _deleting ? null : _confirmLogOut,
            icon: const Icon(Icons.logout, size: 16),
            label: Text(
              _loggingOut ? l10n.accountLoggingOut : l10n.accountLogOutRow,
            ),
          ),
        ),
        const SizedBox(height: HyfaeTokens.space3),
        Align(
          alignment: Alignment.centerLeft,
          child: OutlinedButton.icon(
            onPressed: _loggingOut || _deleting
                ? null
                : () => confirmAccountDeletion(
                    ref,
                    context,
                    widget.state.pubkey,
                    onBusy: (busy) => setState(() => _deleting = busy),
                  ),
            icon: const Icon(
              Icons.delete_outline,
              size: 16,
              color: HyfaeTokens.red,
            ),
            label: Text(
              _deleting ? l10n.accountDeleteWorking : l10n.accountDeleteRow,
              style: const TextStyle(color: HyfaeTokens.red),
            ),
          ),
        ),
      ],
    );
  }
}

/// One visible, confirmed local-deletion flow for both the app bar and the
/// bottom action row. The caller owns only its busy indicator; the shared
/// helper owns the warning, navigation lifetime, and app-control call.
Future<void> confirmAccountDeletion(
  WidgetRef ref,
  BuildContext context,
  String pubkey, {
  ValueChanged<bool>? onBusy,
}) async {
  final AppControl control = ref.appControl;
  final NavigatorState navigator = Navigator.of(context);
  final AppLocalizations l10n = AppLocalizations.of(context);
  final bool? confirmed = await showDialog<bool>(
    context: context,
    builder: (BuildContext dialogContext) => AlertDialog(
      title: Text(l10n.accountDeleteConfirmTitle),
      content: Text(l10n.accountDeleteConfirmBody(shortPubkey(pubkey))),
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
  if (!(confirmed ?? false) || !context.mounted) return;
  onBusy?.call(true);
  try {
    await deleteSessionAccount(control, navigator, pubkey);
  } on Object {
    onBusy?.call(false);
  }
}

class _DeleteAccountAppBarAction extends ConsumerStatefulWidget {
  const _DeleteAccountAppBarAction({required this.state});

  final AccountState state;

  @override
  ConsumerState<_DeleteAccountAppBarAction> createState() =>
      _DeleteAccountAppBarActionState();
}

class _DeleteAccountAppBarActionState
    extends ConsumerState<_DeleteAccountAppBarAction> {
  bool _deleting = false;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: AppLocalizations.of(context).accountDeleteRow,
      onPressed: _deleting
          ? null
          : () => confirmAccountDeletion(
              ref,
              context,
              widget.state.pubkey,
              onBusy: (busy) => setState(() => _deleting = busy),
            ),
      icon: const Icon(Icons.delete_outline, color: HyfaeTokens.red),
    );
  }
}

/// "My account is compromised": the self-signed alarm (ticket 05, ADR 0041).
///
/// Placed beside the recovery row rather than three settings deep, because the
/// person looking for it is looking while panicking - and because the two rows
/// are one story. The row above is the backup that was supposed to make this
/// unnecessary; this is the row for when it wasn't.
///
/// It reports what the operation reported. `moderation.declareCompromised`
/// answers `published`, and the two outcomes are two sentences: a label this
/// device stored while every relay refused it is known to exactly one person, and
/// "done" over that would leave someone believing they had warned the people they
/// were trying to warn.
///
/// There is no "never mind" button, and that absence is the mechanism rather than
/// a missing feature (ADR 0041): a retraction would be signed with the same key
/// the attacker now holds, so any undo path is his path too. The confirm dialog
/// says so *before* the signature, since after it there is nothing left to decide.
class _CompromisedSection extends ConsumerStatefulWidget {
  const _CompromisedSection({required this.pubkey});

  /// This device's own account key, hex. The op is self-targeted by construction,
  /// so there is nothing here for a paste mistake to reach.
  final String pubkey;

  @override
  ConsumerState<_CompromisedSection> createState() =>
      _CompromisedSectionState();
}

class _CompromisedSectionState extends ConsumerState<_CompromisedSection> {
  bool _busy = false;

  /// null until something has been signed from this widget; true/false is the
  /// relay's own answer, which is what decides the sentence below the row.
  bool? _published;
  String? _error;

  Future<void> _declare() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // In-flight from before the dialog, not from after it: a row that stays
    // enabled while its own confirmation is open can be tapped again, and a
    // second dialog over an irreversible signature is a worse interface than a
    // row that goes grey for a moment.
    setState(() {
      _busy = true;
      _error = null;
      _published = null;
    });
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(l10n.accountCompromisedConfirmTitle),
        content: Text(l10n.accountCompromisedConfirmBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.accountCompromisedConfirmAction),
          ),
        ],
      ),
    );
    if (!mounted) return;
    if (confirmed != true) {
      // Declining is a whole answer, not a half-signed one: the row comes back
      // on immediately, with nothing said.
      setState(() => _busy = false);
      return;
    }
    try {
      // A query, not a command: the answer IS the payload (whether the relay took
      // it), and a command's bare ack would throw it away.
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationDeclareCompromised,
            payload: <String, Object?>{},
          );
      if (!mounted) return;
      setState(() {
        _busy = false;
        _published = payload['published'] == true;
      });
      // The row's own "you already said this" notice comes from the same
      // derivation everyone else uses, so it cannot disagree with the signature
      // that was just filed.
      ref.invalidate(identityStatusProvider(widget.pubkey));
    } on Object catch (err) {
      // An engine refusal rather than a relay refusal: nothing was signed, and
      // the line says why. The headline says that outright instead of leaving it
      // to be inferred from a red line of English.
      if (!mounted) return;
      setState(() {
        _busy = false;
        _published = null;
        _error = '$err';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // `compromised` is this viewer's own state - true because THIS device holds a
    // self-signed alarm - so the notice appears for the person who signed it and
    // for nobody else, which is the intended reading.
    final bool live =
        ref.watch(identityStatusProvider(widget.pubkey)).value?.compromised ??
        false;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ListTile(
          contentPadding: EdgeInsets.zero,
          leading: Icon(
            live ? Icons.lock_clock : Icons.vpn_key_off_outlined,
            size: 18,
          ),
          title: Text(l10n.accountCompromisedRow),
          subtitle: Text(
            l10n.accountCompromisedRowBody,
            style: HyfaeText.bodySmall,
          ),
          trailing: const Icon(Icons.chevron_right, size: 18),
          // Re-signable on purpose: a label that no relay took is exactly the
          // state this row can leave, and taking the row away after a failed
          // attempt would leave the reader holding an alarm nobody can see.
          onTap: _busy ? null : _declare,
        ),
        if (live) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space2),
          _Notice(
            icon: Icons.campaign_outlined,
            color: HyfaeTokens.amber,
            body: l10n.accountCompromisedLive,
          ),
        ],
        if (_published != null) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space2),
          _Notice(
            icon: _published! ? Icons.check : Icons.error_outline,
            color: _published! ? HyfaeTokens.accent : HyfaeTokens.amber,
            body: _published!
                ? l10n.accountCompromisedSent
                : l10n.accountCompromisedStoredNotPublished,
          ),
        ],
        if (_error != null) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space2),
          _Notice(
            icon: Icons.info_outline,
            color: HyfaeTokens.red,
            title: l10n.accountMigrationFailed,
            body: _error!,
          ),
        ],
      ],
    );
  }
}

/// "This account continues an earlier one" (ticket 05, ADR 0041/0042).
///
/// This is the same statement an attacker can publish about any key - a claim is
/// publishable by anyone who can sign, and the derivation is written to survive
/// that. What this screen can do about it is say plainly, before signing, that the
/// reader is publishing a permanent public link between two of their own keys, and
/// that it buys no protection for the key they lost.
///
/// The npub is checked here before anything leaves the device. The module does
/// refuse a malformed key, but a refusal arrives as an engine error line, and an
/// engine error line is not an explanation of a bad paste.
class _ClaimMigrationSection extends ConsumerStatefulWidget {
  const _ClaimMigrationSection({required this.pubkey});

  /// This device's own key, hex: the successor, which is the half of the pair the
  /// reader cannot choose.
  final String pubkey;

  @override
  ConsumerState<_ClaimMigrationSection> createState() =>
      _ClaimMigrationSectionState();
}

class _ClaimMigrationSectionState
    extends ConsumerState<_ClaimMigrationSection> {
  final TextEditingController _from = TextEditingController();

  bool _busy = false;
  bool? _published;
  String? _error;

  @override
  void dispose() {
    _from.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? old = normalizePubkey(_from.text);
    if (old == null) {
      setState(() {
        _error = l10n.accountBadNpub;
        _published = null;
      });
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
      _published = null;
    });
    final bool confirmed = await _confirm();
    if (!mounted) return;
    if (!confirmed) {
      setState(() => _busy = false);
      return;
    }
    try {
      // The normalised hex, not the pasted text: the label's value carries this
      // string into every reader's derivation, and a derivation that compares
      // `npub1…` against `0a3f…` never matches, so a claim saved in either
      // spelling would be a claim that silently never resolves.
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationClaimMigration,
            payload: <String, Object?>{'fromPubkey': old},
          );
      if (!mounted) return;
      setState(() {
        _busy = false;
        _published = payload['published'] == true;
      });
      // Both ends of the link: the account that was left behind is where the
      // banner a reader goes to look at lives.
      ref.invalidate(identityStatusProvider(widget.pubkey));
      ref.invalidate(identityStatusProvider(old));
      _from.clear();
    } on Object catch (err) {
      // Includes the module's own refusal of a key claiming to succeed itself -
      // refused rather than guessed at here, since the engine's line names the
      // account and the mistake in one sentence.
      if (!mounted) return;
      setState(() {
        _busy = false;
        _published = null;
        _error = '$err';
      });
    }
  }

  Future<bool> _confirm() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? answer = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(l10n.accountContinueOldConfirmTitle),
        content: Text(l10n.accountContinueOldConfirmBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.accountCompromisedConfirmAction),
          ),
        ],
      ),
    );
    return answer == true;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(l10n.accountContinueOldRow, style: HyfaeText.heading),
        const SizedBox(height: HyfaeTokens.space2),
        Text(l10n.accountContinueOldRowBody, style: HyfaeText.bodySmall),
        const SizedBox(height: HyfaeTokens.space3),
        TextFormField(
          controller: _from,
          enabled: !_busy,
          autocorrect: false,
          enableSuggestions: false,
          keyboardType: TextInputType.text,
          // An npub is pasted, never typed, so the submit key is the button
          // below rather than the keyboard's own Enter.
          decoration: InputDecoration(
            labelText: l10n.accountContinueOldField,
            border: const OutlineInputBorder(),
          ),
          style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
        ),
        if (_error != null) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space3),
          _Notice(
            icon: Icons.info_outline,
            color: HyfaeTokens.red,
            title: l10n.accountMigrationFailed,
            body: _error!,
          ),
        ],
        if (_published != null) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space3),
          _Notice(
            icon: _published! ? Icons.check : Icons.error_outline,
            color: _published! ? HyfaeTokens.accent : HyfaeTokens.amber,
            body: _published!
                ? l10n.accountContinueOldSent
                : l10n.accountCompromisedStoredNotPublished,
          ),
        ],
        const SizedBox(height: HyfaeTokens.space3),
        Align(
          alignment: Alignment.centerLeft,
          child: FilledButton(
            onPressed: _busy ? null : _submit,
            child: Text(l10n.accountContinueOldAction),
          ),
        ),
      ],
    );
  }
}

/// Re-seal this account's key with a different passphrase.
///
/// Three fields rather than one because the change is unverifiable from the
/// inside: a mistyped new passphrase would produce a working change and an
/// account the reader cannot open tomorrow, which is the failure this whole
/// ticket is about. The current passphrase is asked for even though the app is
/// already unlocked, because the module verifies it rather than trusting an
/// unlocked process - a phone left open should not re-key an account on one tap.
class _ChangePassphraseSection extends ConsumerStatefulWidget {
  const _ChangePassphraseSection({required this.pubkey});

  /// Which account a successful change re-sealed. The browser tier's write is
  /// per account record (multi-account ticket 03), so the "store it back" half
  /// of a change needs the name, and an unlocked engine opens exactly one — the
  /// screen cannot be wrong about whose key it changed.
  final String pubkey;

  @override
  ConsumerState<_ChangePassphraseSection> createState() =>
      _ChangePassphraseSectionState();
}

class _ChangePassphraseSectionState
    extends ConsumerState<_ChangePassphraseSection> {
  final TextEditingController _current = TextEditingController();
  final TextEditingController _next = TextEditingController();
  final TextEditingController _repeat = TextEditingController();

  String? _error;
  bool _done = false;
  bool _busy = false;

  @override
  void dispose() {
    _current.dispose();
    _next.dispose();
    _repeat.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (_next.text != _repeat.text) {
      setState(() {
        _error = l10n.accountGateErrorPassphrasesDiffer;
        _done = false;
      });
      return;
    }
    if (_next.text.length < kMinPassphraseLength) {
      setState(() {
        _error = l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength);
        _done = false;
      });
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
      _done = false;
    });
    try {
      // A query, not a command: the FFI layer answers a command with a bare ack
      // and drops the payload, and this answer IS the payload - the reason a
      // refusal happened, and the new envelope a browser has to go and store.
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.identityModule,
            operation: BackendEndpoints.identityChangePassword,
            payload: <String, Object?>{
              'current': _current.text,
              'next': _next.text,
            },
          );
      if (!mounted) return;
      if (payload['changed'] == true) {
        final Object? sealed = payload['sealedKey'];
        if (sealed is String && sealed.isNotEmpty) {
          // The browser tier: this module cannot reach IndexedDB from inside a
          // Go call, so the host that can is handed the bytes — named by pubkey,
          // because a browser holding several accounts must not guess which
          // envelope a passphrase change replaced. An empty value is the native
          // tier, which rewrote its own file and returns nothing.
          //
          // The new passphrase goes with them so that the same write can renew
          // this account's saved sign-in (ADR 0044): a wrap left holding the old
          // passphrase would fail on the next reload, which is a worse reading of
          // "keep me signed in" than never having offered it. This is the one
          // place both halves are in hand at once, which is why the renewal hangs
          // off this call rather than living in a second one that could disagree.
          await adoptSealedKey(widget.pubkey, sealed, passphrase: _next.text);
        }
        setState(() {
          _busy = false;
          _done = true;
          _error = null;
        });
        _current.clear();
        _next.clear();
        _repeat.clear();
        return;
      }
      setState(() {
        _busy = false;
        _error =
            accountFormCopy(l10n, '${payload['reason'] ?? ''}') ??
            l10n.accountChangeFailed;
      });
    } on Object catch (err) {
      // A module error rather than a refusal: a store that failed, which the
      // reader cannot re-type their way out of. The engine's line goes under the
      // fields verbatim, because that is what a report needs.
      if (!mounted) return;
      setState(() {
        _busy = false;
        _error = '$err';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const SizedBox(height: HyfaeTokens.space5),
        Text(l10n.accountChangeTitle, style: HyfaeText.heading),
        const SizedBox(height: HyfaeTokens.space2),
        Text(l10n.accountChangeBody, style: HyfaeText.bodySmall),
        const SizedBox(height: HyfaeTokens.space3),
        _field(_current, l10n.accountChangeCurrentLabel),
        const SizedBox(height: HyfaeTokens.space3),
        _field(_next, l10n.accountChangeNewLabel),
        const SizedBox(height: HyfaeTokens.space3),
        _field(_repeat, l10n.accountChangeRepeatLabel),
        if (_error != null) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space3),
          _Notice(
            icon: Icons.info_outline,
            color: HyfaeTokens.red,
            body: _error!,
          ),
        ],
        if (_done) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space3),
          _Notice(
            icon: Icons.check,
            color: HyfaeTokens.accent,
            body: l10n.accountChangeDone,
          ),
        ],
        const SizedBox(height: HyfaeTokens.space3),
        Align(
          alignment: Alignment.centerLeft,
          child: FilledButton(
            onPressed: _busy ? null : _submit,
            child: Text(
              _busy ? l10n.accountGateWorking : l10n.accountChangeAction,
            ),
          ),
        ),
      ],
    );
  }

  Widget _field(TextEditingController controller, String label) =>
      TextFormField(
        controller: controller,
        obscureText: true,
        enabled: !_busy,
        autocorrect: false,
        enableSuggestions: false,
        decoration: InputDecoration(
          labelText: label,
          border: const OutlineInputBorder(),
        ),
        style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
      );
}

/// An icon, a sentence, and no colour claim in the text itself: red and amber
/// ride the icon at 16px, where the words stay at the readable tier (design
/// doctrine's contrast rule, and the reason the gate spells it out too).
class _Notice extends StatelessWidget {
  const _Notice({
    required this.icon,
    required this.color,
    this.title,
    required this.body,
  });

  final IconData icon;
  final Color color;
  final String? title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.only(top: 2),
          child: Icon(icon, size: 16, color: color),
        ),
        const SizedBox(width: HyfaeTokens.space2),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              if (title != null) ...<Widget>[
                Text(
                  title!,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.textPrimary,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 2),
              ],
              Text(
                body,
                style: HyfaeText.bodySmall.copyWith(
                  color: HyfaeTokens.textPrimary,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
