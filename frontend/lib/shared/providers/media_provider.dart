import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';

class MediaConfigState {
  final String blossomServer;
  final bool blossomEnabled;

  const MediaConfigState({
    this.blossomServer = '',
    this.blossomEnabled = true,
  });
}

final mediaConfigProvider =
    AsyncNotifierProvider<MediaConfigNotifier, MediaConfigState>(
  MediaConfigNotifier.new,
);

class MediaConfigNotifier extends AsyncNotifier<MediaConfigState> {
  @override
  Future<MediaConfigState> build() async {
    final engine = ref.watch(engineProvider);

    final config = await EngineHelper.sendQuery(
      engine: engine,
      module: 'media',
      operation: BackendEndpoints.mediaConfigGet,
    );

    return MediaConfigState(
      blossomServer: config['blossomServer']?.toString() ?? '',
      blossomEnabled: config['blossomEnabled'] == true,
    );
  }

  Future<void> setBlossomEnabled(bool enabled) async {
    final engine = ref.read(engineProvider);
    await EngineHelper.sendCommand(
      engine: engine,
      module: 'media',
      operation: BackendEndpoints.mediaConfigSet,
      payload: {'blossomEnabled': enabled.toString()},
    );
    ref.invalidateSelf();
  }
}
