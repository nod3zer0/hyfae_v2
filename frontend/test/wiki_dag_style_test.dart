import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/wiki/wiki_dag_style.dart';
import 'package:frontend/shared/theme/app_theme.dart';

void main() {
  group('colorForWotScore', () {
    test('scores >= 4 are accent (trusted)', () {
      expect(colorForWotScore(4.0), HyfaeColors.accent);
      expect(colorForWotScore(5.0), HyfaeColors.accent);
    });

    test('scores in [3, 4) are amber (neutral)', () {
      expect(colorForWotScore(3.0), HyfaeColors.amber);
      expect(colorForWotScore(3.9), HyfaeColors.amber);
    });

    test('scores below 3 are red (untrusted/debunked)', () {
      expect(colorForWotScore(2.9), HyfaeColors.red);
      expect(colorForWotScore(0.0), HyfaeColors.red);
    });
  });

  group('radiusForEndorsements', () {
    test('zero net endorsements returns the base radius', () {
      final base = radiusForEndorsements(0, 0);
      expect(radiusForEndorsements(3, 3), base);
    });

    test('more net endorsements increases radius', () {
      final small = radiusForEndorsements(1, 0);
      final large = radiusForEndorsements(8, 0);
      expect(large, greaterThan(small));
    });

    test('net endorsements never decrease radius below base', () {
      final base = radiusForEndorsements(0, 0);
      final debunked = radiusForEndorsements(0, 10);
      expect(debunked, base);
    });

    test('radius is clamped and does not grow unbounded', () {
      final huge = radiusForEndorsements(1000, 0);
      final atCap = radiusForEndorsements(10, 0);
      expect(huge, atCap);
    });
  });

  group('isHighDisagreement', () {
    test('debunks outweighing endorsements is high disagreement', () {
      expect(isHighDisagreement(1, 3), isTrue);
      expect(isHighDisagreement(0, 1), isTrue);
    });

    test('endorsements at or above debunks is not', () {
      expect(isHighDisagreement(3, 3), isFalse);
      expect(isHighDisagreement(5, 1), isFalse);
      expect(isHighDisagreement(0, 0), isFalse);
    });
  });

  group('agreementShare', () {
    test('null when nobody has verdicted', () {
      expect(agreementShare(0, 0), isNull);
    });

    test('share of endorsements with n', () {
      final (double share, int n) = agreementShare(7, 3)!;
      expect(share, closeTo(0.7, 0.001));
      expect(n, 10);
    });

    test('unanimous endorsement is 1.0', () {
      final (double share, int n) = agreementShare(4, 0)!;
      expect(share, 1.0);
      expect(n, 4);
    });
  });
}
