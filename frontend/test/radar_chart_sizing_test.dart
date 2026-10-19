import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/widgets/radar_chart.dart';

/// The radar's canvas is derived from its container, and this is the gate for
/// that claim.
///
/// The defect was a constant. `RadarChart` drew into `Size(220, 220)` no matter
/// what it was given, which was harmless until the same file was changed to let
/// the axis labels win the collision with the polygon (they are laid out first
/// and the polygon takes what is left — correct, because a clipped word is worse
/// than a smaller chart). Once the labels were authoritative, the fixed 220 was
/// the thing silently paying: on a 360dp card the widest axis word reserves
/// ~78px a side and cannot wrap (a tag is one token; wrapping it means cutting
/// it), so the radius fell to ~32px — 15% of the box. At that radius 0.72
/// against 0.58 against 0.40 draws as an equilateral ornament: the polygon
/// cannot show the only thing it exists to show, and the per-axis numbers next
/// to it quietly become the whole message.
///
/// Nothing in the suite could see that. It is not a contrast pair, not a token,
/// not an overflow, not a finder — the widget rendered, laid out, and painted a
/// shape that was simply too small to mean anything. Only the two assertions
/// below would have caught it, and they existed nowhere: that the canvas is the
/// card's width, and that it is not a constant.
void main() {
  const List<RadarAxis> axes = <RadarAxis>[
    RadarAxis(label: '#cultivation', value: 0.72, peersCaption: '3 friends'),
    RadarAxis(label: '#identification', value: 0.58, peersCaption: '4 friends'),
    RadarAxis(label: '#mycology', value: 0.40, peersCaption: '2 friends'),
  ];

  /// Pumps the chart inside a card [width] wide, the way the profile card does
  /// it: a `Center` around the chart, inside a fixed-width box.
  ///
  /// The `Center` is not decoration and its absence was this file's first bug.
  /// `SizedBox(width: X, child: RadarChart(...))` hands the child a TIGHT width
  /// of X, and `CustomPaint` obeys tight constraints over its own `size` — so
  /// the box measured X whatever the widget decided, and the first two
  /// assertions below passed without testing anything (300 == 300, by the
  /// wrapper). The third case is what caught it: at 900 it reported 800, the
  /// viewport, not the 320 cap. A widget test whose harness pins the number it
  /// then asserts is the same trap as a ratchet nobody re-measures — green in
  /// both directions.
  Future<void> pumpAtWidth(WidgetTester tester, double width) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SizedBox(
            width: width,
            child: Center(
              child: RadarChart(axes: axes), // as in profile_screen.dart
            ),
          ),
        ),
      ),
    );
  }

  testWidgets('the canvas takes the width it is given', (tester) async {
    await pumpAtWidth(tester, 300);
    // The card's width, not a literal: 300dp of card is ~72px of radius
    // instead of the ~32 the constant produced.
    expect(tester.getSize(find.byType(RadarChart)).width, 300);
    // NOT the same as the width. This assertion used to read `300`, i.e. it
    // pinned the square — and the square was the second defect in this file:
    // the radius is bound by the WIDTH (the widest axis word reserves ~86px a
    // side), so on a 320 canvas the labels needed ~30px of the height and the
    // remaining ~70px of the square was empty card, twice over (above and
    // below). A chart whose ink is a cross, boxed as a square, reads on the
    // artifact as a component that failed to finish loading. The height is the
    // ink's own extent now, so it is shorter than the width and neither number
    // is declared.
    //
    // Read the number as what it is measured with: this suite draws in Ahem,
    // where every glyph is a 1em square, so "#identification" is 165px wide and
    // the radius is pinned at its floor by words that are half the canvas. The
    // shipped geometry — Inter, ~half the width, a 74px radius — is the thing
    // `profile_person_reputation.png` shows. What this assertion can pin here is
    // the shape of the bug: the box used to be as tall as it was wide, and now
    // it is not.
    final double height = tester.getSize(find.byType(RadarChart)).height;
    expect(height, isNot(300));
    // And it is not a different constant either — the same chart in a narrower
    // card measures a different height, because both numbers come out of one
    // layout pass rather than out of a literal. (Which way it moves depends on
    // the font: under Ahem the narrow card wraps the captions to more lines and
    // gets TALLER. Direction is not the claim; derivation is.)
    await pumpAtWidth(tester, 224);
    expect(tester.getSize(find.byType(RadarChart)).height, isNot(height));
  });

  testWidgets('a taller label lengthens the canvas, it does not shrink the '
      'polygon', (tester) async {
    // The claim the derived height buys, and the reason the square was not
    // merely ugly. While the canvas was a square, height was a SECOND binding
    // constraint on the radius: `min(width-bound, height-bound)`. A label that
    // wrapped to a third line — three-line labels are normal, since tags are
    // user text and the caption line is a sentence — therefore took pixels out
    // of the chart, silently, on whatever screen the copy happened to need
    // them. Now the labels can only ever spend height, so the radius (which
    // the width sets) survives them.
    Future<double> heightOf(List<RadarAxis> axisSet, double width) async {
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: SizedBox(
              width: width,
              child: Center(child: RadarChart(axes: axisSet)),
            ),
          ),
        ),
      );
      return tester.getSize(find.byType(RadarChart)).height;
    }

    const List<RadarAxis> wideLabels = <RadarAxis>[
      RadarAxis(label: '#cultivation', value: 0.72, peersCaption: '12 friends'),
      RadarAxis(
        label: '#identification',
        value: 0.58,
        peersCaption: 'a dozen collaborators',
      ),
      RadarAxis(label: '#mycology', value: 0.40, peersCaption: '2 friends'),
    ];

    final double tall = await heightOf(wideLabels, 300);
    final double short = await heightOf(axes, 300);
    // The longer copy costs the CARD height…
    expect(tall, greaterThan(short));
    // …and costs the chart nothing: the width, which is what the radius is
    // derived from, is the same 300 in both cases by construction.
    expect(tester.getSize(find.byType(RadarChart)).width, 300);
    expect(tester.takeException(), isNull);
  });

  testWidgets('the box follows the spokes, not the rim the spokes could have '
      'reached', (tester) async {
    // Same labels, three axes against four. The triangle's two lower spokes
    // point ±30° down from horizontal, so they stop at HALF the radius, while a
    // four-axis chart has a spoke pointing straight down that reaches the rim.
    // The canvas therefore has to be shorter for three axes — and the gap is
    // 0.5 * radius, which is the half-radius of card the six-axis-bounded box
    // used to leave under the bottom labels on the profile artifact (60dp
    // measured, all of it at the bottom, none of it at the top).
    //
    // Labels are one character here on purpose: they cannot wrap in any font,
    // so every label in both sets has the same height and the difference below
    // is geometry rather than typography. That makes the assertion true under
    // Ahem, which is the only way this file can claim anything about direction.
    Future<double> heightWith(List<RadarAxis> axisSet) async {
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: SizedBox(
              width: 300,
              child: Center(child: RadarChart(axes: axisSet)),
            ),
          ),
        ),
      );
      return tester.getSize(find.byType(RadarChart)).height;
    }

    List<RadarAxis> axesOf(int n) => <RadarAxis>[
      for (int i = 0; i < n; i++)
        RadarAxis(label: String.fromCharCode(0x61 + i), value: 0.5),
    ];

    final double three = await heightWith(axesOf(3));
    final double four = await heightWith(axesOf(4));
    expect(three, lessThan(four));
    // And the width is unaffected either way — the spokes spend height, not the
    // axis the radius is derived from.
    expect(tester.getSize(find.byType(RadarChart)).width, 300);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a narrower card gets a narrower chart, never an overflow', (
    tester,
  ) async {
    await pumpAtWidth(tester, 224); // the 280dp card's inner width
    expect(tester.getSize(find.byType(RadarChart)).width, 224);
    expect(tester.takeException(), isNull);
    // Recorded, not fixed: at 224 the widest label still leaves a small radius.
    // The per-axis value and caption lines carry the figures there, and the
    // alternative — a wider canvas — overflows the width the shot exists to
    // test. Shrinking the caption is not on the table: 11px is the floor.
  });

  testWidgets('the cap holds when there is room to spare', (tester) async {
    await pumpAtWidth(tester, 900);
    expect(tester.getSize(find.byType(RadarChart)).width, 320);
  });

  testWidgets('an unbounded width falls back to the cap instead of throwing', (
    tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: RadarChart(axes: axes),
          ),
        ),
      ),
    );
    expect(tester.getSize(find.byType(RadarChart)).width, 320);
    expect(tester.takeException(), isNull);
  });
}
