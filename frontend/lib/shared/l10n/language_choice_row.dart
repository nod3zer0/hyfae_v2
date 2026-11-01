import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';
import 'locale_provider.dart';
import 'locale_resolver.dart';

/// The three app-language options with their wording, in the one place that
/// words them.
///
/// Two surfaces offer this choice: the settings screen's radio group and the
/// account gate's [LanguageChoiceRow] (auth-login ticket 04). Both read these
/// keys, because the underlying rule is one rule: a second screen free to
/// re-word the same three options is how a setting ends up needing an
/// explanation of which of the two it actually changed.
///
/// The two language names are written in their OWN language (i18n spec decision
/// 8): the reader who cannot read the current UI language is exactly the reader
/// who has to pick their own name out of a list, and "English"/"Čeština" read
/// the same under either UI. "Follow system" is the translated one, because it
/// names no language to recognise.
Map<AppLocalePreference, String> appLanguageLabels(AppLocalizations l10n) =>
    <AppLocalePreference, String>{
      AppLocalePreference.system: l10n.settingsLanguageSystem,
      AppLocalePreference.en: l10n.settingsLanguageEnglish,
      AppLocalePreference.cs: l10n.settingsLanguageCzech,
    };

/// The language choice as a row of chips: all three options visible at once, the
/// current one filled.
///
/// The settings screen offers the same three values as a radio group. This row
/// exists because the account gate needs the choice without needing the screen:
/// the gate is the app's first screen, and Settings sits behind the account it
/// cannot yet open. What the two share is the wording ([appLanguageLabels]) and
/// the provider they write; what differs is the shape, because a vertical radio
/// list would push the gate's own form down the page, and the whole point here
/// is a control that costs the reader no room and no reading.
///
/// Chips rather than a dropdown on purpose: a closed control hides its options
/// behind the very literacy the reader may be missing, which is the one thing a
/// language switcher may not do.
///
/// The two fills are the app's measured chip pairings, not new decisions:
/// `theme_contrast_test.dart` asserts `textSecondary` on `spore` and
/// `chipLabelSelected` on `accentDim` on every run. The theme's own
/// `chipTheme.selectedColor` is deliberately not used: at 12% alpha it composites
/// DARKER than an unselected chip's `spore`, which inverts the one thing this
/// row has to say.
///
/// Choosing repaints on the next frame ([AppLocalizations] is looked up per
/// build from the widget's [Locale]), so no reboot is involved and the text
/// already typed into the gate's fields survives the switch, which is the same
/// live-apply property the settings picker has.
class LanguageChoiceRow extends ConsumerWidget {
  const LanguageChoiceRow({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppLocalePreference selected = ref.watch(localePreferenceProvider);
    final Map<AppLocalePreference, String> labels = appLanguageLabels(l10n);

    return Wrap(
      spacing: HyfaeTokens.space2,
      runSpacing: HyfaeTokens.space1,
      children: <Widget>[
        for (final MapEntry<AppLocalePreference, String> entry
            in labels.entries)
          ChoiceChip(
            // "Follow system" comes first because it is what a fresh device
            // shows, and this row is the one place that can say so in plain
            // sight of the two languages it would replace.
            label: Text(entry.value),
            selected: entry.key == selected,
            showCheckmark: false,
            visualDensity: VisualDensity.compact,
            labelStyle: entry.key == selected
                ? HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.chipLabelSelected,
                    fontWeight: FontWeight.w500,
                  )
                : HyfaeText.bodySmall,
            backgroundColor: HyfaeTokens.spore,
            selectedColor: HyfaeTokens.accentDim,
            // One hairline for both states: `ChoiceChip` has no `selectedSide`,
            // and the fill is the indicator anyway - `accentDim` is opaque and
            // saturated where `spore` is a dark neutral, so the current choice
            // is the green pill.
            side: const BorderSide(color: HyfaeTokens.outline, width: 0.5),
            onSelected: (bool _) {
              // The already-selected chip stays tappable and does the same
              // nothing it always did: `onPressed: null` is this app's sign
              // for "not available", and the current language is not
              // unavailable.
              ref.read(localePreferenceProvider.notifier).select(entry.key);
            },
          ),
      ],
    );
  }
}
