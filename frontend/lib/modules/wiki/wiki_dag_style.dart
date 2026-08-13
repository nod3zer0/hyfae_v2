import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';

/// Same thresholds as [WotScoreBadge] (0-5 scale): >=4 accent (trusted/green),
/// >=3 amber (neutral), else red (untrusted/debunked). Kept as a standalone function
/// (rather than inline in the DAG widget) so it's unit-testable without a widget tree.
Color colorForWotScore(double score) {
  if (score >= 4) return HyfaeColors.accent;
  if (score >= 3) return HyfaeColors.amber;
  return HyfaeColors.red;
}

const double _baseNodeRadius = 18;
const double _maxNodeRadius = 34;
const double _radiusPerEndorsement = 1.6;
const int _maxCountedNetEndorsements = 10;

/// Node radius scaled by net endorsements (endorseCount - debunkCount), clamped to a
/// sane min/max band so a single wildly-endorsed node doesn't dwarf the rest of the
/// graph. Standalone/pure so it's unit-testable independent of graphview rendering.
double radiusForEndorsements(int endorseCount, int debunkCount) {
  final int net = (endorseCount - debunkCount).clamp(0, _maxCountedNetEndorsements);
  final double radius = _baseNodeRadius + net * _radiusPerEndorsement;
  return radius.clamp(_baseNodeRadius, _maxNodeRadius);
}
