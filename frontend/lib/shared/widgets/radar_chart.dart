import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

/// One axis of the expertise radar.
class RadarAxis {
  const RadarAxis({required this.label, required this.value, this.peers});

  final String label;

  /// 0..1. Trust scores are already in that range — no rescale here, so
  /// a 0.8 spoke means exactly what the backend computed.
  final double value;

  /// How many reports back the axis (the own profile's friend count);
  /// rendered as a small caption so "averaged over N friends" is
  /// visible, not implied.
  final int? peers;
}

/// A dependency-free radar/spider chart (trust-surfacing ticket 01):
/// axes around a center, one spoke each, filled polygon over the
/// values. Drawn with a CustomPainter rather than a chart package —
/// the app carries no chart dependency and this is one shape.
///
/// An axis list of 1 or 2 still renders (a degenerate polygon: a point
/// or a line) — the caller decides whether that's worth showing; the
/// chart itself never fabricates axes.
class RadarChart extends StatelessWidget {
  const RadarChart({super.key, required this.axes, this.size = 220});

  final List<RadarAxis> axes;
  final double size;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: Size(size, size),
      painter: _RadarPainter(axes: axes),
    );
  }
}

class _RadarPainter extends CustomPainter {
  _RadarPainter({required this.axes});

  final List<RadarAxis> axes;

  @override
  void paint(Canvas canvas, Size size) {
    if (axes.isEmpty) return;
    final Offset center = Offset(size.width / 2, size.height / 2);
    final double radius = math.min(size.width, size.height) / 2 - 28;
    if (radius <= 0) return;

    final int n = axes.length;
    final Paint ring = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 0.5
      ..color = HyfaeColors.border;

    // Reference rings at 0.5 and 1.0 so a spoke's length is readable
    // against something, not guessed.
    for (final double r in <double>[0.5, 1.0]) {
      canvas.drawCircle(center, radius * r, ring);
    }

    // Axis lines + labels.
    final TextPainter tp = TextPainter(textDirection: TextDirection.ltr);
    for (int i = 0; i < n; i++) {
      final double angle = -math.pi / 2 + (2 * math.pi * i / n);
      final Offset edge = Offset(
        center.dx + radius * math.cos(angle),
        center.dy + radius * math.sin(angle),
      );
      canvas.drawLine(center, edge, ring);

      final RadarAxis axis = axes[i];
      final String caption =
          axis.peers != null && axis.peers! > 0 ? '\n${axis.peers} peers' : '';
      tp.text = TextSpan(
        text: '#${axis.label}\n${(axis.value * 5).toStringAsFixed(1)}'
            .replaceAll('.0', '') +
            caption,
        style: const TextStyle(
          color: HyfaeColors.textMuted,
          fontSize: 10,
          height: 1.2,
        ),
      );
      tp.layout();
      // Place the label just past the spoke's end, flipped inward when
      // the spoke points sideways so wide labels stay in bounds.
      final double dirX = math.cos(angle);
      final double dx = dirX.abs() < 0.3
          ? -tp.width / 2
          : dirX > 0
              ? 4
              : -tp.width - 4;
      final double dy = math.sin(angle) < 0 ? -tp.height - 4 : 4;
      tp.paint(
        canvas,
        Offset(edge.dx + dx, edge.dy + dy),
      );
    }

    // The value polygon.
    final Path poly = Path();
    for (int i = 0; i < n; i++) {
      final double angle = -math.pi / 2 + (2 * math.pi * i / n);
      final double r = radius * axes[i].value.clamp(0.0, 1.0);
      final Offset p = Offset(
        center.dx + r * math.cos(angle),
        center.dy + r * math.sin(angle),
      );
      i == 0 ? poly.moveTo(p.dx, p.dy) : poly.lineTo(p.dx, p.dy);
    }
    if (n >= 3) poly.close();

    final Paint fill = Paint()
      ..style = PaintingStyle.fill
      ..color = HyfaeColors.accent.withValues(alpha: 0.18);
    canvas.drawPath(poly, fill);
    final Paint stroke = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.5
      ..color = HyfaeColors.accent;
    canvas.drawPath(poly, stroke);
  }

  @override
  bool shouldRepaint(_RadarPainter oldDelegate) =>
      oldDelegate.axes.length != axes.length ||
      oldDelegate.axes.any((a) =>
          !axes.any((b) => b.label == a.label && b.value == a.value));
}
