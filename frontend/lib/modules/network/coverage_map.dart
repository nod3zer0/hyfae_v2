import 'dart:math' as math;
import 'dart:ui' show PathMetric;

import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/relay_tier_badge.dart';

/// The coverage map's data model and painter (network-view ticket 11).
///
/// Painted, not widget-noded, on purpose: the `RadarChart`/`CompassGrid`
/// precedent proves painted widgets are doctrine-compatible, and a canvas
/// whose ink is derived from label metrics cannot overflow the way a
/// hand-raised box does. Rules carried over from those precedents and the
/// network map's six defect classes:
///
/// * every label is laid out through `TextPainter` with a `HyfaeText`
///   style, and the canvas size is DERIVED from what they measure — the
///   box is never declared;
/// * localized strings arrive finished (the painter has no
///   `BuildContext`, so it cannot reach the localization table);
/// * status is never color alone: every hub state pairs its hue with a
///   drawn glyph and a word-bearing legend sheet, and every stroke is a
///   full-strength token (the map pass measured an alpha-tinted amber
///   edge at 2.08:1 — a tint no token owns cannot carry meaning at
///   hairline weight);
/// * presence is shown as an AGE, never as an "online" boolean.
///
/// Layout is a deterministic three-part read: the relay band along the
/// top (the anchored hubs), people below-left, covered subjects
/// below-right. Outbox coverage runs person → hub; the forwarding layer
/// runs claimant → subject through the hub-free middle channel, so the
/// two edge classes never read as one flow.

/// One relay hub on the map.
class CoverageMapRelay {
  const CoverageMapRelay({
    required this.label,
    required this.state,
    required this.url,
    this.relayType = 'general',
  });

  /// The host spelling every other relay row uses (scheme and trailing
  /// slash stay off the chip).
  final String label;

  final CoverageRelayState state;

  /// The relay's full URL — the id the detail rows and
  /// RelayDetailScreen key on. The map's hub tap routes here too
  /// (the clickability report); label alone cannot resolve it.
  final String url;

  /// Routing tier shared with relay settings and diagnostics.
  final String relayType;
}

enum CoverageRelayState { serving, degraded, idle, off }

/// One person node: someone followed, or a claimant the forwarding layer
/// routes through.
class CoverageMapPerson {
  const CoverageMapPerson({required this.label, this.presenceLabel});

  final String label;

  /// The compact age of this person's latest presence edition, when they
  /// are a claimant ("2m"). Null is honest for people the node follows
  /// but who have never published presence — the map claims no liveness
  /// it was not told about.
  final String? presenceLabel;
}

/// One covered subject node.
class CoverageMapSubject {
  const CoverageMapSubject({required this.label, required this.caption});

  final String label;
  final String caption;
}

/// The whole picture, pre-joined: edges are index pairs into the three
/// lists, so the painter only measures and draws.
class CoverageMapModel {
  const CoverageMapModel({
    required this.relays,
    required this.people,
    required this.subjects,
    required this.outboxEdges,
    required this.forwardEdges,
    this.totalRelayCount,
    this.totalPeopleCount,
    this.totalSubjectCount,
  });

  final List<CoverageMapRelay> relays;
  final List<CoverageMapPerson> people;
  final List<CoverageMapSubject> subjects;

  /// (person index, relay index): the author publishes through the relay.
  final List<(int, int)> outboxEdges;

  /// (person index, subject index): the claimant forwards the subject.
  final List<(int, int)> forwardEdges;

  final int? totalRelayCount;
  final int? totalPeopleCount;
  final int? totalSubjectCount;

  int get totalRelays => totalRelayCount ?? relays.length;
  int get totalPeople => totalPeopleCount ?? people.length;
  int get totalSubjects => totalSubjectCount ?? subjects.length;
  int get omittedNodeCount =>
      totalRelays -
      relays.length +
      totalPeople -
      people.length +
      totalSubjects -
      subjects.length;

  bool get isEmpty => relays.isEmpty && people.isEmpty && subjects.isEmpty;

  /// Bounds the expensive painted summary while retaining full-list counts.
  /// Kept nodes are prefixes, so surviving edge indices stay unchanged.
  CoverageMapModel bounded({int perClass = 20}) {
    if (relays.length <= perClass &&
        people.length <= perClass &&
        subjects.length <= perClass) {
      return this;
    }
    final relayCount = math.min(perClass, relays.length);
    final peopleCount = math.min(perClass, people.length);
    final subjectCount = math.min(perClass, subjects.length);
    return CoverageMapModel(
      relays: relays.take(relayCount).toList(growable: false),
      people: people.take(peopleCount).toList(growable: false),
      subjects: subjects.take(subjectCount).toList(growable: false),
      outboxEdges: [
        for (final edge in outboxEdges)
          if (edge.$1 < peopleCount && edge.$2 < relayCount) edge,
      ],
      forwardEdges: [
        for (final edge in forwardEdges)
          if (edge.$1 < peopleCount && edge.$2 < subjectCount) edge,
      ],
      totalRelayCount: totalRelays,
      totalPeopleCount: totalPeople,
      totalSubjectCount: totalSubjects,
    );
  }
}

/// The map's own paint vocabulary. The legend sheet builds its swatches
/// from THESE constants, so the legend cannot drift from the canvas it
/// explains (the legend rule: one source of truth, or the second copy
/// lies).
abstract final class CoverageMapPaint {
  static const Color relayServing = HyfaeTokens.accent;
  static const Color relayDegraded = HyfaeTokens.amber;
  static const Color relayIdle = HyfaeTokens.textSecondary;
  static const Color relayOff = HyfaeTokens.textSecondary;

  static const Color outboxEdge = HyfaeTokens.textSecondary;
  static const Color forwardEdge = HyfaeTokens.accent;

  static const double outboxStroke = 1.2;
  static const double forwardStroke = 1.5;

  /// Node title: 11px/w500 in the content tier — the map pass moved the
  /// relay host word here after it shipped at 10px in the decoration
  /// tier; a node's NAME is the one word the reader must read.
  static TextStyle get nodeTitle =>
      HyfaeText.label.copyWith(color: HyfaeTokens.textPrimary);

  /// A tag subject's label. Accent is a word-capable hue on every fill
  /// (theme_contrast_test.dart asserts it), and the `#` prefix carries
  /// the kind too — the hue is not the only signal.
  static TextStyle get tagTitle =>
      HyfaeText.label.copyWith(color: HyfaeTokens.accent);

  /// Captions under node titles (presence age, forwarder count).
  static TextStyle get nodeCaption => HyfaeText.caption;
}

/// Lays out and paints the coverage map. Construct with the width the
/// card gives; everything else derives from label metrics.
class CoverageMapPainter extends CustomPainter {
  CoverageMapPainter({required this.model, required this.width}) {
    _layout();
  }

  final CoverageMapModel model;
  final double width;

  late final Size canvasSize;
  late final List<Rect> _hubRects;
  late final List<Offset> _personDots;
  late final List<Rect> _subjectRects;
  late final List<TextPainter> _hubLabels;

  /// The relay index whose hub rect contains [position], or null. The
  /// map's hubs are the click targets the detail rows already are: a
  /// tap on a painted relay opens the same RelayDetailScreen the row
  /// below opens (the owner's "the relays in the coverage map are not
  /// clickable" report) — the rects are the painter's own layout, so
  /// the hit test cannot drift from what is painted.
  int? hitRelay(Offset position) {
    for (int i = 0; i < _hubRects.length; i++) {
      if (_hubRects[i].contains(position)) return i;
    }
    return null;
  }

  /// The center of relay hub [index] — where the widget test taps to
  /// prove the tap routes (the rects are private layout, the center is
  /// the stable fact a test needs).
  Offset hubCenter(int index) => _hubRects[index].center;

  late final List<TextPainter> _personLabels;
  late final List<TextPainter> _personCaptions;
  late final List<TextPainter> _subjectLabels;
  late final List<TextPainter> _subjectCaptions;

  // ── geometry constants ──────────────────────────────────────────
  static const double _pad = 10;
  static const double _dotRadius = 4;
  static const double _edgeChannel = 20;
  static const double _bandGap = 26;
  static const double _nodeHPad = 8;
  static const double _hubGap = 12;
  static const double _labelDotGap = 6;
  static const double _titleCaptionGap = 3;
  static const double _rowH = 40;

  void _layout() {
    // Labels first (the radar chart's rule): the box gets whatever they
    // leave, never the other way round.
    final int nP = model.people.length;
    final int nS = model.subjects.length;
    final int nR = model.relays.length;

    // Fixed chrome around the two lower columns: dot, its gap, and each
    // node's horizontal padding. What remains is split between the two
    // label caps so the columns always fit the offered width — a label
    // that cannot fit ellipsizes rather than overflows (280dp is a
    // first-class width, not an afterthought).
    const double personChrome = _dotRadius * 2 + _labelDotGap;
    const double subjectChrome = _nodeHPad * 2;
    final double fixed = _pad * 2 + _edgeChannel + personChrome + subjectChrome;
    final double labelCap = ((width - fixed) / 2).clamp(48.0, 104.0).toDouble();

    _hubLabels = <TextPainter>[
      for (final CoverageMapRelay r in model.relays)
        _label(
          '${r.label} · ${relayTierCode(r.relayType)}',
          labelCap + 56,
          CoverageMapPaint.nodeTitle,
        ),
    ];
    _personLabels = <TextPainter>[
      for (final CoverageMapPerson p in model.people)
        _label(p.label, labelCap, CoverageMapPaint.nodeTitle),
    ];
    _personCaptions = <TextPainter>[
      for (final CoverageMapPerson p in model.people)
        _label(p.presenceLabel ?? '', labelCap, CoverageMapPaint.nodeCaption),
    ];
    _subjectLabels = <TextPainter>[
      for (final CoverageMapSubject s in model.subjects)
        _label(
          s.label,
          labelCap,
          s.label.startsWith('#')
              ? CoverageMapPaint.tagTitle
              : CoverageMapPaint.nodeTitle,
        ),
    ];
    _subjectCaptions = <TextPainter>[
      for (final CoverageMapSubject s in model.subjects)
        _label(s.caption, labelCap, CoverageMapPaint.nodeCaption),
    ];

    // Relay band: hubs wrap into as many rows as the width forces.
    final double hubLabelW = _hubLabels.isEmpty
        ? 0
        : _hubLabels.map((TextPainter t) => t.width).reduce(math.max);
    final double hubLabelH = _hubLabels.isEmpty
        ? 0
        : _hubLabels.map((TextPainter t) => t.height).reduce(math.max);
    const double hubChromeH = _nodeHPad * 2;
    final double hubW = hubLabelW + 10 /* glyph */ + 2 * _nodeHPad;
    final double hubH = hubLabelH + hubChromeH;
    final int perRow = nR == 0
        ? 1
        : math.max(1, ((width - 2 * _pad) / (hubW + _hubGap)).floor());
    final int hubRows = nR == 0 ? 0 : (nR / perRow).ceil();
    final double bandH = hubRows == 0
        ? 0
        : hubRows * (hubH + _hubGap) - _hubGap;

    // Lower region: people and subjects each occupy one slot per row,
    // spread evenly over whatever the taller column needs. The slot is
    // derived from the subject node's own ink (title + caption + chrome),
    // NOT a declared constant — the first cut used a flat 40 and at 280dp
    // the ~50px nodes overlapped their neighbours, the square-canvas
    // defect class again: a box that ignores what paints inside it.
    final double subjectNodeH = nS == 0
        ? 0
        : _subjectLabels.map((TextPainter t) => t.height).reduce(math.max) +
              _titleCaptionGap +
              _subjectCaptions
                  .map((TextPainter t) => t.height)
                  .reduce(math.max) +
              2 * _nodeHPad;
    final double rowH = math.max(_rowH, subjectNodeH + 8);
    final double lowerH = math.max(nP, nS) * rowH;

    canvasSize = Size(width, _pad + bandH + _bandGap + lowerH + _pad);

    // Hub anchors: even slots per row, centered in each slot.
    _hubRects = <Rect>[
      for (int i = 0; i < nR; i++)
        () {
          final int row = i ~/ perRow;
          final int col = i % perRow;
          final int inRow = math.min(perRow, nR - row * perRow);
          final double slot = (width - 2 * _pad) / inRow;
          final double cx = _pad + col * slot + slot / 2;
          final double cy = _pad + hubH / 2 + row * (hubH + _hubGap);
          return Rect.fromCenter(
            center: Offset(cx, cy),
            width: hubW,
            height: hubH,
          );
        }(),
    ];

    final double lowerTop = _pad + bandH + _bandGap;
    _personDots = <Offset>[
      for (int i = 0; i < nP; i++)
        Offset(
          _pad + _dotRadius,
          lowerTop + (i + 0.5) * lowerH / math.max(nP, 1),
        ),
    ];
    _subjectRects = <Rect>[
      for (int j = 0; j < nS; j++)
        () {
          final double w = _subjectLabels[j].width + 2 * _nodeHPad;
          final double h =
              _subjectLabels[j].height +
              _titleCaptionGap +
              _subjectCaptions[j].height +
              2 * _nodeHPad;
          final double cy = lowerTop + (j + 0.5) * lowerH / math.max(nS, 1);
          final double cx = width - _pad - w / 2;
          return Rect.fromCenter(center: Offset(cx, cy), width: w, height: h);
        }(),
    ];
  }

  TextPainter _label(String text, double maxWidth, TextStyle style) =>
      TextPainter(
        text: TextSpan(text: text, style: style),
        textDirection: TextDirection.ltr,
        maxLines: 1,
        ellipsis: '…',
      )..layout(maxWidth: math.max(1, maxWidth));

  @override
  void paint(Canvas canvas, Size size) {
    _paintEdges(canvas);
    _paintHubs(canvas);
    _paintPeople(canvas);
    _paintSubjects(canvas);
  }

  void _paintEdges(Canvas canvas) {
    final Paint outbox = Paint()
      ..color = CoverageMapPaint.outboxEdge
      ..style = PaintingStyle.stroke
      ..strokeWidth = CoverageMapPaint.outboxStroke;
    final Paint forward = Paint()
      ..color = CoverageMapPaint.forwardEdge
      ..style = PaintingStyle.stroke
      ..strokeWidth = CoverageMapPaint.forwardStroke;
    for (final (int, int) e in model.outboxEdges) {
      if (e.$1 >= _personDots.length || e.$2 >= _hubRects.length) continue;
      final Offset from = _personDots[e.$1];
      final Rect hub = _hubRects[e.$2];
      canvas.drawLine(from, Offset(hub.center.dx, hub.bottom), outbox);
    }
    for (final (int, int) e in model.forwardEdges) {
      if (e.$1 >= _personDots.length || e.$2 >= _subjectRects.length) {
        continue;
      }
      final Offset from = _personDots[e.$1];
      final Rect subject = _subjectRects[e.$2];
      canvas.drawLine(
        Offset(from.dx + _dotRadius + 1, from.dy),
        Offset(subject.left - 1, subject.center.dy),
        forward,
      );
    }
  }

  void _paintHubs(Canvas canvas) {
    for (int i = 0; i < model.relays.length; i++) {
      final CoverageMapRelay relay = model.relays[i];
      final Rect rect = _hubRects[i];
      final TextPainter label = _hubLabels[i];
      final Color stroke = switch (relay.state) {
        CoverageRelayState.serving => CoverageMapPaint.relayServing,
        CoverageRelayState.degraded => CoverageMapPaint.relayDegraded,
        CoverageRelayState.idle => CoverageMapPaint.relayIdle,
        CoverageRelayState.off => CoverageMapPaint.relayOff,
      };
      final RRect rrect = RRect.fromRectAndRadius(
        rect,
        const Radius.circular(4),
      );
      canvas.drawRRect(rrect, Paint()..color = HyfaeTokens.surfaceHighest);
      final Paint border = Paint()
        ..color = stroke
        ..style = PaintingStyle.stroke
        ..strokeWidth = relay.state == CoverageRelayState.serving ? 1.5 : 1;
      if (relay.state == CoverageRelayState.off) {
        // The off verdict is the user's own act; a dashed border keeps it
        // quiet but present, and the glyph below names it a third time.
        CoverageMapGlyphs.drawDashedRRect(canvas, rrect, border);
      } else {
        canvas.drawRRect(rrect, border);
      }
      // Glyph + label, left-aligned inside the hub. The glyph carries the
      // state a second time, so the border hue never works alone.
      final Offset glyphCenter = Offset(
        rect.left + _nodeHPad + 3,
        rect.center.dy,
      );
      CoverageMapGlyphs.drawRelayGlyph(canvas, relay.state, glyphCenter);
      label.paint(
        canvas,
        Offset(rect.left + _nodeHPad + 10, rect.center.dy - label.height / 2),
      );
    }
  }

  void _paintPeople(Canvas canvas) {
    for (int i = 0; i < model.people.length; i++) {
      final Offset dot = _personDots[i];
      CoverageMapGlyphs.drawPersonDot(canvas, dot);
      final TextPainter label = _personLabels[i];
      label.paint(
        canvas,
        Offset(dot.dx + _dotRadius + _labelDotGap, dot.dy - label.height - 2),
      );
      final TextPainter caption = _personCaptions[i];
      if (caption.plainText.isNotEmpty) {
        caption.paint(
          canvas,
          Offset(
            dot.dx + _dotRadius + _labelDotGap,
            dot.dy + _titleCaptionGap - 2,
          ),
        );
      }
    }
  }

  void _paintSubjects(Canvas canvas) {
    for (int i = 0; i < model.subjects.length; i++) {
      final Rect rect = _subjectRects[i];
      final RRect rrect = RRect.fromRectAndRadius(
        rect,
        const Radius.circular(10),
      );
      canvas.drawRRect(rrect, Paint()..color = HyfaeTokens.surfaceHighest);
      canvas.drawRRect(
        rrect,
        Paint()
          ..color = HyfaeTokens.outline
          ..style = PaintingStyle.stroke
          ..strokeWidth = 0.5,
      );
      final TextPainter label = _subjectLabels[i];
      label.paint(canvas, Offset(rect.left + _nodeHPad, rect.top + _nodeHPad));
      _subjectCaptions[i].paint(
        canvas,
        Offset(
          rect.left + _nodeHPad,
          rect.top + _nodeHPad + label.height + _titleCaptionGap,
        ),
      );
    }
  }

  @override
  bool shouldRepaint(CoverageMapPainter oldDelegate) =>
      oldDelegate.width != width || oldDelegate.model != model;
}

/// The glyph and dot drawing the canvas and the legend sheet share, so a
/// legend row explains exactly the mark the canvas drew.
abstract final class CoverageMapGlyphs {
  static void drawRelayGlyph(
    Canvas canvas,
    CoverageRelayState state,
    Offset center,
  ) {
    final Color color = switch (state) {
      CoverageRelayState.serving => CoverageMapPaint.relayServing,
      CoverageRelayState.degraded => CoverageMapPaint.relayDegraded,
      CoverageRelayState.idle => CoverageMapPaint.relayIdle,
      CoverageRelayState.off => CoverageMapPaint.relayOff,
    };
    switch (state) {
      case CoverageRelayState.serving:
      case CoverageRelayState.idle:
        // Filled dot = connected and serving; hollow = known but not
        // connected. Shape carries the difference, color repeats it.
        drawDot(
          canvas,
          center,
          3,
          color,
          filled: state == CoverageRelayState.serving,
        );
      case CoverageRelayState.degraded:
        drawExclamation(canvas, center, color);
      case CoverageRelayState.off:
        drawPowerOff(canvas, center, color);
    }
  }

  static void drawDot(
    Canvas canvas,
    Offset center,
    double radius,
    Color color, {
    required bool filled,
  }) {
    final Paint paint = Paint()
      ..color = color
      ..style = filled ? PaintingStyle.fill : PaintingStyle.stroke
      ..strokeWidth = 1.2;
    canvas.drawCircle(center, radius, paint);
  }

  /// The person node's mark: a small neutral dot. Presence is carried by
  /// the AGE caption, never by a hue — there is no "online" color on this
  /// map.
  static void drawPersonDot(Canvas canvas, Offset center) {
    drawDot(canvas, center, 4, HyfaeTokens.textSecondary, filled: true);
  }

  static void drawExclamation(Canvas canvas, Offset center, Color color) {
    final Paint paint = Paint()
      ..color = color
      ..strokeWidth = 1.6
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round;
    canvas.drawLine(
      Offset(center.dx, center.dy - 3.2),
      Offset(center.dx, center.dy + 0.4),
      paint,
    );
    canvas.drawCircle(
      Offset(center.dx, center.dy + 3.2),
      0.9,
      Paint()..color = color,
    );
  }

  static void drawPowerOff(Canvas canvas, Offset center, Color color) {
    final Paint paint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.2;
    // A circle with a gap at the top and a vertical bar through it — the
    // conventional power-off mark, drawn so the legend and the hub show
    // the same shape.
    canvas.drawArc(
      Rect.fromCircle(center: center, radius: 3.4),
      -math.pi / 2 + 0.55,
      2 * math.pi - 1.1,
      false,
      paint,
    );
    canvas.drawLine(
      Offset(center.dx, center.dy - 4.6),
      Offset(center.dx, center.dy - 0.6),
      paint,
    );
  }

  /// Dashed outline for the user-switched-off hub: the shape says "off"
  /// before any color does.
  static void drawDashedRRect(Canvas canvas, RRect rrect, Paint paint) {
    final Path path = Path()..addRRect(rrect);
    for (final PathMetric metric in path.computeMetrics()) {
      double d = 0;
      while (d < metric.length) {
        final double end = math.min(d + 3, metric.length);
        canvas.drawPath(metric.extractPath(d, end), paint);
        d += 6;
      }
    }
  }
}
