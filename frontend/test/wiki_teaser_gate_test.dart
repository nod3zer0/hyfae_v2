import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/wiki_teaser_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/modules/active_modules_provider.dart';

void main() {
  test('a retired wiki module is never queried for feed teasers', () async {
    final engine = _RecordingEngine();
    final container = ProviderContainer(
      overrides: [
        engineProvider.overrideWithValue(engine),
        moduleVisibilityProvider.overrideWithValue(
          const ModuleVisibility(<String>{'post'}),
        ),
      ],
    );
    addTearDown(container.dispose);

    final state = container.read(wikiTeaserProvider);
    expect(state.loading, isFalse);
    expect(state.articles, isEmpty);
    expect(engine.queries, isEmpty);
  });
}

class _RecordingEngine implements HyfaeEngine {
  final queries = <String>[];
  final _events = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _events.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    queries.add('${request.module}.${request.operation}');
    return request.requestId;
  }

  @override
  Future<void> shutdown() => _events.close();
}
