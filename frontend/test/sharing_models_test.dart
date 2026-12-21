import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/models/sharing_models.dart';

import 'sharing_test_fixtures.dart';

void main() {
  test('sharing policy parses ordered rules, limits, and mirror action', () {
    final policy = SharingPolicy.fromJson(sharingPolicyJson());
    expect(policy.rules, hasLength(3));
    expect(policy.rules[2].mirror, isTrue);
    expect(policy.rules[2].limit.items, 32);
    expect(policy.rules[2].limit.poolBytes, 33554432);
    expect(policy.toJson()['rules'], hasLength(3));
  });

  test('observation parses RFC3339 timestamps and unknown bytes', () {
    final observations =
        sharingActivityJson()['observations']! as List<Object?>;
    final observation = ServeObservation.fromJson(
      (observations.single as Map).cast<String, Object?>(),
    );
    expect(observation.at, greaterThan(0));
    expect(observation.bytes, 2048);
    expect(formatSharingBytes(-1), 'unknown');
    expect(formatSharingBytes(2048), '2.0 KiB');
  });

  test('status preserves discovered coverage and device evidence', () {
    final snapshot = AvailabilitySnapshot.fromJson(sharingStatusJson());
    expect(snapshot.serving, isTrue);
    expect(snapshot.coverage.targetEvents, -1);
    expect(snapshot.coverage.heldMedia, 5);
    expect(snapshot.devices.single.deviceId, 'home-server');
  });
}
