import '../../modules/wiki/wiki_providers.dart' show normalizeWikiSlug;

// [[Title@id]]: an optional '@'-separated revision id after the label.
// The id is a hex nostr event id naming one revision of the target
// article — the collision-proof link form the editor's autocomplete
// inserts. A bare [[Title]] keeps the slug form (ambiguous by design:
// the multiverse may hold many authors' articles under one title).
final RegExp _wikilinkPattern = RegExp(r'\[\[([^\[\]]+)\]\]');

/// Splits the inside of a `[[...]]` into label and optional revision id.
/// `[Bitcoin@abcdef…]` → `('Bitcoin', 'abcdef…')`; `[Bitcoin]` →
/// `('Bitcoin', null)`. A label containing '@' without a hex-tail (an email
/// address in a title, say) is treated as bare: only `@<hex id>` parses as
/// the id form.
({String label, String? targetId}) parseWikilinkBody(String body) {
  final int at = body.indexOf('@');
  if (at < 0) return (label: body, targetId: null);
  final String candidate = body.substring(at + 1).trim();
  final bool isHexId =
      RegExp(r'^[0-9a-fA-F]+$').hasMatch(candidate) && candidate.length >= 16;
  if (!isHexId) return (label: body, targetId: null);
  return (label: body.substring(0, at).trim(), targetId: candidate);
}

/// Rewrites Obsidian-style `[[Article Title]]` references in [markdown] into
/// standard markdown links that `flutter_markdown_plus` already knows how to
/// render and report taps for via `onTapLink` — this avoids writing a custom
/// inline-span renderer just to make `[[...]]` tappable. The synthetic
/// `wiki://` scheme lets callers distinguish a wikilink tap from an ordinary
/// external link tap in the same `onTapLink` callback.
///
/// Two link forms:
/// - `[[Title]]` → `[Title](wiki://<slug>)` — the article's d-tag; the
///   tap goes to the by-d-tag search screen (the multiverse's
///   disambiguation flow).
/// - `[[Title@<hex revision id>]]` → `[Title](wiki://id/<id>)` — names
///   one revision of one article (globally unique, collision-proof);
///   the tap resolves the id locally and opens that article.
String preprocessWikilinks(String markdown) {
  return markdown.replaceAllMapped(_wikilinkPattern, (Match m) {
    final ({String label, String? targetId}) parts = parseWikilinkBody(m.group(1)!);
    if (parts.targetId != null) {
      return '[${parts.label}](wiki://id/${parts.targetId})';
    }
    final String dTag = normalizeWikiSlug(parts.label);
    return '[${parts.label}](wiki://$dTag)';
  });
}

/// The article id encoded in a `wiki://...` href produced by
/// [preprocessWikilinks] (slug form), or null if [href] doesn't use that
/// scheme or uses the id form ([wikiLinkTargetId] covers that one).
String? wikiLinkArticleId(String? href) {
  if (href == null || !href.startsWith('wiki://')) return null;
  final String rest = href.substring('wiki://'.length);
  if (rest.startsWith('id/')) return null;
  return rest;
}

/// The revision id encoded in a `wiki://id/...` href produced by
/// [preprocessWikilinks], or null if [href] isn't that form.
String? wikiLinkTargetId(String? href) {
  if (href == null || !href.startsWith('wiki://id/')) return null;
  final String id = href.substring('wiki://id/'.length);
  return id.isEmpty ? null : id;
}

class WikilinkTarget {
  const WikilinkTarget({required this.dTag, required this.label, this.targetId});

  final String dTag;
  final String label;

  /// The `[[Label@id]]` form's revision id, when the link carries one —
  /// an outbound link that resolves to one article, not a d-tag search.
  final String? targetId;
}

/// The distinct articles [markdown] links to via `[[...]]`, in first-seen
/// order — the "outbound" half of an article's local link neighborhood (see
/// wiki_graph_screen.dart), the other half being [WikiBacklinksPanel]'s
/// inbound view. Keeps the original link text as [WikilinkTarget.label] so
/// the graph can show a readable title without an extra fetch just to
/// resolve one.
List<WikilinkTarget> extractWikilinks(String markdown) {
  final List<WikilinkTarget> seen = <WikilinkTarget>[];
  final Set<String> seenDTags = <String>{};
  for (final Match m in _wikilinkPattern.allMatches(markdown)) {
    final ({String label, String? targetId}) parts = parseWikilinkBody(m.group(1)!);
    final String dTag = normalizeWikiSlug(parts.label);
    if (dTag.isNotEmpty && seenDTags.add(dTag)) {
      seen.add(WikilinkTarget(dTag: dTag, label: parts.label, targetId: parts.targetId));
    }
  }
  return seen;
}
