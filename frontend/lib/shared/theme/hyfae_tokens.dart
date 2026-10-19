import 'package:flutter/material.dart';

/// Hyfae design tokens: the single source of truth for the visual design
/// language. Authored per the ui-rework map (ticket 01).
///
/// Layering: `HyfaeColors` (app_theme.dart) is kept as a thin alias layer
/// over these tokens so untouched screens keep rendering unchanged
/// (decision: alias-only migration). New surface code uses these tokens
/// only.
///
/// Design direction: evolved from the HTML mockup palette — dark
/// near-black surfaces with a muted moss-green accent, expanded into
/// proper tiers (surfaces, outlines, content, semantic states) plus
/// typography, spacing, and radius scales. Inter is the only family.

/// Semantic color, spacing, and radius tokens.
class HyfaeTokens {
  HyfaeTokens._();

  // -- Surfaces (bottom up) ---------------------------------------------
  static const Color bg = Color(0xFF0E0F0D);
  static const Color surface = Color(0xFF161814);
  static const Color surfaceHigh = Color(0xFF1C1F1A);
  static const Color surfaceHighest = Color(0xFF22261F);

  // -- Outlines ----------------------------------------------------------
  static const Color outline = Color(0x2E78A05A); // rgba(120,160,90,0.18)
  static const Color outlineActive = Color(0x7378A05A); // rgba(120,160,90,0.45)

  // -- Content (text tiers) ----------------------------------------------
  static const Color textPrimary = Color(0xFFD8DDD2);

  /// The secondary content tier: captions, subtitles, counts, descriptions.
  ///
  /// This value is a decision, not a starting point, and both halves of it
  /// are printed by `theme_contrast_test.dart` on every run - the old hex
  /// lives in that test as a measured constant precisely so this comment
  /// does not have to be believed.
  ///
  /// The original `#7A8572` cleared AA on exactly the two flattest fills
  /// (4.96 on [bg], 4.62 on [surface]) and failed all three raised ones
  /// (4.30 on [surfaceHigh], 3.97 on [surfaceHighest], 3.39 on [spore]).
  /// That is not a dim tier, it is a page colour: cards, sheets and
  /// synthetic cards are where captions actually live, so every screen the
  /// screenshot pass photographed had hand-lifted its copy to [textPrimary]
  /// to stay readable, and the screens nobody photographed shipped sub-AA.
  ///
  /// Lightened toward white until the hardest fill clears with margin
  /// instead of landing on the line: [spore] is the binding constraint and
  /// measures 4.84 (bg 7.09, surface 6.60, surfaceHigh 6.15, surfaceHighest
  /// 5.68). The hierarchy the tier exists to create survives the lift -
  /// 1.96:1 below [textPrimary], 3.00:1 above [textTertiary] - so "quieter"
  /// still means something in both directions, and the decoration tier
  /// keeps its own job and its own sub-AA status.
  static const Color textSecondary = Color(0xFF97A091);
  static const Color textTertiary = Color(0xFF4A5244);

  // -- Accent -------------------------------------------------------------
  static const Color accent = Color(0xFF7AA35A);
  static const Color accentDim = Color(0xFF4A6836);
  static const Color accentGlow = Color(0x1F7AA35A); // rgba(122,163,90,0.12)

  /// The label/icon color of a SELECTED chip — one whose fill is
  /// [accentDim]. Not a shorthand for `accent`: `accent` text on that fill
  /// measures 2.17:1 (theme_contrast_test.dart measures the pair, and this
  /// token against it), which is the third time a translucent-or-dim accent
  /// *surface* was found carrying an accent *label* that no gate had ever
  /// paired. The selected state keeps saying "selected" through its accent
  /// border and its dark fill; only the label tier changes, to 4.57:1.
  static const Color chipLabelSelected = textPrimary;

  // -- Semantic states -----------------------------------------------------
  static const Color amber = Color(0xFFC9933A);
  static const Color amberDim = Color(0x26C9933A); // rgba(201,147,58,0.15)
  static const Color red = Color(0xFFB85050);
  static const Color redDim = Color(0x26B85050); // rgba(184,80,80,0.15)

  // -- Legacy named colors (distinct values with no tier replacement) -----
  static const Color spore = Color(0xFF2A3328);

  // -- Spacing scale (4pt base) --------------------------------------------
  static const double space1 = 4;
  static const double space2 = 8;
  static const double space3 = 12;
  static const double space4 = 16;
  static const double space5 = 24;
  static const double space6 = 32;

  // -- Radius scale ----------------------------------------------------------
  static const double radiusSm = 8;
  static const double radiusMd = 10;
  static const double radiusLg = 14;
  static const double radiusFull = 999;
}

/// Text styles on the scale. Named for their role, not their size, so
/// call sites read by intent. All Inter; weights: w400 body, w500
/// emphasis/labels, w600 headings.
class HyfaeText {
  HyfaeText._();

  // Display: article titles, large numbers
  static const TextStyle display = TextStyle(
    fontFamily: 'Inter',
    fontSize: 22,
    fontWeight: FontWeight.w600,
    height: 1.25,
    color: HyfaeTokens.textPrimary,
  );

  // Page headers, screen titles
  static const TextStyle title = TextStyle(
    fontFamily: 'Inter',
    fontSize: 16,
    fontWeight: FontWeight.w600,
    height: 1.3,
    color: HyfaeTokens.textPrimary,
  );

  // Card titles, list headers
  static const TextStyle heading = TextStyle(
    fontFamily: 'Inter',
    fontSize: 14,
    fontWeight: FontWeight.w500,
    height: 1.35,
    color: HyfaeTokens.textPrimary,
  );

  // Body copy, article prose
  static const TextStyle body = TextStyle(
    fontFamily: 'Inter',
    fontSize: 13,
    height: 1.5,
    color: HyfaeTokens.textPrimary,
  );

  // Secondary body, descriptions
  static const TextStyle bodySmall = TextStyle(
    fontFamily: 'Inter',
    fontSize: 12,
    height: 1.45,
    color: HyfaeTokens.textSecondary,
  );

  // Metadata, captions, timestamps
  static const TextStyle caption = TextStyle(
    fontFamily: 'Inter',
    fontSize: 11,
    height: 1.4,
    color: HyfaeTokens.textSecondary,
  );

  // Tags, chips, compact labels
  static const TextStyle label = TextStyle(
    fontFamily: 'Inter',
    fontSize: 11,
    fontWeight: FontWeight.w500,
    height: 1.35,
    color: HyfaeTokens.accent,
  );
}
