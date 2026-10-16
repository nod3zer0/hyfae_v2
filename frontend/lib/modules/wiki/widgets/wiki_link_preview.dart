import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import '../../../shared/theme/hyfae_tokens.dart';
import '../../../shared/utils/npub.dart';
import '../wiki_providers.dart';

/// The first ~120 characters of the first non-heading, non-blank line —
/// enough to tell two same-titled articles apart, without leaking a wall
/// of markdown into a one-line row. Shared by the `[[` autocomplete
/// suggestions and the hover/long-press link preview.
String wikilinkContentSnippet(String content) {
  for (final String line in content.split('\n')) {
    final String t = line.trim();
    if (t.isEmpty || t.startsWith('#')) continue;
    return t.length > 120 ? '${t.substring(0, 120)}…' : t;
  }
  return '';
}

/// A locally-resolved peek at a wikilink's target article: title, author,
/// a content snippet. Enough to recognize the article — and enough to
/// tell two same-titled articles apart — without navigating to it.
class WikilinkPreviewData {
  const WikilinkPreviewData({
    required this.title,
    required this.authorPubkey,
    required this.dTag,
    required this.snippet,
  });

  factory WikilinkPreviewData.fromRevision(WikiRevision rev) =>
      WikilinkPreviewData(
        title: rev.title.isEmpty ? rev.dTag : rev.title,
        authorPubkey: rev.authorPubkey,
        dTag: rev.dTag,
        snippet: wikilinkContentSnippet(rev.content),
      );

  final String title;
  final String authorPubkey;
  final String dTag;
  final String snippet;
}

/// The hover/long-press preview card: a small elevated surface near the
/// pointer showing the target article's title and opening snippet. Pure
/// display — no navigation, nothing fetched beyond the local resolution
/// the caller already did.
class WikilinkPreviewCard extends StatelessWidget {
  const WikilinkPreviewCard({super.key, required this.data});

  final WikilinkPreviewData data;

  @override
  Widget build(BuildContext context) {
    return Container(
      constraints: const BoxConstraints(maxWidth: 340),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline),
        boxShadow: <BoxShadow>[
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.4),
            blurRadius: 12,
            offset: const Offset(0, 4),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              const Icon(
                Icons.menu_book_outlined,
                size: 16,
                color: HyfaeTokens.accent,
              ),
              const SizedBox(width: HyfaeTokens.space2),
              Flexible(
                child: Text(
                  data.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: HyfaeText.label,
                ),
              ),
            ],
          ),
          if (data.snippet.isNotEmpty) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              data.snippet,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textTertiary,
              ),
            ),
          ],
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            shortPubkey(data.authorPubkey),
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textTertiary),
          ),
        ],
      ),
    );
  }
}

/// A rendered wikilink label: styled text that navigates on tap, and —
/// when [onPeek] is supplied — peeks the target article on mouse hover
/// or touch long-press instead of navigating.
///
/// Deliberately not a TextSpan with a recognizer: flutter_markdown_plus
/// rebuilds every Text/RichText child's span during its inline merge
/// (keeping only text, recognizer and style), which would strip
/// TextSpan.onEnter; and a recognizer-based long-press loses the arena
/// to the surrounding SelectionArea before it can fire. A plain widget
/// passes through the merge untouched (the same path images take), and
/// a raw [Listener] reads pointer up-events directly, past both
/// problems. The trade-off: the label is its own inline run in the
/// paragraph's Wrap, so a link label that outgrows one line wraps
/// within itself rather than with the surrounding sentence.
class WikilinkLabel extends StatefulWidget {
  const WikilinkLabel({
    super.key,
    required this.text,
    required this.style,
    required this.onTap,
    this.onPeek,
    this.onHoverOut,
  });

  final String text;
  final TextStyle style;

  /// Any release that isn't a preview long-press: navigate.
  final VoidCallback onTap;

  /// Show the preview card at the pointer's position (mouse hover or
  /// touch long-press). Null disables the preview affordance.
  final void Function(Offset globalPosition)? onPeek;

  /// The mouse left the label — dismiss the preview.
  final VoidCallback? onHoverOut;

  @override
  State<WikilinkLabel> createState() => _WikilinkLabelState();
}

class _WikilinkLabelState extends State<WikilinkLabel> {
  Timer? _holdTimer;
  bool _peekFired = false;
  Offset _downPosition = Offset.zero;

  @override
  void dispose() {
    _holdTimer?.cancel();
    super.dispose();
  }

  void _cancelHold() {
    _holdTimer?.cancel();
    _holdTimer = null;
  }

  void _handleDown(PointerDownEvent event) {
    _cancelHold();
    _peekFired = false;
    _downPosition = event.position;
    final void Function(Offset globalPosition)? peek = widget.onPeek;
    // Touch only: on a mouse, press-and-hold is still a click (hover
    // covers desktop previewing). Holding past kLongPressTimeout fires
    // the peek; the timer is fake-clock driven, so it works in tests
    // exactly like a real gesture recognizer's deadline.
    if (peek == null || event.kind != PointerDeviceKind.touch) return;
    _holdTimer = Timer(kLongPressTimeout, () {
      _peekFired = true;
      peek(_downPosition);
    });
  }

  void _handleMove(PointerMoveEvent event) {
    // Dragging away (scrolling) is not a long-press.
    if ((event.position - _downPosition).distance > kTouchSlop) {
      _cancelHold();
    }
  }

  void _handleUp(PointerUpEvent event) {
    _cancelHold();
    // The release that ends a peek long-press must not navigate; only
    // a release before the timer fired is a tap.
    if (_peekFired) {
      _peekFired = false;
      return;
    }
    widget.onTap();
  }

  @override
  Widget build(BuildContext context) {
    final void Function(Offset globalPosition)? peek = widget.onPeek;
    return MouseRegion(
      onEnter: peek == null ? null : (PointerEnterEvent e) => peek(e.position),
      onExit: widget.onHoverOut == null
          ? null
          : (PointerExitEvent _) => widget.onHoverOut!(),
      child: Listener(
        onPointerDown: _handleDown,
        onPointerMove: _handleMove,
        onPointerUp: _handleUp,
        onPointerCancel: (PointerCancelEvent _) => _cancelHold(),
        child: Text(widget.text, style: widget.style),
      ),
    );
  }
}
