import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'label_definition_editor_sheet.dart';
import 'label_effects.dart';
import 'label_response_sheet.dart';

class LabelResponsesPanel extends ConsumerWidget {
  const LabelResponsesPanel({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final definitionsAsync = ref.watch(labelDefinitionsProvider);
    final preferencesAsync = ref.watch(effectPreferencesProvider);
    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  l10n.labelResponsesSettingsTitle,
                  style: HyfaeText.body,
                ),
              ),
              IconButton(
                tooltip: l10n.labelDefinitionTitle,
                onPressed: () => LabelDefinitionEditorSheet.show(context),
                icon: const Icon(Icons.add),
              ),
            ],
          ),
          Text(
            l10n.labelResponsesSettingsSubtitle,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          if (definitionsAsync.isLoading || preferencesAsync.isLoading)
            const Center(child: CircularProgressIndicator(strokeWidth: 2))
          else if (definitionsAsync.hasError || preferencesAsync.hasError)
            TextButton(
              onPressed: () {
                ref.invalidate(labelDefinitionsProvider);
                ref.invalidate(effectPreferencesProvider);
              },
              child: Text(l10n.commonRetry),
            )
          else ...[
            for (final definition
                in definitionsAsync.value ?? const <LabelDefinition>[])
              ListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(definition.displayName),
                subtitle: Text(
                  '${definition.value} · ${definition.targets.join(', ')}\n'
                  '${_preferenceLabel(l10n, definition, preferencesAsync.value)}',
                ),
                trailing: const Icon(Icons.tune),
                onTap: () => LabelResponseSheet.show(
                  context,
                  value: definition.value,
                  target: definition.targets.first,
                ),
              ),
            if ((definitionsAsync.value ?? const <LabelDefinition>[]).isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(
                  vertical: HyfaeTokens.space2,
                ),
                child: Text(
                  l10n.labelResponsesEmpty,
                  style: HyfaeText.bodySmall,
                ),
              ),
          ],
        ],
      ),
    );
  }

  String _preferenceLabel(
    AppLocalizations l10n,
    LabelDefinition definition,
    EffectPreferences? preferences,
  ) {
    final override = preferences?.prefs[definition.value];
    if (override == null) {
      return '${l10n.labelUseRecommendation}: ${labelEffectName(l10n, definition.effect)}';
    }
    final tags = preferences?.scopes[definition.value] ?? const <String>[];
    return '${labelEffectName(l10n, override)} · ${tags.join(', ')}';
  }
}
