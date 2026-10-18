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
    this.size = 240.0,
    this.axisLabels,
  });

  final double x;
  final double y;
  final void Function(double x, double y) onPositionChanged;
  final VoidCallback? onDragEnd;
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

/// Which edge a painted label belongs to — positioning is per-role, not
/// per-string (a localized label must not be identity-compared).
enum _LabelRole { quality, disagree, agree }

class _CompassGridState extends State<CompassGrid> {
  static const double _markerRadius = 10.0;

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
    final double nx =
        ((offset.dx - cx) / (cx - _markerRadius)).clamp(-1.0, 1.0);
    final double ny =
        (-(offset.dy - cy) / (cy - _markerRadius)).clamp(-1.0, 1.0);
    return Offset(nx, ny);
  }

  void _handleDrag(Offset localPosition) {
    final Offset clamped = Offset(
      localPosition.dx.clamp(0.0, widget.size),
      localPosition.dy.clamp(0.0, widget.size),
    );
    final Offset norm = _pixelToNorm(clamped);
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
          onPanStart: (d) => _handleDrag(d.localPosition),
          onPanUpdate: (d) => _handleDrag(d.localPosition),
          onPanEnd: (d) => widget.onDragEnd?.call(),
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
      canvas.drawRect(Rect.fromLTWH(0, 0, size.width, size.height),
          Paint()..color = tint);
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
    canvas.drawLine(Offset(cx, 0), Offset(cx, size.height), axisPaint);
    canvas.drawLine(Offset(0, cy), Offset(size.width, cy), axisPaint);

    // Universal compass axes: Y = quality (deliberately independent of X = agreement —
    // see CalculateOverallWoT in pkg/network — good/bad content and agree/disagree with
    // it are different judgments, this grid must not visually imply they're correlated).
    final CompassAxisLabels l =
        labels ?? const CompassAxisLabels(
              highQuality: _labelHighQuality,
              lowQuality: _labelLowQuality,
              disagree: _labelDisagree,
              agree: _labelAgree,
            );
    _drawLabel(canvas, l.highQuality, Offset(cx, 6), size, top: true);
    _drawLabel(canvas, l.lowQuality, Offset(cx, size.height - 6), size, top: false);
    _drawLabel(canvas, l.disagree, Offset(6, cy), size, role: _LabelRole.disagree);
    _drawLabel(canvas, l.agree, Offset(size.width - 6, cy), size, role: _LabelRole.agree);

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
    canvas.drawLine(Offset(markerX, 0), Offset(markerX, size.height), crossPaint);
    canvas.drawLine(Offset(0, markerY), Offset(size.width, markerY), crossPaint);
  }

  Color _markerColor(double height) {
    // Map pixel Y back to [-1,1] to colour the marker
    final double normY = -((markerY - (height / 2)) / (height / 2 - 10)).clamp(-1.0, 1.0);
    if (normY < -0.7) return HyfaeColors.red;
    if (normY < 0) return HyfaeColors.amber;
    return HyfaeColors.accent;
  }

  void _drawLabel(
    Canvas canvas,
    String text,
    Offset position,
    Size size, {
    bool top = false,
    _LabelRole role = _LabelRole.quality,
  }) {
    final TextPainter tp = TextPainter(
      text: TextSpan(
        text: text,
        style: const TextStyle(
          color: HyfaeColors.textMuted,
          fontSize: 8,
          fontWeight: FontWeight.w500,
        ),
      ),
      textDirection: TextDirection.ltr,
    )..layout(maxWidth: 60);

    Offset drawAt;
    if (role == _LabelRole.quality) {
      if (top) {
        drawAt = Offset(position.dx - tp.width / 2, position.dy);
      } else {
        drawAt = Offset(
            position.dx - tp.width / 2, position.dy - tp.height);
      }
    } else if (role == _LabelRole.disagree) {
      drawAt = Offset(position.dx, position.dy - tp.height / 2);
    } else {
      drawAt = Offset(position.dx - tp.width, position.dy - tp.height / 2);
    }

    tp.paint(canvas, drawAt);
  }

  @override
  bool shouldRepaint(_GridPainter old) =>
      old.markerX != markerX || old.markerY != markerY || old.tint != tint;
}
