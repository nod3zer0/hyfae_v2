import 'dart:math' as math;
import 'dart:ui' show PathMetric;

import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

/// One axis of the expertise radar.
class RadarAxis {
  const RadarAxis({
    required this.label,
    required this.value,
    this.quietValue,
    this.peersCaption,
  });

  final String label;

  /// 0..1. Trust scores are already in that range — no rescale here, so
  /// a 0.8 spoke means exactly what the backend computed.
  final double value;

  /// The axis' second reading on the same 0..1 scale - on the profile
  /// radar the viewer's own average quality, drawn as the quiet dashed
  /// polygon against the network's fused one (ticket 09: the chart
  /// shows WHICH numbers fed it, and this is the other half). Null on
  /// an axis the viewer never rated draws that spoke of the quiet
  /// polygon at zero, which is also honest: zero own evidence is what
  /// it means.
  final double? quietValue;

  /// How many reports back the axis, as finished text ("3 friends"),
  /// rendered as a small caption so "averaged over N friends" is visible,
  /// not implied.
  ///
  /// A String rather than a count on purpose: this widget paints through a
  /// [CustomPainter], which has no BuildContext, so nothing downstream could
  /// reach a localization table. The first version built the caption inside
  /// the painter from an int, with the word `'peers'` written into the Dart —
  /// English on every locale, invisible to the l10n sweep and to the guard
  /// that scans for hardcoded English (the compass legend's `\n${axis.peers}
  /// peers`, the same shape, the same cause). Formatting is the caller's job;
  /// the painter only draws.
  final String? peersCaption;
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
  const RadarChart({
    super.key,
    required this.axes,
    this.maxSize = 320,
    this.valueLegend,
    this.quietLegend,
  });

  final List<RadarAxis> axes;

  /// The cap on the square canvas, not its size — see [build].
  final double maxSize;

  /// Finished legend words for the solid (values) and quiet polygons,
  /// localized by the caller (the painter-can't-localize rule from
  /// [RadarAxis.peersCaption] applies here too, and the legend is a
  /// widget, so it COULD localize - the call stays with one rule). Both
  /// must be set for the legend to draw, and it only draws when at
  /// least one axis carries a quiet value.
  final String? valueLegend;
  final String? quietLegend;

  bool get quietLegendVisible =>
      valueLegend != null &&
      quietLegend != null &&
      axes.any((RadarAxis a) => a.quietValue != null);

  @override
  Widget build(BuildContext context) {
    // The canvas takes the width it is GIVEN, up to a cap.
    //
    // It used to be a flat `size: 220`, decided before anything about the
    // labels was known — and the previous change to this file made the labels
    // authoritative (they are laid out first and the polygon gets what is
    // left, which is right: a clipped word is worse than a smaller chart).
    // That left the constant in place as the thing that silently paid: on a
    // 360dp card the widest axis word ("#identification", a single token that
    // cannot wrap without cutting it mid-word) reserves ~78px a side, so
    // radius = 110 − 78 = 32, i.e. 15% of the box is chart. At r=32 the
    // polygon cannot do its one job — 3.6 against 2.9 against 3.3 draws as an
    // equilateral ornament, and a shape that cannot show the difference is
    // decoration claiming to be a measurement. The per-axis numbers beside it
    // are what carried the information; that is the chart failing, not
    // degrading gracefully.
    //
    // So the canvas is derived, never declared: 300dp of card yields ~72px of
    // radius instead of 32. It is overflow-safe by construction (it cannot ask
    // for more width than the card has), which a hand-raised constant is not —
    // the same 280dp artifact that made the label wrapping necessary would have
    // made a wider literal overflow.
    //
    // Deriving it did not always extend to the height: the box was a SQUARE,
    // and a square is a second decision, not a neutral one. On the profile
    // artifact at 390dp the width bound the radius at 74px (the widest axis
    // word takes ~86px a side) while the labels needed ~30px of the height, so
    // the bottom ~70px of the 320px square held nothing, and the card around it
    // was that much taller to hold nothing in turn — a chart whose ink is a
    // cross, boxed as a square, reads as a component that failed to finish
    // loading. Height is therefore the ink's own extent, which costs the
    // polygon exactly nothing: `min(width-bound, height-bound)` is the same
    // number either way, because the height is now derived FROM the radius the
    // width produced. Deriving it is not the same as bounding it generously,
    // though: the extent is measured per side off the spokes that exist, because
    // a radar's ink is not symmetric about its center unless its axes are — see
    // [_RadarPainter._layout] for what the generous version left behind.
    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        final double available = constraints.hasBoundedWidth
            ? constraints.maxWidth
            : maxSize;
        // The painter lays the labels out and derives the canvas from them, so
        // the size asked for here and the size painted with cannot drift apart:
        // the text metrics live on the side that sizes the box.
        final _RadarPainter painter = _RadarPainter(
          axes: axes,
          width: math.min(maxSize, available),
        );
        final Widget canvas = CustomPaint(
          size: painter.canvasSize,
          painter: painter,
        );
        // No quiet polygon drawn, no legend - the swatch would explain
        // a line that is not there. The strings arrive finished (see
        // [RadarAxis.peersCaption] for why the l10n work is the
        // caller's), the swatches use the SAME paint constants the
        // canvas drew with.
        if (!quietLegendVisible) return canvas;
        return Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            canvas,
            const SizedBox(height: HyfaeTokens.space2),
            Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: <Widget>[
                _LegendSwatch(color: HyfaeColors.accent, label: valueLegend!),
                const SizedBox(width: HyfaeTokens.space4),
                _LegendSwatch(
                  color: HyfaeColors.accentDim,
                  dashed: true,
                  label: quietLegend!,
                ),
              ],
            ),
          ],
        );
      },
    );
  }
}

/// One legend entry: a 24px line sample (solid, or dashed the way the
/// quiet polygon is) in the SAME color the canvas painted, beside the
/// caller-finished word it explains.
class _LegendSwatch extends StatelessWidget {
  const _LegendSwatch({
    required this.color,
    required this.label,
    this.dashed = false,
  });

  final Color color;
  final String label;
  final bool dashed;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        SizedBox(
          width: 24,
          height: 12,
          child: CustomPaint(painter: _LegendLinePainter(color, dashed)),
        ),
        const SizedBox(width: HyfaeTokens.space1),
        Text(label, style: HyfaeText.caption),
      ],
    );
  }
}

class _LegendLinePainter extends CustomPainter {
  const _LegendLinePainter(this.color, this.dashed);

  final Color color;
  final bool dashed;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.5
      ..color = color;
    const double y = 6;
    if (!dashed) {
      canvas.drawLine(const Offset(0, y), Offset(size.width, y), p);
      return;
    }
    double x = 0;
    while (x < size.width) {
      canvas.drawLine(Offset(x, y), Offset(x + 4, y), p);
      x += 7;
    }
  }

  @override
  bool shouldRepaint(_LegendLinePainter oldDelegate) =>
      oldDelegate.color != color || oldDelegate.dashed != dashed;
}

class _RadarPainter extends CustomPainter {
  /// Lays the labels out at construction rather than at paint time: the canvas
  /// size is derived from what they measure, so the metrics have to exist
  /// before the box is sized, and the box is sized before anything paints.
  _RadarPainter({required this.axes, required this.width}) {
    _layout();
  }

  final List<RadarAxis> axes;

  /// The width the canvas is laid out for. The labels reserve from this; the
  /// height is whatever they leave, which is why it is not also an input.
  final double width;

  late final List<TextPainter> labels;
  late final double radius;
  late final Size canvasSize;

  /// Distance from the canvas top to the polygon's center — where [paint]
  /// puts its origin, and the reason the box is not simply centered.
  late final double topExtent;

  void _layout() {
    // Labels are laid out BEFORE the polygon is sized, and the polygon gets
    // whatever the labels leave. The first version did it the other way
    // around: it reserved a fixed 28px, then painted labels of whatever height
    // the text happened to have, and every label sits entirely outside that
    // radius (dy is always ±height+4). So a label of three lines on a spoke
    // pointing straight down started 4px below the circle and ran past the
    // canvas edge, where the canvas clips: "3 friends" cut through the word,
    // the tag rail's clipped "#" in a place no finder can reach.
    //
    // It is also what makes the 11px caption affordable: the chart gives up
    // a few pixels of radius instead of the reader giving up a word.
    // Tags are user text and can be any length, so a label is given a width
    // to wrap inside rather than a width it happens to reach: an unbounded
    // 30-character tag would otherwise demand a reserve larger than the canvas
    // and take the whole chart with it. Wrapping costs the chart nothing and
    // the reader a line; ellipsizing mid-word is the defect class this file
    // just removed itself from.
    final double labelMaxWidth = width * 0.34;
    final List<TextPainter> laid = <TextPainter>[];
    for (final RadarAxis axis in axes) {
      final TextPainter tp = TextPainter(textDirection: TextDirection.ltr)
        ..text = TextSpan(
          text:
              '#${axis.label}\n'
              '${(axis.value * 5).toStringAsFixed(1).replaceAll('.0', '')}'
              '${axis.peersCaption == null ? '' : '\n${axis.peersCaption}'}',
          // textMuted -> the caption token: this block is the only thing that
          // says which axis is which and over how many friends its score was
          // averaged, i.e. content, and the decoration tier put it at 2.05 on
          // the card it is drawn on, at a raw `fontSize: 10` under the app's
          // own 11px floor (the compass legend's exact three-part defect).
          style: HyfaeText.caption.copyWith(height: 1.2),
        )
        ..layout(maxWidth: labelMaxWidth);
      laid.add(tp);
    }
    double horizontalNeed = 0;
    for (int i = 0; i < laid.length; i++) {
      final double angle = -math.pi / 2 + (2 * math.pi * i / laid.length);
      // Mirrors the placement rule below: sideways spokes center their label
      // on the axis, everything else hangs the full width outboard.
      horizontalNeed = math.max(
        horizontalNeed,
        math.cos(angle).abs() < 0.3 ? laid[i].width / 2 : laid[i].width + 4,
      );
    }
    // The width is the binding constraint and the height is the remainder:
    // wide labels spend width, and the canvas then takes exactly the height the
    // labels plus the polygon need.
    //
    // The floor is for the one case wrapping cannot solve: a single
    // unbreakable tag longer than the wrap width (words are not hyphenated, and
    // a tag is one word). Before, that demanded a reserve larger than the
    // canvas and the whole radar silently disappeared — an absent chart reads
    // as "no data", which is a lie when the data is on screen. Now the polygon
    // keeps its minimum and the over-long word is what loses pixels.
    labels = laid;
    radius = laid.isEmpty ? 0 : math.max(24.0, width / 2 - horizontalNeed);
    // Height = the ink's own extent, measured SIDE BY SIDE off the spokes the
    // axes actually draw, so nothing in the box is empty and
    // `min(width-bound, height-bound)` still returns the width-bound radius:
    // shortening the canvas cannot shorten the chart, because the chart never
    // depended on the height.
    //
    // Per-side, and not one worst-case label doubled, because the first version
    // of this derivation did exactly that and left the defect it was written to
    // remove. A label sits at `radius * sin(angle)` from the center vertically,
    // so only a spoke that points straight up or down reaches the rim: on a
    // three-axis chart the two lower spokes are at ±30° from horizontal and
    // stop at half the radius, which bounded `2 * (radius + label)` by an ink
    // line half a radius away. Measured on the profile artifact: 60dp of card
    // below the bottom labels (the top gap being padding, since the top spoke
    // does point straight up), i.e. the empty space collected at the BOTTOM of
    // the card, where a reader has just finished the last thing on it and takes
    // it for an unfinished component — the exact reading the square was removed
    // for. Four axes get it exactly right and three get it wrong by half a
    // radius, and the axis count is the author's rating history, so the amount
    // of nothing in the card was a function of somebody's data.
    double aboveNeed = 0;
    double belowNeed = 0;
    for (int i = 0; i < laid.length; i++) {
      final double s = math.sin(-math.pi / 2 + (2 * math.pi * i / laid.length));
      // Mirrors [paint]: a label's outer edge is its full height plus the 4px
      // gap away from its spoke's end, on whichever side of the center that
      // spoke points.
      final double need = radius * s.abs() + laid[i].height + 4;
      if (s < 0) {
        aboveNeed = math.max(aboveNeed, need);
      } else {
        belowNeed = math.max(belowNeed, need);
      }
    }
    topExtent = aboveNeed;
    canvasSize = Size(width, laid.isEmpty ? 0 : aboveNeed + belowNeed);
  }

  @override
  void paint(Canvas canvas, Size size) {
    if (axes.isEmpty) return;
    // The center is where the layout said to put it, not the middle of the box:
    // the box is the ink's extent, and the ink is asymmetric about the center
    // whenever the spokes are (three axes: one up, two at ±30° down).
    final Offset center = Offset(size.width / 2, topExtent);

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

    // Axis lines.
    final List<Offset> edges = <Offset>[];
    for (int i = 0; i < n; i++) {
      final double angle = -math.pi / 2 + (2 * math.pi * i / n);
      final Offset edge = Offset(
        center.dx + radius * math.cos(angle),
        center.dy + radius * math.sin(angle),
      );
      edges.add(edge);
      canvas.drawLine(center, edge, ring);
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

    // The quiet polygon: the same spokes read through the viewer's own
    // quality instead of the network's fused trust (ticket 09's "which
    // numbers fed this"). DASHED so it can never be mistaken for the
    // fused one at a glance, no fill so the two polygons never fight
    // for the card. An axis the viewer never rated sits at zero - the
    // honest reading of "no own evidence" - and when NO axis carries a
    // quiet value the polygon is skipped first so the canvas does not
    // claim a shape it does not have.
    if (axes.any((RadarAxis a) => a.quietValue != null)) {
      final Path quiet = Path();
      for (int i = 0; i < n; i++) {
        final double angle = -math.pi / 2 + (2 * math.pi * i / n);
        final double r = radius * (axes[i].quietValue ?? 0).clamp(0.0, 1.0);
        final Offset p = Offset(
          center.dx + r * math.cos(angle),
          center.dy + r * math.sin(angle),
        );
        i == 0 ? quiet.moveTo(p.dx, p.dy) : quiet.lineTo(p.dx, p.dy);
      }
      if (n >= 3) quiet.close();
      final Paint quietStroke = Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.5
        ..color = HyfaeColors.accentDim;
      // Stroke-only, hand-dashed along the closed border (4px on, 3px
      // off, matching the legend swatch): a custom painter carries no
      // dash-effect dependency, and a second filled face over the value
      // polygon would turn the pair into a war of two alpha washes.
      for (final PathMetric m in quiet.computeMetrics()) {
        double d = 0;
        while (d < m.length) {
          final double end = math.min(d + 4, m.length);
          canvas.drawPath(m.extractPath(d, end), quietStroke);
          d = end + 3;
        }
      }
    }

    // Labels paint LAST — the compass legend's rule. They normally land
    // outside the polygon, but that is a consequence of the geometry rather
    // than a promise: at the radius floor, or with a value of 1.0 driving a
    // spoke to the very rim, an accent stroke crosses a tag name. Text with a
    // graphic drawn through it is unreadable in a way a graphic beside
    // readable text never is.
    for (int i = 0; i < n; i++) {
      final double angle = -math.pi / 2 + (2 * math.pi * i / n);
      final TextPainter tp = labels[i];
      // Place the label just past the spoke's end, flipped inward when
      // the spoke points sideways so wide labels stay in bounds.
      final double dirX = math.cos(angle);
      final double dx = dirX.abs() < 0.3
          ? -tp.width / 2
          : dirX > 0
          ? 4
          : -tp.width - 4;
      final double dy = math.sin(angle) < 0 ? -tp.height - 4 : 4;
      tp.paint(canvas, Offset(edges[i].dx + dx, edges[i].dy + dy));
    }
  }

  @override
  bool shouldRepaint(_RadarPainter oldDelegate) =>
      oldDelegate.width != width ||
      oldDelegate.axes.length != axes.length ||
      oldDelegate.axes.any(
        (a) => !axes.any(
          (b) =>
              b.label == a.label &&
              b.value == a.value &&
              b.quietValue == a.quietValue,
        ),
      );
}
