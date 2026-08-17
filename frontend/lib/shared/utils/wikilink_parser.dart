import '../../modules/wiki/wiki_providers.dart' show normalizeWikiSlug;

final RegExp _wikilinkPattern = RegExp(r'\[\[([^\[\]]+)\]\]');

/// Rewrites Obsidian-style `[[Article Title]]` references in [markdown] into standard
/// markdown links (`[Article Title](wiki://article-title)`) that `flutter_markdown_plus`
/// already knows how to render and report taps for via `onTapLink` - this avoids writing
/// a custom inline-span renderer just to make `[[...]]` tappable. The synthetic
/// `wiki://` scheme lets callers distinguish a wikilink tap from an ordinary external
/// link tap in the same `onTapLink` callback.
String preprocessWikilinks(String markdown) {
  return markdown.replaceAllMapped(_wikilinkPattern, (Match m) {
    final String label = m.group(1)!;
    final String dTag = normalizeWikiSlug(label);
    return '[$label](wiki://$dTag)';
  });
}

/// The article id encoded in a `wiki://...` href produced by [preprocessWikilinks], or
/// null if [href] doesn't use that scheme.
String? wikiLinkArticleId(String? href) {
  if (href == null || !href.startsWith('wiki://')) return null;
  return href.substring('wiki://'.length);
}

class WikilinkTarget {
  const WikilinkTarget({required this.dTag, required this.label});
  final String dTag;
  final String label;
}

/// The distinct articles [markdown] links to via `[[...]]`, in first-seen order - the
/// "outbound" half of an article's local link neighborhood (see wiki_graph_screen.dart),
/// the other half being [WikiBacklinksPanel]'s inbound view. Keeps the original link
/// text as [WikilinkTarget.label] so the graph can show a readable title without an
/// extra fetch just to resolve one.
List<WikilinkTarget> extractWikilinks(String markdown) {
  final List<WikilinkTarget> seen = <WikilinkTarget>[];
  final Set<String> seenDTags = <String>{};
  for (final Match m in _wikilinkPattern.allMatches(markdown)) {
    final String label = m.group(1)!;
    final String dTag = normalizeWikiSlug(label);
    if (dTag.isNotEmpty && seenDTags.add(dTag)) {
      seen.add(WikilinkTarget(dTag: dTag, label: label));
    }
  }
  return seen;
}
