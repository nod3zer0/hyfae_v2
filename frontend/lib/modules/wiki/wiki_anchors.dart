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
