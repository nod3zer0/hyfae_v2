import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../core/contracts/backend_endpoints.dart';
import '../core/ffi/account_store_seam.dart';
import '../core/identity/identity_provider.dart';
import 'account_form_copy.dart';
import 'account_gate.dart' show kMinPassphraseLength;
import 'app_control.dart';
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
      appBar: AppBar(title: Text(l10n.accountTitle)),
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

  Future<void> _confirmLogOut() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(l10n.accountLogOutConfirmTitle),
        content: Text(l10n.accountLogOutConfirmBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.accountLogOutRow),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    setState(() => _loggingOut = true);
    try {
      await ref.appControl.logOut();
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
        if (!state.isExtension) const _ChangePassphraseSection(),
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
            onPressed: _loggingOut ? null : _confirmLogOut,
            icon: const Icon(Icons.logout, size: 16),
            label: Text(
              _loggingOut ? l10n.accountLoggingOut : l10n.accountLogOutRow,
            ),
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
  const _ChangePassphraseSection();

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
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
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
          // Go call, so the host that can is handed the bytes. An empty value is
          // the native tier, which rewrote its own file and returns nothing.
          await adoptSealedKey(sealed);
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
