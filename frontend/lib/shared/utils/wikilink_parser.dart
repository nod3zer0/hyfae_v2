import 'package:flutter/rendering.dart' show TextRange;

/// The wiki slug rule, inlined now that the wiki module is retired:
/// trim, lowercase, non-letter/digit runs collapse to one dash.
String normalizeWikiSlug(String input) {
  final String lowered = input.trim().toLowerCase();
  final String collapsed = lowered.replaceAll(
    RegExp(r'[^\p{L}\p{N}]+', unicode: true),
    '-',
  );
  return collapsed.replaceAll(RegExp(r'^-+|-+$'), '');
}



// [[Title@id]]: an optional '@'-separated revision id after the label.
// The id is a hex nostr event id naming one revision of the target
// article — the collision-proof link form the editor's autocomplete
// inserts. A bare [[Title]] keeps the slug form (ambiguous by design:
// the multiverse may hold many authors' articles under one title).
final RegExp _wikilinkPattern = RegExp(r'\[\[([^\[\]]+)\]\]');
final RegExp _eventIdPattern = RegExp(r'^[0-9a-fA-F]{64}$');

/// Splits the inside of a `[[...]]` into label and optional revision id.
/// `[Bitcoin@abcdef…]` → `('Bitcoin', 'abcdef…')`; `[Bitcoin]` →
/// `('Bitcoin', null)`. A label containing '@' without a hex-tail (an email
/// address in a title, say) is treated as bare: only `@<hex id>` parses as
/// the id form.
({String label, String? targetId}) parseWikilinkBody(String body) {
  final int at = body.indexOf('@');
  if (at < 0) return (label: body, targetId: null);
  final String candidate = body.substring(at + 1).trim();
  if (!_eventIdPattern.hasMatch(candidate)) {
    return (label: body, targetId: null);
  }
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
    final ({String label, String? targetId}) parts = parseWikilinkBody(
      m.group(1)!,
    );
    final String dTag = normalizeWikiSlug(parts.label);
    if (parts.targetId != null) {
      return '[${parts.label}](wiki://id/${parts.targetId}?dTag=${Uri.encodeQueryComponent(dTag)})';
    }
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
  final int queryAt = href.indexOf('?');
  final String id = href.substring(
    'wiki://id/'.length,
    queryAt < 0 ? href.length : queryAt,
  );
  return _eventIdPattern.hasMatch(id) ? id : null;
}

/// The labeled article's d-tag, retained so an unheld revision id can use
/// the same disambiguating title search as a bare link.
String? wikiLinkFallbackDTag(String? href) {
  if (href == null || wikiLinkTargetId(href) == null) return null;
  final String? dTag = Uri.tryParse(href)?.queryParameters['dTag'];
  return dTag == null || dTag.isEmpty ? null : dTag;
}

/// The state of the `[[...]]` span a caret sits inside, for the editor's
/// autocomplete: [span] is the whole `[[...]]` (brackets included) and
/// [query] is the typed text between the brackets (label only — an `@id`
/// tail already present counts as committed text, not query).
class ActiveWikilinkSpan {
  const ActiveWikilinkSpan({required this.span, required this.query});

  final TextRange span;
  final String query;
}

/// The `[[...]]` span containing the caret, or null when the caret isn't
/// inside one. "Inside" means strictly between the opening `[[` and the
/// closing `]]` (or end-of-text for an unterminated span — typing `[[Bit`
/// at the end of the draft is the autocomplete's prime case). The query
/// is the label text typed so far, `@`-tail excluded.
ActiveWikilinkSpan? activeWikilinkAt(String text, int caret) {
  if (text.isEmpty || caret < 0 || caret > text.length) return null;
  final int open = text.lastIndexOf('[[', caret.clamp(0, text.length));
  if (open < 0) return null;
  // A ]] between the [[ and the caret closed the span already.
  final int closed = text.indexOf(']]', open);
  if (closed >= 0 && closed < caret) return null;
  final int innerStart = open + 2;
  final int innerEnd = closed < 0 ? text.length : closed;
  if (caret < innerStart) return null; // caret is on the [[ itself
  final String inner = text.substring(
    innerStart,
    innerEnd.clamp(innerStart, text.length),
  );
  // The query is the label; if an @id tail is being typed, it's part of
  // the committed text after the @.
  final int at = inner.indexOf('@');
  final String label = (at >= 0 ? inner.substring(0, at) : inner).trim();
  return ActiveWikilinkSpan(
    span: TextRange(start: open, end: closed < 0 ? text.length : closed + 2),
    query: label,
  );
}

class WikilinkTarget {
  const WikilinkTarget({
    required this.dTag,
    required this.label,
    this.targetId,
  });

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
    final ({String label, String? targetId}) parts = parseWikilinkBody(
      m.group(1)!,
    );
    final String dTag = normalizeWikiSlug(parts.label);
    if (dTag.isNotEmpty && seenDTags.add(dTag)) {
      seen.add(
        WikilinkTarget(
          dTag: dTag,
          label: parts.label,
          targetId: parts.targetId,
        ),
      );
    }
  }
  return seen;
}
