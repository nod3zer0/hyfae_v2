import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_filter_provider.dart';

void main() {
  final day = DateTime.utc(2026, 12, 19);

  test('near balanced and wider reach map to normalized exposure shares', () {
    final near = const FeedFilter(reach: 0).toRankParams(now: day);
    expect(near['nearShare'], 0.85);
    expect(near['widerShare'], 0.05);
    expect(near['exploreShare'], 0.10);
    expect(near['exploreSeed'], '2026-12-19');

    final balanced = FeedFilter.neutral.toRankParams(now: day);
    expect(balanced['nearShare'], 0.60);
    expect(balanced['widerShare'], 0.25);
    expect(balanced['exploreShare'], 0.15);

    final wider = const FeedFilter(reach: 1).toRankParams(now: day);
    expect(wider['nearShare'], 0.15);
    expect(wider['widerShare'], 0.85);
    expect(wider['exploreShare'], 0);
  });

  test('reach is independent from the evidence-ranking dials', () {
    final params = const FeedFilter(reach: 1).toRankParams(now: day);
    expect(params['qualityFloor'], 0.4);
    expect(params['bodShare'], 0.3);
    expect(params['agreeSplit'], 0.5);
    expect(params['window'], 30);
  });
}
