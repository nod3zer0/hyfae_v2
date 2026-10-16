import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart';
import '../wiki_providers.dart';
import 'wiki_link_preview.dart';

/// A locally-held article offered by the `[[` autocomplete: enough of the
/// article to pick one — title, author, a content snippet — plus the
/// revision id the completion will pin into the `[[Title@id]]` link.
/// The display fields are [WikilinkPreviewData] — the same shape the
/// hover/long-press preview shows, built by the same `fromRevision`.
class WikilinkSuggestion {
  const WikilinkSuggestion({
    required this.data,
    required this.revisionId,
  });

  factory WikilinkSuggestion.fromRevision(WikiRevision rev) =>
      WikilinkSuggestion(
        data: WikilinkPreviewData.fromRevision(rev),
        revisionId: rev.id,
      );

  final WikilinkPreviewData data;
  final String revisionId;

  String get title => data.title;
  String get authorPubkey => data.authorPubkey;
  String get snippet => data.snippet;

  /// What tapping the row inserts into the editor's text: the
  /// collision-proof `[[Title@id]]` form (the id of this article's
  /// newest locally-held revision, which wiki.get resolves back to the
  /// article for any holder).
  String get completion => '[[$title@$revisionId]]';
}

/// One row of the autocomplete overlay.
class WikilinkSuggestionTile extends StatelessWidget {
  const WikilinkSuggestionTile({
    super.key,
    required this.suggestion,
    required this.onTap,
  });

  final WikilinkSuggestion suggestion;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space3,
          vertical: HyfaeTokens.space2,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    suggestion.title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: HyfaeText.label,
                  ),
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Text(
                  shortPubkey(suggestion.authorPubkey),
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textTertiary,
                  ),
                ),
              ],
            ),
            if (suggestion.snippet.isNotEmpty)
              Text(
                suggestion.snippet,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textTertiary,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// The overlay itself: a Material card pinned above the editor's bottom
/// padding, listing suggestions. Pure presentation — querying and span
/// math live in the editor screen's state.
class WikilinkAutocompleteOverlay extends ConsumerWidget {
  const WikilinkAutocompleteOverlay({
    super.key,
    required this.suggestions,
    required this.onSelected,
    required this.onDismissed,
  });

  final List<WikilinkSuggestion> suggestions;
  final ValueChanged<WikilinkSuggestion> onSelected;
  final VoidCallback onDismissed;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 4, vertical: 4),
      color: HyfaeTokens.surfaceHigh,
      elevation: 4,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxHeight: 220),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space3,
                HyfaeTokens.space2,
                HyfaeTokens.space1,
                0,
              ),
              child: Row(
                children: <Widget>[
                  const Icon(
                    Icons.search,
                    size: 14,
                    color: HyfaeTokens.textTertiary,
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  Text(
                    l10n.wikiAutocompleteHeading,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textTertiary,
                    ),
                  ),
                  const Spacer(),
                  IconButton(
                    icon: const Icon(
                      Icons.close,
                      size: 16,
                      color: HyfaeTokens.textTertiary,
                    ),
                    onPressed: onDismissed,
                  ),
                ],
              ),
            ),
            Flexible(
              child: suggestions.isEmpty
                  ? Padding(
                      padding: const EdgeInsets.all(HyfaeTokens.space3),
                      child: Text(
                        l10n.wikiAutocompleteEmpty,
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.textTertiary,
                        ),
                      ),
                    )
                  : ListView.builder(
                      shrinkWrap: true,
                      itemCount: suggestions.length,
                      itemBuilder: (BuildContext context, int index) =>
                          WikilinkSuggestionTile(
                            suggestion: suggestions[index],
                            onTap: () => onSelected(suggestions[index]),
                          ),
                    ),
            ),
          ],
        ),
      ),
    );
  }
}
