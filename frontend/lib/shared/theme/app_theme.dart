import 'package:flutter/material.dart';
import 'hyfae_tokens.dart';

export 'hyfae_tokens.dart';

/// Hyfae design-token colours, aliased onto the token layer
/// (hyfae_tokens.dart) so untouched screens keep rendering unchanged.
/// New code should use `HyfaeTokens` / `HyfaeText` directly.
class HyfaeColors {
  HyfaeColors._();

  static const Color bg = HyfaeTokens.bg;
  static const Color surface = HyfaeTokens.surface;
  static const Color card = HyfaeTokens.surfaceHigh;
  static const Color border = HyfaeTokens.outline;
  static const Color borderActive = HyfaeTokens.outlineActive;
  static const Color accent = HyfaeTokens.accent;
  static const Color accentDim = HyfaeTokens.accentDim;
  static const Color accentGlow = HyfaeTokens.accentGlow;
  static const Color amber = HyfaeTokens.amber;
  static const Color red = HyfaeTokens.red;
  static const Color text = HyfaeTokens.textPrimary;
  static const Color textDim = HyfaeTokens.textSecondary;
  static const Color textMuted = HyfaeTokens.textTertiary;
  static const Color spore = HyfaeTokens.spore;
}

class AppTheme {
  AppTheme._();

  static ThemeData get darkTheme {
    final ColorScheme colorScheme = ColorScheme.dark(
      primary: HyfaeColors.accent,
      onPrimary: HyfaeColors.bg,
      primaryContainer: HyfaeColors.accentDim,
      onPrimaryContainer: HyfaeColors.accent,
      secondary: HyfaeColors.amber,
      onSecondary: HyfaeColors.bg,
      surface: HyfaeColors.surface,
      onSurface: HyfaeColors.text,
      error: HyfaeColors.red,
      onError: HyfaeColors.text,
      outline: HyfaeColors.border,
      outlineVariant: HyfaeColors.borderActive,
    );

    return ThemeData(
      useMaterial3: true,
      brightness: Brightness.dark,
      colorScheme: colorScheme,
      fontFamily: 'Inter',
      scaffoldBackgroundColor: HyfaeColors.bg,

      // AppBar
      appBarTheme: const AppBarTheme(
        backgroundColor: HyfaeColors.surface,
        foregroundColor: HyfaeColors.text,
        elevation: 0,
        scrolledUnderElevation: 0,
        titleTextStyle: TextStyle(
          fontFamily: 'Inter',
          color: HyfaeColors.text,
          fontSize: 16,
          fontWeight: FontWeight.w500,
          letterSpacing: 0.03,
        ),
      ),

      // Cards
      cardTheme: CardThemeData(
        color: HyfaeColors.card,
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(10),
          side: const BorderSide(color: HyfaeColors.border, width: 0.5),
        ),
      ),

      // Bottom navigation
      //
      // THE PRIMARY NAVIGATION, AND THE ONE THING THE SCREENSHOT PASS NEVER
      // SAW. Every artifact photographs a screen; the bar lives on the shell
      // BELOW every screen, so no PNG ever contained it, and what it shipped
      // with is the worst pairing in the app: five destination names - the
      // only text that says where a tap goes - at the decoration tier,
      // measured 2.20:1 on this bar's own surface (theme_contrast_test.dart
      // prints the tier per fill). Unselected is not the same as unreadable:
      // a destination you cannot read is a destination you cannot reach, and
      // the dim tier is reserved for copy that is optional.
      //
      // Both bars now wear the content tier when unselected (6.60 on
      // surface). Selection still does NOT rest on colour alone: the
      // destination also swaps its outlined glyph for the filled one and
      // grows the accentGlow pill behind it, so two signals survive a
      // colour-blind reader or a bad display.
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: HyfaeColors.surface,
        indicatorColor: HyfaeColors.accentGlow,
        elevation: 0,
        height: 56,
        iconTheme: WidgetStateProperty.resolveWith((Set<WidgetState> states) {
          if (states.contains(WidgetState.selected)) {
            return const IconThemeData(color: HyfaeColors.accent, size: 22);
          }
          return const IconThemeData(color: HyfaeColors.textDim, size: 22);
        }),
        labelTextStyle: WidgetStateProperty.resolveWith((
          Set<WidgetState> states,
        ) {
          if (states.contains(WidgetState.selected)) {
            return const TextStyle(
              fontFamily: 'Inter',
              color: HyfaeColors.accent,
              fontSize: 11,
              fontWeight: FontWeight.w500,
            );
          }
          return const TextStyle(
            fontFamily: 'Inter',
            color: HyfaeColors.textDim,
            fontSize: 11,
          );
        }),
      ),

      // Navigation rail (desktop) — the same five destinations at >= 900dp,
      // so it carries the same fix and the same reason.
      navigationRailTheme: NavigationRailThemeData(
        backgroundColor: HyfaeColors.surface,
        indicatorColor: HyfaeColors.accentGlow,
        selectedIconTheme: const IconThemeData(color: HyfaeColors.accent),
        unselectedIconTheme: const IconThemeData(color: HyfaeColors.textDim),
        selectedLabelTextStyle: const TextStyle(
          color: HyfaeColors.accent,
          fontSize: 11,
        ),
        unselectedLabelTextStyle: const TextStyle(
          color: HyfaeColors.textDim,
          fontSize: 11,
        ),
      ),

      // Divider
      dividerTheme: const DividerThemeData(
        color: HyfaeColors.border,
        thickness: 0.5,
        space: 0,
      ),

      // Bottom sheet (for WoT rating)
      //
      // This used to be `rgba(10,12,9,0.85)`, a translucent near-black that
      // composites DARKER than [HyfaeTokens.bg]: 85% of #0A0C09 over the
      // dimmed page lands around #090B08 (theme_contrast_test.dart measures
      // the blend). A sheet darker than the page it rises from inverts the
      // surface ladder - the topmost layer read as a hole punched in the
      // screen, and every sheet that did not pass its own `backgroundColor`
      // inherited it. Sheets are the tallest layer, so they get the surface
      // tier the hand-fixed twitter sheets already use, and the fill stays
      // BELOW the fills it carries ([HyfaeTokens.surfaceHigh] inputs,
      // [HyfaeTokens.spore] chips) instead of competing with them.
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: HyfaeColors.surface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(14)),
          side: BorderSide(color: HyfaeColors.border, width: 0.5),
        ),
        // The handle is the sheet's only "I drag" affordance, which makes it
        // meaningful graphics (3:1), not decoration. At the decoration tier
        // it measured 2.20:1 on this fill and read as a printing artifact.
        dragHandleColor: HyfaeColors.textDim,
        showDragHandle: true,
      ),

      // Chip
      chipTheme: ChipThemeData(
        backgroundColor: HyfaeColors.spore,
        side: const BorderSide(color: HyfaeColors.border, width: 0.5),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        labelStyle: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
        selectedColor: HyfaeColors.accentGlow,
        secondarySelectedColor: HyfaeColors.accentGlow,
      ),

      // Input fields
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: HyfaeColors.card,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: HyfaeColors.border, width: 0.5),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: HyfaeColors.border, width: 0.5),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(
            color: HyfaeColors.borderActive,
            width: 0.5,
          ),
        ),
        hintStyle: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
        labelStyle: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
        contentPadding: const EdgeInsets.symmetric(
          horizontal: 12,
          vertical: 10,
        ),
      ),

      // Filled / tonal buttons
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: HyfaeColors.accentDim,
          foregroundColor: HyfaeColors.accent,
          side: const BorderSide(color: HyfaeColors.accent, width: 0.5),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
          textStyle: const TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
        ),
      ),

      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: HyfaeColors.textDim,
          side: const BorderSide(color: HyfaeColors.border, width: 0.5),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
          textStyle: const TextStyle(fontSize: 12),
        ),
      ),

      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: HyfaeColors.accent,
          textStyle: const TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
        ),
      ),

      // Text
      textTheme: const TextTheme(
        headlineSmall: TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
        ),
        titleMedium: TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 14,
        ),
        titleSmall: TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 12,
        ),
        bodyMedium: TextStyle(color: HyfaeColors.text, fontSize: 12),
        // Material falls back to bodySmall for the copy it authors itself -
        // input helper text, list and menu trailing captions. It shipped at
        // the decoration tier AND 10px: text the framework writes for the
        // user, at the one tier the doctrine says is never for text you
        // must read, under the app's own 11px floor.
        bodySmall: TextStyle(color: HyfaeColors.textDim, fontSize: 11),
        labelLarge: TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 12,
        ),
        labelMedium: TextStyle(color: HyfaeColors.textDim, fontSize: 11),
        // Same floor as everywhere else: the accent keeps its role, the 10px
        // does not (11 is the smallest size this app ships copy at).
        labelSmall: TextStyle(color: HyfaeColors.accent, fontSize: 11),
      ),

      // Snack bar
      snackBarTheme: const SnackBarThemeData(
        backgroundColor: HyfaeColors.card,
        contentTextStyle: TextStyle(color: HyfaeColors.text, fontSize: 12),
      ),

      // FAB
      floatingActionButtonTheme: const FloatingActionButtonThemeData(
        backgroundColor: HyfaeColors.accentDim,
        // No FAB in the app still uses this default (all five set their own
        // colors), so nothing visible changes — but an accent glyph on an
        // accentDim button is the 2.17:1 selected-chip pairing, and leaving
        // it here is just pre-loading the defect for the next FAB.
        foregroundColor: HyfaeTokens.chipLabelSelected,
      ),

      // Icon
      iconTheme: const IconThemeData(color: HyfaeColors.textDim, size: 18),

      // ListTile
      listTileTheme: const ListTileThemeData(
        iconColor: HyfaeColors.textDim,
        textColor: HyfaeColors.text,
        // A subtitle is the sentence that says what a row IS ("node and
        // swarm configuration"), i.e. content, so it wears the content tier;
        // the decoration tier here would put it at 2.05-2.20:1 on the fills
        // ListTile actually renders on.
        subtitleTextStyle: TextStyle(
          color: HyfaeColors.textDim,
          fontSize: 11,
        ),
      ),

      // Search bar
      searchBarTheme: SearchBarThemeData(
        backgroundColor: WidgetStateProperty.all(HyfaeColors.card),
        elevation: WidgetStateProperty.all(0),
        side: WidgetStateProperty.all(
          const BorderSide(color: HyfaeColors.border, width: 0.5),
        ),
        hintStyle: WidgetStateProperty.all(
          const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
        ),
        textStyle: WidgetStateProperty.all(
          const TextStyle(color: HyfaeColors.text, fontSize: 12),
        ),
      ),
    );
  }

  // There used to be a second text vocabulary here - captionMuted,
  // authorName, timestamp, tagLabel, subtitle - "to reduce inline style
  // definitions". Nothing in lib/, test/ or integration_test/ ever read
  // them, and leaving them cost more than they saved: a name like
  // `timestamp` (11px, decoration tier) is a vocabulary entry, and the next
  // session reaches for the name instead of consulting the doctrine. That
  // is how "timestamps are decoration" survives a palette fix. `HyfaeText`
  // is the text layer; this file is colours and component themes only.
}
