import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/data_saver_provider.dart';
import '../../shared/theme/app_theme.dart';

class UsageChart extends StatelessWidget {
  const UsageChart({super.key, required this.buckets});

  final List<UsageBucket> buckets;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final total = buckets.fold<int>(0, (sum, bucket) => sum + bucket.bytes);
    final totalLabel = formatDailyUsage(total);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Row(
          children: <Widget>[
            Expanded(
              child: Text(l10n.dataSaverUsageLast24, style: HyfaeText.label),
            ),
            Text(totalLabel, style: HyfaeText.caption),
          ],
        ),
        const SizedBox(height: HyfaeTokens.space2),
        Semantics(
          label: l10n.dataSaverUsageChartSemantic(totalLabel),
          child: SizedBox(
            width: double.infinity,
            height: 140,
            child: CustomPaint(painter: _UsageBarsPainter(buckets: buckets)),
          ),
        ),
        const SizedBox(height: HyfaeTokens.space2),
        Text(l10n.dataSaverUsageScope, style: HyfaeText.caption),
      ],
    );
  }
}

class _UsageBarsPainter extends CustomPainter {
  const _UsageBarsPainter({required this.buckets});

  final List<UsageBucket> buckets;

  @override
  void paint(Canvas canvas, Size size) {
    final baseline = Paint()
      ..color = HyfaeColors.border
      ..strokeWidth = 1;
    canvas.drawLine(
      Offset(0, size.height - 1),
      Offset(size.width, size.height - 1),
      baseline,
    );
    if (buckets.isEmpty || size.width <= 0 || size.height <= 1) return;

    final maxBytes = buckets.fold<int>(
      1,
      (max, bucket) => math.max(max, bucket.bytes),
    );
    final slot = size.width / buckets.length;
    final barWidth = math.max(2.0, math.min(12.0, slot * 0.65));
    final paint = Paint()..color = HyfaeColors.accent;
    for (var i = 0; i < buckets.length; i++) {
      final bytes = buckets[i].bytes;
      if (bytes <= 0) continue;
      final height = math.max(2.0, (size.height - 8) * bytes / maxBytes);
      final center = slot * i + slot / 2;
      final rect = Rect.fromLTWH(
        center - barWidth / 2,
        size.height - height - 1,
        barWidth,
        height,
      );
      canvas.drawRRect(
        RRect.fromRectAndRadius(rect, const Radius.circular(2)),
        paint,
      );
    }
  }

  @override
  bool shouldRepaint(_UsageBarsPainter oldDelegate) {
    if (identical(buckets, oldDelegate.buckets)) return false;
    if (buckets.length != oldDelegate.buckets.length) return true;
    for (var i = 0; i < buckets.length; i++) {
      if (buckets[i].start != oldDelegate.buckets[i].start ||
          buckets[i].bytes != oldDelegate.buckets[i].bytes) {
        return true;
      }
    }
    return false;
  }
}
