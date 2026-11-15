import 'dart:async';

import 'package:flutter/foundation.dart' show immutable;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../contracts/backend_endpoints.dart';

/// Focus mode's registry introspection (the focus-mode spec's settled
/// design): the engine's standing module IDs, consulted ONCE at boot.
/// A disabled module is absent from the engine (the config gate), so it
/// is absent from this answer — no config passthrough that could drift.
final activeModulesProvider = FutureProvider<Set<String>>((Ref ref) async {
  try {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.netModule,
      operation: BackendEndpoints.netModules,
      payload: const <String, Object?>{},
    );
    // The bare-list payload arrives under 'result' (the event bridge's
    // wrap convention for bare arrays — backend_contracts.dart).
    return switch (payload) {
      <String, Object?>{'result': final List<Object?> rows} =>
        rows.map((Object? m) => m.toString()).toSet(),
      _ => const <String>{'__registry_unknown__'},
    };
  } catch (_) {
    // A registry that could not be read (bridge not yet up, a test
    // harness without the net host) fails open: every tab shows, the
    // pre-focus-mode behavior. Focus mode is a strictness feature, and
    // failing to read its registry must not blind the whole app.
    return const <String>{'__registry_unknown__'};
  }
});

/// Whether a nav surface's backing module is standing. The sentinel
/// ('__registry_unknown__') means the registry could not be read —
/// every surface shows (fail-open, see above). Tabs whose module is
/// disabled are hidden; the core tabs (Feed, Profile) always stand.
@immutable
final class ModuleVisibility {
  const ModuleVisibility(this.active);
  final Set<String> active;

  bool visible(String moduleId) =>
      active.contains('__registry_unknown__') || active.contains(moduleId);

  /// Wiki + community-backed review UI. Both are discontinued by
  /// default; only a registry explicitly named both retains these rows.
  /// Registry-read failure stays fail-open for same reason as the tabs:
  /// a read/host unavailable in isolated harnesses is not evidence of a
  /// deliberately discontinued backend.
  bool get factChecksAvailable => visible('wiki') && visible('community');
}

final moduleVisibilityProvider = Provider<ModuleVisibility>(
  (Ref ref) => ModuleVisibility(
    ref.watch(activeModulesProvider).asData?.value ??
        const <String>{'__registry_unknown__'},
  ),
);
