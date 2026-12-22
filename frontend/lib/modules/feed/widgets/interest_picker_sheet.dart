import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../interest_profile_provider.dart';
import '../trending_tags_provider.dart';

/// The first-run interest picker (feed tailoring): one short
/// questionnaire that tailors Home immediately — every selected tag is
/// PINNED (the one editable subscription list; there is no second
/// interest mechanism to keep in sync), and the next Home read merges
/// them. Options come from the trending read (what is being talked
/// about in your network now) with the all-time census as the
/// cold-network fallback; free typing is deliberately absent — the
/// tag browser is the typing surface, this is the cold-start answer.
///
/// Shown once (the picker-done flag persists on dismiss); reachable
/// again from the tag browser's "pick interests" row.
class InterestPickerSheet extends ConsumerStatefulWidget {
  const InterestPickerSheet({super.key});

  @override
  ConsumerState<InterestPickerSheet> createState() =>
      _InterestPickerSheetState();
}

class _InterestPickerSheetState extends ConsumerState<InterestPickerSheet> {
  final Set<String> _selected = <String>{};

  static const int _maxOptions = 18;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final Set<String> pinned = ref.watch(pinnedTagsProvider).toSet();
    final Set<String> blocked = ref.watch(blockedTagsProvider).toSet();

    // The curated starters (the owner's cold-start fix, 2026-12-04): a
    // hand-picked vocabulary that ALWAYS rides the picker, ahead of the
    // observed data. Trending over held notes is what the discovery pump
    // happened to sample, and on a fresh node that sample is whatever the
    // public relays carried — a single spam account's ninety blobs under
    // one hashtag can be the whole trending list. Starters make the
    // questionnaire answerable on day one; the observed tags join them
    // rather than replace them.
    const List<String> starterTags = <String>[
      'nostr',
      'introductions',
      'news',
      'science',
      'technology',
      'programming',
      'photography',
      'art',
      'music',
      'books',
      'movies',
      'gaming',
      'history',
      'cooking',
      'food',
      'baking',
      'coffee',
      'gardening',
      'nature',
      'travel',
      'sports',
      'football',
      'cycling',
      'running',
      'outdoors',
      'diy',
      'repair',
      'crafts',
      'parenting',
      'pets',
      'health',
      'education',
      'local',
    ];

    // Trending first (the now-signal), census as the fallback when the
    // network is quiet — a cold node still deserves a cold-start
    // questionnaire. Both are local truths over held posts.
    final List<String> trending =
        (ref
                    .watch(trendingTagsProvider(20))
                    .value
                    ?.map((TrendingTagView t) => t.tag) ??
                const <String>[])
            .where((String tag) => !blocked.contains(tag))
            .take(_maxOptions)
            .toList(growable: false);
    final List<String> census =
        (ref.watch(tagCountsProvider('')).value ?? const <TagCountView>[])
            .map((TagCountView c) => c.tag)
            .where(
              (String tag) =>
                  !blocked.contains(tag) &&
                  !trending.contains(tag) &&
                  !pinned.contains(tag),
            )
            .take(_maxOptions - trending.length)
            .toList(growable: false);
    // Starters merge last-wins-visibility: they lead the chip row (a
    // reader picking from a cold corpus should see real topics first),
    // deduped against everything the observed reads produced.
    final List<String> starters = starterTags
        .where(
          (String tag) =>
              !blocked.contains(tag) &&
              !pinned.contains(tag) &&
              !trending.contains(tag) &&
              !census.contains(tag),
        )
        .toList(growable: false);

    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      // The topic list scrolls; the question and actions do not. A broad starter
      // vocabulary must not push Save below a short phone's viewport.
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * 0.75,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.interestPickerTitle, style: HyfaeText.title),
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.interestPickerBody, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            Flexible(
              child: SingleChildScrollView(
                child: Wrap(
                  spacing: HyfaeTokens.space2,
                  runSpacing: HyfaeTokens.space2,
                  children: <Widget>[
                    for (final String tag in <String>[
                      ...starters,
                      ...trending,
                      ...census,
                    ])
                      FilterChip(
                        label: Text('#$tag'),
                        selected: _selected.contains(tag),
                        onSelected: (bool on) => setState(() {
                          if (on) {
                            _selected.add(tag);
                          } else {
                            _selected.remove(tag);
                          }
                        }),
                      ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: HyfaeTokens.space4),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: <Widget>[
                TextButton(
                  onPressed: () => _finish(pin: false),
                  child: Text(l10n.interestPickerSkip),
                ),
                const SizedBox(width: HyfaeTokens.space2),
                FilledButton(
                  onPressed: _selected.isEmpty
                      ? null
                      : () => _finish(pin: true),
                  child: Text(l10n.interestPickerSave(_selected.length)),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _finish({required bool pin}) async {
    // Capture the handles BEFORE the first await: the multi-pin loop
    // awaits an engine round trip per tag, and the sheet can unmount
    // underneath it (the user's report: the ref threw
    // "about to or has been unmounted" mid-loop). A ConsumerStatefulElement
    // refuses ref reads after dispose — reading once here and using the
    // captured notifier objects keeps the loop legal across unmounts.
    final pinned = ref.read(pinnedTagsProvider.notifier);
    final interest = ref.read(interestProfileProvider.notifier);
    final NavigatorState navigator = Navigator.of(context);
    if (pin) {
      // One batched write, not one per tag: the old loop awaited
      // pinTag per selection, each a full engine round trip (the boot
      // burst could hold the single connection and time one out),
      // which is why a multi-select needed the Continue button
      // pressed once per tag. The provider's pinTag still exists for
      // single-pin call sites; the picker's multi-select writes the
      // whole set at once through the same provider's backend.
      await pinned.pinAll(_selected);
    }
    // Done on dismiss either way — the picker is a one-time cold-start
    // answer, never a nag; the tag browser remains the standing door.
    await interest.markPickerDone();
    if (mounted) {
      navigator.pop();
    }
  }
}
