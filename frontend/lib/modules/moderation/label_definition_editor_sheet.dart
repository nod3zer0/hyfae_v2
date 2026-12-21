import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';
import 'label_effects.dart';

class LabelDefinitionEditorSheet extends ConsumerStatefulWidget {
  const LabelDefinitionEditorSheet({
    super.key,
    this.initialValue,
    this.existing,
  });
  final String? initialValue;
  final LabelDefinition? existing;

  static Future<LabelDefinition?> show(
    BuildContext context, {
    String? initialValue,
    LabelDefinition? existing,
  }) {
    return showModalBottomSheet<LabelDefinition>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) => LabelDefinitionEditorSheet(
        initialValue: initialValue,
        existing: existing,
      ),
    );
  }

  @override
  ConsumerState<LabelDefinitionEditorSheet> createState() =>
      _LabelDefinitionEditorSheetState();
}

class _LabelDefinitionEditorSheetState
    extends ConsumerState<LabelDefinitionEditorSheet> {
  late final TextEditingController _value = TextEditingController(
    text: widget.existing?.value ?? widget.initialValue ?? '',
  );
  late final TextEditingController _name = TextEditingController(
    text: widget.existing?.displayName ?? '',
  );
  late final TextEditingController _description = TextEditingController(
    text: widget.existing?.description ?? '',
  );
  late final TextEditingController _evidence = TextEditingController(
    text: widget.existing?.evidenceGuidance ?? '',
  );
  late final TextEditingController _tags = TextEditingController(
    text: widget.existing?.tagScopes.join(', ') ?? '',
  );
  late Set<String> _targets = {...?widget.existing?.targets};
  late String _effect = widget.existing?.effect ?? 'none';
  bool _saving = false;

  @override
  void initState() {
    super.initState();
    if (_targets.isEmpty) _targets = {'person'};
  }

  @override
  void dispose() {
    _value.dispose();
    _name.dispose();
    _description.dispose();
    _evidence.dispose();
    _tags.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    if (_saving) return;
    setState(() => _saving = true);
    try {
      final payload = await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationLabelDefinitionSave,
        payload: {
          'value': _value.text.trim(),
          'displayName': _name.text.trim(),
          'description': _description.text.trim(),
          'targets': _targets.toList()..sort(),
          'evidenceGuidance': _evidence.text.trim(),
          'effect': _effect,
          'tagScopes': parseLabelTagScopes(_tags.text),
        },
      );
      ref.invalidate(labelDefinitionsProvider);
      if (mounted) {
        Navigator.of(context).pop(
          LabelDefinition.fromJson(
            (payload['definition'] as Map).cast<String, Object?>(),
          ),
        );
      }
    } catch (error) {
      if (mounted) showConnectedError(context, error);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final effects = labelEffectsForTargets(_targets);
    final tags = parseLabelTagScopes(_tags.text);
    final needsTags = _effect == 'hide_author_tag' || _effect == 'detach';
    final valid =
        _value.text.trim().isNotEmpty &&
        _name.text.trim().isNotEmpty &&
        _description.text.trim().isNotEmpty &&
        _targets.isNotEmpty &&
        effects.contains(_effect) &&
        (!needsTags || tags.isNotEmpty || _value.text.startsWith('off-topic/'));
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
            Text(l10n.labelDefinitionTitle, style: HyfaeText.title),
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              l10n.labelDefinitionExplainer,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            TextField(
              controller: _value,
              readOnly: widget.existing != null,
              decoration: InputDecoration(
                labelText: l10n.labelValueLabel,
                hintText: l10n.labelValueHint,
              ),
              onChanged: (_) => setState(() {}),
            ),
            TextField(
              controller: _name,
              decoration: InputDecoration(
                labelText: l10n.labelDisplayNameLabel,
              ),
              onChanged: (_) => setState(() {}),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _description,
              minLines: 2,
              maxLines: 4,
              decoration: InputDecoration(
                labelText: l10n.labelDescriptionLabel,
                hintText: l10n.labelDescriptionHint,
              ),
              onChanged: (_) => setState(() {}),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _evidence,
              minLines: 2,
              maxLines: 4,
              decoration: InputDecoration(
                labelText: l10n.labelEvidenceGuidanceLabel,
                hintText: l10n.labelEvidenceGuidanceHint,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            Text(l10n.labelTargetsLabel, style: HyfaeText.heading),
            Wrap(
              spacing: HyfaeTokens.space2,
              children: [
                for (final target in labelEffectTargets)
                  FilterChip(
                    label: Text(l10n.labelTargetName(target)),
                    selected: _targets.contains(target),
                    onSelected: (selected) => setState(() {
                      if (selected) {
                        _targets.add(target);
                      } else if (_targets.length > 1) {
                        _targets.remove(target);
                      }
                      if (!labelEffectsForTargets(_targets).contains(_effect)) {
                        _effect = 'none';
                      }
                    }),
                  ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            DropdownButtonFormField<String>(
              isExpanded: true,
              initialValue: effects.contains(_effect) ? _effect : 'none',
              decoration: InputDecoration(
                labelText: l10n.labelRecommendedEffect,
              ),
              items: [
                for (final effect in effects)
                  DropdownMenuItem(
                    value: effect,
                    child: Text(labelEffectName(l10n, effect)),
                  ),
              ],
              onChanged: (value) => setState(() => _effect = value ?? 'none'),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _tags,
              decoration: InputDecoration(
                labelText: l10n.labelTagScopesLabel,
                hintText: l10n.labelTagScopesHint,
              ),
              onChanged: (_) => setState(() {}),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            ConnectedSection(
              title: l10n.labelEffectPreviewTitle,
              subtitle: labelEffectPreview(l10n, _effect, tags),
              children: const [],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              l10n.labelRecommendationWarning,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton(
              onPressed: valid && !_saving ? _save : null,
              child: Text(l10n.commonSave),
            ),
          ],
        ),
      ),
    );
  }
}
