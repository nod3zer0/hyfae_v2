import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Last successful presentation snapshots for one engine session.
///
/// The ProviderScope is keyed by the engine instance, so disposing that scope
/// drops every snapshot with it. Keys include the query arguments; values keep
/// their parsed models by reference rather than serializing a second database.
class SessionDataCache {
  static const int _maxEntries = 128;

  final Map<Object, Object> _values = <Object, Object>{};
  final Map<Object, Future<Object>> _inFlight = <Object, Future<Object>>{};

  T? read<T extends Object>(Object key) {
    final Object? value = _values[key];
    return value is T ? value : null;
  }

  Iterable<MapEntry<Object, Object>> get entries => _values.entries;

  void write(Object key, Object value) {
    _values.remove(key);
    _values[key] = value;
    if (_values.length <= _maxEntries) return;
    Object? evict;
    for (final Object candidate in _values.keys) {
      if (!_inFlight.containsKey(candidate)) {
        evict = candidate;
        break;
      }
    }
    if (evict != null) _values.remove(evict);
  }

  /// Updates cached projections without changing their keys or recency order.
  void updateValues<T extends Object>(T Function(T value) update) {
    _values.updateAll((_, Object value) => value is T ? update(value) : value);
  }

  /// Shares one authoritative read across rebuilds and simultaneous gestures.
  /// A failed read leaves the last successful snapshot available.
  Future<T> run<T extends Object>(Object key, Future<T> Function() query) {
    final Future<Object>? pending = _inFlight[key];
    if (pending != null) return pending as Future<T>;

    late final Future<T> tracked;
    tracked = Future<T>.sync(query)
        .then((T value) {
          write(key, value);
          return value;
        })
        .whenComplete(() {
          if (identical(_inFlight[key], tracked)) _inFlight.remove(key);
        });
    _inFlight[key] = tracked;
    return tracked;
  }

  void clear() {
    _values.clear();
    _inFlight.clear();
  }
}

final sessionDataCacheProvider = Provider<SessionDataCache>((ref) {
  final SessionDataCache cache = SessionDataCache();
  ref.onDispose(cache.clear);
  return cache;
});

/// Cache-first query lifecycle for simple request/response surfaces.
///
/// build returns a held value synchronously and starts revalidation in the
/// background. Controllers may remain autoDispose: their subscriptions and
/// network work end off-screen, while the engine-scoped snapshot survives.
abstract class SessionQueryController<T extends Object>
    extends Notifier<AsyncValue<T>> {
  Object get cacheKey;

  Future<T> fetch();

  void onBuild() {}

  T? seedFromCache(SessionDataCache cache) => cache.read<T>(cacheKey);

  /// Returns the shared read for dependents that previously used `.future`.
  Future<T> load() {
    return ref.read(sessionDataCacheProvider).run<T>(cacheKey, fetch);
  }

  @override
  AsyncValue<T> build() {
    final T? cached = seedFromCache(ref.read(sessionDataCacheProvider));
    onBuild();
    unawaited(refresh());
    return cached == null
        ? AsyncValue<T>.loading()
        : AsyncValue<T>.data(cached);
  }

  Future<void> refresh() async {
    // Create the future before the first await. In particular, do not write
    // state synchronously here: Riverpod has not assigned build's initial
    // state yet when this is called from build().
    final Future<T> read = load();
    try {
      final T value = await read;
      if (ref.mounted) state = AsyncValue<T>.data(value);
    } catch (error, stack) {
      if (!ref.mounted) return;
      if (state.hasValue) {
        debugPrint('$runtimeType refresh failed; keeping cached data: $error');
        return;
      }
      state = AsyncError<T>(error, stack);
    }
  }
}
