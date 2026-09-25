import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:markdown/markdown.dart' as md;

import '../../../shared/theme/hyfae_tokens.dart';
import '../../../shared/utils/wikilink_parser.dart';
import '../wiki_anchors.dart';

/// The article reading surface (ui-rework ticket 04): the rendered revision
/// with disputed spans highlighted inline.
///
/// Highlights: anchored context notes (revision-rooted comments carrying a
/// quote anchor) whose quote re-anchors into the rendered revision become
/// `==...==` spans in the markdown source before parsing, and a custom
/// DelimiterSyntax turns them into a `disputed` element painted amber.
/// Stale notes — the anchor's quote no longer in the text — park in a
/// footer list with their quoted text shown, so drift is visible rather
/// than silently article-level (ticket 07's drift rule b).
class WikiHighlightedProse extends StatelessWidget {
  const WikiHighlightedProse({
    super.key,
    required this.content,
    required this.staleNotes,
    this.onWikilinkTap,
  });

  /// The revision's markdown, with anchored spans already merged in as
  /// `==...==` markers (see [mergeSpans] in wiki_anchors.dart).
  final String content;

  /// Notes whose anchor did not re-anchor against this revision — parked
  /// visibly below the prose.
  final List<AnchoredNote> staleNotes;

  final void Function(String dTag)? onWikilinkTap;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        MarkdownBody(
          data: content,
          inlineSyntaxes: <md.InlineSyntax>[DisputedSpanSyntax()],
          builders: <String, MarkdownElementBuilder>{
            'disputed': DisputedSpanBuilder(),
          },
          styleSheet: MarkdownStyleSheet(
            p: HyfaeText.body,
            h1: HyfaeText.display,
            h2: HyfaeText.heading.copyWith(fontSize: 18),
            h3: HyfaeText.heading.copyWith(fontSize: 16),
            a: const TextStyle(
              color: HyfaeTokens.accent,
              decoration: TextDecoration.underline,
            ),
          ),
          onTapLink: (String text, String? href, String title) {
            final String? linkedDTag = wikiLinkArticleId(href);
            if (linkedDTag == null || linkedDTag.isEmpty) return;
            onWikilinkTap?.call(linkedDTag);
          },
        ),
        if (staleNotes.isNotEmpty) ...<Widget>[
          SizedBox(height: HyfaeTokens.space4),
          StaleNotesCard(notes: staleNotes),
        ],
      ],
    );
  }
}

/// `==highlight==` → a `disputed` inline element.
class DisputedSpanSyntax extends md.DelimiterSyntax {
  DisputedSpanSyntax()
      : super(
          '==',
          requiresDelimiterRun: true,
          allowIntraWord: true,
          startCharacter: 0x3D, // '='
          tags: <md.DelimiterTag>[md.DelimiterTag('disputed', 2)],
        );
}

/// Renders the `disputed` element: the highlight is paint, not structure —
/// an amber wash and a wavy underline over the span's own text. Tap
/// behavior (opening the anchored note) arrives with the attach sheet in
/// ticket 09.
class DisputedSpanBuilder extends MarkdownElementBuilder {
  @override
  bool isBlockElement() => false;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    md.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    final String? text = _textOf(element);
    if (text == null) return null;
    return Text(
      text,
      style: (preferredStyle ?? HyfaeText.body).copyWith(
        decoration: TextDecoration.underline,
        decorationColor: HyfaeTokens.amber,
        decorationStyle: TextDecorationStyle.wavy,
        backgroundColor: HyfaeTokens.amberDim,
      ),
    );
  }

  String? _textOf(md.Node node) {
    if (node is md.Text) return node.text;
    if (node is! md.Element) return null;
    final List<md.Node>? children = node.children;
    if (children == null) return null;
    final StringBuffer buf = StringBuffer();
    for (final md.Node c in children) {
      final String? t = _textOf(c);
      if (t != null) buf.write(t);
    }
    return buf.isEmpty ? null : buf.toString();
  }
}

/// Stale notes park here: visible, quoted, clearly marked as no longer
/// anchored — the honest alternative to silently promoting them to
/// article-level notes.
class StaleNotesCard extends StatelessWidget {
  const StaleNotesCard({super.key, required this.notes});

  final List<AnchoredNote> notes;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              const Icon(Icons.link_off, size: 14, color: HyfaeTokens.textTertiary),
              SizedBox(width: HyfaeTokens.space2),
              Text(
                'unanchored notes (${notes.length})',
                style: HyfaeText.caption.copyWith(color: HyfaeTokens.textTertiary),
              ),
            ],
          ),
          SizedBox(height: HyfaeTokens.space2),
          for (final AnchoredNote n in notes)
            Padding(
              padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    '“${n.anchor.quote}”',
                    style: HyfaeText.bodySmall.copyWith(
                      color: HyfaeTokens.textTertiary,
                      fontStyle: FontStyle.italic,
                    ),
                  ),
                  Text(
                    '${n.authorNickname}: ${n.content}',
                    style: HyfaeText.bodySmall,
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
