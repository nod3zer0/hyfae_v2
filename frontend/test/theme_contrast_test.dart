// WCAG 2.1 contrast over the REAL token values (docs/agents/
// design-doctrine.md). The kit's browser gate measures computed CSS
// styles; Flutter renders to canvas, so the honest equivalent is the
// math itself — every color IS a token, so the pair ratios are exact,
// deterministic, and reproducible without a browser. Every number
// printed by this test is measured, never asserted from memory.
//
// Policy (the doctrine's "verify every state" applied to pairs):
// * content text — anything the user reads as information — must hold
//   4.5:1 (AA for normal text) on EVERY surface it renders on, which is
//   what makes a tier a tier rather than a colour that happens to work on
//   the page behind a list;
// * a tier allowed to sit below AA is the decoration tier only, and it is
//   recorded as a MEASURED deviation, printed every run so it stays
//   visible, and listed in the doctrine's deviations ledger. It is not
//   silently passed, and nothing may be moved into it to save ink.
import 'dart:math' as math;

import 'package:flutter/material.dart'
    show
        BottomSheetThemeData,
        NavigationBarThemeData,
        NavigationRailThemeData,
        TextTheme,
        ThemeData,
        TextStyle,
        WidgetState;
import 'package:flutter/painting.dart' show Color;
import 'package:flutter_test/flutter_test.dart';
// app_theme.dart re-exports the tokens, so the two names this file needs
// from it are listed explicitly: the token file stays the visible source of
// the values under test, and AppTheme is here only as the object whose
// composed pairs are checked at the end.
import 'package:frontend/shared/theme/app_theme.dart'
    show AppTheme, HyfaeColors;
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

    // The secondary content tier renders on EVERY surface, because it is
    // the tier captions, subtitles and counts use and those live on cards
    // and sheets as much as on pages. It used to clear only the two lowest
    // (4.96 on bg, 4.62 on surface) while failing the three raised ones
    // (4.30 / 3.97 / 3.39) - which is the same thing as having no secondary
    // tier for cards at all, so each screen either hand-moved its captions
    // up to the primary tier or shipped sub-AA copy. The token moved
    // instead, and all five are asserted now: a tier that works only on the
    // page behind a list is not a content tier.
    for (final MapEntry<String, Color> s in surfaces.entries) {
      test('textSecondary on ${s.key}', () {
        final double r = _ratio(HyfaeTokens.textSecondary, s.value);
        // ignore: avoid_print
        print('textSecondary on ${s.key}: ${r.toStringAsFixed(2)}:1');
        expect(
          r,
          greaterThanOrEqualTo(4.5),
          reason: 'measured $r:1 on ${s.key}',
        );
      });
    }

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

    // (The notification center's preview line, which the first screenshot
    // pass found wearing textMuted on an accentGlow band, is the `surface`
    // case of the loop above; the band itself is measured in the
    // deviations group.)

    // The tier a line of copy may wear is a function of the FILL it lands
    // on, not of how important the author felt about it. The screenshot
    // pass over the sheets found the same mistake three times over (menu
    // tile subtitles, subscription counts, the tag browser's scope
    // sentence, the wiki teaser excerpt, the post card's language flag and
    // edition count): copy written as "secondary" on a surface where the
    // secondary tier does not hold, answered by dropping to the decoration
    // tier, which produced text no one can read. Both halves are pinned
    // here so the next one is a decision with numbers, not a reflex.
    // This table used to be the evidence that the secondary tier was a
    // PAGE tier (AA on bg/surface only) and that a raised fill therefore
    // had exactly one usable tier. That is what each screen was built
    // against, and it is why a dozen caption sites got hand-lifted to the
    // reading tier. The palette decision moved the tier instead of keeping
    // the per-screen workarounds, so the same table now prints a different
    // world: secondary clears every fill, which is the minimum a tier
    // called "content" has to do. The tertiary column is untouched, and is
    // still the numeric form of "never put copy you must READ in
    // textTertiary".
    test('the tiers, per fill: what each one is worth where it lands', () {
      final Color sheet = _c('surface'); // the sheets' fill
      final Color card = _c('surfaceHigh'); // cards, input fills, menu tiles
      final Color tallest = _c('surfaceHighest'); // the highest fill in the app
      final Color chip = _c('spore'); // the language flag's pill
      for (final MapEntry<String, Color> e in <String, Color>{
        'sheet (surface)': sheet,
        'card': card,
        'card (tallest)': tallest,
        'chip (spore)': chip,
      }.entries) {
        // ignore: avoid_print
        print(
          'on ${e.key}: tertiary ${_ratio(HyfaeTokens.textTertiary, e.value).toStringAsFixed(2)}:1'
          ' secondary ${_ratio(HyfaeTokens.textSecondary, e.value).toStringAsFixed(2)}:1'
          ' primary ${_ratio(HyfaeTokens.textPrimary, e.value).toStringAsFixed(2)}:1',
        );
        // A caption site should not have to know which surface it landed
        // on to be readable. If this fails, someone darkened the tier back
        // into a page-only colour and every card caption is sub-AA again.
        expect(
          _ratio(HyfaeTokens.textSecondary, e.value),
          greaterThanOrEqualTo(4.5),
          reason:
              'secondary copy on ${e.key} must read without a per-screen lift',
        );
        // The other half: the decoration tier stays under AA on every
        // fill, so "dim" keeps meaning "optional".
        expect(
          _ratio(HyfaeTokens.textTertiary, e.value),
          lessThan(4.5),
          reason:
              'if the decoration tier clears AA, it stops being decoration '
              'and this table stops meaning what it says',
        );
      }
      // The reading tier holds everywhere too, and remains the only choice
      // on a composite the user moves (the compass case below).
      for (final Color fill in <Color>[card, chip]) {
        expect(
          _ratio(HyfaeTokens.textPrimary, fill),
          greaterThanOrEqualTo(4.5),
          reason: 'the reading tier must hold on every fill',
        );
      }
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
      // The figure the third pass actually decided on: the reflex tier as it
      // existed BEFORE the palette moved. Printed rather than paraphrased,
      // because the doctrine quotes 3.76/3.58 as the measurement that settled
      // that legend, and a number quoted from this repo has to be one this
      // test emits — otherwise the history is prose, and prose is how a figure
      // quietly becomes wrong.
      final double oldSecondaryHigh = _ratio(_oldTextSecondary, redTint);
      final double oldSecondaryLow = _ratio(_oldTextSecondary, accentTint);
      // ignore: avoid_print
      print(
        'compass labels in the OLD textSecondary (#7a8572): '
        '${oldSecondaryHigh.toStringAsFixed(2)}:1 on red, '
        '${oldSecondaryLow.toStringAsFixed(2)}:1 on accent '
        '(the pairing the decision was made against)',
      );
      // The shipped pairing was broken; pinned so it cannot be reintroduced
      // from memory ("it looked fine in the screenshot").
      expect(
        shipped,
        lessThan(4.5),
        reason: 'the old legend color must stay measured, not remembered',
      );
      // The tier the labels use now clears AA on BOTH composites, which is
      // what measuring the tint instead of the card is for.
      //
      // Why the printed secondary line is not an argument for moving the
      // legend back down: it passed at 5.38/5.11 only AFTER the palette
      // decision, and it passed on the two blends this test picked by hand
      // - the ends of the slider's range over one card fill. A legend that
      // needs the exact worst case to still be legible is a legend one
      // palette nudge away from invisible, and 11px text is less able to
      // spend a thin margin, not more. The reading tier clears both by a
      // wide margin (printed above), and that margin is exactly what text
      // drawn on a background the user is moving should be bought with.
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

    // THE SHELL: the bar every screen sits on top of, and therefore the one
    // surface no screenshot in this repo has ever contained (the harness
    // photographs screens; the NavigationBar belongs to the shell below
    // them). It shipped both bars - bottom bar under 900dp, rail above -
    // with their unselected label AND icon on the decoration tier, i.e. the
    // five destination names at 2.20:1 on their own surface. Selection does
    // not depend on that: the destination also swaps its outlined glyph for
    // the filled one and grows an accent pill behind it, so the dim tier
    // was buying nothing but unreachability.
    test('the navigation bar: destinations are readable when NOT selected', () {
      const Color barFill = HyfaeTokens.surface; // navigationBarTheme fill
      final Color pill = _over(HyfaeTokens.accentGlow, barFill);
      final double label = _ratio(HyfaeTokens.textSecondary, barFill);
      final double labelOnPill = _ratio(HyfaeTokens.textSecondary, pill);
      // The icon inside the selected pill is meaningful graphics, so its
      // floor is 3:1, not 4.5 (nothing here is text).
      final double iconOnPill = _ratio(HyfaeTokens.accent, pill);
      final double shippedUnselected = _ratio(
        HyfaeTokens.textTertiary,
        barFill,
      );
      // ignore: avoid_print
      print('nav bar fill ${_hex(barFill)}, selection pill ${_hex(pill)}');
      // ignore: avoid_print
      print(
        'destination label: tertiary (as shipped) ${shippedUnselected.toStringAsFixed(2)}:1, '
        'textSecondary (now) ${label.toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'a label that lands on the selection pill: '
        '${labelOnPill.toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'accent glyph on the selection pill: ${iconOnPill.toStringAsFixed(2)}:1 '
        '(floor 3.0 - graphics, not text)',
      );
      expect(
        shippedUnselected,
        lessThan(4.5),
        reason:
            'the pairing the bar shipped with stays measured, not remembered',
      );
      expect(
        label,
        greaterThanOrEqualTo(4.5),
        reason:
            'a destination you cannot read is a destination you cannot reach',
      );
      // The pill is small, but Material can size a label onto it at some
      // widths and paddings; the tier has to survive that too rather than
      // being legal only on the flat bar.
      expect(
        labelOnPill,
        greaterThanOrEqualTo(4.5),
        reason: 'the label must survive landing on the selection indicator',
      );
      expect(
        iconOnPill,
        greaterThanOrEqualTo(3.0),
        reason:
            'the selected glyph is the non-color signal; it must be visible',
      );
    });

    // The sheets' old theme fill was translucent, and this is the state the
    // user actually sees: source-over of the theme color on what is behind
    // it. Measured, because "it looked like a raised panel" is not evidence.
    test('the sheet fill the theme used to carry, composited', () {
      const Color oldSheet = Color(0xD90A0C09); // rgba(10,12,9,0.85)
      final Color onBg = _over(oldSheet, HyfaeTokens.bg);
      final Color onScrimmedPage = _over(
        oldSheet,
        _over(const Color(0xFF000000).withValues(alpha: 0.32), HyfaeTokens.bg),
      );
      // ignore: avoid_print
      print('old sheet fill over bg composites to ${_hex(onBg)}');
      // ignore: avoid_print
      print(
        'old sheet fill over a scrim-dimmed page composites to '
        '${_hex(onScrimmedPage)}',
      );
      // The claim in the theme comment: the tallest layer was DARKER than
      // the page under it, which is the surface ladder upside down.
      expect(
        _luminance(onBg),
        lessThan(_luminance(HyfaeTokens.bg)),
        reason: 'the sheet used to sit BELOW the page it rises from',
      );
      expect(
        _luminance(onScrimmedPage),
        lessThan(_luminance(HyfaeTokens.surface)),
        reason:
            'and it stayed below the surface tier even with the scrim '
            'lightening what was behind it',
      );
      // The fill it has now is the same tier the test above measures every
      // caption against, so sheets inherit the guarantee instead of needing
      // a per-screen `backgroundColor`.
      expect(
        _ratio(HyfaeTokens.textSecondary, HyfaeTokens.surface),
        greaterThanOrEqualTo(4.5),
      );
    });
  });

  group('recorded deviations (measured, printed, never silently passed)', () {
    // The doctrine's deviations ledger, as numbers: design decisions
    // recorded in docs/agents/design-doctrine.md, printed on every run so
    // drift is visible; a change here is a palette decision, not a test
    // flake.
    //
    // This group used to carry three AA failures. Two are gone because the
    // palette moved instead of the ledger growing (the secondary tier on
    // `surfaceHigh` and `spore` are asserted in the group above now), and
    // what is left is a tier that is dim ON PURPOSE plus the measurements
    // that record why the other two were worth changing a token for.
    test('the dim tiers, measured', () {
      for (final MapEntry<String, Color> s in surfaces.entries) {
        // ignore: avoid_print
        print(
          'textTertiary on ${s.key}: '
          '${_ratio(HyfaeTokens.textTertiary, s.value).toStringAsFixed(2)}:1',
        );
      }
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
      print('accentGlow over surface blends to ${_hex(band)}');
      // The preview line as it shipped: the decoration tier on the band.
      final double shipped = _ratio(HyfaeTokens.textTertiary, band);
      // The content tier on the same band, before and after the palette
      // moved: the second argument for deleting the band was "no text tier
      // rescues it", and that argument is now measured rather than quoted
      // from an older run of this file.
      final double oldSecondary = _ratio(_oldTextSecondary, band);
      final double secondary = _ratio(HyfaeTokens.textSecondary, band);
      // ignore: avoid_print
      print(
        'textTertiary on that band (the old preview): ${shipped.toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'the old textSecondary (#7a8572) on that band: '
        '${oldSecondary.toStringAsFixed(2)}:1',
      );
      // ignore: avoid_print
      print(
        'the new textSecondary on that band, after the palette moved: '
        '${secondary.toStringAsFixed(2)}:1',
      );
      expect(
        shipped,
        lessThan(4.5),
        reason: 'the shipped pairing must stay measured, not remembered',
      );
      // THE REASON THE BAND IS GONE HAS MOVED, and this assertion is the
      // record of it. When the band was deleted, the objection was twofold:
      // no text tier cleared it (the three lines printed above are that
      // measurement, old tier and new), AND an accent fill that shouts on
      // three of four rows makes an unread list read as a SELECTED one.
      // The first objection is void now - the lighter content tier clears
      // the band, so contrast no longer forbids it. The band stays deleted
      // on the second objection alone: an unread marker must not wear the
      // selection colour, and unread is still carried by an accent icon, a
      // bold title and a trailing dot, two of them not color at all.
      // Bringing it back is therefore a taste argument, not a number, and
      // this comment is where the argument has to start.
      expect(
        secondary,
        greaterThanOrEqualTo(4.5),
        reason:
            'the band is no longer forbidden by contrast - it is forbidden '
            'because it lies about selection',
      );
    });

    // The palette decision, kept as a measurement instead of a story.
    // `textSecondary` used to be #7A8572; the value is gone from the
    // tokens, so without this the old numbers would survive only as prose
    // in a comment - and prose is how the 333 ratchet drifted 29. The old
    // hex is pinned here and measured on every run, which is what makes
    // "we moved it because it failed on raised fills" checkable.
    test('what the OLD secondary tier cost, measured', () {
      for (final MapEntry<String, Color> s in surfaces.entries) {
        final double r = _ratio(_oldTextSecondary, s.value);
        // ignore: avoid_print
        print(
          'old textSecondary #7a8572 on ${s.key}: ${r.toStringAsFixed(2)}:1',
        );
        // The lift was not cosmetic: the two flattest fills already passed
        // and the three raised ones did not, which is the exact shape of
        // "a tier that is only legal behind a list".
        expect(
          r,
          s.key == 'bg' || s.key == 'surface'
              ? greaterThanOrEqualTo(4.5)
              : lessThan(4.5),
          reason:
              'the reason for the decision, re-measured: old tier on ${s.key}',
        );
      }
      // And the new tier is not just "brighter": it keeps its distance from
      // both neighbours, so the hierarchy the dim tier exists to create
      // survives the lift.
      final double vsPrimary = _ratio(
        HyfaeTokens.textPrimary,
        HyfaeTokens.textSecondary,
      );
      final double vsTertiary = _ratio(
        HyfaeTokens.textSecondary,
        HyfaeTokens.textTertiary,
      );
      // ignore: avoid_print
      print(
        'tier separation: primary/secondary ${vsPrimary.toStringAsFixed(2)}:1, '
        'secondary/tertiary ${vsTertiary.toStringAsFixed(2)}:1',
      );
      expect(
        vsPrimary,
        greaterThan(1.5),
        reason: 'a secondary tier this close to primary is a second primary',
      );
      expect(
        vsTertiary,
        greaterThan(1.5),
        reason:
            'the quiet tier must stay visibly quieter than the content tier',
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
      // The palette decision did NOT make this pairing legal, and that is
      // worth pinning rather than assuming: the secondary tier rose by ~1.7
      // stops everywhere else and still lands at 2.33 here, because the chip
      // is a mid-tone fill, not a dark one. Without this line the next pass
      // re-derives "just use secondary, it is AA now" from the AA group's own
      // success — which is true of every fill EXCEPT this one.
      expect(
        secondary,
        lessThan(4.5),
        reason:
            'the selected chip still needs chipLabelSelected; the tier lift '
            'does not reach a mid-tone fill',
      );
      // The figure the fourth pass actually chose against, printed so the
      // ledger's 1.63 stays a measurement after the palette moved.
      final double secondaryOld = _ratio(_oldTextSecondary, chip);
      // ignore: avoid_print
      print(
        'the same label on the OLD textSecondary (#7a8572): '
        '${secondaryOld.toStringAsFixed(2)}:1',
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

  // ---------------------------------------------------------------
  // The theme, not only the tokens.
  // ---------------------------------------------------------------
  // Everything above measures TOKEN pairs, and a token pair is not what a
  // user sees: the theme decides which pair gets composed, because it picks
  // the fill a sheet paints and the tier a destination label wears. A file
  // that only knows tokens therefore stays green while the theme ships an
  // illegal pairing, which is not hypothetical - it is what this pass found
  // in the nav bar (destinations at the decoration tier, 2.20:1) and the
  // bottom sheet (a fill darker than the page it rises from). This group
  // reads `AppTheme.darkTheme` and pins the values the measurements above
  // assumed. It is the call-site pin a widget test would be, for a file
  // with no widgets to pump.
  group('the theme ships the pairs this file measures', () {
    final ThemeData theme = AppTheme.darkTheme;

    test('HyfaeColors forwards to HyfaeTokens instead of freezing it', () {
      // The alias layer exists so legacy screens need no EDITS, not so they
      // keep being painted the old way: it carries the old vocabulary and
      // forwards to the new values, and that forwarding is the whole reason
      // one token value can fix a hundred screens at once. Re-freezing it
      // (`textDim = Color(0xFF7A8572)`) would pass every other gate in this
      // repo, because app_theme.dart is sanctioned to hold raw colors - so
      // the palette decision could be silently un-made by a commit whose
      // message was "don't disturb the old screens". This test is what
      // makes that a failure instead of a diff.
      expect(HyfaeColors.text, HyfaeTokens.textPrimary);
      expect(HyfaeColors.textDim, HyfaeTokens.textSecondary);
      expect(HyfaeColors.textMuted, HyfaeTokens.textTertiary);
      expect(HyfaeColors.card, HyfaeTokens.surfaceHigh);
      expect(HyfaeColors.surface, HyfaeTokens.surface);
      // And the names rank the tiers in an order English would not guess:
      // `textDim` is the content tier, `textMuted` the decoration one. The
      // tier is read from this map, never inferred from the name.
      expect(
        _ratio(HyfaeColors.textDim, HyfaeTokens.surface),
        greaterThanOrEqualTo(4.5),
        reason: 'the alias called "dim" is the tier content reads at',
      );
    });

    test('the navigation bar and rail wear the content tier unselected', () {
      final NavigationBarThemeData bar = theme.navigationBarTheme;
      final Color barFill = bar.backgroundColor!;
      expect(barFill, HyfaeTokens.surface);
      final TextStyle? label = bar.labelTextStyle?.resolve(<WidgetState>{});
      expect(
        label?.color,
        HyfaeTokens.textSecondary,
        reason:
            'five destination names is the only text that says where a tap '
            'goes; at the decoration tier on this fill they measured 2.20:1, '
            'which is primary navigation a reader cannot read',
      );
      expect(
        _ratio(label!.color!, barFill),
        greaterThanOrEqualTo(4.5),
        reason:
            'the tier and the fill are pinned above; this re-measures '
            'the PAIR the theme actually composes',
      );
      expect(label.fontSize, greaterThanOrEqualTo(11.0));
      expect(
        bar.iconTheme?.resolve(<WidgetState>{})?.color,
        HyfaeTokens.textSecondary,
      );
      expect(
        bar.iconTheme?.resolve(<WidgetState>{WidgetState.selected})?.color,
        HyfaeTokens.accent,
        reason:
            'selection is the filled glyph and the pill, not color '
            'alone - the accent is the third signal, never the only one',
      );
      final NavigationRailThemeData rail = theme.navigationRailTheme;
      expect(
        rail.backgroundColor,
        barFill,
        reason:
            'desktop and mobile are the same five destinations, so they '
            'carry the same fill and the same tier',
      );
      expect(rail.unselectedLabelTextStyle?.color, HyfaeTokens.textSecondary);
      expect(rail.unselectedIconTheme?.color, HyfaeTokens.textSecondary);
    });

    test('the sheet fill sits where the surface ladder says', () {
      final BottomSheetThemeData sheet = theme.bottomSheetTheme;
      final Color fill = sheet.backgroundColor!;
      expect(fill, HyfaeTokens.surface);
      // page -> sheet -> card/field -> tallest, in luminance. The value
      // this replaced composited DARKER than the page (#0b0c0a against
      // #0e0f0d, measured in the group above), which reads as a hole in the
      // screen rather than a panel raised out of it.
      expect(
        _luminance(fill),
        greaterThan(_luminance(HyfaeTokens.bg)),
        reason: 'the tallest layer must not be the darkest thing on screen',
      );
      expect(
        _luminance(HyfaeTokens.surfaceHigh),
        greaterThan(_luminance(fill)),
        reason:
            'a sheet has to stay BELOW the fields and cards it carries, '
            'or the ladder flattens and a field vanishes into its sheet',
      );
      expect(
        _luminance(HyfaeTokens.surfaceHighest),
        greaterThan(_luminance(HyfaeTokens.surfaceHigh)),
      );
      expect(
        _ratio(HyfaeTokens.textSecondary, fill),
        greaterThanOrEqualTo(4.5),
      );
      final Color handle = sheet.dragHandleColor!;
      expect(
        _ratio(handle, fill),
        greaterThanOrEqualTo(3.0),
        reason:
            'the handle is the sheet\'s only "I drag" mark, so it is '
            'meaningful graphics (3:1), not decoration',
      );
    });

    test('the copy Material writes for the user is content at >= 11px', () {
      // bodySmall and labelSmall are not styles this app renders: they are
      // what the framework renders when it authors text on the app's behalf
      // - input helper text, list and menu trailing captions. Nobody chose
      // them per screen, so nobody could catch them: both shipped at the
      // decoration tier AND 10px, under the floor the ratchet guards on
      // every file EXCEPT this one.
      final TextTheme text = theme.textTheme;
      expect(text.bodySmall?.color, HyfaeTokens.textSecondary);
      expect(text.bodySmall?.fontSize, 11.0);
      expect(text.labelSmall?.fontSize, 11.0);
      expect(text.labelMedium?.fontSize, 11.0);
      expect(
        theme.listTileTheme.subtitleTextStyle?.color,
        HyfaeTokens.textSecondary,
        reason:
            'a subtitle is the sentence that says what a row IS; the '
            'decoration tier here is 2.05-2.20:1 on real fills',
      );
      expect(
        _ratio(
          theme.listTileTheme.subtitleTextStyle!.color!,
          HyfaeTokens.surfaceHigh,
        ),
        greaterThanOrEqualTo(4.5),
      );
    });
  });
}

/// The value `HyfaeTokens.textSecondary` held before the palette decision.
/// Not a token — it exists only so the decision stays a measurement: the
/// tokens file no longer contains this color, so a comment claiming the old
/// tier "failed on raised fills" would otherwise be unverifiable prose, and
/// prose is exactly how a number drifts.
const Color _oldTextSecondary = Color(0xFF7A8572);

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
