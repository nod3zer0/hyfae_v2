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
      // A hue on a darker version of itself. `FilledButton` composes its fill
      // and label from primaryContainer/onPrimaryContainer — NOT from
      // primary/onPrimary, which is what these two slots looked like they were
      // mirroring — so every filled button in the app painted `accent` text on
      // an `accentDim` ground: 2.17:1, on 11 call sites, in every sheet's
      // primary action (Save, Apply, the interest picker, the rating sheet).
      // It reads as a disabled button, which is the failure the doctrine has
      // the sharpest rule about: the disabled look belongs to disabled
      // controls, and a form whose Save cannot be read is a form whose user
      // cannot tell whether it worked.
      //
      // Set to the pair the app already uses for a primary action everywhere
      // a color was typed by hand — the FAB, the Follow button, a selected
      // chip: accent ground, bg ink, 6.60:1. Nothing in lib/ read these two
      // slots by name, so the only thing this changes is the button.
      primaryContainer: HyfaeColors.accent,
      onPrimaryContainer: HyfaeColors.bg,
      secondary: HyfaeColors.amber,
      onSecondary: HyfaeColors.bg,
      // `SegmentedButton` paints its selected segment from
      // `secondaryContainer` — a slot `ColorScheme.dark` never received,
      // so the getter fell back to `secondary` itself and every selected
      // segment painted the warning hue (amber on amber-dim ink) as the
      // picker's resting state: the flagger roster, the rating sheet's
      // agree/disagree, the map's layer switch all wore it.
      // `onSecondaryContainer` falls back to `onSecondary` (bg) the same
      // way, so the label ink was right by accident while the ground was
      // wrong. Set to the accent pair the app already uses for a selected
      // control (a selected chip, the Follow button): accent ground, bg
      // ink, 6.60:1 — the same measured pair the primaryContainer comment
      // below records.
      secondaryContainer: HyfaeColors.accent,
      onSecondaryContainer: HyfaeColors.bg,
      surface: HyfaeColors.surface,
      onSurface: HyfaeColors.text,
      error: HyfaeColors.red,
      // Measured, and neither direction reaches AA: bg on red is 2.62, text
      // on red is 3.53, so `text` is the better of two failures rather than a
      // pass. Red is the one hue in this palette with no text tier (see
      // theme_contrast_test.dart, "a status hue worn as text"), which is why
      // the app keeps red on glyphs and hairlines and gives red WORDS a tier.
      // Recorded, not silently shipped: the assertion lives in that file.
      onError: HyfaeColors.text,
      outline: HyfaeColors.border,
      outlineVariant: HyfaeColors.borderActive,
    );

    return ThemeData(
      useMaterial3: true,
      brightness: Brightness.dark,
      colorScheme: colorScheme,
      // Checkbox got no theme for the app's whole life, so the default
      // Material pairing stood in: unselected boxes paint
      // `unselectedWidgetColor` (white70 — 2px on the sheet's #161814
      // fill, invisible: the report sheet's Author/Post/Media boxes
      // photographed as near-transparent outlines) and the selected box
      // fills `_colors.secondary` = amber, the warning hue, as a
      // CHECKMARK'S resting state. The theme routes the two states to
      // pairs the app already measures: the selected fill is the accent
      // (the selected chip's ground, 6.60 with bg ink — the check), the
      // unselected side rides textDim (textSecondary, the tier captions
      // clear AA on every dark fill, 4.84 on the worst). Not a const
      // entry: the selected state needs a resolveWith, and a method
      // invocation cannot sit inside a const constructor.
      checkboxTheme: CheckboxThemeData(
        fillColor: WidgetStateProperty.resolveWith((Set<WidgetState> states) {
          if (states.contains(WidgetState.selected)) {
            return HyfaeColors.accent;
          }
          return Colors.transparent;
        }),
        checkColor: const WidgetStatePropertyAll<Color>(HyfaeColors.bg),
        side: const BorderSide(color: HyfaeColors.textDim, width: 2),
      ),
      // This line reaches `textTheme` — and nothing else.
      //
      // A component theme's own text style is applied by that widget AS the
      // style rather than merged into the ambient one, so a `chipTheme` or
      // `filledButtonTheme` entry that declares a size but no family REPLACES
      // the Inter-carrying textTheme default with the embedder's fallback.
      // Measured on the linux embed before this was written ("Corrections" at
      // 12px: 62.0 in the fallback, 66.3 in Inter): FilledButton, TextButton,
      // OutlinedButton and Chip were all drawing in the fallback face — the
      // two most common controls in the app set in a sixth typeface — while
      // `InputDecoration`, `SearchBar` and `ListTile`, which merge, kept
      // Inter. So every sized style below names the family, and
      // design_doctrine_guard_test.dart keeps it that way.
      //
      // The width half of this matters retroactively: any "does this label fit
      // this button/chip" judgement made while these entries were family-less
      // was measured on glyphs ~7% narrower than the ones now drawn.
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
          fontFamily: 'Inter',
          color: HyfaeColors.accent,
          fontSize: 11,
        ),
        unselectedLabelTextStyle: const TextStyle(
          fontFamily: 'Inter',
          color: HyfaeColors.textDim,
          fontSize: 11,
        ),
      ),

      // Tab bars — the third navigation surface, and until now the only one
      // with no theme at all: profile, bazaar, wiki, wiki's merge requests
      // and the attach-context sheet each picked their own label tiers, so
      // the same rule was answered five different ways. The profile picked
      // `textMuted` (= [HyfaeTokens.textTertiary], the decoration tier) for
      // labels a reader must read in order to move; bazaar picked Material
      // `Colors.white` / `white54`, which is a second theme wearing the
      // framework's name.
      //
      // Same rule as the two nav bars, one step up in size: an unselected
      // DESTINATION is content (textSecondary, 6.60 on the app bar's
      // surface), and selection is carried by the accent label plus the
      // indicator — the indicator is a shape, so the state survives a
      // reader who cannot separate the two hues.
      //
      // Two more questions this entry had not answered, both measured on the
      // linux embed (see the tab-fit note in
      // integration_test/screenshot_test.dart). `flutter test` cannot see text
      // metrics at all: every glyph there is the 1em Ahem square — naming
      // 'Inter' in a widget test changes nothing, and Flutter 3.35 ships no
      // FontLoader to register the real faces — so no width assertion in
      // test/ is worth writing; the gate lives with the harness.
      //
      // THE FAMILY. Both label styles declared a size and a weight but no
      // `fontFamily`, so the strip drew in the embedder's fallback face while
      // every other line in the app draws in Inter: five tab strips wearing a
      // sixth, silent typeface. The styles now come off the token scale, which
      // names Inter for them. Naming it costs width — Inter measures 8-11%
      // wider than the fallback here ("Corrections" 62.0 → 67.3) — which is
      // why the family fix and the padding fix land together rather than one
      // at a time: alone, the brand fix would have made the clipping below
      // worse.
      //
      // THE WIDTH. Material's `kTabLabelPadding` is 16 a side, so a 3-up strip
      // at the harness's narrowest width offers 280/3 − 32 = 61.3px per label.
      // "Corrections" needs 67.3 (62.0 in the fallback — it clipped in either
      // face), so `profile_280.png` rendered "Correction" with the last letter
      // cut and no ellipsis to admit it, on the one label whose entire job is
      // to say where a tap goes, under a selection indicator painted in the
      // same clipped space. 8 a side offers 77.3 and every tab label the app
      // ships, in both locales, at every width the harness shoots, fits: worst
      // is "Moje články" at 69.1 (8.2 to spare), then "Corrections" 67.3. The
      // other option — `isScrollable: true` — would hide a whole destination
      // off-edge to save one letter, trading a clipped word for an invisible
      // one. Two Czech strings in the attach-context sheet fit at no padding
      // at all ("Napsat poznámku" is 103.7 against 93.3 of tab at 280, i.e.
      // clipped at every width the app supports) and were shortened instead:
      // a translation that cannot fit its container is a copy problem, not a
      // layout problem.
      tabBarTheme: TabBarThemeData(
        labelColor: HyfaeColors.accent,
        unselectedLabelColor: HyfaeColors.textDim,
        indicatorColor: HyfaeColors.accent,
        indicatorSize: TabBarIndicatorSize.label,
        labelStyle: HyfaeText.bodySmall.copyWith(fontWeight: FontWeight.w500),
        unselectedLabelStyle: HyfaeText.bodySmall,
        labelPadding: EdgeInsets.symmetric(horizontal: 8),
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
        labelStyle: const TextStyle(fontFamily: 'Inter', color: HyfaeColors.textDim, fontSize: 12),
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
        hintStyle: const TextStyle(fontFamily: 'Inter', color: HyfaeColors.textMuted, fontSize: 12),
        labelStyle: const TextStyle(fontFamily: 'Inter', color: HyfaeColors.textDim, fontSize: 12),
        contentPadding: const EdgeInsets.symmetric(
          horizontal: 12,
          vertical: 10,
        ),
      ),

      // Filled / tonal buttons — the app's primary action, 11 call sites.
      //
      // This entry, not `colorScheme`, is what a `FilledButton` paints: a
      // component theme shadows the scheme, and the pair it shadowed the
      // scheme WITH was `accent` text on an `accentDim` ground — a hue lettered
      // on a darker copy of itself, 2.17:1, in every sheet's primary verb
      // (Save, Apply, the interest picker, the rating sheet, the wiki merge
      // review). On screen the profile editor's Save reads as a disabled
      // button, which is the failure the doctrine has its sharpest rule about:
      // the disabled look belongs to disabled controls.
      //
      // The fix is consolidation, not a new decision: bright accent ground,
      // `bg` ink, 6.60:1 — the pairing the FAB, the Follow button and a
      // selected chip already wear wherever a color was typed by hand. The
      // 0.5 accent hairline is gone with it: an edge the same color as its own
      // fill is a border that paints nothing.
      //
      // theme_contrast_test.dart resolves THIS style rather than reading the
      // scheme, because the first version of that measurement read the scheme,
      // went green, and described a pair this entry overrode.
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: HyfaeColors.accent,
          foregroundColor: HyfaeColors.bg,
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
          textStyle: const TextStyle(fontFamily: 'Inter', fontSize: 12, fontWeight: FontWeight.w500),
        ),
      ),

      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: HyfaeColors.textDim,
          side: const BorderSide(color: HyfaeColors.border, width: 0.5),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
          textStyle: const TextStyle(fontFamily: 'Inter', fontSize: 12),
        ),
      ),

      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: HyfaeColors.accent,
          textStyle: const TextStyle(fontFamily: 'Inter', fontSize: 12, fontWeight: FontWeight.w500),
        ),
      ),

      // Text
      textTheme: const TextTheme(
        headlineSmall: TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
        ),
        titleMedium: TextStyle(
          fontFamily: 'Inter',
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 14,
        ),
        titleSmall: TextStyle(
          fontFamily: 'Inter',
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 12,
        ),
        bodyMedium: TextStyle(fontFamily: 'Inter', color: HyfaeColors.text, fontSize: 12),
        // Material falls back to bodySmall for the copy it authors itself -
        // input helper text, list and menu trailing captions. It shipped at
        // the decoration tier AND 10px: text the framework writes for the
        // user, at the one tier the doctrine says is never for text you
        // must read, under the app's own 11px floor.
        bodySmall: TextStyle(fontFamily: 'Inter', color: HyfaeColors.textDim, fontSize: 11),
        labelLarge: TextStyle(
          fontFamily: 'Inter',
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
          fontSize: 12,
        ),
        labelMedium: TextStyle(fontFamily: 'Inter', color: HyfaeColors.textDim, fontSize: 11),
        // Same floor as everywhere else: the accent keeps its role, the 10px
        // does not (11 is the smallest size this app ships copy at).
        labelSmall: TextStyle(fontFamily: 'Inter', color: HyfaeColors.accent, fontSize: 11),
      ),

      // Snack bar
      snackBarTheme: const SnackBarThemeData(
        backgroundColor: HyfaeColors.card,
        contentTextStyle: TextStyle(fontFamily: 'Inter', color: HyfaeColors.text, fontSize: 12),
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
          fontFamily: 'Inter',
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
          const TextStyle(fontFamily: 'Inter', color: HyfaeColors.textMuted, fontSize: 12),
        ),
        textStyle: WidgetStateProperty.all(
          const TextStyle(fontFamily: 'Inter', color: HyfaeColors.text, fontSize: 12),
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
