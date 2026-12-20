import '../../l10n/generated/app_localizations.dart';

const labelEffectTargets = {'person', 'post', 'media', 'object'};

List<String> labelEffectsForTargets(Set<String> targets) {
  final effects = <String>['none', 'blur', 'collapse'];
  final allPerson = targets.isNotEmpty && targets.every((t) => t == 'person');
  final allObjects = targets.isNotEmpty && targets.every((t) => t != 'person');
  if (allPerson) effects.addAll(['hide_author', 'hide_author_tag']);
  if (allObjects) effects.addAll(['hide', 'detach']);
  return effects;
}

String labelEffectName(AppLocalizations l10n, String effect) =>
    switch (effect) {
      'blur' => l10n.labelEffectBlur,
      'collapse' => l10n.labelEffectCollapse,
      'hide' => l10n.labelEffectHide,
      'hide_author' => l10n.labelEffectHideAuthor,
      'hide_author_tag' => l10n.labelEffectHideAuthorTag,
      'detach' => l10n.labelEffectDetach,
      _ => l10n.labelEffectBadge,
    };

String labelEffectPreview(
  AppLocalizations l10n,
  String effect,
  List<String> tags,
) {
  final scope = tags.isEmpty ? l10n.labelEffectEverywhere : tags.join(', ');
  return switch (effect) {
    'blur' => l10n.labelPreviewBlur(scope),
    'collapse' => l10n.labelPreviewCollapse(scope),
    'hide' => l10n.labelPreviewHide(scope),
    'hide_author' => l10n.labelPreviewHideAuthor(scope),
    'hide_author_tag' => l10n.labelPreviewHideAuthorTag(scope),
    'detach' => l10n.labelPreviewDetach(scope),
    _ => l10n.labelPreviewBadge,
  };
}

List<String> parseLabelTagScopes(String raw) {
  final tags = raw
      .split(',')
      .map((tag) => tag.trim().replaceFirst(RegExp(r'^#'), '').toLowerCase())
      .where((tag) => tag.isNotEmpty)
      .toSet()
      .toList(growable: false);
  return tags;
}
