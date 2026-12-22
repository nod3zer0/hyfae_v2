import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../modules/moderation/content_warning_vocabulary.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

class CwPreferences {
  const CwPreferences({
    this.defaultAction = 'blur',
    this.actions = const {},
    this.synonyms = const {},
  });

  factory CwPreferences.fromJson(Map<String, Object?> json) {
    Map<String, String> strings(String key) =>
        (json[key] as Map? ?? const {}).cast<String, Object?>().map(
          (key, value) =>
              MapEntry(normalizeCwCategory(key), value?.toString() ?? ''),
        )..removeWhere((key, value) => key.isEmpty || value.isEmpty);
    final action = json['default']?.toString() ?? 'blur';
    return CwPreferences(
      defaultAction: const {'show', 'blur', 'hide'}.contains(action)
          ? action
          : 'blur',
      actions: strings('actions'),
      synonyms: strings('synonyms'),
    );
  }

  final String defaultAction;
  final Map<String, String> actions;
  final Map<String, String> synonyms;

  String canonical(String value) => canonicalCwCategory(value, synonyms);

  String actionFor(String value) => actions[canonical(value)] ?? defaultAction;

  CwPreferences copyWith({
    String? defaultAction,
    Map<String, String>? actions,
    Map<String, String>? synonyms,
  }) => CwPreferences(
    defaultAction: defaultAction ?? this.defaultAction,
    actions: actions ?? this.actions,
    synonyms: synonyms ?? this.synonyms,
  );

  Map<String, Object?> toJson() => {
    'default': defaultAction,
    'actions': actions,
    'synonyms': synonyms,
  };
}

final cwPreferencesProvider = FutureProvider.autoDispose<CwPreferences>((
  ref,
) async {
  try {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.moderationModule,
          operation: BackendEndpoints.moderationCwSettingsGet,
          retries: 2,
        );
    return CwPreferences.fromJson(payload);
  } on Exception {
    return const CwPreferences();
  }
});

Future<CwPreferences> saveCwPreferences(
  WidgetRef ref,
  CwPreferences preferences,
) async {
  await ref
      .read(engineProvider)
      .command(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationCwSettingsSet,
        payload: preferences.toJson(),
      );
  ref.invalidate(cwPreferencesProvider);
  return preferences;
}
