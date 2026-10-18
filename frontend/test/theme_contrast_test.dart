// WCAG 2.1 contrast over the REAL token values (docs/agents/
// design-doctrine.md). The kit's browser gate measures computed CSS
// styles; Flutter renders to canvas, so the honest equivalent is the
// math itself — every color IS a token, so the pair ratios are exact,
// deterministic, and reproducible without a browser. Every number
// printed by this test is measured, never asserted from memory.
//
// Policy (the doctrine's "verify every state" applied to pairs):
// * content text — anything the user reads as information — must hold
//   4.5:1 (AA for normal text) on every surface it renders on;
// * the dim tiers below AA are recorded as MEASURED deviations, printed
//   every run so they stay visible, and listed in the doctrine's
//   deviations ledger. They are not silently passed.
import 'dart:math' as math;

import 'package:flutter/painting.dart' show Color;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/theme/hyfae_tokens.dart';

/// WCAG 2.1 relative luminance (https://www.w3.org/TR/WCAG21/#dfn-
/// relative-luminance), computed in sRGB linear space.
double _luminance(Color c) {
  double lin(int channel) {
    final double s = channel / 255;
    return s <= 0.04045
        ? s / 12.92
        : math.pow((s + 0.055) / 1.055, 2.4) as double;
  }

  int channel(Color c, double Function(Color) component) =>
      (component(c) * 255.0).round() & 0xff;

  return 0.2126 * lin(channel(c, (Color c) => c.r)) +
      0.7152 * lin(channel(c, (Color c) => c.g)) +
      0.0722 * lin(channel(c, (Color c) => c.b));
}

/// WCAG 2.1 contrast ratio (1..21).
double _ratio(Color a, Color b) {
  final double la = _luminance(a);
  final double lb = _luminance(b);
  final double hi = math.max(la, lb);
  final double lo = math.min(la, lb);
  return (hi + 0.05) / (lo + 0.05);
}

void main() {
  final Map<String, Color> surfaces = <String, String>{
    'bg': 'bg',
    'surface': 'surface',
    'surfaceHigh': 'surfaceHigh',
    'surfaceHighest': 'surfaceHighest',
    'spore': 'spore',
  }.map((String k, String v) => MapEntry<String, Color>(k, _c(v)));

  group('content text holds AA (>= 4.5:1) on every surface it renders on', () {
    // textPrimary is the reading tier: body copy, headings, post
    // content. It renders on every surface.
    for (final MapEntry<String, Color> s in surfaces.entries) {
      test('textPrimary on ${s.key}', () {
        final double r = _ratio(HyfaeTokens.textPrimary, s.value);
        expect(r, greaterThanOrEqualTo(4.5), reason: 'measured $r:1');
      });
    }

    // textSecondary renders body-level secondary copy (bodySmall,
    // captions) on the two page surfaces: bg (the screen behind lists)
    // and surface (sheets' own background where present).
    test('textSecondary on bg', () {
      final double r = _ratio(HyfaeTokens.textSecondary, _c('bg'));
      expect(r, greaterThanOrEqualTo(4.5), reason: 'measured $r:1');
    });

    // accent is text too — labels, active chips, the Follow buttons'
    // wording — on the surfaces those render on. The screenshot pass
    // added spore: tag chips and section headers put accent text on
    // that raised surface everywhere (the test computes the real
    // ratio; it lands right at the AA line, which is exactly why it
    // needs pinning).
    for (final String name in <String>[
      'bg',
      'surface',
      'surfaceHigh',
      'spore',
    ]) {
      test('accent on $name', () {
        final double r = _ratio(HyfaeTokens.accent, _c(name));
        expect(r, greaterThanOrEqualTo(4.5), reason: 'measured $r:1');
      });
    }

    // FilledButton: accent background, bg foreground.
    test('bg (button label) on accent (button surface)', () {
      final double r = _ratio(_c('bg'), HyfaeTokens.accent);
      expect(r, greaterThanOrEqualTo(4.5), reason: 'measured $r:1');
    });

    // The notification center's preview line, on the surface it now
    // renders on. The screenshot pass found it wearing `textMuted` (=
    // textTertiary, the decoration tier) ON TOP OF an `accentGlow` band;
    // both halves of that measured below AA (printed in the deviations
    // group below), which is why the tier moved up and the band went.
    test('textSecondary on surface (notification preview)', () {
      final double r = _ratio(HyfaeTokens.textSecondary, _c('surface'));
      expect(r, greaterThanOrEqualTo(4.5), reason: 'measured $r:1');
    });

    // The tier a line of copy may wear is a function of the FILL it lands
    // on, not of how important the author felt about it. The screenshot
    // pass over the sheets found the same mistake three times over (menu
    // tile subtitles, subscription counts, the tag browser's scope
    // sentence, the wiki teaser excerpt, the post card's language flag and
    // edition count): copy written as "secondary" on a surface where the
    // secondary tier does not hold, answered by dropping to the decoration
    // tier, which produced text no one can read. Both halves are pinned
    // here so the next one is a decision with numbers, not a reflex.
    test('the tiers, per fill: what each one is worth where it lands', () {
      final Color sheetOld = _c('surfaceHigh'); // the sheets' old fill
      final Color sheetNew = _c('surface'); // the fill they use now
      final Color card = _c('surfaceHigh'); // cards, input fills, menu tiles
      final Color chip = _c('spore'); // the language flag's pill
      for (final MapEntry<String, Color> e in <String, Color>{
        'sheet (was surfaceHigh)': sheetOld,
        'sheet (now surface)': sheetNew,
        'card': card,
        'chip (spore)': chip,
      }.entries) {
        // ignore: avoid_print
        print(
          'on ${e.key}: tertiary ${_ratio(HyfaeTokens.textTertiary, e.value).toStringAsFixed(2)}:1'
          ' secondary ${_ratio(HyfaeTokens.textSecondary, e.value).toStringAsFixed(2)}:1'
          ' primary ${_ratio(HyfaeTokens.textPrimary, e.value).toStringAsFixed(2)}:1',
        );
      }
      // The claim the sheet fill rests on: the secondary tier is a page
      // tier, not a raised-card tier. Reverting the sheets to surfaceHigh
      // would put every caption line in them under AA by construction.
      expect(
        _ratio(HyfaeTokens.textSecondary, sheetNew),
        greaterThanOrEqualTo(4.5),
        reason: 'the sheets are painted surface so captions clear AA',
      );
      expect(
        _ratio(HyfaeTokens.textSecondary, sheetOld),
        lessThan(4.5),
        reason: 'the fill the sheets left is where the defect came from',
      );
      // And the claim the raised-fill fixes rest on: on a card or a chip,
      // the only tier that holds is the reading tier. Nothing moved to
      // textSecondary on those fills was ever a fix, which is why the menu
      // subtitle and the language flag shipped at primary instead.
      expect(
        _ratio(HyfaeTokens.textPrimary, card),
        greaterThanOrEqualTo(4.5),
        reason: 'menu subtitles and the edition count land on a card fill',
      );
      expect(
        _ratio(HyfaeTokens.textPrimary, chip),
        greaterThanOrEqualTo(4.5),
        reason: 'the language flag lands on spore',
      );
      expect(
        _ratio(HyfaeTokens.textSecondary, chip),
        lessThan(4.5),
        reason:
            'the reflex tier for content is not enough on spore either, '
            'so the flag is not "one tier dimmer than the timestamp", it '
            'is legible or it is not',
      );
    });

    // The compass axis labels sit on a background the USER MOVES: the grid
    // tints the marker's quadrant red or accent, so measuring them against
    // the bare card would be measuring a state that is only on screen for an
    // instant. These are the alphas `_quadrantTint` actually reaches at the
    // ends of its range (red 0.15 at y = -1, accent 0.12 at y = +1) over the
    // post card's own surfaceHigh — i.e. the worst the drag can produce.
    test('compass axis labels hold AA on both quadrant tints', () {
      final Color redTint = _over(
        HyfaeTokens.red.withValues(alpha: 0.15),
        _c('surfaceHigh'),
      );
      final Color accentTint = _over(
        HyfaeTokens.accent.withValues(alpha: 0.12),
        _c('surfaceHigh'),
      );
      // The tier they shipped in (textMuted == textTertiary, at fontSize 8).
      final double shipped = _ratio(HyfaeTokens.textTertiary, redTint);
      final double secondaryHigh = _ratio(HyfaeTokens.textSecondary, redTint);
      final double secondaryLow = _ratio(HyfaeTokens.textSecondary, accentTint);
      final double primaryHigh = _ratio(HyfaeTokens.textPrimary, redTint);
      final double primaryLow = _ratio(HyfaeTokens.textPrimary, accentTint);
      // ignore: avoid_print
      print('red 15% over surfaceHigh blends to ${_hex(redTint)}');
      // ignore: avoid_print
      print('accent 12% over surfaceHigh blends to ${_hex(accentTint)}');
      // ignore: avoid_print
      print(
        'compass labels as shipped (textTertiary on red): '
        '${shipped.toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'compass labels in textSecondary: '
        '${secondaryHigh.toStringAsFixed(2)}:1 on red, '
        '${secondaryLow.toStringAsFixed(2)}:1 on accent',
      );
      // ignore: avoid_print
      print(
        'compass labels in textPrimary: '
        '${primaryHigh.toStringAsFixed(2)}:1 on red, '
        '${primaryLow.toStringAsFixed(2)}:1 on accent',
      );
      // The shipped pairing was broken; pinned so it cannot be reintroduced
      // from memory ("it looked fine in the screenshot").
      expect(
        shipped,
        lessThan(4.5),
        reason: 'the old legend color must stay measured, not remembered',
      );
      // The tier the labels use now is the one that clears AA on BOTH
      // composites, which is the point of measuring the tint rather than the
      // card: textSecondary clears neither, so the legend could not stay
      // there just because it is the usual content tier.
      expect(
        primaryHigh,
        greaterThanOrEqualTo(4.5),
        reason: 'the quality axis legend must stay readable while dragging',
      );
      expect(
        primaryLow,
        greaterThanOrEqualTo(4.5),
        reason: 'the agreement axis legend must stay readable while dragging',
      );
    });
  });

  group('recorded deviations (measured, printed, never silently passed)', () {
    // The doctrine's deviations ledger, as numbers. These run WITHOUT an
    // AA assertion on purpose: the values are design decisions recorded
    // in docs/agents/design-doctrine.md. They print on every run so
    // drift is visible; a change here is a palette decision, not a test
    // flake.
    test('the dim tiers, measured', () {
      // ignore: avoid_print
      print(
        'textSecondary on surfaceHigh: '
        '${_ratio(HyfaeTokens.textSecondary, _c('surfaceHigh')).toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'textSecondary on spore: '
        '${_ratio(HyfaeTokens.textSecondary, _c('spore')).toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'textTertiary on bg: '
        '${_ratio(HyfaeTokens.textTertiary, _c('bg')).toStringAsFixed(2)}:1',
      );
      // The floor: decoration tier it may be, but it must stay above
      // 1.5:1 — below that it is not dim, it is invisible.
      expect(
        _ratio(HyfaeTokens.textTertiary, _c('bg')),
        greaterThan(1.5),
        reason: 'the decoration tier must remain at least perceivable',
      );
    });

    // Translucent composites ARE measurable: a solid translucent token
    // over an opaque surface is a source-over blend, and Flutter
    // rasterizes it in sRGB, so the blended color is exactly what the
    // user sees. The doctrine's deviations ledger used to wave these
    // off as needing manual review; this is the review, in numbers.
    test('what the notification unread band cost, measured', () {
      final Color band = _over(HyfaeTokens.accentGlow, _c('surface'));
      // ignore: avoid_print
      print(
        'accentGlow over surface blends to '
        '#${(band.r * 255).round().toRadixString(16).padLeft(2, '0')}'
        '${(band.g * 255).round().toRadixString(16).padLeft(2, '0')}'
        '${(band.b * 255).round().toRadixString(16).padLeft(2, '0')}',
      );
      // The preview line as it shipped: the decoration tier on the band.
      final double old = _ratio(HyfaeTokens.textTertiary, band);
      // The tier that replaced it, still on the band.
      final double kept = _ratio(HyfaeTokens.textSecondary, band);
      // ignore: avoid_print
      print(
        'textTertiary on that band (the old preview): ${old.toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'textSecondary on that band (would-be fix): ${kept.toStringAsFixed(2)}:1',
      );
      // Neither reaches AA, so no text color rescues the band: the band
      // itself was the defect. That is the assertion worth keeping.
      expect(
        old,
        lessThan(4.5),
        reason: 'the shipped pairing must stay measured, not remembered',
      );
      expect(
        kept,
        lessThan(4.5),
        reason:
            'if a future palette makes the band readable, that is a '
            'deliberate decision to bring it back, not a silent one',
      );
    });

    // `accentDim` is the SELECTED state of the chip idiom (compose's
    // language/tags/mention chips, the submit chip, the active tag chip),
    // and the label on it was `accent` — a pair this file had never
    // measured, because every other accent case is measured against a
    // SURFACE token. Unlike accentGlow it is opaque, so no compositing:
    // #4A6836 is exactly what the user sees. Nothing in the harness showed
    // it either: every compose artifact photographs the EMPTY composer, so
    // the selected/enabled state — the only state a submission happens in
    // — was never on screen to be judged.
    test('the selected chip: accent label on accentDim, measured', () {
      const Color chip = HyfaeTokens.accentDim;
      final double accent = _ratio(HyfaeTokens.accent, chip);
      final double secondary = _ratio(HyfaeTokens.textSecondary, chip);
      final double onChipDark = _ratio(_c('bg'), chip);
      final double primary = _ratio(HyfaeTokens.chipLabelSelected, chip);
      // ignore: avoid_print
      print('accentDim is ${_hex(chip)} (opaque, not a tint)');
      // ignore: avoid_print
      print(
        'label on a selected chip: accent ${accent.toStringAsFixed(2)}:1, '
        'textSecondary ${secondary.toStringAsFixed(2)}:1, '
        'bg ${onChipDark.toStringAsFixed(2)}:1, '
        'chipLabelSelected ${primary.toStringAsFixed(2)}:1',
      );
      // The shipped pairing. Under AA by a margin no rounding argument
      // closes, which is why the label tier moved (and why the dark label
      // the button idiom uses elsewhere does not work here either).
      expect(
        accent,
        lessThan(4.5),
        reason: 'the selected chip label must stay measured, not remembered',
      );
      expect(
        onChipDark,
        lessThan(4.5),
        reason:
            '"use the button pairing" is not a fix on this fill: the chip '
            'stays mid-tone, so it needs the light label, not a dark one',
      );
      // The tier the selected chips use now.
      expect(
        primary,
        greaterThanOrEqualTo(4.5),
        reason: 'a selected control must be readable while it is selected',
      );

      // The sibling pairing, checked so the fix stops at the real boundary
      // instead of sweeping every accent-on-accent in sight: the
      // `accentGlow` chips (12%, translucent — wiki's bound-post pill, the
      // context picker's selected row) carry the same accent label on a
      // paler version of the same idea.
      final Color glowChip = _over(HyfaeTokens.accentGlow, _c('surfaceHigh'));
      final double glowAccent = _ratio(HyfaeTokens.accent, glowChip);
      // ignore: avoid_print
      print('accentGlow over surfaceHigh blends to ${_hex(glowChip)}');
      // ignore: avoid_print
      print('accent label on a glow chip: ${glowAccent.toStringAsFixed(2)}:1');
      expect(
        glowAccent,
        greaterThanOrEqualTo(4.5),
        reason:
            'the glow chips stay as they are, and this is the number that '
            'says why - a sweep that "fixed" them would have been noise',
      );
    });
  });
}

/// `#rrggbb`, for the numbers this test prints.
String _hex(Color c) =>
    '#${(c.r * 255).round().toRadixString(16).padLeft(2, '0')}'
    '${(c.g * 255).round().toRadixString(16).padLeft(2, '0')}'
    '${(c.b * 255).round().toRadixString(16).padLeft(2, '0')}';

/// Source-over composite of a translucent color over an opaque one.
Color _over(Color fg, Color bg) {
  final double a = fg.a;
  double chan(double Function(Color) f) => (a * f(fg) + (1 - a) * f(bg)) * 255;
  return Color.fromARGB(
    0xff,
    chan((Color c) => c.r).round(),
    chan((Color c) => c.g).round(),
    chan((Color c) => c.b).round(),
  );
}

Color _c(String name) {
  switch (name) {
    case 'bg':
      return HyfaeTokens.bg;
    case 'surface':
      return HyfaeTokens.surface;
    case 'surfaceHigh':
      return HyfaeTokens.surfaceHigh;
    case 'surfaceHighest':
      return HyfaeTokens.surfaceHighest;
    case 'spore':
      return HyfaeTokens.spore;
  }
  throw ArgumentError('unknown surface $name');
}
