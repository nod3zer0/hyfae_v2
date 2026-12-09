import 'dart:async';

import 'package:battery_plus/battery_plus.dart';
import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import 'app_resume_observer.dart';
import 'data_saver_provider.dart';

/// The device-condition bridge (the data-saver spec's "push on change +
/// on resume" contract, wired at last): turns the platform's battery and
/// connectivity readings into [DeviceCondition] pushes through
/// `net.hostState`, on every change and on each app resume. One provider
/// mounted at the app root (`app.dart`), the same lifetime rule
/// followsChangedBridgeProvider keeps: the streams live as long as the
/// engine does, not as long as whichever screen is open.

/// The condition-mapping vocabulary, stated as data so the bridge and
/// its tests share one definition (fail-open by the spec's own rule:
/// unknown falls toward Full; spend is restricted only when the user's
/// own rule says so).
///
/// - `mobile` is metered; every other live connection (wifi, ethernet,
///   bluetooth, vpn, satellite) is not; a lone `none` claims nothing —
///   the last reading stands for a transient drop rather than declaring
///   the network unmetered. Multiple simultaneous interfaces: metered
///   wins, the conservative billing answer.
bool? meteredFromResults(List<ConnectivityResult> results) {
  if (results.contains(ConnectivityResult.none) && results.length == 1) {
    return null;
  }
  return results.contains(ConnectivityResult.mobile);
}

/// The battery half of a state change: charging (true when external
/// power, `BatteryState.full` included — a full battery on external
/// power is exactly the case the rule must never fire under) and
/// whether the level claim stands (`retractLevel` for unknown — a
/// desktop without a battery reads -1 from the level and never claims,
/// and an unreadable state never claims either). The caller pairs this
/// with a best-effort level read; this mapping alone decides the shape.
({bool charging, bool retractLevel}) chargingFromState(BatteryState state) {
  switch (state) {
    case BatteryState.charging:
    case BatteryState.full:
    // Connected to external power but not charging (a charge limit or
    // a weak adapter): external power is external power — the battery
    // rule must never fire while the device is plugged in, whatever
    // the battery is doing about it.
    case BatteryState.connectedNotCharging:
      return (charging: true, retractLevel: false);
    case BatteryState.unknown:
      return (charging: false, retractLevel: true);
    case BatteryState.discharging:
      return (charging: false, retractLevel: false);
  }
}

/// One push composition: a half never read claims nothing — the
/// engine's zero-value handling (metered false, BatteryPct -1) is the
/// fail-open default, and the pushed shape says exactly that: absent,
/// not zero.
DeviceCondition composeCondition({
  bool? metered,
  bool? charging,
  int? batteryPct,
}) => DeviceCondition(
  metered: metered ?? false,
  charging: charging ?? false,
  batteryPct: batteryPct ?? -1,
);

/// A 6.x `checkConnectivity`/`onConnectivityChanged` answer arrives as a
/// List; the single-result shape is the 5.x one. Normalizing here keeps
/// every call site on one vocabulary.
List<ConnectivityResult> asConnectivityResults(Object? raw) {
  if (raw is List<ConnectivityResult>) return raw;
  if (raw is ConnectivityResult) return <ConnectivityResult>[raw];
  return const <ConnectivityResult>[];
}

final deviceConditionBridgeProvider = Provider<void>((ref) {
  // kIsWeb guard (wasm-eviction ticket): battery_plus and
  // connectivity_plus ship no web implementation in this app, so every
  // read/stream lands in MissingPluginException — the console log the
  // wasm session fills with on boot and each resume. Nothing here can
  // claim anything on the web tier; the engine's fail-open zero-value
  // handling is the state the bridge would push anyway.
  if (kIsWeb) return;

  final Battery battery = Battery();
  final Connectivity connectivity = Connectivity();

  // The latest reading of each half; the push composes both, so a
  // battery change does not erase the network reading and vice versa.
  // Nullable: null = "never read, claim nothing".
  bool? metered;
  bool? charging;
  int? batteryPct;

  Future<void> push() async {
    await ref.read(engineProvider).query(
      module: BackendEndpoints.netModule,
      operation: BackendEndpoints.netHostState,
      payload: composeCondition(
        metered: metered,
        charging: charging,
        batteryPct: batteryPct,
      ).toJson(),
    );
  }

  void pushUnawaited() {
    unawaited(push());
  }

  // Best-effort level read: -1 means no battery (a desktop without
  // one) — claim nothing, the battery rule needs a usable reading to
  // fire. A failed read leaves the previous value standing.
  Future<void> readLevel() async {
    try {
      final int level = await battery.batteryLevel;
      if (level >= 0) batteryPct = level;
    } catch (e) {
      // ignore: avoid_print
      print('device condition: battery level read failed: $e');
    }
  }

  StreamSubscription<List<ConnectivityResult>>? connectivitySub;
  StreamSubscription<BatteryState>? batterySub;

  try {
    // The first reading comes from checkConnectivity, then the stream
    // keeps it fresh. A failed plugin read is logged, named, and the
    // half stays null — fail-open, never a silent metered claim.
    unawaited(() async {
      try {
        metered = meteredFromResults(
          asConnectivityResults(await connectivity.checkConnectivity()),
        );
        pushUnawaited();
      } catch (e) {
        // ignore: avoid_print
        print('device condition: connectivity read failed: $e');
      }
    }());
    connectivitySub = connectivity.onConnectivityChanged.listen((raw) {
      metered = meteredFromResults(asConnectivityResults(raw));
      pushUnawaited();
    }, onError: (Object e) {
      // ignore: avoid_print
      print('device condition: connectivity stream failed: $e');
    });
  } catch (e) {
    // ignore: avoid_print
    print('device condition: connectivity unavailable: $e');
  }

  try {
    unawaited(() async {
      try {
        await readLevel();
        final ({bool charging, bool retractLevel}) mapped =
            chargingFromState(await battery.batteryState);
        charging = mapped.charging;
        if (mapped.retractLevel) batteryPct = null;
        pushUnawaited();
      } catch (e) {
        // ignore: avoid_print
        print('device condition: battery read failed: $e');
      }
    }());
    batterySub = battery.onBatteryStateChanged.listen((BatteryState state) {
      final ({bool charging, bool retractLevel}) mapped =
          chargingFromState(state);
      charging = mapped.charging;
      if (mapped.retractLevel) batteryPct = null;
      // The state change may also carry a level change; read it
      // best-effort so the pushed pair is consistent.
      unawaited(() async {
        await readLevel();
        pushUnawaited();
      }());
    }, onError: (Object e) {
      // ignore: avoid_print
      print('device condition: battery stream failed: $e');
    });
  } catch (e) {
    // ignore: avoid_print
    print('device condition: battery unavailable: $e');
  }

  // The resume push (the app_resume_observer pattern): returning to the
  // foreground re-reads both halves — Android cuts streams while
  // dozed, and a long backgrounded stretch may have changed everything.
  observeAppResume(ref, () async {
    await readLevel();
    try {
      final ({bool charging, bool retractLevel}) mapped =
          chargingFromState(await battery.batteryState);
      charging = mapped.charging;
      if (mapped.retractLevel) batteryPct = null;
    } catch (_) {
      // The previous readings stand.
    }
    try {
      metered = meteredFromResults(
        asConnectivityResults(await connectivity.checkConnectivity()),
      );
    } catch (_) {
      // The previous reading stands.
    }
    pushUnawaited();
  });

  ref.onDispose(() {
    connectivitySub?.cancel();
    batterySub?.cancel();
  });
});
