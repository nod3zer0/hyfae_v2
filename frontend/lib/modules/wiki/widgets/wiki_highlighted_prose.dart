import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:markdown/markdown.dart' as md;

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/hyfae_tokens.dart';
import '../../../shared/utils/wiki_link_opener.dart';
import '../wiki_anchors.dart';
import 'wiki_link_preview.dart';

/// The article reading surface (ui-rework tickets 04 + 09): the rendered
/// revision with disputed spans highlighted inline and tappable.
///
/// Highlights: anchored context notes (revision-rooted comments carrying a
/// quote anchor) whose quote re-anchors into the rendered revision become
/// `==...==` spans in the markdown source before parsing, and a custom
/// DelimiterSyntax turns them into a `disputed` element painted amber.
/// Stale notes — the anchor's quote no longer in the text — park in a
/// footer list with their quoted text shown, so drift is visible rather
/// than silently article-level (ticket 07's drift rule b).
///
/// Tapping a highlighted span opens its note (ticket 09): the span's
/// exact text is the anchor quote the sheet wrote, so the note is found
/// by exact quote match among the re-anchored notes. Multiple notes on
/// one span all match; the callback receives them all.
///
/// Wikilink previews (ticket 04): hovering (desktop) or long-pressing
/// (touch) a wiki:// link resolves the target article locally — via
/// [resolveWikilinkPreview], supplied by the article screen — and shows
/// [WikilinkPreviewCard] near the pointer. No navigation, no network
/// fetch. The custom 'a' element builder flattens link text to plain
/// text (nested emphasis inside a link label is rare; the preview and
/// tap behaviors are the point here).
class WikiHighlightedProse extends StatefulWidget {
  const WikiHighlightedProse({
    super.key,
    required this.content,
    required this.staleNotes,
    required this.anchoredNotes,
    this.onWikilinkTap,
    this.onExternalLinkTap,
    this.onSpanTap,
    this.resolveWikilinkPreview,
  });

  /// The revision's markdown, with anchored spans already merged in as
  /// `==...==` markers (see [mergeSpans] in wiki_anchors.dart).
  final String content;

  /// Notes whose anchor did not re-anchor against this revision — parked
  /// visibly below the prose.
  final List<AnchoredNote> staleNotes;

  /// All re-anchored notes, consulted when a highlighted span is tapped
  /// to find the note(s) whose quote is that span's exact text.
  final List<AnchoredNote> anchoredNotes;

  final void Function(String href)? onWikilinkTap;

  /// An external (non-wiki) link was tapped — normally
  /// [openExternalLink], called with the raw href. Only http(s) hrefs
  /// reach the browser (isLaunchableExternalHref's gate).
  final void Function(String href)? onExternalLinkTap;

  /// A highlighted span was tapped: the note(s) whose quote is the
  /// span's exact text.
  final void Function(List<AnchoredNote> notes)? onSpanTap;

  /// Resolves a wiki:// href to a local preview of its target article
  /// (title + snippet), for the hover/long-press preview. Null disables
  /// the preview affordance.
  final Future<WikilinkPreviewData?> Function(String href)?
  resolveWikilinkPreview;

  @override
  State<WikiHighlightedProse> createState() => _WikiHighlightedProseState();
}

/// The preview card and where it sits — the payload of the prose
/// widget's [_preview] notifier.
class _PreviewPlacement {
  const _PreviewPlacement(this.data, this.position);

  final WikilinkPreviewData data;
  final Offset position;
}

class _WikiHighlightedProseState extends State<WikiHighlightedProse> {
  final GlobalKey _stackKey = GlobalKey();

  /// Where the preview card sits, in the Stack's coordinate space. A
  /// ValueNotifier, not setState: rebuilding the prose (MarkdownBody)
  /// would recreate every link's MouseRegion, and the mouse tracker
  /// fires onEnter for each new annotation under the cursor — a
  /// peek-rebuild-repeek loop. Only the card slot listens.
  final ValueNotifier<_PreviewPlacement?> _preview =
      ValueNotifier<_PreviewPlacement?>(null);

  /// Bumped on every hide/peek so a resolver that lands after the user
  /// moved on (hovered out, long-press cancelled) can't pop a stale card.
  int _peekGeneration = 0;

  @override
  void dispose() {
    _preview.dispose();
    super.dispose();
  }

  void _hidePreview() {
    _peekGeneration++;
    _preview.value = null;
  }

  /// The card's top-left in the Stack's coordinate space: below-right
  /// of the pointer, clamped so a link at the right or bottom edge
  /// doesn't push the card out of the prose.
  Offset _cardPosition(Offset global) {
    final RenderBox? box =
        _stackKey.currentContext?.findRenderObject() as RenderBox?;
    if (box == null || !box.attached) return global;
    final Size cardMax = const Size(340, 200);
    final Offset local = box.globalToLocal(global) + const Offset(12, 16);
    final double left = local.dx
        .clamp(0.0, (box.size.width - cardMax.width).clamp(0.0, box.size.width))
        .toDouble();
    final double top = local.dy
        .clamp(
          0.0,
          (box.size.height - cardMax.height).clamp(0.0, box.size.height),
        )
        .toDouble();
    return Offset(left, top);
  }

  void _handleLinkTap(String? href) {
    _hidePreview();
    if (href == null || href.isEmpty) return;
    if (href.startsWith('wiki://')) {
      widget.onWikilinkTap?.call(href);
      return;
    }
    if (isLaunchableExternalHref(href)) {
      widget.onExternalLinkTap?.call(href);
    }
    // Anything else (mailto:, javascript:, unknown schemes)
    // stays inert — no gesture on a href we can't vouch for.
  }

  /// Peek at a wiki:// link's target: resolve locally (no navigation, no
  /// network fetch) and show the card near the pointer. Shared by mouse
  /// hover and touch long-press.
  Future<void> _peek(Offset globalPosition, String href) async {
    final Future<WikilinkPreviewData?> Function(String href)? resolver =
        widget.resolveWikilinkPreview;
    if (resolver == null) return;
    final int generation = ++_peekGeneration;
    final WikilinkPreviewData? data = await resolver(href);
    if (data == null) return;
    // A hide or a newer peek happened while the resolver ran — drop
    // this result rather than popping a card the user moved on from.
    if (generation != _peekGeneration) return;
    _preview.value = _PreviewPlacement(data, _cardPosition(globalPosition));
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Stack(
          key: _stackKey,
          children: <Widget>[
            MarkdownBody(
              data: widget.content,
              inlineSyntaxes: <md.InlineSyntax>[DisputedSpanSyntax()],
              builders: <String, MarkdownElementBuilder>{
                'disputed': DisputedSpanBuilder(
                  onSpanTap: widget.onSpanTap == null
                      ? null
                      : (String text) => widget.onSpanTap!(
                          widget.anchoredNotes
                              .where((AnchoredNote n) => n.anchor.quote == text)
                              .toList(growable: false),
                        ),
                ),
                'a': _PreviewableLinkBuilder(
                  onTapLink: _handleLinkTap,
                  canPreview: widget.resolveWikilinkPreview != null,
                  onPeek: (Offset globalPosition, String href) =>
                      unawaited(_peek(globalPosition, href)),
                  onHoverOut: _hidePreview,
                ),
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
              onTapLink: (String text, String? href, String title) =>
                  _handleLinkTap(href),
            ),
            ValueListenableBuilder<_PreviewPlacement?>(
              valueListenable: _preview,
              builder: (BuildContext context, _PreviewPlacement? p, Widget? _) {
                if (p == null) return const SizedBox.shrink();
                // IgnorePointer: the card is pure display. It must
                // not sit in the hit-test path over the label — the
                // mouse would leave the label's region for the card,
                // fire onExit, hide the card, re-enter the label,
                // peek again: an oscillation loop. Through the card
                // the mouse keeps hovering the label beneath.
                return Positioned(
                  left: p.position.dx,
                  top: p.position.dy,
                  child: TapRegion(
                    // Any tap outside the card dismisses it ("tap
                    // elsewhere"), anywhere in the app — the card
                    // itself is display-only (IgnorePointer), so it
                    // never steals hover from the label beneath.
                    onTapOutside: (PointerDownEvent _) => _hidePreview(),
                    child: IgnorePointer(
                      child: WikilinkPreviewCard(data: p.data),
                    ),
                  ),
                );
              },
            ),
          ],
        ),
        if (widget.staleNotes.isNotEmpty) ...<Widget>[
          SizedBox(height: HyfaeTokens.space4),
          StaleNotesCard(notes: widget.staleNotes),
        ],
      ],
    );
  }
}

/// The custom 'a' element builder: renders each link as a
/// [WikilinkLabel] — a plain widget, not a TextSpan, because the
/// package's inline merging rebuilds every Text/RichText child's span
/// (keeping only text, recognizer and style), which strips
/// TextSpan.onEnter; non-Text widgets pass through untouched (the same
/// path images take).
///
/// Registering a builder for 'a' takes over from the package's own link
/// handling (its createLink/recognizer path is skipped for elements
/// with a custom builder), so the tap behavior is re-created here —
/// flattened to plain text, since the builder API hands back the whole
/// element and nested emphasis inside a link label is rare. The
/// trade-off: the label becomes its own inline run in the paragraph's
/// Wrap, so a long label wraps within itself rather than flowing with
/// the surrounding sentence.
class _PreviewableLinkBuilder extends MarkdownElementBuilder {
  _PreviewableLinkBuilder({
    required this.onTapLink,
    required this.canPreview,
    required this.onPeek,
    required this.onHoverOut,
  });

  final void Function(String? href) onTapLink;

  /// Whether previewing is enabled at all (a resolver was supplied).
  final bool canPreview;

  final void Function(Offset globalPosition, String href) onPeek;
  final VoidCallback onHoverOut;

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
    final String? href = element.attributes['href'];
    final bool previewable =
        canPreview && href != null && href.startsWith('wiki://');

    return WikilinkLabel(
      text: text,
      style: _linkStyle(preferredStyle),
      onTap: () => onTapLink(href),
      onPeek: previewable
          ? (Offset globalPosition) => onPeek(globalPosition, href)
          : null,
      onHoverOut: previewable ? onHoverOut : null,
    );
  }

  TextStyle _linkStyle(TextStyle? preferredStyle) =>
      (preferredStyle ?? HyfaeText.body).copyWith(
        color: HyfaeTokens.accent,
        decoration: TextDecoration.underline,
      );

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
/// an amber wash and a wavy underline over the span's own text, tappable
/// to open the anchored note(s) (ticket 09). The span's own text is the
/// anchor quote; [onSpanTap] receives it and resolves the notes.
class DisputedSpanBuilder extends MarkdownElementBuilder {
  DisputedSpanBuilder({this.onSpanTap});

  /// Called with the tapped span's exact text (the anchor quote).
  final void Function(String text)? onSpanTap;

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
    final void Function(String)? tap = onSpanTap;
    if (tap == null) {
      return Text(text, style: _spanStyle(preferredStyle));
    }
    final TapGestureRecognizer recognizer = TapGestureRecognizer()
      ..onTap = () => tap(text);
    return Text.rich(
      TextSpan(
        text: text,
        recognizer: recognizer,
        style: _spanStyle(preferredStyle),
      ),
    );
  }

  TextStyle _spanStyle(TextStyle? preferredStyle) =>
      (preferredStyle ?? HyfaeText.body).copyWith(
        decoration: TextDecoration.underline,
        decorationColor: HyfaeTokens.amber,
        decorationStyle: TextDecorationStyle.wavy,
        backgroundColor: HyfaeTokens.amberDim,
      );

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
    final AppLocalizations l10n = AppLocalizations.of(context);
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
              const Icon(
                Icons.link_off,
                size: 14,
                color: HyfaeTokens.textTertiary,
              ),
              SizedBox(width: HyfaeTokens.space2),
              Text(
                l10n.wikiUnanchoredNotes(notes.length),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textTertiary,
                ),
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
