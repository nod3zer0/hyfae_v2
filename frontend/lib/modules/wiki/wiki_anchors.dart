import 'dart:math' as math;

import 'package:flutter/painting.dart';

/// The text-span anchor model (ui-rework tickets 07/04): a comment's
/// quote/prefix/suffix triple, W3C Web Annotation style. The wire shape
/// is `network.Anchor` on the comment note (json: quote/prefix/suffix).
class WikiAnchor {
  const WikiAnchor({
    required this.quote,
    this.prefix = '',
    this.suffix = '',
  });

  factory WikiAnchor.fromWire(Map<String, Object?> m) => WikiAnchor(
        quote: m['quote']?.toString() ?? '',
        prefix: m['prefix']?.toString() ?? '',
        suffix: m['suffix']?.toString() ?? '',
      );

  final String quote;
  final String prefix;
  final String suffix;

  bool get isEmpty => quote.isEmpty;
}

/// Builds the anchor triple for a freshly selected span (ticket 07's
/// model, ticket 09's selection flow): the quote verbatim plus the
/// surrounding context window the re-anchor ladder disambiguates with.
///
/// The window is taken from [content] in markdown-source space — the
/// same space [reAnchorNotes] searches, so an anchor built here
/// round-trips across revisions without a space conversion. ~32 chars
/// of prefix and suffix match the backend's documented 32-64 window.
WikiAnchor buildAnchor(String content, int start, int end) {
  final String quote = content.substring(start, end);
  const int window = 32;
  final int prefixStart = math.max(0, start - window);
  final int suffixEnd = math.min(content.length, end + window);
  return WikiAnchor(
    quote: quote,
    prefix: content.substring(prefixStart, start),
    suffix: content.substring(end, suffixEnd),
  );
}

/// Finds the plain text a reader selected in the rendered prose inside
/// [source], the revision's markdown — the inverse of what the renderer
/// does when it strips markup. A SelectionArea reports only the selected
/// string, not offsets, and the rendered text omits the markup runs the
/// parser consumes: the `==` highlight wrappers this pipeline injects,
/// `*`/`_` emphasis, backtick code spans. The exact match runs first;
/// the tolerant pass then allows the source to carry those marker runs
/// the selection does not see. Returns null when the selection crosses
/// markup this cannot skip (link syntax, whose parenthesised URL never
/// renders) — the honest failure: the caller anchors nothing rather
/// than a span that would immediately park stale.
TextRange? findSelectionRange(String selection, String source) {
  if (selection.isEmpty) return null;
  final int exact = source.indexOf(selection);
  if (exact >= 0) return TextRange(start: exact, end: exact + selection.length);
  for (int start = 0; start < source.length; start++) {
    final TextRange? r = _matchTolerant(selection, source, start);
    if (r != null) return r;
  }
  return null;
}

TextRange? _matchTolerant(String selection, String source, int start) {
  int s = start;
  int p = 0;
  while (p < selection.length) {
    if (s >= source.length) return null;
    if (source.codeUnitAt(s) == selection.codeUnitAt(p)) {
      s++;
      p++;
      continue;
    }
    // A marker run in the source the rendered text omits: the `==`
    // wrappers, `*`/`_` emphasis, or a backtick. Skip one run and keep
    // matching; if the selection's next character is not what follows
    // the run, this start was wrong and the caller tries the next one.
    final int c = source.codeUnitAt(s);
    if (c == 0x3D /* = */ || c == 0x2A /* * */ || c == 0x5F /* _ */ || c == 0x60 /* ` */) {
      while (s < source.length && source.codeUnitAt(s) == c) {
        s++;
      }
      continue;
    }
    return null;
  }
  return TextRange(start: start, end: s);
}

/// One anchored context note, re-anchored against the revision the reader
/// is currently viewing: [range] is the quote's span in [content], null
/// when no match survived (parked as stale — 07's drift rule b).
class AnchoredNote {
  const AnchoredNote({
    required this.authorPubkey,
    required this.authorNickname,
    required this.content,
    required this.createdAt,
    required this.anchor,
    this.range,
  });

  final String authorPubkey;
  final String authorNickname;
  final String content;
  final DateTime createdAt;
  final WikiAnchor anchor;

  /// The quote's span (start/end string indices, end exclusive) within
  /// the rendered revision's plain text — null when the anchor did not
  /// re-anchor (stale).
  final TextRange? range;

  bool get isStale => range == null;
}

/// Re-anchors [notes]' anchors against [content], the rendered revision's
/// text (markdown source — the anchor was made against a revision's raw
/// markdown, so it is searched in the same space).
///
/// Drift rules (ticket 07's answer): exact prefix+quote+suffix first, then
/// quote alone (best-scoring candidate), then stale. The stored
/// revisionId is provenance, not a lock — a note follows its quote across
/// routine edits and only parks when the quote itself is gone.
List<AnchoredNote> reAnchorNotes(
  List<AnchoredNote> notes,
  String content,
) {
  return notes.map((AnchoredNote n) {
    if (n.anchor.isEmpty) {
      return n; // anchorless comment: nothing to re-anchor
    }
    final TextRange? r = _findAnchor(n.anchor, content);
    if (r == null) {
      return n; // stale — no matching span survived
    }
    return AnchoredNote(
      authorPubkey: n.authorPubkey,
      authorNickname: n.authorNickname,
      content: n.content,
      createdAt: n.createdAt,
      anchor: n.anchor,
      range: r,
    );
  }).toList();
}

TextRange? _findAnchor(WikiAnchor a, String content) {
  // Ladder 1: the full context window disambiguates repeats of the quote.
  if (a.prefix.isNotEmpty || a.suffix.isNotEmpty) {
    final String window = '${a.prefix}${a.quote}${a.suffix}';
    final int i = content.indexOf(window);
    if (i >= 0) {
      return TextRange(start: i + a.prefix.length, end: i + a.prefix.length + a.quote.length);
    }
  }
  // Ladder 2: the quote alone, best-scoring = first occurrence. A quote
  // repeated N times is at least anchored to *a* span of the same text;
  // scoring by surrounding similarity adds complexity for the rare case.
  final int j = content.indexOf(a.quote);
  if (j >= 0) {
    return TextRange(start: j, end: j + a.quote.length);
  }
  return null;
}

/// Splits [content] into highlightable and non-highlightable runs for the
/// markdown pipeline: matched spans become `==...==` inline markers the
/// renderer styles, everything else passes through untouched.
///
/// Overlapping spans are merged (a span partially covered by another is
/// absorbed into the union — two notes disputing overlapping text are
/// telling the reader the same region is contested).
List<HighlightedSpan> mergeSpans(List<TextRange> spans, String content) {
  if (spans.isEmpty) return const <HighlightedSpan>[];
  final List<TextRange> sorted = List<TextRange>.from(spans)
    ..sort((TextRange a, TextRange b) => a.start.compareTo(b.start));
  final List<HighlightedSpan> out = <HighlightedSpan>[];
  int cursor = 0;
  for (final TextRange s in sorted) {
    final int start = math.max(0, math.min(s.start, content.length));
    final int end = math.max(start, math.min(s.end, content.length));
    if (start > cursor) {
      out.add(HighlightedSpan(content.substring(cursor, start), false));
    }
    if (end > cursor || start >= cursor) {
      out.add(HighlightedSpan(content.substring(start, math.max(end, cursor)), true));
    }
    cursor = math.max(cursor, end);
  }
  if (cursor < content.length) {
    out.add(HighlightedSpan(content.substring(cursor), false));
  }
  return out;
}

class HighlightedSpan {
  const HighlightedSpan(this.text, this.highlighted);

  final String text;
  final bool highlighted;
}
