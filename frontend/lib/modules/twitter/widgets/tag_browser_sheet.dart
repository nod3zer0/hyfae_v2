import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/aliases_provider.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/providers/topic_candidates_provider.dart';
import '../../../shared/providers/topic_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../trending_tags_provider.dart';
import 'tag_alias_sheet.dart';
import '../../settings/storage_scope_screen.dart';
import 'interest_picker_sheet.dart';

const Color _sheetFill = HyfaeTokens.surface;

class TagBrowserSheet extends ConsumerStatefulWidget {
  const TagBrowserSheet({
    super.key,
    required this.onPin,
    required this.onUnpin,
    required this.onBlock,
    required this.onUnblock,
  });

  final void Function(String) onPin;
  final void Function(String) onUnpin;
  final void Function(String) onBlock;
  final void Function(String) onUnblock;

  @override
  ConsumerState<TagBrowserSheet> createState() => TagBrowserSheetState();
}

class TagBrowserSheetState extends ConsumerState<TagBrowserSheet> {
  String _query = '';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String normalizedQuery = _query.trim().toLowerCase();
    // Every source is a watched provider (feed tailoring rework): a pin
    // made anywhere — this sheet's own rows, the interest picker nested
    // inside it — re-renders them; a snapshot taken at open time went
    // stale the moment any pin path ran.
    final Set<String> pinned = ref.watch(pinnedTagsProvider).toSet();
    final Set<String> blocked = ref.watch(blockedTagsProvider).toSet();
    final List<String> recentTags = ref.watch(tagSuggestionsProvider);
    // "Active now" (feed tailoring): the recent-window read — what is
    // being talked about among the posts this device holds, leading
    // the browser because it is the question the census cannot answer.
    // Local truth by construction; never a global trending claim.
    final List<TrendingTagView> trending =
        (ref.watch(trendingTagsProvider(20)).value ?? const <TrendingTagView>[])
            .where((TrendingTagView t) => !blocked.contains(t.tag))
            .toList(growable: false);
    // Discovery is the census now (ticket 10): every tag on held posts,
    // most-used first, prefix-filtered by the search box server-side.
    // Recents ride alongside — a tag you used is a tag you may pin,
    // whether or not this node holds any posts carrying it.
    final AsyncValue<List<TagCountView>> census = ref.watch(
      tagCountsProvider(normalizedQuery),
    );
    final Map<String, int> counts = <String, int>{
      for (final TagCountView c in census.value ?? const <TagCountView>[])
        c.tag: c.count,
    };
    final List<TagCountView> discovered =
        (census.value ?? const <TagCountView>[])
            .where((TagCountView view) => !blocked.contains(view.tag))
            .toList(growable: false);
    final List<String> recents = recentTags
        .where((String t) => normalizedQuery.isEmpty && !counts.containsKey(t))
        .toList(growable: false);
    // Free-text tags have no registry — the typed query itself is always
    // pinnable, listed first when it isn't among the suggestions.
    final bool queryIsNew =
        normalizedQuery.isNotEmpty &&
        !counts.containsKey(normalizedQuery) &&
        !recents.contains(normalizedQuery) &&
        !pinned.contains(normalizedQuery);
    final List<TrendingTagView> trendingHits = trending
        .where(
          (TrendingTagView t) =>
              normalizedQuery.isEmpty || t.tag.startsWith(normalizedQuery),
        )
        .toList(growable: false);

    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(l10n.tagBrowserTitle, style: HyfaeText.title),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            onChanged: (v) => setState(() => _query = v),
            style: HyfaeText.body,
            decoration: InputDecoration(
              hintText: l10n.tagBrowserSearchHint,
              isDense: true,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          Flexible(
            child: census.when(
              loading: () => const Center(
                child: Padding(
                  padding: EdgeInsets.all(HyfaeTokens.space4),
                  child: SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: HyfaeTokens.accent,
                    ),
                  ),
                ),
              ),
              // A failure that whispers is a failure the user attributes to
              // their own network. The copy carries what happened (not a
              // color), and the tier is the one this fill supports at AA, so
              // the sentence is at least readable when it appears.
              error: (Object e, StackTrace _) => Text(
                l10n.tagBrowserDiscoveryFailed('$e'),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textPrimary,
                ),
              ),
              data: (List<TagCountView> rows) => Material(
                color: Colors.transparent,
                child: ListView(
                  shrinkWrap: true,
                  children: <Widget>[
                    // The standing door back into the interest picker
                    // (feed tailoring): first run happens from the Home
                    // empty state; this row is how it is REACHED after,
                    // instead of becoming dark-mode-only machinery.
                    if (normalizedQuery.isEmpty)
                      ListTile(
                        dense: true,
                        visualDensity: VisualDensity.compact,
                        leading: const Icon(
                          Icons.interests,
                          size: 16,
                          color: HyfaeTokens.accent,
                        ),
                        // The body tier, not `label`: the tag rows under
                        // this one title themselves at body (13), so at 11
                        // the door into the picker rendered smaller than
                        // what was behind it (the menu sheet's inversion,
                        // same cause - `label` is a chip style, and this is
                        // a row). Trailing chevron because this row OPENS
                        // something; the pin row below acts in place and so
                        // wears none.
                        title: Text(
                          l10n.tagBrowserPickInterests,
                          style: HyfaeText.body.copyWith(
                            color: HyfaeTokens.accent,
                          ),
                        ),
                        trailing: const Icon(
                          Icons.chevron_right,
                          size: 16,
                          color: HyfaeTokens.textSecondary,
                        ),
                        onTap: () => showModalBottomSheet<void>(
                          context: context,
                          backgroundColor: _sheetFill,
                          isScrollControlled: true,
                          shape: const RoundedRectangleBorder(
                            borderRadius: BorderRadius.vertical(
                              top: Radius.circular(HyfaeTokens.radiusLg),
                            ),
                          ),
                          builder: (_) => const InterestPickerSheet(),
                        ),
                      ),
                    ListTile(
                      dense: true,
                      visualDensity: VisualDensity.compact,
                      leading: const Icon(
                        Icons.link,
                        size: 16,
                        color: HyfaeTokens.accent,
                      ),
                      title: Text(
                        l10n.tagAliasManageEntry,
                        style: HyfaeText.body.copyWith(
                          color: HyfaeTokens.accent,
                        ),
                      ),
                      trailing: const Icon(
                        Icons.chevron_right,
                        size: 16,
                        color: HyfaeTokens.textSecondary,
                      ),
                      onTap: () =>
                          TagAliasSheet.show(context, seedTag: normalizedQuery),
                    ),
                    if (queryIsNew)
                      ListTile(
                        dense: true,
                        visualDensity: VisualDensity.compact,
                        leading: const Icon(
                          Icons.add,
                          size: 16,
                          color: HyfaeTokens.accent,
                        ),
                        title: Text(
                          l10n.tagBrowserPinTag(normalizedQuery),
                          // Body tier for the same reason as the row above:
                          // it sits among 13px tag rows.
                          style: HyfaeText.body.copyWith(
                            color: HyfaeTokens.accent,
                          ),
                        ),
                        onTap: () => widget.onPin(normalizedQuery),
                      ),
                    // Active now leads the browser (feed tailoring):
                    // recent-window activity answers "what is being
                    // talked about", the question the all-time census
                    // below cannot. Empty or cold trending simply
                    // skips the section — never a stuck placeholder.
                    if (trendingHits.isNotEmpty) ...<Widget>[
                      _sectionHeader(
                        l10n.tagBrowserActiveNowHeader,
                        l10n.tagBrowserActiveNowSubtitle,
                        Icons.trending_up,
                      ),
                      for (final TrendingTagView t in trendingHits)
                        _trendingTile(l10n, t, pinned.contains(t.tag)),
                    ],
                    if (discovered.isNotEmpty) ...<Widget>[
                      _sectionHeader(
                        l10n.tagBrowserMostPostsHeader,
                        null,
                        Icons.tag,
                      ),
                      ...discovered.map(
                        (TagCountView view) =>
                            _tagTile(l10n, view, view.count, pinned),
                      ),
                    ],
                    ...recents.map(
                      (tag) => _tagTile(
                        l10n,
                        TagCountView(tag: tag, count: 0),
                        null,
                        pinned,
                      ),
                    ),
                    // The blocked list's home (wayfinder ticket 03):
                    // struck-through rows with an unblock action, shown
                    // only when the verdict list is non-empty and the
                    // search box is not filtering (a blocked tag the user
                    // types is un-blockable through the same rows).
                    if (blocked.isNotEmpty &&
                        (normalizedQuery.isEmpty ||
                            blocked.any(
                              (String b) => b.startsWith(normalizedQuery),
                            ))) ...<Widget>[
                      const SizedBox(height: HyfaeTokens.space2),
                      Padding(
                        padding: const EdgeInsets.only(
                          bottom: HyfaeTokens.space1,
                        ),
                        child: Text(
                          l10n.tagBrowserBlockedHeader,
                          style: HyfaeText.label,
                        ),
                      ),
                      for (final String tag in blocked)
                        if (normalizedQuery.isEmpty ||
                            tag.startsWith(normalizedQuery))
                          _blockedTile(l10n, tag),
                    ],
                    // Relay routing for the exact tag being searched
                    // (ticket 10's topic.candidates read): which relays
                    // trusted peers signalled for this tag, WoT-weighted
                    // — how the feed reaches beyond local posts.
                    if (normalizedQuery.isNotEmpty)
                      TagCandidatesLine(tag: normalizedQuery),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  /// One section header in the browser: icon + label (status is never
  /// carried by color alone) and an optional honest-scope subtitle.
  Widget _sectionHeader(String label, String? subtitle, IconData icon) {
    return Padding(
      padding: const EdgeInsets.only(
        top: HyfaeTokens.space2,
        bottom: HyfaeTokens.space1,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Icon(icon, size: 12, color: HyfaeTokens.textTertiary),
              const SizedBox(width: HyfaeTokens.space1),
              Text(label, style: HyfaeText.label),
            ],
          ),
          // The scope sentence is this section's honesty: "Active now"
          // without "recent posts among what this device holds" is a
          // trending-worldwide claim the architecture cannot make. Copy
          // that exists to keep a promise honest is not decoration, so it
          // wears the tier that holds AA on this sheet rather than the one
          // that says "dimmer than the header".
          if (subtitle != null) Text(subtitle, style: HyfaeText.caption),
        ],
      ),
    );
  }

  /// One "Active now" row: the recent-window count, not the census —
  /// the same local-truth scoping the feed's activity cards carry.
  Widget _trendingTile(
    AppLocalizations l10n,
    TrendingTagView t,
    bool isPinned,
  ) {
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: Icon(
        isPinned ? Icons.push_pin : Icons.trending_up,
        size: 16,
        color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textSecondary,
      ),
      title: Text(
        '#${t.tag}',
        style: HyfaeText.body.copyWith(
          color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textPrimary,
        ),
      ),
      // The windowed count, in the caption style's own tier: the number is
      // the row's whole claim ("7 recent posts in your network"), and a
      // count the user is meant to act on cannot live in the decoration
      // tier. The size step (13 over 11) carries the hierarchy instead.
      subtitle: Text(
        l10n.feedActivityCardCount(t.count),
        style: HyfaeText.caption,
      ),
      trailing: isPinned
          ? TextButton(
              onPressed: () => widget.onUnpin(t.tag),
              child: Text(l10n.tagBrowserLeave),
            )
          : TextButton(
              onPressed: () => widget.onPin(t.tag),
              child: Text(l10n.tagBrowserJoin),
            ),
    );
  }

  Widget _tagTile(
    AppLocalizations l10n,
    TagCountView view,
    int? count,
    Set<String> pinned,
  ) {
    if (view.merged) return _mergedTagTile(l10n, view, pinned);
    final String tag = view.tag;
    final bool isPinned = pinned.contains(tag);
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: Icon(
        isPinned ? Icons.push_pin : Icons.tag,
        size: 16,
        color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textSecondary,
      ),
      title: Text(
        '#$tag',
        style: HyfaeText.body.copyWith(
          color: isPinned ? HyfaeTokens.accent : HyfaeTokens.textPrimary,
        ),
      ),
      subtitle: count == null
          ? null
          : Text(l10n.tagBrowserPostCount(count), style: HyfaeText.caption),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          IconButton(
            tooltip: l10n.storageExactTagControl,
            icon: const Icon(Icons.storage_outlined, size: 20),
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                settings: RouteSettings(name: 'storage-tag-$tag'),
                builder: (_) => StorageScopeScreen.tag(tag),
              ),
            ),
          ),
          if (isPinned)
            TextButton(
              onPressed: () => widget.onUnpin(tag),
              child: Text(l10n.tagBrowserLeave),
            )
          else
            TextButton(
              onPressed: () => widget.onPin(tag),
              child: Text(l10n.tagBrowserJoin),
            ),
        ],
      ),
    );
  }

  Widget _mergedTagTile(
    AppLocalizations l10n,
    TagCountView view,
    Set<String> pinned,
  ) {
    final List<String> members = view.exactMembers;
    final bool allPinned = members.every(pinned.contains);
    return ExpansionTile(
      leading: const Icon(Icons.link, size: 16, color: HyfaeTokens.accent),
      title: Text(
        compactAliasLabel(members, displayTag: view.displayTag),
        style: HyfaeText.body,
      ),
      subtitle: Text(
        '${l10n.tagBrowserPostCount(view.count)} · '
        '${l10n.tagAliasAllMembers(members.length)}',
        style: HyfaeText.caption,
      ),
      childrenPadding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space3,
      ),
      children: <Widget>[
        for (final String member in members)
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            leading: Icon(
              pinned.contains(member) ? Icons.push_pin : Icons.tag,
              size: 16,
            ),
            title: Text('#$member', style: HyfaeText.bodySmall),
            trailing: TextButton(
              onPressed: () => pinned.contains(member)
                  ? ref.read(pinnedTagsProvider.notifier).unpinTag(member)
                  : ref.read(pinnedTagsProvider.notifier).pinTag(member),
              child: Text(
                pinned.contains(member)
                    ? l10n.tagBrowserLeave
                    : l10n.tagBrowserJoin,
              ),
            ),
          ),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
            onPressed: () => _confirmMergedPin(l10n, members, !allPinned),
            icon: const Icon(Icons.push_pin_outlined, size: 16),
            label: Text(
              allPinned ? l10n.tagAliasUnpinAll : l10n.tagAliasPinAll,
            ),
          ),
        ),
      ],
    );
  }

  Future<void> _confirmMergedPin(
    AppLocalizations l10n,
    List<String> members,
    bool pin,
  ) async {
    final String tags = members.map((String tag) => '#$tag').join(', ');
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(
          pin
              ? l10n.tagAliasPinConfirmTitle(tags)
              : l10n.tagAliasUnpinConfirmTitle(tags),
        ),
        content: Text(
          pin ? l10n.tagAliasPinConfirmBody : l10n.tagAliasUnpinConfirmBody,
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(pin ? l10n.tagAliasPinAll : l10n.tagAliasUnpinAll),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    for (final String member in members) {
      final bool saved = pin
          ? await ref.read(pinnedTagsProvider.notifier).pinTag(member)
          : await ref.read(pinnedTagsProvider.notifier).unpinTag(member);
      if (!saved) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(content: Text(l10n.tagAliasActionFailed(member))),
          );
        }
        return;
      }
    }
  }

  /// One blocked-tag row: struck through, with the unblock action
  /// beside it (the browser is the single home for undo — wayfinder
  /// ticket 03's decision). No count is shown: blocked content is never
  /// stored, so any count would be zero and meaningless.
  Widget _blockedTile(AppLocalizations l10n, String tag) {
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: const Icon(
        Icons.block,
        size: 16,
        color: HyfaeTokens.textSecondary,
      ),
      // Struck through, yes - that is the state marker, and the icon and
      // the subtitle repeat it, so nothing rides on color alone. What must
      // NOT ride on it is legibility: the whole row existed in the
      // decoration tier, which reads as a disabled control, and this row
      // is the OPPOSITE of disabled - it is the undo path, the one row the
      // user needs to read carefully enough to un-block the right tag. The
      // disabled look belongs to disabled controls; a blocked tag is a
      // live fact with a live action beside it.
      title: Text(
        '#$tag',
        style: HyfaeText.body.copyWith(
          color: HyfaeTokens.textSecondary,
          decoration: TextDecoration.lineThrough,
          decorationColor: HyfaeTokens.textSecondary,
        ),
      ),
      subtitle: Text(l10n.tagBrowserBlockedSubtitle, style: HyfaeText.caption),
      trailing: TextButton(
        onPressed: () => widget.onUnblock(tag),
        child: Text(l10n.tagBrowserUnblock),
      ),
    );
  }
}

/// Relay candidates for one tag (topic.candidates, ticket 10's
/// discovery read): the WoT-weighted relays trusted peers signalled as
/// serving this tag. Rendered as routing information in the tag
/// browser — a signaler count is entry into the idea space, never a
/// moderation statement.

class TagCandidatesLine extends ConsumerWidget {
  const TagCandidatesLine({super.key, required this.tag});

  final String tag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<List<TopicCandidateView>> candidates = ref.watch(
      topicCandidatesProvider(tag),
    );
    return candidates.maybeWhen(
      data: (List<TopicCandidateView> rows) {
        if (rows.isEmpty) return const SizedBox.shrink();
        return Padding(
          padding: const EdgeInsets.only(
            left: HyfaeTokens.space2,
            top: HyfaeTokens.space3,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  const Icon(
                    Icons.alt_route,
                    size: 12,
                    color: HyfaeTokens.textSecondary,
                  ),
                  SizedBox(width: HyfaeTokens.space1),
                  // Provenance copy: which of the user's own trusted
                  // signals carried this tag here. It is the answer to
                  // "why is this being suggested to me", the question a
                  // centralized discover feed never has to answer - in the
                  // decoration tier it was unreadable, which is the same
                  // outcome as not shipping it.
                  Text(
                    l10n.tagBrowserRoutedViaTrustedSignals(rows.length),
                    style: HyfaeText.caption,
                  ),
                ],
              ),
              for (final TopicCandidateView c in rows)
                Padding(
                  padding: const EdgeInsets.only(
                    left: HyfaeTokens.space4,
                    top: HyfaeTokens.space1,
                  ),
                  // Which relay, how many of the user's signalers agreed:
                  // the per-item half of the provenance above.
                  child: Text(
                    '${c.relay} · '
                    '${l10n.tagBrowserSignalers(c.signalerCount)}',
                    style: HyfaeText.caption,
                  ),
                ),
            ],
          ),
        );
      },
      orElse: () => const SizedBox.shrink(),
    );
  }
}

/// The placeholder card that replaces a post the reader just blocked or
/// muted from its own options sheet (block-and-report ticket 03): the
/// row states what happened and who or what it names, and carries the
/// two actions the verdict's contract promises — Undo, which reverses
/// exactly the verdict taken, and Report, the ordinary flag flow for
/// the hidden post. The card renders in the post's slot the same frame
/// the verdict stuck, so nothing silently disappears under the reader.
