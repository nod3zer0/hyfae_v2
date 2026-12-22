import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/cw_categories_provider.dart';
import '../../shared/providers/cw_preferences_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../moderation/content_warning_vocabulary.dart';

class CwBlurPanel extends ConsumerStatefulWidget {
  const CwBlurPanel({super.key});

  @override
  ConsumerState<CwBlurPanel> createState() => _CwBlurPanelState();
}

class _CwBlurPanelState extends ConsumerState<CwBlurPanel> {
  final _alias = TextEditingController();
  final _canonical = TextEditingController();
  CwPreferences? _edited;
  bool _writing = false;
  String? _error;

  CwPreferences get _preferences =>
      _edited ?? ref.read(cwPreferencesProvider).value ?? const CwPreferences();

  @override
  void dispose() {
    _alias.dispose();
    _canonical.dispose();
    super.dispose();
  }

  Future<void> _save(CwPreferences next) async {
    if (_writing) return;
    setState(() {
      _edited = next;
      _writing = true;
      _error = null;
    });
    try {
      final saved = await saveCwPreferences(ref, next);
      if (mounted) setState(() => _edited = saved);
    } on Exception catch (error) {
      if (mounted) {
        setState(() {
          _edited = null;
          _error = '$error';
        });
      }
    } finally {
      if (mounted) setState(() => _writing = false);
    }
  }

  Future<void> _setAction(String category, String action) async {
    final actions = Map<String, String>.of(_preferences.actions);
    if (action == _preferences.defaultAction) {
      actions.remove(category);
    } else {
      actions[category] = action;
    }
    await _save(_preferences.copyWith(actions: actions));
  }

  Future<void> _setGroup(CwGroup group, String action) async {
    final actions = Map<String, String>.of(_preferences.actions);
    for (final definition in standardCwDefinitions.where(
      (item) => item.group == group,
    )) {
      if (action == _preferences.defaultAction) {
        actions.remove(definition.category);
      } else {
        actions[definition.category] = action;
      }
    }
    await _save(_preferences.copyWith(actions: actions));
  }

  Future<void> _addSynonym() async {
    final alias = normalizeCwCategory(_alias.text);
    final canonical = canonicalCwCategory(
      _canonical.text,
      _preferences.synonyms,
    );
    if (alias.isEmpty || canonical.isEmpty || alias == canonical) return;
    final synonyms = Map<String, String>.of(_preferences.synonyms)
      ..[alias] = canonical;
    await _save(_preferences.copyWith(synonyms: synonyms));
    _alias.clear();
    _canonical.clear();
  }

  String _actionLabel(AppLocalizations l10n, String action) => switch (action) {
    'blur' => l10n.settingsCwBlur,
    'hide' => l10n.settingsCwHide,
    _ => l10n.settingsCwShow,
  };

  Widget _actionChoices(
    AppLocalizations l10n,
    String selected,
    ValueChanged<String> select,
  ) {
    return Wrap(
      spacing: HyfaeTokens.space1,
      children: [
        for (final action in const ['show', 'blur', 'hide'])
          ChoiceChip(
            label: Text(_actionLabel(l10n, action)),
            selected: selected == action,
            onSelected: _writing ? null : (_) => select(action),
          ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final asyncPreferences = ref.watch(cwPreferencesProvider);
    final preferences =
        _edited ?? asyncPreferences.value ?? const CwPreferences();
    final seen =
        <String>{
          for (final item
              in ref.watch(seenCwCategoriesProvider).value ??
                  const <SeenCwCategory>[])
            preferences.canonical(item.category),
          ...preferences.actions.keys,
        }..removeWhere(
          (category) =>
              category.isEmpty || standardCwCategories.contains(category),
        );
    return ExpansionTile(
      title: Text(l10n.settingsCwPolicyTitle, style: HyfaeText.body),
      subtitle: Text(
        l10n.settingsCwPolicySubtitle,
        style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
      ),
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space3),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (_error != null)
                Text(
                  _error!,
                  style: HyfaeText.caption.copyWith(color: HyfaeColors.red),
                ),
              if (asyncPreferences.isLoading && _edited == null)
                const Padding(
                  padding: EdgeInsets.all(HyfaeTokens.space3),
                  child: Center(
                    child: CircularProgressIndicator(strokeWidth: 2),
                  ),
                )
              else ...[
                const SizedBox(height: HyfaeTokens.space2),
                Text(l10n.settingsCwDefaultLabel, style: HyfaeText.bodySmall),
                _actionChoices(
                  l10n,
                  preferences.defaultAction,
                  (action) =>
                      _save(preferences.copyWith(defaultAction: action)),
                ),
                for (final group in CwGroup.values)
                  ExpansionTile(
                    tilePadding: EdgeInsets.zero,
                    childrenPadding: EdgeInsets.zero,
                    title: Text(
                      cwGroupLabel(l10n, group),
                      style: HyfaeText.bodySmall,
                    ),
                    trailing: PopupMenuButton<String>(
                      tooltip: l10n.settingsCwSetGroup,
                      icon: const Icon(Icons.tune, size: 18),
                      onSelected: (action) => _setGroup(group, action),
                      itemBuilder: (_) => [
                        for (final action in const ['show', 'blur', 'hide'])
                          PopupMenuItem(
                            value: action,
                            child: Text(_actionLabel(l10n, action)),
                          ),
                      ],
                    ),
                    children: [
                      for (final definition in standardCwDefinitions.where(
                        (item) => item.group == group,
                      ))
                        Padding(
                          padding: const EdgeInsets.only(
                            bottom: HyfaeTokens.space1,
                          ),
                          child: Row(
                            children: [
                              Expanded(
                                child: Text(
                                  cwCategoryLabel(l10n, definition.category),
                                ),
                              ),
                              DropdownButton<String>(
                                value: preferences.actionFor(
                                  definition.category,
                                ),
                                onChanged: _writing
                                    ? null
                                    : (action) => _setAction(
                                        definition.category,
                                        action!,
                                      ),
                                items: [
                                  for (final action in const [
                                    'show',
                                    'blur',
                                    'hide',
                                  ])
                                    DropdownMenuItem(
                                      value: action,
                                      child: Text(_actionLabel(l10n, action)),
                                    ),
                                ],
                              ),
                            ],
                          ),
                        ),
                    ],
                  ),
                if (seen.isNotEmpty)
                  ExpansionTile(
                    tilePadding: EdgeInsets.zero,
                    title: Text(
                      l10n.moderationCwSeenSection,
                      style: HyfaeText.bodySmall,
                    ),
                    children: [
                      for (final category in seen)
                        Row(
                          children: [
                            Expanded(
                              child: Text(cwCategoryLabel(l10n, category)),
                            ),
                            DropdownButton<String>(
                              value: preferences.actionFor(category),
                              onChanged: _writing
                                  ? null
                                  : (action) => _setAction(category, action!),
                              items: [
                                for (final action in const [
                                  'show',
                                  'blur',
                                  'hide',
                                ])
                                  DropdownMenuItem(
                                    value: action,
                                    child: Text(_actionLabel(l10n, action)),
                                  ),
                              ],
                            ),
                          ],
                        ),
                    ],
                  ),
                const Divider(),
                Text(l10n.settingsCwSynonymsTitle, style: HyfaeText.body),
                Text(
                  l10n.settingsCwSynonymsSubtitle,
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
                for (final entry in preferences.synonyms.entries)
                  ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    title: Text(
                      l10n.settingsCwSynonymPair(entry.key, entry.value),
                    ),
                    trailing: IconButton(
                      tooltip: l10n.settingsCwSynonymRemove,
                      onPressed: _writing
                          ? null
                          : () {
                              final synonyms = Map<String, String>.of(
                                preferences.synonyms,
                              )..remove(entry.key);
                              _save(preferences.copyWith(synonyms: synonyms));
                            },
                      icon: const Icon(Icons.delete_outline, size: 18),
                    ),
                  ),
                Row(
                  children: [
                    Expanded(
                      child: TextField(
                        controller: _alias,
                        decoration: InputDecoration(
                          labelText: l10n.settingsCwSynonymAliasLabel,
                          isDense: true,
                        ),
                      ),
                    ),
                    const SizedBox(width: HyfaeTokens.space2),
                    Expanded(
                      child: TextField(
                        controller: _canonical,
                        decoration: InputDecoration(
                          labelText: l10n.settingsCwSynonymCanonicalLabel,
                          isDense: true,
                        ),
                        onSubmitted: (_) => _addSynonym(),
                      ),
                    ),
                    IconButton(
                      tooltip: l10n.settingsCwSynonymAdd,
                      onPressed: _writing ? null : _addSynonym,
                      icon: const Icon(Icons.add, color: HyfaeTokens.accent),
                    ),
                  ],
                ),
              ],
              const SizedBox(height: HyfaeTokens.space2),
            ],
          ),
        ),
      ],
    );
  }
}
