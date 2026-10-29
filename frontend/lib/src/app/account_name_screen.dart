import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/profile/profile_service.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';

/// The one question a brand-new account has no answer to yet: what people
/// should call you (live report 2026-10-29: a create never asked).
///
/// A Nostr account is a key and nothing but a key; the name is kind-0 profile
/// metadata published on its behalf. The op that does it (`profile.set`)
/// exists, and so does an editor for later - Settings -> Profile Details - but
/// a reader met by a recovery phrase, a tour and a feed full of other people's
/// names was never told theirs starts out as a bare npub. This screen is that
/// sentence with a field in it.
///
/// Ordering in the create flow is deliberate: after the phrase screen, before
/// the tour. The phrase is the account itself and must be kept before anything
/// else happens; the name is a changeable public statement, so it comes second
/// - and it is skippable, because a key with no name is a working account,
/// while a name with no kept phrase is a lost one. Create flow only: a restore
/// or an import already has a kind-0 somewhere, waiting to be fetched.
///
/// The field and the failure sentence are the profile editor's own strings, on
/// purpose: this screen and the editor are two visits to one object, and a
/// "name" here that became a "nickname" there is how one thing gets named three
/// times.
class AccountNameScreen extends ConsumerStatefulWidget {
  const AccountNameScreen({super.key, required this.onDone});

  /// Ends the step - saved or skipped, both count. Called by the two buttons
  /// and by nothing else: like the phrase screen before it, a back gesture
  /// must not mean "no name on purpose".
  final VoidCallback onDone;

  @override
  ConsumerState<AccountNameScreen> createState() => _AccountNameScreenState();
}

class _AccountNameScreenState extends ConsumerState<AccountNameScreen> {
  final TextEditingController _name = TextEditingController();

  bool _busy = false;
  Object? _error;

  @override
  void initState() {
    super.initState();
    // The button's disabled state is decided at build, so typing has to
    // schedule one: `onPressed: null` until there is something to publish
    // (design doctrine: an enabled Save on an empty draft is a lie).
    _name.addListener(() => setState(() {}));
  }

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final String name = _name.text.trim();
    if (name.isEmpty || _busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      // The local truth is the write the module makes before returning; the
      // kind-0 publish is the module's async follow-through (the editor's
      // "saved and published" sentence is the same split for the same op).
      await ProfileService.set(
        engine: ref.read(engineProvider),
        name: name,
        avatarUrl: '',
      );
      if (!mounted) return;
      widget.onDone();
    } on Object catch (err) {
      // The engine's own line, same seam the editor uses: a name that was not
      // saved is reported where it happened, with the field untouched so a
      // retry of a flaky node is one tap rather than a re-type.
      if (!mounted) return;
      setState(() {
        _busy = false;
        _error = err;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      appBar: AppBar(
        title: Text(l10n.accountNameTitle),
        automaticallyImplyLeading: false,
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
                Text(l10n.accountNameBody, style: HyfaeText.body),
                const SizedBox(height: HyfaeTokens.space5),
                TextFormField(
                  controller: _name,
                  enabled: !_busy,
                  autocorrect: false,
                  enableSuggestions: false,
                  keyboardType: TextInputType.text,
                  decoration: InputDecoration(
                    labelText: l10n.profileEditorNicknameLabel,
                    hintText: l10n.profileEditorNicknameHint,
                    border: const OutlineInputBorder(),
                  ),
                  style: HyfaeText.body.copyWith(
                    color: HyfaeTokens.textPrimary,
                  ),
                  onFieldSubmitted: (_) =>
                      _name.text.trim().isEmpty ? null : _save(),
                ),
                if (_error != null) ...<Widget>[
                  const SizedBox(height: HyfaeTokens.space4),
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
                          l10n.profileEditorSaveFailed('$_error'),
                          style: HyfaeText.bodySmall.copyWith(
                            color: HyfaeTokens.textPrimary,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
                const SizedBox(height: HyfaeTokens.space5),
                Wrap(
                  spacing: HyfaeTokens.space3,
                  runSpacing: HyfaeTokens.space2,
                  children: <Widget>[
                    FilledButton(
                      onPressed: _busy || _name.text.trim().isEmpty
                          ? null
                          : _save,
                      child: Text(
                        _busy
                            ? l10n.accountGateWorking
                            : l10n.accountNameActionSave,
                      ),
                    ),
                    TextButton(
                      onPressed: _busy ? null : widget.onDone,
                      child: Text(l10n.accountNameActionSkip),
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
}
