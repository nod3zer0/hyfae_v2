import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../profile/mutes_provider.dart';
import '../twitter_discovery_feed_provider.dart';
import '../twitter_feed_provider.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/verdicts_provider.dart';

/// What the reader just did to one post, carried from the sheet to
/// whatever surface rendered the post, so the row can become a
/// placeholder card instead of silently vanishing (block-and-report
/// ticket 03's sheet contract). [tier] is the store/reading promise the
/// verdict keeps; [personScoped] separates the person and the cross
/// from the plain tag; [tag] is null only for the person scope.
class PostVerdictAction {
  const PostVerdictAction({
    required this.tier,
    required this.authorPubkey,
    required this.personScoped,
    this.tag,
  });

  final VerdictTier tier;
  final String authorPubkey;
  final bool personScoped;
  final String? tag;
}

enum VerdictTier { blocked, muted }

/// The block/mute scope sheet (block-and-report ticket 03): the post
/// options' two new rows open it, and it asks which scope the verdict
/// names — this author, one of the post's tags, or the cross of both.
/// The store tier (block) confirms before it takes the verdict, the
/// same rule the long-press block-tag fast path set: one tap on a
/// destructive row is one slip of the thumb from a purge.
///
/// [onVerdict] fires after a verdict that stuck, with the descriptor
/// the surface needs to render its placeholder. Null on surfaces with
/// no placeholder contract (the verdict still lands; the row leaves on
/// the next refresh).
Future<void> showVerdictScopeSheet(
  BuildContext context, {
  required VerdictTier tier,
  required String authorPubkey,
  required String authorLabel,
  required List<String> postTags,
  required String postId,
  void Function(PostVerdictAction action)? onVerdict,
}) {
  return showModalBottomSheet<void>(
    context: context,
    backgroundColor: HyfaeColors.card,
    isScrollControlled: true,
    shape: const RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
    ),
    builder: (sheetContext) => _VerdictScopeSheet(
      tier: tier,
      authorPubkey: authorPubkey,
      authorLabel: authorLabel,
      postTags: postTags,
      postId: postId,
      onVerdict: onVerdict,
    ),
  );
}

class _VerdictScopeSheet extends ConsumerStatefulWidget {
  const _VerdictScopeSheet({
    required this.tier,
    required this.authorPubkey,
    required this.authorLabel,
    required this.postTags,
    required this.postId,
    this.onVerdict,
  });

  final VerdictTier tier;
  final String authorPubkey;
  final String authorLabel;
  final List<String> postTags;
  final String postId;
  final void Function(PostVerdictAction action)? onVerdict;

  @override
  ConsumerState<_VerdictScopeSheet> createState() =>
      _VerdictScopeSheetState();
}

class _VerdictScopeSheetState extends ConsumerState<_VerdictScopeSheet> {
  final Set<String> _taken = <String>{};

  bool get _isBlock => widget.tier == VerdictTier.blocked;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> tags = <String>{
      for (final String t in widget.postTags) t.trim().toLowerCase(),
    }.where((String t) => t.isNotEmpty).toList()..sort();

    return SafeArea(
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.heightOf(context) * 0.8,
        ),
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Text(
                  _isBlock ? l10n.blockSheetTitle : l10n.muteSheetTitle,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 16,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              // The person scope: the whole author. A block purges
              // their held content on this device; a mute hides them
              // from every read. Both name the author — the sheet's
              // one row that is about a person, not a topic.
              _scopeTile(
                title: _isBlock
                    ? l10n.blockPersonScope(widget.authorLabel)
                    : l10n.mutePersonScope(widget.authorLabel),
                icon: Icons.person_off_outlined,
                key: 'person',
                onTake: () => _take(
                  PostVerdictAction(
                    tier: widget.tier,
                    authorPubkey: widget.authorPubkey,
                    personScoped: true,
                  ),
                ),
              ),
              // One row per tag the post carries: the topic scope.
              for (final String tag in tags)
                _scopeTile(
                  title: _isBlock
                      ? l10n.blockTagScope(tag)
                      : l10n.muteTagScope(tag),
                  icon: Icons.label_off_outlined,
                  key: 'tag:$tag',
                  onTake: () => _take(
                    PostVerdictAction(
                      tier: widget.tier,
                      authorPubkey: widget.authorPubkey,
                      personScoped: false,
                      tag: tag,
                    ),
                  ),
                ),
              // One row per (tag, author) cross: the narrowest verdict —
              // this one author's posts under this one tag.
              for (final String tag in tags)
                _scopeTile(
                  title: _isBlock
                      ? l10n.blockTagFromScope(widget.authorLabel, tag)
                      : l10n.muteTagFromScope(widget.authorLabel, tag),
                  icon: Icons.person_search_outlined,
                  key: 'cross:$tag',
                  onTake: () => _take(
                    PostVerdictAction(
                      tier: widget.tier,
                      authorPubkey: widget.authorPubkey,
                      personScoped: true,
                      tag: tag,
                    ),
                  ),
                ),
              const SizedBox(height: HyfaeTokens.space2),
            ],
          ),
        ),
      ),
    );
  }

  Widget _scopeTile({
    required String title,
    required IconData icon,
    required String key,
    required VoidCallback onTake,
  }) {
    final bool taken = _taken.contains(key);
    return ListTile(
      key: ValueKey<String>(key),
      leading: Icon(
        icon,
        color: taken ? HyfaeColors.accent : HyfaeColors.textMuted,
      ),
      title: Text(
        title,
        style: TextStyle(
          color: taken ? HyfaeColors.accent : HyfaeColors.text,
          fontSize: 13,
        ),
      ),
      // A taken verdict's row stops claiming an action it already
      // answered: the checkmark says so, the row is dead.
      trailing: taken
          ? const Icon(Icons.check, color: HyfaeColors.accent, size: 18)
          : null,
      enabled: !taken,
      onTap: taken ? null : onTake,
    );
  }

  Future<void> _take(PostVerdictAction action) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // A store-tier verdict purges held content: the confirm dialog the
    // long-press tag block set is the rule, not a style choice.
    if (_isBlock) {
      final bool? ok = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => AlertDialog(
          backgroundColor: HyfaeColors.card,
          title: Text(
            l10n.verdictBlockConfirmTitle,
            style: const TextStyle(color: HyfaeColors.text, fontSize: 15),
          ),
          content: Text(
            l10n.verdictBlockConfirmBody,
            style: const TextStyle(
              color: HyfaeTokens.textSecondary,
              fontSize: 12,
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: Text(
                l10n.commonCancel,
                style: const TextStyle(color: HyfaeColors.textMuted),
              ),
            ),
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: Text(
                l10n.verdictBlockConfirmAction,
                style: const TextStyle(color: HyfaeColors.red),
              ),
            ),
          ],
        ),
      );
      if (ok != true || !mounted) return;
    }
    final bool took = await _apply(action);
    if (!mounted) return;
    if (took) {
      setState(() => _taken.add(_scopeKey(action)));
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            _isBlock ? l10n.verdictTakenBlocked : l10n.verdictTakenMuted,
          ),
        ),
      );
      widget.onVerdict?.call(action);
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.verdictFailed),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }

  String _scopeKey(PostVerdictAction action) =>
      action.personScoped && action.tag == null
      ? 'person'
      : action.personScoped
      ? 'cross:${action.tag}'
      : 'tag:${action.tag}';

  Future<bool> _apply(PostVerdictAction action) async {
    // Blocking a tag unpins it (the mutual exclusion the tag block's
    // own flow keeps): the pin cannot survive a verdict that refuses
    // the tag's storage.
    if (action.tier == VerdictTier.blocked && !action.personScoped) {
      final String tag = action.tag!;
      final bool took = await ref
          .read(blockedTagsProvider.notifier)
          .blockTag(tag);
      if (took) {
        ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
        // The purge removed the held rows on the backend; the loaded
        // feed keeps them until its next query (live report). The
        // verdict sheet can be opened over either feed, so both
        // providers refresh.
        ref.invalidate(twitterFeedProvider);
        ref.invalidate(twitterDiscoveryFeedProvider);
      }
      return took;
    }
    if (action.tier == VerdictTier.blocked) {
      if (action.tag == null) {
        return ref
            .read(blockedAuthorsProvider.notifier)
            .blockAuthor(action.authorPubkey);
      }
      return ref
          .read(authorTagVerdictsProvider.notifier)
          .blockTagFrom(action.authorPubkey, action.tag!);
    }
    // The reading tier.
    if (!action.personScoped) {
      return ref.read(mutedTagsProvider.notifier).muteTag(action.tag!);
    }
    if (action.tag == null) {
      await ref
          .read(mutesProvider.notifier)
          .mute(action.authorPubkey, target: action.authorPubkey);
      return true;
    }
    return ref
        .read(authorTagVerdictsProvider.notifier)
        .muteTagFrom(action.authorPubkey, action.tag!);
  }
}

/// The undo half of the placeholder contract: reverses exactly the
/// verdict the descriptor names, across the four providers the sheet
/// wrote through. Returns whether the reversal stuck, so the caller
/// knows whether to put the post back.
Future<bool> undoPostVerdict(
  WidgetRef ref,
  PostVerdictAction action,
) async {
  if (action.tier == VerdictTier.blocked && !action.personScoped) {
    return ref.read(blockedTagsProvider.notifier).unblockTag(action.tag!);
  }
  if (action.tier == VerdictTier.blocked) {
    if (action.tag == null) {
      return ref
          .read(blockedAuthorsProvider.notifier)
          .unblockAuthor(action.authorPubkey);
    }
    return ref
        .read(authorTagVerdictsProvider.notifier)
        .unblockTagFrom(action.authorPubkey, action.tag!);
  }
  if (!action.personScoped) {
    return ref.read(mutedTagsProvider.notifier).unmuteTag(action.tag!);
  }
  if (action.tag == null) {
    await ref.read(mutesProvider.notifier).unmute(
          action.authorPubkey,
          target: action.authorPubkey,
        );
    return true;
  }
  return ref
      .read(authorTagVerdictsProvider.notifier)
      .unmuteTagFrom(action.authorPubkey, action.tag!);
}
