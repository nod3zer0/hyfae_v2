import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/events/location_provider.dart';

void main() {
  test('Prague encodes to standard approximate geohash', () {
    expect(encodeGeohash(50.0755, 14.4378, 5), 'u2fkb');
  });

  test('precise venue uses seven characters and preserves area prefix', () {
    final precise = encodeGeohash(50.0755, 14.4378, 7);
    expect(precise.length, 7);
    expect(precise.startsWith('u2fkb'), isTrue);
  });

  test('decode recovers the selected area center', () {
    final point = decodeGeohash('u2fkb');
    expect(point.latitude, closeTo(50.0755, 0.01));
    expect(point.longitude, closeTo(14.4378, 0.01));
  });

  test('invalid precision is rejected', () {
    expect(() => encodeGeohash(50, 14, 0), throwsArgumentError);
    expect(() => encodeGeohash(50, 14, 13), throwsArgumentError);
  });
}
