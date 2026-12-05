import 'package:battery_plus/battery_plus.dart';
import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/providers/device_condition_bridge.dart';

/// The device-condition bridge's mapping contract (the data-saver
/// spec's fail-open rule made testable): the pushed condition says
/// exactly what the host observed and nothing it did not — an unknown
/// half claims nothing, and no mapping ever fabricates a claim the
/// engine's Effective() would treat as evidence.
void main() {
  group('meteredFromResults', () {
    test('mobile is metered', () {
      expect(meteredFromResults(<ConnectivityResult>[ConnectivityResult.mobile]),
          isTrue);
    });

    test('wifi and ethernet are not metered', () {
      expect(meteredFromResults(<ConnectivityResult>[ConnectivityResult.wifi]),
          isFalse);
      expect(
          meteredFromResults(
              <ConnectivityResult>[ConnectivityResult.ethernet]),
          isFalse);
    });

    test('a lone none claims nothing (null)', () {
      expect(meteredFromResults(<ConnectivityResult>[ConnectivityResult.none]),
          isNull);
    });

    test('mobile alongside none is still metered', () {
      // Multiple simultaneous interfaces: the conservative billing
      // answer wins over the absent one.
      expect(
        meteredFromResults(<ConnectivityResult>[
          ConnectivityResult.mobile,
          ConnectivityResult.none,
        ]),
        isTrue,
      );
    });

    test('mobile alongside wifi is metered (metered wins)', () {
      expect(
        meteredFromResults(<ConnectivityResult>[
          ConnectivityResult.wifi,
          ConnectivityResult.mobile,
        ]),
        isTrue,
      );
    });
  });

  group('chargingFromState', () {
    test('charging and full report external power', () {
      expect(chargingFromState(BatteryState.charging).charging, isTrue);
      expect(chargingFromState(BatteryState.full).charging, isTrue);
      expect(chargingFromState(BatteryState.full).retractLevel, isFalse,
          reason: 'a full battery is a reading; the rule never fires '
              'while charging, but the level claim stands');
    });

    test('connectedNotCharging is external power (7.x enum)', () {
      // A charge limit or a weak adapter: plugged in, battery idle. The
      // rule must never fire while the device is on external power.
      expect(chargingFromState(BatteryState.connectedNotCharging).charging,
          isTrue);
      expect(
          chargingFromState(BatteryState.connectedNotCharging).retractLevel,
          isFalse);
    });

    test('discharging is not charging and keeps the level', () {
      final result = chargingFromState(BatteryState.discharging);
      expect(result.charging, isFalse);
      expect(result.retractLevel, isFalse);
    });

    test('unknown claims no power state and retracts the level', () {
      final result = chargingFromState(BatteryState.unknown);
      expect(result.charging, isFalse);
      expect(result.retractLevel, isTrue);
    });
  });

  group('composeCondition', () {
    test('an unread half falls to the engine zero value', () {
      final json = composeCondition().toJson();
      expect(json['Metered'], isFalse);
      expect(json['Charging'], isFalse);
      expect(json['BatteryPct'], -1);
    });

    test('a read half carries its observation', () {
      final json = composeCondition(metered: true, charging: false, batteryPct: 42)
          .toJson();
      expect(json['Metered'], isTrue);
      expect(json['Charging'], isFalse);
      expect(json['BatteryPct'], 42);
    });

    test('the pushed shape is the wire contract the Go Condition parses',
        () {
      // The Go side reads Metered/Charging/BatteryPct (policy.go's
      // Condition); a key drift breaks at the engine, not silently.
      expect(composeCondition().toJson().keys.toSet(),
          <String>{'Metered', 'Charging', 'BatteryPct'});
    });
  });

  group('asConnectivityResults', () {
    test('a 6.x list answer passes through', () {
      expect(
        asConnectivityResults(<ConnectivityResult>[
          ConnectivityResult.wifi,
          ConnectivityResult.vpn,
        ]),
        <ConnectivityResult>[ConnectivityResult.wifi, ConnectivityResult.vpn],
      );
    });

    test('a 5.x single answer wraps', () {
      expect(asConnectivityResults(ConnectivityResult.mobile),
          <ConnectivityResult>[ConnectivityResult.mobile]);
    });

    test('an unreadable answer is empty (claims nothing)', () {
      expect(asConnectivityResults('garbage'), isEmpty);
    });
  });

  test('the engine zero condition never satisfies the battery rule',
      () {
    // The end-to-end failure this wiring closes: a host that never
    // pushes (the pre-bridge shape) leaves Effective() at Full no
    // matter what the policy says — pinned here so a later engine
    // change cannot silently make an absent reading restrictive.
    final json = composeCondition().toJson();
    expect(
      json['BatteryPct'],
      anyOf(isNegative, equals(-1)),
      reason: 'the fail-open reading must be outside 0-100, '
          'so batteryRuleApplies (BatteryPct >= 0) stays false',
    );
  });
}
