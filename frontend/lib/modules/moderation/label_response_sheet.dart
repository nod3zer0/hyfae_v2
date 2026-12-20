import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/post_labels_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';
import 'label_definition_editor_sheet.dart';
import 'label_effects.dart';

class LabelResponseSheet extends ConsumerStatefulWidget {
  const LabelResponseSheet({
    super.key,
    required this.value,
    required this.target,
    this.postId,
  });
  final String value;
  final String target;
  final String? postId;

  static Future<void> show(
    BuildContext context, {
    required String value,
    required String target,
    String? postId,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) =>
          LabelResponseSheet(value: value, target: target, postId: postId),
    );
  }

  @override
  ConsumerState<LabelResponseSheet> createState() => _LabelResponseSheetState();
}

class _LabelResponseSheetState extends ConsumerState<LabelResponseSheet> {
  final TextEditingController _tags = TextEditingController();
  String _choice = 'default';
  bool _initialized = false;
  bool _saving = false;

  @override
  void dispose() {
    _tags.dispose();
    super.dispose();
  }

  void _initialize(EffectPreferences preferences) {
    if (_initialized) return;
    _choice = preferences.prefs[widget.value] ?? 'default';
    _tags.text = (preferences.scopes[widget.value] ?? const []).join(', ');
    _initialized = true;
  }

  Future<void> _save(EffectPreferences current) async {
    if (_saving) return;
    setState(() => _saving = true);
    final prefs = Map<String, String>.from(current.prefs);
    final scopes = <String, List<String>>{
      for (final entry in current.scopes.entries) entry.key: [...entry.value],
    };
    if (_choice == 'default') {
      prefs.remove(widget.value);
      scopes.remove(widget.value);
    } else {
      prefs[widget.value] = _choice;
      final tags = parseLabelTagScopes(_tags.text);
      if (tags.isEmpty) {
        scopes.remove(widget.value);
      } else {
        scopes[widget.value] = tags;
      }
    }
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationEffectPrefsSet,
        payload: {'prefs': prefs, 'scopes': scopes},
      );
      ref.invalidate(effectPreferencesProvider);
      if (widget.postId != null) {
        ref.invalidate(postLabelsProvider(widget.postId!));
        final fresh = await ref.read(postLabelsProvider(widget.postId!).future);
        ref.read(postLabelsStoreProvider.notifier).put(widget.postId!, fresh);
      }
      if (mounted) Navigator.of(context).pop();
    } catch (error) {
      if (mounted) showConnectedError(context, error);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final definitionsAsync = ref.watch(labelDefinitionsProvider);
    final preferencesAsync = ref.watch(effectPreferencesProvider);
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    if (definitionsAsync.isLoading || preferencesAsync.isLoading) {
      return const SizedBox(
        height: 240,
        child: Center(child: CircularProgressIndicator()),
      );
    }
    if (definitionsAsync.hasError || preferencesAsync.hasError) {
      return SafeArea(
        child: TextButton(
          onPressed: () {
            ref.invalidate(labelDefinitionsProvider);
            ref.invalidate(effectPreferencesProvider);
          },
          child: Text(l10n.commonRetry),
        ),
      );
    }
    final definitions = (definitionsAsync.value ?? const <LabelDefinition>[])
        .where((definition) => definition.value == widget.value)
        .toList(growable: false);
    final preferences =
        preferencesAsync.value ??
        const EffectPreferences(prefs: {}, scopes: {});
    _initialize(preferences);
    final effects = [
      'default',
      ...labelEffectsForTargets({widget.target}),
    ];
    return SafeArea(
      child: SingleChildScrollView(
        padding: EdgeInsets.only(
          left: HyfaeTokens.space4,
          right: HyfaeTokens.space4,
          bottom: MediaQuery.viewInsetsOf(context).bottom + HyfaeTokens.space4,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(l10n.labelResponseTitle(widget.value), style: HyfaeText.title),
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              l10n.labelResponseExplainer,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            for (final definition in definitions)
              ConnectedSection(
                title: definition.displayName,
                subtitle: definition.description,
                children: [
                  const SizedBox(height: HyfaeTokens.space2),
                  ConnectedPersonKey(pubkey: definition.author),
                  Text(
                    '${labelEffectName(l10n, definition.effect)} · ${definition.tagScopes.join(', ')}',
                    style: HyfaeText.caption,
                  ),
                  if (definition.evidenceGuidance.isNotEmpty)
                    Text(definition.evidenceGuidance),
                  if (definition.author == self)
                    TextButton.icon(
                      onPressed: () => LabelDefinitionEditorSheet.show(
                        context,
                        existing: definition,
                      ),
                      icon: const Icon(Icons.edit),
                      label: Text(l10n.labelEditDefinition),
                    ),
                ],
              ),
            const SizedBox(height: HyfaeTokens.space3),
            DropdownButtonFormField<String>(
              isExpanded: true,
              initialValue: effects.contains(_choice) ? _choice : 'default',
              decoration: InputDecoration(labelText: l10n.labelMyResponse),
              items: [
                DropdownMenuItem(
                  value: 'default',
                  child: Text(l10n.labelUseRecommendation),
                ),
                for (final effect in effects.skip(1))
                  DropdownMenuItem(
                    value: effect,
                    child: Text(labelEffectName(l10n, effect)),
                  ),
              ],
              onChanged: (value) =>
                  setState(() => _choice = value ?? 'default'),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _tags,
              decoration: InputDecoration(
                labelText: l10n.labelTagScopesLabel,
                hintText: l10n.labelTagScopesHint,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              _choice == 'default'
                  ? l10n.labelResponseDefaultPreview
                  : labelEffectPreview(
                      l10n,
                      _choice,
                      parseLabelTagScopes(_tags.text),
                    ),
              style: HyfaeText.bodySmall,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton(
              onPressed: _saving ? null : () => _save(preferences),
              child: Text(l10n.commonSave),
            ),
          ],
        ),
      ),
    );
  }
}
