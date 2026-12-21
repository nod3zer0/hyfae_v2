import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'sharing_rule_editor.dart';

class SharingRulesScreen extends ConsumerStatefulWidget {
  const SharingRulesScreen({super.key});

  @override
  ConsumerState<SharingRulesScreen> createState() => _SharingRulesScreenState();
}

class _SharingRulesScreenState extends ConsumerState<SharingRulesScreen> {
  SharingPolicy? _draft;
  bool _dirty = false;
  bool _advanced = false;
  bool _saving = false;
  final _maxConcurrent = TextEditingController();
  final _perPeerConcurrent = TextEditingController();
  final _uploadRateMb = TextEditingController();

  @override
  void dispose() {
    for (final controller in <TextEditingController>[
      _maxConcurrent,
      _perPeerConcurrent,
      _uploadRateMb,
    ]) {
      controller.dispose();
    }
    super.dispose();
  }

  void _setDraft(SharingPolicy policy, {bool dirty = true}) {
    _draft = policy;
    _dirty = dirty;
    _maxConcurrent.text = '${policy.maxConcurrent}';
    _perPeerConcurrent.text = '${policy.perRequesterConcurrent}';
    _uploadRateMb.text = policy.uploadBytesPerSecond == 0
        ? ''
        : '${policy.uploadBytesPerSecond ~/ (1024 * 1024)}';
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final asyncPolicy = ref.watch(sharingPolicyProvider);
    return asyncPolicy.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(l10n.sharingError(error.toString())),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton(
              onPressed: () =>
                  ref.read(sharingPolicyProvider.notifier).refresh(),
              child: Text(l10n.sharingRetry),
            ),
          ],
        ),
      ),
      data: (policy) {
        if (!_dirty) _setDraft(policy, dirty: false);
        final draft = _draft ?? policy;
        return ListView(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            Text(l10n.sharingRulesIntro, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            SegmentedButton<bool>(
              segments: <ButtonSegment<bool>>[
                ButtonSegment<bool>(
                  value: false,
                  label: Text(l10n.sharingSimple),
                ),
                ButtonSegment<bool>(
                  value: true,
                  label: Text(l10n.sharingAdvanced),
                ),
              ],
              selected: <bool>{_advanced},
              onSelectionChanged: (selection) =>
                  setState(() => _advanced = selection.single),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            if (!_advanced) ...<Widget>[
              Text(l10n.sharingPresets, style: HyfaeText.heading),
              const SizedBox(height: HyfaeTokens.space2),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space2,
                children: <Widget>[
                  _PresetButton(
                    label: l10n.sharingPresetPersonal,
                    onPressed: () => _save(_personalPolicy(draft)),
                  ),
                  _PresetButton(
                    label: l10n.sharingPresetKnown,
                    onPressed: () => _save(_knownPolicy(draft)),
                  ),
                  _PresetButton(
                    label: l10n.sharingPresetDiscovery,
                    onPressed: () => _save(_discoveryPolicy(draft)),
                  ),
                ],
              ),
            ] else ...<Widget>[
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.sharingPolicyEnabled),
                value: draft.enabled,
                onChanged: (value) =>
                    setState(() => _setDraft(draft.copyWith(enabled: value))),
              ),
              Text(l10n.sharingGlobalLimits, style: HyfaeText.heading),
              Row(
                children: <Widget>[
                  Expanded(
                    child: _numberField(
                      _maxConcurrent,
                      l10n.sharingMaxConcurrent,
                    ),
                  ),
                  const SizedBox(width: HyfaeTokens.space3),
                  Expanded(
                    child: _numberField(
                      _perPeerConcurrent,
                      l10n.sharingPerPeerConcurrent,
                    ),
                  ),
                  const SizedBox(width: HyfaeTokens.space3),
                  Expanded(
                    child: _numberField(_uploadRateMb, l10n.sharingUploadRate),
                  ),
                ],
              ),
            ],
            const SizedBox(height: HyfaeTokens.space3),
            if (draft.rules.isEmpty)
              Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space5),
                child: Text(l10n.sharingNoRules, textAlign: TextAlign.center),
              )
            else
              for (var index = 0; index < draft.rules.length; index++)
                _RuleRow(
                  rule: draft.rules[index],
                  advanced: _advanced,
                  first: index == 0,
                  last: index == draft.rules.length - 1,
                  onEdit: () => _editRule(draft.rules[index]),
                  onDelete: () => _deleteRule(index),
                  onUp: () => _moveRule(index, index - 1),
                  onDown: () => _moveRule(index, index + 1),
                  onEnabled: (enabled) {
                    final rules = List<SharingRule>.of(draft.rules);
                    rules[index] = rules[index].copyWith(enabled: enabled);
                    setState(() => _setDraft(draft.copyWith(rules: rules)));
                  },
                ),
            const SizedBox(height: HyfaeTokens.space3),
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space2,
              children: <Widget>[
                FilledButton.icon(
                  icon: const Icon(Icons.add),
                  label: Text(l10n.sharingAddRule),
                  onPressed: () => _editRule(null),
                ),
                OutlinedButton.icon(
                  icon: const Icon(Icons.rule),
                  label: Text(l10n.sharingSimulator),
                  onPressed: () => showSharingSimulator(context),
                ),
                FilledButton.icon(
                  icon: const Icon(Icons.save_outlined),
                  label: Text(
                    _saving ? l10n.sharingSaving : l10n.sharingSavePolicy,
                  ),
                  onPressed: _saving ? null : () => _save(draft),
                ),
              ],
            ),
          ],
        );
      },
    );
  }

  Widget _numberField(TextEditingController controller, String label) {
    return TextField(
      controller: controller,
      decoration: InputDecoration(labelText: label, isDense: true),
      keyboardType: TextInputType.number,
      onChanged: (_) => _dirty = true,
    );
  }

  SharingPolicy _personalPolicy(SharingPolicy current) {
    final rules = current.rules
        .where((rule) => rule.id != 'personal-family')
        .toList();
    rules.insert(
      0,
      const SharingRule(
        id: 'personal-family',
        enabled: true,
        resource: ResourceSelector(scope: 'own'),
        audience: AudienceSelector(kind: 'family'),
        discover: true,
        serve: true,
      ),
    );
    return current.copyWith(enabled: true, rules: rules);
  }

  SharingPolicy _knownPolicy(SharingPolicy current) {
    return current.copyWith(
      enabled: true,
      rules: current.rules
          .where((rule) => rule.id != 'default-welcome')
          .toList(),
    );
  }

  SharingPolicy _discoveryPolicy(SharingPolicy current) {
    return current.copyWith(
      enabled: true,
      rules: const <SharingRule>[
        SharingRule(
          id: 'default-discovery',
          enabled: true,
          resource: ResourceSelector(scope: 'all'),
          audience: AudienceSelector(kind: 'everyone'),
          discover: true,
          serve: false,
        ),
      ],
    );
  }

  Future<void> _editRule(SharingRule? existing) async {
    final draft = _draft;
    if (draft == null) return;
    final result = await showSharingRuleEditor(
      context,
      existing: existing,
      newId: 'rule-${draft.rules.length + 1}',
    );
    if (result == null || !mounted) return;
    final rules = List<SharingRule>.of(draft.rules);
    if (existing == null) {
      rules.add(result.rule);
    } else {
      final index = rules.indexWhere((rule) => rule.id == existing.id);
      if (index >= 0) rules[index] = result.rule;
    }
    setState(() => _setDraft(draft.copyWith(rules: rules)));
    if (result.retain || result.subscribe) {
      try {
        await ref
            .read(sharingServiceProvider)
            .applyCollectionIntent(
              result.rule,
              retain: result.retain,
              subscribe: result.subscribe,
            );
      } catch (error) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(
                AppLocalizations.of(
                  context,
                ).sharingCollectionFailed(error.toString()),
              ),
            ),
          );
        }
      }
    }
  }

  void _deleteRule(int index) {
    final draft = _draft;
    if (draft == null) return;
    final rules = List<SharingRule>.of(draft.rules)..removeAt(index);
    setState(() => _setDraft(draft.copyWith(rules: rules)));
  }

  void _moveRule(int from, int to) {
    final draft = _draft;
    if (draft == null || to < 0 || to >= draft.rules.length) return;
    final rules = List<SharingRule>.of(draft.rules);
    final rule = rules.removeAt(from);
    rules.insert(to, rule);
    setState(() => _setDraft(draft.copyWith(rules: rules)));
  }

  Future<void> _save(SharingPolicy policy) async {
    final l10n = AppLocalizations.of(context);
    final updated = policy.copyWith(
      maxConcurrent:
          int.tryParse(_maxConcurrent.text.trim()) ?? policy.maxConcurrent,
      perRequesterConcurrent:
          int.tryParse(_perPeerConcurrent.text.trim()) ??
          policy.perRequesterConcurrent,
      uploadBytesPerSecond:
          (int.tryParse(_uploadRateMb.text.trim()) ?? 0) * 1024 * 1024,
    );
    setState(() => _saving = true);
    try {
      final saved = await ref
          .read(sharingPolicyProvider.notifier)
          .save(updated);
      if (mounted) {
        _setDraft(saved, dirty: false);
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.sharingPolicySaved)));
      }
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.sharingPolicySaveFailed(error.toString())),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }
}

class _PresetButton extends StatelessWidget {
  const _PresetButton({required this.label, required this.onPressed});
  final String label;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return OutlinedButton(onPressed: onPressed, child: Text(label));
  }
}

class _RuleRow extends StatelessWidget {
  const _RuleRow({
    required this.rule,
    required this.advanced,
    required this.first,
    required this.last,
    required this.onEdit,
    required this.onDelete,
    required this.onUp,
    required this.onDown,
    required this.onEnabled,
  });

  final SharingRule rule;
  final bool advanced;
  final bool first;
  final bool last;
  final VoidCallback onEdit;
  final VoidCallback onDelete;
  final VoidCallback onUp;
  final VoidCallback onDown;
  final ValueChanged<bool> onEnabled;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final services = <String>[
      if (rule.discover) l10n.sharingDiscover,
      if (rule.serve) l10n.sharingServe,
      if (rule.mirror) l10n.sharingMirror,
    ];
    return Card(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space2),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Switch(value: rule.enabled, onChanged: onEnabled),
                Expanded(child: Text(rule.id)),
              ],
            ),
            Text(
              '${rule.resource.scope}${rule.resource.value.isEmpty ? '' : ':${rule.resource.value}'}'
              ' → ${rule.audience.kind}\n${services.join(' · ')}',
              style: HyfaeText.bodySmall,
            ),
            Wrap(
              alignment: WrapAlignment.end,
              children: <Widget>[
                if (advanced) ...<Widget>[
                  IconButton(
                    tooltip: l10n.sharingMoveUp,
                    icon: const Icon(Icons.arrow_upward),
                    onPressed: first ? null : onUp,
                  ),
                  IconButton(
                    tooltip: l10n.sharingMoveDown,
                    icon: const Icon(Icons.arrow_downward),
                    onPressed: last ? null : onDown,
                  ),
                ],
                IconButton(
                  tooltip: l10n.sharingEditRule,
                  icon: const Icon(Icons.edit_outlined),
                  onPressed: onEdit,
                ),
                IconButton(
                  tooltip: l10n.sharingDeleteRule,
                  icon: const Icon(Icons.delete_outline),
                  onPressed: onDelete,
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
