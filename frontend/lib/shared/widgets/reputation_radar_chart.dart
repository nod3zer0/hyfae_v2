import 'dart:math' as math;
import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

/// A single axis on the radar chart.
class RadarAxis {
  const RadarAxis({required this.label, required this.value});

  /// Display label (e.g. "Tech", "Politics").
  final String label;

  /// Trust score for this axis, clamped to [0.0, 1.0].
  final double value;
}

/// A spider / radar chart for displaying a user's multi-dimensional reputation.
///
/// Usage:
/// ```dart
/// ReputationRadarChart(
///   axes: [
///     const RadarAxis(label: 'Tech', value: 0.82),
///     const RadarAxis(label: 'Politics', value: 0.41),
///     const RadarAxis(label: 'History', value: 0.67),
///     const RadarAxis(label: 'Science', value: 0.75),
///     const RadarAxis(label: 'Art', value: 0.55),
///   ],
/// )
/// ```
///
/// Backend hook: replace the sample axes passed in from your provider, e.g.:
///   `GET /wot/reputation/:userId/radar` → deserialise into List<RadarAxis>.
class ReputationRadarChart extends StatelessWidget {
  const ReputationRadarChart({
    super.key,
    required this.axes,
    this.size = 220.0,
    this.rings = 4,
  }) : assert(axes.length >= 3, 'Need at least 3 axes for a radar chart');

  final List<RadarAxis> axes;

  /// Diameter of the chart area.
  final double size;

  /// Number of concentric ring lines to draw.
  final int rings;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: size,
      height: size,
      child: CustomPaint(
        painter: _RadarPainter(axes: axes, rings: rings),
        size: Size(size, size),
      ),
    );
  }
}

class _RadarPainter extends CustomPainter {
  const _RadarPainter({required this.axes, required this.rings});

  final List<RadarAxis> axes;
  final int rings;

  @override
  void paint(Canvas canvas, Size size) {
    final double cx = size.width / 2;
    final double cy = size.height / 2;
    // Leave room for labels around the edge.
    final double outerRadius = (size.width / 2) - 28;

    final int n = axes.length;
    final double angleStep = (2 * math.pi) / n;
    // Start at top (-π/2) so the first axis points up.
    const double startAngle = -math.pi / 2;

    // ── Concentric rings ─────────────────────────────────────────────────
    final Paint ringPaint = Paint()
      ..color = HyfaeColors.border
      ..style = PaintingStyle.stroke
      ..strokeWidth = 0.5;

    for (int r = 1; r <= rings; r++) {
      final double radius = outerRadius * r / rings;
      final Path ringPath = Path();
      for (int i = 0; i < n; i++) {
        final double angle = startAngle + angleStep * i;
        final double px = cx + radius * math.cos(angle);
        final double py = cy + radius * math.sin(angle);
        if (i == 0) {
          ringPath.moveTo(px, py);
        } else {
          ringPath.lineTo(px, py);
        }
      }
      ringPath.close();
      canvas.drawPath(ringPath, ringPaint);
    }

    // ── Axis spokes ───────────────────────────────────────────────────────
    final Paint spokePaint = Paint()
      ..color = HyfaeColors.border
      ..strokeWidth = 0.5;

    for (int i = 0; i < n; i++) {
      final double angle = startAngle + angleStep * i;
      canvas.drawLine(
        Offset(cx, cy),
        Offset(cx + outerRadius * math.cos(angle),
               cy + outerRadius * math.sin(angle)),
        spokePaint,
      );
    }

    // ── Value polygon ─────────────────────────────────────────────────────
    final Path valuePath = Path();
    for (int i = 0; i < n; i++) {
      final double angle = startAngle + angleStep * i;
      final double r = outerRadius * axes[i].value.clamp(0.0, 1.0);
      final double px = cx + r * math.cos(angle);
      final double py = cy + r * math.sin(angle);
      if (i == 0) {
        valuePath.moveTo(px, py);
      } else {
        valuePath.lineTo(px, py);
      }
    }
    valuePath.close();

    // Fill
    canvas.drawPath(
      valuePath,
      Paint()..color = HyfaeColors.accentGlow,
    );
    // Stroke
    canvas.drawPath(
      valuePath,
      Paint()
        ..color = HyfaeColors.accent
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.5,
    );

    // Value dots
    final Paint dotPaint = Paint()..color = HyfaeColors.accent;
    for (int i = 0; i < n; i++) {
      final double angle = startAngle + angleStep * i;
      final double r = outerRadius * axes[i].value.clamp(0.0, 1.0);
      canvas.drawCircle(
        Offset(cx + r * math.cos(angle), cy + r * math.sin(angle)),
        3.5,
        dotPaint,
      );
    }

    // ── Axis labels ───────────────────────────────────────────────────────
    for (int i = 0; i < n; i++) {
      final double angle = startAngle + angleStep * i;
      final double labelRadius = outerRadius + 16;
      final double lx = cx + labelRadius * math.cos(angle);
      final double ly = cy + labelRadius * math.sin(angle);

      final TextPainter tp = TextPainter(
        text: TextSpan(
          text: axes[i].label,
          style: const TextStyle(
            color: HyfaeColors.textDim,
            fontSize: 9,
            fontWeight: FontWeight.w500,
          ),
        ),
        textDirection: TextDirection.ltr,
        textAlign: TextAlign.center,
      )..layout(maxWidth: 50);

      tp.paint(
        canvas,
        Offset(lx - tp.width / 2, ly - tp.height / 2),
      );
    }
  }

  @override
  bool shouldRepaint(_RadarPainter old) => old.axes != axes;
}
