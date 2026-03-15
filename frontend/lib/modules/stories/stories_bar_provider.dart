import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'stories_bar_widget.dart';

final storiesBarProvider =
    NotifierProvider.autoDispose<StoriesBarController, List<StoryBarItem>>(
      StoriesBarController.new,
    );

class StoriesBarController extends Notifier<List<StoryBarItem>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  @override
  List<StoryBarItem> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestStories());
    return _dummyStories();
  }

  Future<void> _requestStories() async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'stories',
            operation: BackendEndpoints.storiesList,
            type: EngineOperationType.query,
            payload: const <String, Object?>{'limit': 30},
          ),
        );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'stories' || event.operation != BackendEndpoints.storiesList) {
      return;
    }

    final Object? rawItems = event.payload['items'];
    if (rawItems is! List) {
      return;
    }

    final List<StoryBarItem> parsed =
        rawItems
            .whereType<Map>()
            .map((Map item) => _mapStory(item.cast<String, Object?>()))
            .where(
              (StoryBarItem item) => item.expiresAt.isAfter(DateTime.now()),
            )
            .toList(growable: false)
          ..sort((StoryBarItem a, StoryBarItem b) {
            final int byScore = b.wotScore.compareTo(a.wotScore);
            if (byScore != 0) {
              return byScore;
            }
            return a.expiresAt.compareTo(b.expiresAt);
          });

    state = parsed;
  }

  StoryBarItem _mapStory(Map<String, Object?> json) {
    return StoryBarItem(
      id: json['id']?.toString() ?? '',
      nickname: json['nickname']?.toString() ?? 'anon',
      avatarUrl: json['avatarUrl']?.toString(),
      expiresAt:
          DateTime.tryParse(json['expiresAt']?.toString() ?? '') ??
          DateTime.now(),
      wotScore: _asDouble(json['wotScore']) ?? 0,
    );
  }

  int _nextRequestId() {
    _requestCounter += 1;
    return _requestCounter;
  }

  double? _asDouble(Object? value) {
    if (value is double) {
      return value;
    }
    if (value is int) {
      return value.toDouble();
    }
    if (value is String) {
      return double.tryParse(value);
    }
    return null;
  }

  List<StoryBarItem> _dummyStories() {
    final DateTime now = DateTime.now();
    return <StoryBarItem>[
      StoryBarItem(
        id: 'dummy-story-1',
        nickname: 'alice',
        expiresAt: now.add(const Duration(hours: 12)),
        wotScore: 4.7,
      ),
      StoryBarItem(
        id: 'dummy-story-2',
        nickname: 'bob',
        expiresAt: now.add(const Duration(hours: 8)),
        wotScore: 3.8,
      ),
      StoryBarItem(
        id: 'dummy-story-3',
        nickname: 'carol',
        expiresAt: now.add(const Duration(hours: 22)),
        wotScore: 4.2,
      ),
    ];
  }
}
