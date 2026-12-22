import '../../l10n/generated/app_localizations.dart';

enum CwGroup { sexual, violence, health, accessibility, entertainment }

class CwDefinition {
  const CwDefinition(this.category, this.group);
  final String category;
  final CwGroup group;
}

const standardCwDefinitions = <CwDefinition>[
  CwDefinition('sexual', CwGroup.sexual),
  CwDefinition('nudity', CwGroup.sexual),
  CwDefinition('porn', CwGroup.sexual),
  CwDefinition('sexual-violence', CwGroup.sexual),
  CwDefinition('violence', CwGroup.violence),
  CwDefinition('gore', CwGroup.violence),
  CwDefinition('war', CwGroup.violence),
  CwDefinition('death', CwGroup.violence),
  CwDefinition('animal-abuse', CwGroup.violence),
  CwDefinition('self-harm', CwGroup.health),
  CwDefinition('suicide', CwGroup.health),
  CwDefinition('eating-disorder', CwGroup.health),
  CwDefinition('substance-use', CwGroup.health),
  CwDefinition('flashing', CwGroup.accessibility),
  CwDefinition('spoilers', CwGroup.entertainment),
];

final standardCwCategories = <String>[
  for (final definition in standardCwDefinitions) definition.category,
];

String normalizeCwCategory(String input) {
  var value = input.trim().toLowerCase().replaceAll(RegExp(r'\s+'), '-');
  if (value.startsWith('cw-')) value = value.substring(3);
  return value;
}

String canonicalCwCategory(String input, Map<String, String> synonyms) {
  var category = normalizeCwCategory(input);
  final seen = <String>{};
  while (synonyms.containsKey(category) && seen.add(category)) {
    category = synonyms[category]!;
  }
  return category;
}

String cwGroupLabel(AppLocalizations l10n, CwGroup group) => switch (group) {
  CwGroup.sexual => l10n.cwGroupSexual,
  CwGroup.violence => l10n.cwGroupViolence,
  CwGroup.health => l10n.cwGroupHealth,
  CwGroup.accessibility => l10n.cwGroupAccessibility,
  CwGroup.entertainment => l10n.cwGroupEntertainment,
};

String cwCategoryLabel(AppLocalizations l10n, String category) =>
    switch (category) {
      'violence' => l10n.moderationReasonCwViolence,
      'gore' => l10n.moderationReasonCwGore,
      'sexual' => l10n.moderationReasonCwSexual,
      'nudity' => l10n.moderationReasonCwNudity,
      'porn' => l10n.moderationReasonCwPorn,
      'sexual-violence' => l10n.moderationReasonCwSexualViolence,
      'war' => l10n.moderationReasonCwWar,
      'death' => l10n.moderationReasonCwDeath,
      'animal-abuse' => l10n.moderationReasonCwAnimalAbuse,
      'self-harm' => l10n.moderationReasonCwSelfHarm,
      'suicide' => l10n.moderationReasonCwSuicide,
      'eating-disorder' => l10n.moderationReasonCwEatingDisorder,
      'substance-use' => l10n.moderationReasonCwSubstanceUse,
      'flashing' => l10n.moderationReasonCwFlashing,
      'spoilers' => l10n.moderationReasonCwSpoilers,
      'unspecified' => l10n.moderationReasonCwUnspecified,
      _ => category,
    };

bool requiresMediaReviewValue(String value) =>
    value == 'csam' || value == 'nonconsensual-sexual-content';
