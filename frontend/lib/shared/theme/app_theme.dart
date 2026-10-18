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
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: HyfaeColors.surface,
        indicatorColor: HyfaeColors.accentGlow,
        elevation: 0,
        height: 56,
        iconTheme: WidgetStateProperty.resolveWith((Set<WidgetState> states) {
          if (states.contains(WidgetState.selected)) {
            return const IconThemeData(color: HyfaeColors.accent, size: 22);
          }
          return const IconThemeData(color: HyfaeColors.textMuted, size: 22);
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
            color: HyfaeColors.textMuted,
            fontSize: 11,
          );
        }),
      ),

      // Navigation rail (desktop)
      navigationRailTheme: NavigationRailThemeData(
        backgroundColor: HyfaeColors.surface,
        indicatorColor: HyfaeColors.accentGlow,
        selectedIconTheme: const IconThemeData(color: HyfaeColors.accent),
        unselectedIconTheme: const IconThemeData(color: HyfaeColors.textMuted),
        selectedLabelTextStyle: const TextStyle(
          color: HyfaeColors.accent,
          fontSize: 11,
        ),
        unselectedLabelTextStyle: const TextStyle(
          color: HyfaeColors.textMuted,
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
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: Color(0xD90A0C09), // rgba(10,12,9,0.85)
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(14)),
          side: BorderSide(color: HyfaeColors.border, width: 0.5),
        ),
        dragHandleColor: HyfaeColors.textMuted,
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
        bodySmall: TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
        labelLarge: TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 12,
        ),
        labelMedium: TextStyle(color: HyfaeColors.textDim, fontSize: 11),
        labelSmall: TextStyle(color: HyfaeColors.accent, fontSize: 10),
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
        subtitleTextStyle: TextStyle(
          color: HyfaeColors.textMuted,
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

  // Common text style constants to reduce inline style definitions
  static const TextStyle captionMuted = TextStyle(
    fontSize: 12,
    color: HyfaeColors.textMuted,
  );

  static const TextStyle authorName = TextStyle(
    fontSize: 13,
    fontWeight: FontWeight.w500,
    color: HyfaeColors.text,
  );

  static const TextStyle timestamp = TextStyle(
    fontSize: 11,
    color: HyfaeColors.textMuted,
  );

  static const TextStyle tagLabel = TextStyle(
    fontSize: 11,
    color: HyfaeColors.accent,
  );

  static const TextStyle subtitle = TextStyle(
    fontSize: 13,
    color: HyfaeColors.textDim,
  );
}
