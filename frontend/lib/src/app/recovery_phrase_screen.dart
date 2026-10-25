import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../core/contracts/backend_endpoints.dart';
import '../core/ffi/account_store_seam.dart';

/// Shows the account's recovery phrase (user-testing ticket 05).
///
/// Two ways to arrive, and the difference is why the words are here at all. As
/// the one-time screen after a create, the app brought the reader here because
/// the phrase exists and has never been seen; as the account sheet's row, the
/// reader came looking for it. The screen does not pretend those are the same
/// visit: the first one has a way out ("I saved it"), the second is dismissed
/// like any other screen.
///
/// The words are fetched here and held here, in state that dies with the widget.
/// They are not put in a provider: a provider would keep the phrase alive for the
/// life of the process, in a cache that outlives every screen that was allowed to
/// look at it, which is the shape this ticket exists to avoid.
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

  @override
  void initState() {
    super.initState();
    _reveal();
  }

  Future<void> _reveal() async {
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityReveal,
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
                  // that sealed a key and then refused to keep it.
                  if (lastBootKeyPersisted() == false) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space4),
                    _notice(
                      icon: Icons.warning_amber_rounded,
                      color: HyfaeTokens.amber,
                      text: l10n.recoveryNotPersisted,
                    ),
                  ],
                ],
                const SizedBox(height: HyfaeTokens.space5),
                Row(
                  children: <Widget>[
                    if (_phrase != null)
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
                    const SizedBox(width: HyfaeTokens.space3),
                    if (widget.onDone != null)
                      FilledButton(
                        onPressed: widget.onDone,
                        child: Text(l10n.recoveryConfirm),
                      ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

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
