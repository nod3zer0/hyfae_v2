import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/providers/identity_status_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/utils/npub.dart';

/// The identity-state surface of a profile: what *this device* can say about the
/// key the page belongs to (ticket 05, ADR 0041).
///
/// It sits ABOVE the Follow button rather than down with the person labels,
/// because everything on it is a fact about the key the reader is about to act
/// on. Following, messaging or vouching for an account whose own key has said
/// "copied" is exactly the decision the banner exists to inform, and a warning
/// placed below the buttons it concerns warns nobody.
///
/// Two states render nothing: nothing to report, and no answer yet (or a failed
/// lookup). That is a deliberate cost. The alternative - a red line every time a
/// label read fails - puts an outage-shaped warning on an innocent person, and a
/// warning that appears for the wrong reason gets ignored for the right one. The
/// consequence is stated rather than hidden: the absence of a banner here is not
/// evidence that no flag exists, anywhere, for anyone. Only a banner this device
/// can cite signatures for is shown, and every reader sees their own.
class IdentityStateSection extends ConsumerWidget {
  const IdentityStateSection({super.key, required this.authorPubkey});

  /// The key being looked at, hex.
  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final IdentityStatusView? view = ref
        .watch(identityStatusProvider(authorPubkey))
        .value;
    if (view == null || (!view.compromised && !view.hasMigration)) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (view.compromised)
            _Card(
              color: HyfaeTokens.amber,
              icon: Icons.lock_clock,
              title: l10n.profileCompromisedTitle,
              body: l10n.profileCompromisedBody,
              note: l10n.profileCompromisedFeedNote,
            ),
          for (final MigrationView m in view.continues)
            _MigrationCard(migration: m, fromThisKey: false),
          for (final MigrationView m in view.succeededBy)
            _MigrationCard(migration: m, fromThisKey: true),
        ],
      ),
    );
  }
}

/// One bordered block: a heading, a sentence, an optional caption.
///
/// Full [Border.all] hairline rather than a coloured side bar - the doctrine
/// guard's "one-sided status bar" tell, and the reason `theme_contrast_test`
/// exists: this app's status colour has to survive being a 16px icon and a
/// hairline, because as a slab of colour behind body text it does not.
class _Card extends StatelessWidget {
  const _Card({
    required this.color,
    required this.icon,
    this.title,
    required this.body,
    this.note,
  });

  /// The status colour, carried by the icon and the hairline - never by the text:
  /// a coloured sentence at body size is the unreadable version of the same fact,
  /// and the words are the part a reader needs.
  final Color color;
  final IconData icon;
  final String? title;
  final String body;
  final String? note;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: color, width: 0.5),
      ),
      child: Row(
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
                if (note != null) ...<Widget>[
                  const SizedBox(height: HyfaeTokens.space2),
                  Text(note!, style: HyfaeText.caption),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// One stated successor relationship, with the tally that makes it decidable.
///
/// The two numbers are the card's reason to exist. `attestations` alone is the
/// attack on this feature - five hundred signatures cost an attacker minutes, and
/// "500 people say this is them" is exactly as much work to render as the truth.
/// Rendered as "you trust 1 of the 500 who signed for it", it is a decision the
/// reader can make, which is the only kind of answer per-viewer trust can give
/// (ADR 0041's third rule). Neither number is ever summed across viewers, and a
/// disagreement between two readers is the mechanism working, not drift.
///
/// [fromThisKey] says which side of the pair the reader is standing on: true on
/// the OLD account's profile ("this key says it moved somewhere"), false on the
/// successor's ("this key says it came from somewhere"). The two readings need
/// different sentences, and one of them - the old side - is the one that has to
/// explain why the account being read confirms nothing.
class _MigrationCard extends ConsumerStatefulWidget {
  const _MigrationCard({required this.migration, required this.fromThisKey});

  final MigrationView migration;

  /// True when the profile being read is the account being left behind.
  final bool fromThisKey;

  @override
  ConsumerState<_MigrationCard> createState() => _MigrationCardState();
}

class _MigrationCardState extends ConsumerState<_MigrationCard> {
  bool _busy = false;

  Future<void> _attest() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final MigrationView m = widget.migration;
    // In-flight before the dialog opens, so the card cannot be tapped into a
    // second confirmation over a signature that cannot be withdrawn.
    setState(() => _busy = true);
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(l10n.profileVouchConfirmTitle),
        content: Text(l10n.profileVouchConfirmBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.profileVouchAction),
          ),
        ],
      ),
    );
    if (!mounted) return;
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    if (confirmed != true) {
      setState(() => _busy = false);
      return;
    }
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationAttestMigration,
        payload: <String, Object?>{
          'newPubkey': m.newPubkey,
          'fromPubkey': m.oldPubkey,
        },
      );
      if (!mounted) return;
      // The same two answers as every other write in this feature: the store
      // keeping a signature and the relay refusing it are different worlds for
      // the person waiting to be believed.
      messenger.showSnackBar(
        SnackBar(
          content: payload['published'] == true
              ? Text(l10n.profileVouchSent)
              : CopyableErrorText(
                  l10n.accountCompromisedStoredNotPublished,
                ),
        ),
      );
      // The tally on this card is the receipt: it re-derives with this viewer's
      // own signature in the set, which is the only confirmation that is not a
      // promise.
      ref.invalidate(identityStatusProvider(widget.migration.newPubkey));
      ref.invalidate(identityStatusProvider(widget.migration.oldPubkey));
    } on Object catch (err) {
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(content: CopyableErrorText(l10n.profileVouchFailed('$err'))),
      );
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final MigrationView m = widget.migration;
    final String heading = widget.fromThisKey
        ? l10n.profileMigrationTo
        : l10n.profileMigrationFrom;
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            heading,
            style: HyfaeText.bodySmall.copyWith(
              color: HyfaeTokens.textPrimary,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          // Both keys in short form, not one of them elided into "this account":
          // the reader compares these against whatever they have open in another
          // tab, and a comparison needs both halves.
          Text(
            l10n.profileMigrationPair(
              shortPubkey(m.oldPubkey),
              shortPubkey(m.newPubkey),
            ),
            style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
          ),
          if (m.oldCompromised && !widget.fromThisKey) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              l10n.profileMigrationFlight,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            ),
          ],
          if (!m.claimedBySuccessor) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              l10n.profileMigrationUnclaimed,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            ),
          ],
          if (widget.fromThisKey) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space2),
            // Why this profile shows no confirmation of its own: the older key is
            // excluded from the tally by the engine, so a reader looking for the
            // victim's opinion of their own successor is told where to stop
            // looking instead of being left to conclude it was never asked.
            Text(
              l10n.profileMigrationOldKeySilent,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            ),
          ],
          const SizedBox(height: HyfaeTokens.space2),
          Text(
            m.attestations == 0
                ? l10n.profileMigrationNone
                : l10n.profileMigrationTally(
                    m.trustedAttestations,
                    m.attestations,
                  ),
            style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textPrimary),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          // Available on both sides, because a reader can recognise a person from
          // either end of the pair, and the signature is about the pair.
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              onPressed: _busy ? null : _attest,
              icon: const Icon(Icons.how_to_reg_outlined, size: 16),
              label: Text(l10n.profileVouchAction),
            ),
          ),
        ],
      ),
    );
  }
}
