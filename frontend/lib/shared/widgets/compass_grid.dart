import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

// ──────────────────────────────────────────────────────────────────────────────
// Custom 2D draggable grid
// ──────────────────────────────────────────────────────────────────────────────

class CompassGrid extends StatefulWidget {
  const CompassGrid({
    super.key,
    required this.x,
    required this.y,
    required this.onPositionChanged,
    this.onDragEnd,
    this.onFirstTouch,
    this.size = 240.0,
    this.axisLabels,
  });

  final double x;
  final double y;
  final void Function(double x, double y) onPositionChanged;
  final VoidCallback? onDragEnd;

  /// Fires once, on the user's first pan or tap of this grid instance.
  /// The quote sheet gates its implicit rating on this: an untouched
  /// compass sits at (0, 0), a real coordinate but not an opinion.
  final VoidCallback? onFirstTouch;
  final double size;

  /// The four axis labels drawn by the painter (top, bottom, left,
  /// right). Null falls back to the hardcoded English pair — callers
  /// should pass their locale's strings (the painter draws outside the
  /// widget tree, so it cannot look up l10n itself).
  final CompassAxisLabels? axisLabels;

  @override
  State<CompassGrid> createState() => _CompassGridState();
}

/// Localized axis labels for [CompassGrid]. Kept as a plain class (not
/// four loose parameters) so call sites stay readable.
class CompassAxisLabels {
  const CompassAxisLabels({
    required this.highQuality,
    required this.lowQuality,
    required this.disagree,
    required this.agree,
  });

  final String highQuality;
  final String lowQuality;
  final String disagree;
  final String agree;
}

class _CompassGridState extends State<CompassGrid> {
  static const double _markerRadius = 10.0;

  /// Whether the user has moved the marker since this grid mounted.
  /// `onPositionChanged` only fires from user input (pan or tap), so
  /// the first callback IS the first expression of intent — the quote
  /// sheet gates its implicit rating on exactly this (an untouched
  /// compass sits at (0, 0), a real coordinate, not an opinion).
  bool _touched = false;

  // Convert normalised [-1, 1] → pixel offset within the grid.
  Offset _normToPixel(double x, double y) {
    final double cx = widget.size / 2;
    final double cy = widget.size / 2;
    return Offset(cx + x * (cx - _markerRadius), cy - y * (cy - _markerRadius));
  }

  // Convert pixel offset → normalised [-1, 1].
  Offset _pixelToNorm(Offset offset) {
    final double cx = widget.size / 2;
    final double cy = widget.size / 2;
    final double nx = ((offset.dx - cx) / (cx - _markerRadius)).clamp(
      -1.0,
      1.0,
    );
    final double ny = (-(offset.dy - cy) / (cy - _markerRadius)).clamp(
      -1.0,
      1.0,
    );
    return Offset(nx, ny);
  }

  void _handleDrag(Offset localPosition) {
    final Offset clamped = Offset(
      localPosition.dx.clamp(0.0, widget.size),
      localPosition.dy.clamp(0.0, widget.size),
    );
    final Offset norm = _pixelToNorm(clamped);
    if (!_touched) {
      _touched = true;
      widget.onFirstTouch?.call();
    }
    widget.onPositionChanged(norm.dx, norm.dy);
  }

  @override
  Widget build(BuildContext context) {
    final Offset markerPx = _normToPixel(widget.x, widget.y);
    final Color tint = _quadrantTint(widget.x, widget.y);

    return Center(
      child: SizedBox(
        width: widget.size,
        height: widget.size,
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          dragStartBehavior: DragStartBehavior.down,
          onVerticalDragStart: (d) => _handleDrag(d.localPosition),
          onVerticalDragUpdate: (d) => _handleDrag(d.localPosition),
          onVerticalDragEnd: (_) => widget.onDragEnd?.call(),
          onHorizontalDragStart: (d) => _handleDrag(d.localPosition),
          onHorizontalDragUpdate: (d) => _handleDrag(d.localPosition),
          onHorizontalDragEnd: (_) => widget.onDragEnd?.call(),
          onTapDown: (d) => _handleDrag(d.localPosition),
          onTapUp: (_) => widget.onDragEnd?.call(),
          child: CustomPaint(
            painter: _GridPainter(
              markerX: markerPx.dx,
              markerY: markerPx.dy,
              tint: tint,
              labels: widget.axisLabels,
            ),
            size: Size(widget.size, widget.size),
          ),
        ),
      ),
    );
  }

  Color _quadrantTint(double x, double y) {
    if (y < -0.5) {
      return HyfaeColors.red.withValues(alpha: 0.05 + ((-y - 0.5) * 0.2));
    }
    if (y > 0.3) {
      return HyfaeColors.accent.withValues(alpha: 0.04 + (y * 0.08));
    }
    return Colors.transparent;
  }
}

class _GridPainter extends CustomPainter {
  const _GridPainter({
    required this.markerX,
    required this.markerY,
    required this.tint,
    this.labels,
  });

  // The hardcoded fallback when the caller passes no axisLabels — the
  // painter draws outside the widget tree and cannot look up l10n.
  static const String _labelHighQuality = 'High quality';
  static const String _labelLowQuality = 'Low quality';
  static const String _labelDisagree = 'Disagree';
  static const String _labelAgree = 'Agree';

  final double markerX;
  final double markerY;
  final Color tint;
  final CompassAxisLabels? labels;

  @override
  void paint(Canvas canvas, Size size) {
    final double cx = size.width / 2;
    final double cy = size.height / 2;

    if (tint != Colors.transparent) {
      canvas.drawRect(
        Rect.fromLTWH(0, 0, size.width, size.height),
        Paint()..color = tint,
      );
    }

    final Paint borderPaint = Paint()
      ..color = HyfaeColors.border
      ..style = PaintingStyle.stroke
      ..strokeWidth = 0.5;
    canvas.drawRect(
      Rect.fromLTWH(1, 1, size.width - 2, size.height - 2),
      borderPaint,
    );

    final Paint gridPaint = Paint()
      ..color = HyfaeColors.border
      ..strokeWidth = 0.5;
    for (int i = 1; i <= 2; i++) {
      final double x = size.width / 3 * i;
      final double y = size.height / 3 * i;
      canvas.drawLine(Offset(x, 0), Offset(x, size.height), gridPaint);
      canvas.drawLine(Offset(0, y), Offset(size.width, y), gridPaint);
    }

    final Paint axisPaint = Paint()
      ..color = HyfaeColors.textMuted
      ..strokeWidth = 1.0;

    // Universal compass axes: Y = quality (deliberately independent of X = agreement —
    // see CalculateOverallWoT in pkg/network — good/bad content and agree/disagree with
    // it are different judgments, this grid must not visually imply they're correlated).
    final CompassAxisLabels l =
        labels ??
        const CompassAxisLabels(
          highQuality: _labelHighQuality,
          lowQuality: _labelLowQuality,
          disagree: _labelDisagree,
          agree: _labelAgree,
        );

    // The labels are laid out BEFORE the axes are drawn because the axes
    // stop short of them now. They used to run underneath, and all four
    // labels sit centred ON their own axis, so every one of them was drawn
    // with a line through the middle of the word: "High quality" read as a
    // struck-out word, which is a bad accident on a control whose whole
    // subject is disagreeing (the screenshot pass saw it in rating_panel.png).
    final TextPainter high = _layout(l.highQuality, size);
    final TextPainter low = _layout(l.lowQuality, size);
    final TextPainter disagree = _layout(l.disagree, size);
    final TextPainter agree = _layout(l.agree, size);

    const double gap = 4.0;
    final double vTop = _edgeInset + high.height + gap;
    final double vBottom = size.height - _edgeInset - low.height - gap;
    if (vTop < vBottom) {
      canvas.drawLine(Offset(cx, vTop), Offset(cx, vBottom), axisPaint);
    }
    final double hLeft = _edgeInset + disagree.width + gap;
    final double hRight = size.width - _edgeInset - agree.width - gap;
    if (hLeft < hRight) {
      canvas.drawLine(Offset(hLeft, cy), Offset(hRight, cy), axisPaint);
    }

    // Painted after the axes, so if a long translation ever does meet a
    // line, the word wins and the line loses.
    high.paint(canvas, Offset(cx - high.width / 2, _edgeInset));
    low.paint(
      canvas,
      Offset(cx - low.width / 2, size.height - _edgeInset - low.height),
    );
    disagree.paint(canvas, Offset(_edgeInset, cy - disagree.height / 2));
    agree.paint(
      canvas,
      Offset(size.width - _edgeInset - agree.width, cy - agree.height / 2),
    );

    canvas.drawCircle(
      Offset(markerX, markerY),
      11,
      Paint()
        ..color = Colors.black.withValues(alpha: 0.3)
        ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 4),
    );

    final Color markerColor = _markerColor(size.height);
    canvas.drawCircle(
      Offset(markerX, markerY),
      10,
      Paint()..color = markerColor,
    );

    canvas.drawCircle(
      Offset(markerX, markerY),
      10,
      Paint()
        ..color = Colors.white.withValues(alpha: 0.8)
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.5,
    );

    final Paint crossPaint = Paint()
      ..color = markerColor.withValues(alpha: 0.35)
      ..strokeWidth = 0.8;
    canvas.drawLine(
      Offset(markerX, 0),
      Offset(markerX, size.height),
      crossPaint,
    );
    canvas.drawLine(
      Offset(0, markerY),
      Offset(size.width, markerY),
      crossPaint,
    );
  }

  Color _markerColor(double height) {
    // Map pixel Y back to [-1,1] to colour the marker
    final double normY = -((markerY - (height / 2)) / (height / 2 - 10)).clamp(
      -1.0,
      1.0,
    );
    if (normY < -0.7) return HyfaeColors.red;
    if (normY < 0) return HyfaeColors.amber;
    return HyfaeColors.accent;
  }

  /// How far a label sits from the grid's edge.
  static const double _edgeInset = 6.0;

  /// The axis labels are the control's MEANING: you cannot place a dot
  /// without knowing which end is quality and which is agreement. They were
  /// painted in `textMuted` (= textTertiary, the decoration tier the
  /// doctrine reserves for timestamps and routing metadata) at a raw
  /// `fontSize: 8`, i.e. below the app's own 11px floor, under an accent dot
  /// that outshone them completely - and not over a flat surface: the grid
  /// tints the marker's quadrant red or accent as you drag.
  ///
  /// Measured over the WORST of those composites (theme_contrast_test.dart
  /// prints every number here): the shipped pairing is 1.79:1; the secondary
  /// tier would be 3.76:1 on the red tint and 3.58:1 on the accent, so the
  /// usual "content is textSecondary" reflex is not enough for this text -
  /// it is small AND it sits on a moving tint. The primary tier measures
  /// 10.54:1 and 10.02:1 on the same two backgrounds, which is the margin the
  /// legend needs while the thing that decides its contrast is under the
  /// user's finger. Same 11px/w500 label style, so only the tier moved.
  static final TextStyle _labelStyle = HyfaeText.label.copyWith(
    color: HyfaeTokens.textPrimary,
  );

  // maxWidth is the grid's own width less the insets: wide enough that a
  // normal translation stays on one line (the old 60px cap only worked
  // because the text was 8px), narrow enough that a long one wraps inside
  // the border instead of over it.
  TextPainter _layout(String text, Size size) => TextPainter(
    text: TextSpan(text: text, style: _labelStyle),
    textDirection: TextDirection.ltr,
  )..layout(maxWidth: size.width - 2 * _edgeInset);

  @override
  bool shouldRepaint(_GridPainter old) =>
      old.markerX != markerX || old.markerY != markerY || old.tint != tint;
}
