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

/// The sketch's "big disagreement" color-coding (ADR 0026's visibility
/// half): a revision the network's verdicts currently lean *against*.
/// Debunks outweighing endorsements marks the node regardless of author
/// trust — a trusted author's debunked revision is exactly the case the
/// reader most needs to see flagged. Standalone/pure, like the functions
/// above, so it's unit-testable without a widget tree.
///
/// ("Removed" revisions from the same sketch comment have no analog:
/// revisions are immutable and nothing is ever deleted — permanent
/// architecture per ADR 0016/0022 — so there is no removed state to
/// color-code.)
bool isHighDisagreement(int endorseCount, int debunkCount) {
  return debunkCount > endorseCount && debunkCount > 0;
}

/// The branch-comparison agreement quantity (map decision Q5): the share
/// of current endorse-vs-debunk verdicts that are endorsements, with the
/// labeler count n returned alongside. Null when nobody has verdicted —
/// rendered "unrated", never a fabricated 0%.
///
/// Honest deviation from Q5's wording ("mean stated Agreement over the
/// viewer's WoT raters"): agreement ratings root at posts only
/// (rating.rate), and per-labeler endorsement rows are not exposed by the
/// backend — the repository carries counts only — so WoT weighting is
/// not computable from the wire. The unweighted verdict share is the
/// real stated-aggregate quantity the wiki domain has; see ticket 08's
/// answer for the parked backend gap.
(double, int)? agreementShare(int endorseCount, int debunkCount) {
  final int n = endorseCount + debunkCount;
  if (n == 0) return null;
  return (endorseCount / n, n);
}
