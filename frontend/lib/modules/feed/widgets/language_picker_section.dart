import 'package:fast_language_detector/fast_language_detector.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../understood_languages_provider.dart';

/// The understood-languages editor as a reusable section (i18n ticket 07
/// seam 4, promoted to a shared widget by ticket 09): the list as
/// removable chips, plus a picker over the detector's language catalog —
/// the reader chooses "Czech (cs)", not a raw BCP-47 code. Every change
/// writes straight through to `understoodLanguagesProvider` — the
/// live-apply contract, so the feed re-filters as the reader edits, not
/// after a separate Apply. Two surfaces host this same widget (the feed
/// filter sheet and the settings screen's language sheet): one source of
/// truth, two doors.
class LanguagePickerSection extends ConsumerStatefulWidget {
  const LanguagePickerSection({super.key});

  @override
  ConsumerState<LanguagePickerSection> createState() =>
      _LanguagePickerSectionState();
}

class _LanguagePickerSectionState extends ConsumerState<LanguagePickerSection> {
  /// Catalog languages sorted by their English name, so the picker is
  /// stable and readable instead of catalog-hash order.
  late final List<Language> _options = LanguageCatalog.all.toList(
    growable: false,
  )..sort((Language a, Language b) => a.name.compareTo(b.name));

  @override
  void dispose() {
    super.dispose();
  }

  Future<void> _add(Language language) async {
    await ref
        .read(understoodLanguagesProvider.notifier)
        .add(language.preferredCode);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> understood = ref.watch(understoodLanguagesProvider);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(l10n.filterLanguagesTitle, style: HyfaeText.label),
        const SizedBox(height: HyfaeTokens.space1),
        if (understood.isNotEmpty) ...<Widget>[
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            children: <Widget>[
              for (final String lang in understood)
                InputChip(
                  label: Text(lang),
                  onDeleted: () => ref
                      .read(understoodLanguagesProvider.notifier)
                      .remove(lang),
                ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
        ],
        DropdownButtonFormField<Language>(
          initialValue: null,
          isExpanded: true,
          decoration: InputDecoration(
            hintText: l10n.filterLanguagesAddHint,
            isDense: true,
          ),
          items: <DropdownMenuItem<Language>>[
            for (final Language language in _options)
              DropdownMenuItem<Language>(
                value: language,
                child: Text(
                  '${language.name} (${language.preferredCode})',
                  style: HyfaeText.body,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
          ],
          onChanged: (Language? language) async {
            if (language == null) return;
            await _add(language);
            if (mounted) setState(() {});
          },
        ),
      ],
    );
  }
}
