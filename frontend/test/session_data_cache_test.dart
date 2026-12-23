import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/providers/session_data_cache.dart';
import 'package:frontend/shared/widgets/async_screen_view.dart';

final _queryHandlerProvider = Provider<Future<String> Function()>((ref) {
  throw UnimplementedError('query handler must be overridden');
});

final _testQueryProvider =
    NotifierProvider.autoDispose<_TestQueryController, AsyncValue<String>>(
      _TestQueryController.new,
    );

class _TestQueryController extends SessionQueryController<String> {
  @override
  Object get cacheKey => 'test-query';

  @override
  Future<String> fetch() => ref.read(_queryHandlerProvider)();
}

Future<void> _flush() => Future<void>.delayed(Duration.zero);

void main() {
  test(
    'rebuild returns the held value before revalidation completes',
    () async {
      final first = Completer<String>();
      final second = Completer<String>();
      var calls = 0;
      final container = ProviderContainer(
        overrides: [
          _queryHandlerProvider.overrideWithValue(() {
            calls++;
            return calls == 1 ? first.future : second.future;
          }),
        ],
      );
      addTearDown(container.dispose);
      final sub = container.listen(_testQueryProvider, (_, __) {});
      addTearDown(sub.close);

      expect(container.read(_testQueryProvider), isA<AsyncLoading<String>>());
      first.complete('held');
      await _flush();
      await _flush();
      expect(container.read(_testQueryProvider).value, 'held');

      container.invalidate(_testQueryProvider);
      final restored = container.read(_testQueryProvider);

      expect(restored, isA<AsyncData<String>>());
      expect(restored.value, 'held');
      expect(calls, 2, reason: 'the cached render still revalidates');

      second.complete('fresh');
      await _flush();
      await _flush();
      expect(container.read(_testQueryProvider).value, 'fresh');
    },
  );

  test('a failed refresh leaves renderable held data', () async {
    var calls = 0;
    final container = ProviderContainer(
      overrides: [
        _queryHandlerProvider.overrideWithValue(() {
          calls++;
          if (calls == 1) return Future<String>.value('held');
          return Future<String>.error(StateError('offline'));
        }),
      ],
    );
    addTearDown(container.dispose);
    final sub = container.listen(_testQueryProvider, (_, __) {});
    addTearDown(sub.close);
    await _flush();
    await _flush();

    await container.read(_testQueryProvider.notifier).refresh();
    final state = container.read(_testQueryProvider);
    final view = state.toViewValue();

    expect(state, isA<AsyncData<String>>());
    expect(state.hasValue, isTrue);
    expect(state.value, 'held');
    expect(view.isLoading, isFalse);
    expect(view.error, isNull);
    expect(view.data, 'held');
  });

  test('simultaneous reads share one in-flight query', () async {
    final cache = SessionDataCache();
    final completer = Completer<String>();
    var calls = 0;
    Future<String> query() {
      calls++;
      return completer.future;
    }

    final first = cache.run<String>('shared', query);
    final second = cache.run<String>('shared', query);

    expect(identical(first, second), isTrue);
    expect(calls, 1);
    completer.complete('value');
    expect(await Future.wait<String>([first, second]), ['value', 'value']);
    expect(cache.read<String>('shared'), 'value');

    await cache.run<String>('shared', () {
      calls++;
      return Future<String>.value('next');
    });
    expect(calls, 2, reason: 'only the in-flight read is shared');
  });

  test('provider scopes isolate cached account data', () {
    final first = ProviderContainer();
    final second = ProviderContainer();
    addTearDown(first.dispose);
    addTearDown(second.dispose);

    first.read(sessionDataCacheProvider).write('private', 'first-account');

    expect(
      first.read(sessionDataCacheProvider).read<String>('private'),
      'first-account',
    );
    expect(
      second.read(sessionDataCacheProvider).read<String>('private'),
      isNull,
    );
  });
}
