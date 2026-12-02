/// Viewport-computed feed page size (implicit-endorsement spec Q13):
/// the frontend — the only layer that knows the screen — asks for a
/// page of what fits plus a buffer, and the backend's hard ceiling
/// (100) clamps the top so no caller can resurrect the freeze.
///
/// A fixed limit: 50 (the pre-spec value) over-asks on small windows
/// and under-asks on large ones; the reported freeze was partly the
/// payload side of exactly that fixed number.
library;

import 'dart:math' as math;

import 'package:flutter/widgets.dart';

/// Estimates how many feed cards fit one viewport height, plus buffer.
///
/// Cards vary in height (text length, media, the engagement row), so
/// the estimate uses a conservative minimum card height — under-asking
/// by a card or two is what the buffer absorbs, and the scroll-edge
/// backfill tops up whatever the estimate missed.
int feedPageSize(BoxConstraints viewport) {
  // A dense post card's minimum: content line, author row, and the
  // engagement row, padding included. Conservative on purpose.
  const double minCardHeight = 160.0;
  const int buffer = 5;
  const int minPage = 10;

  if (viewport.maxHeight.isNaN || viewport.maxHeight <= 0) {
    return defaultFeedPageSize;
  }
  final int fit = viewport.maxHeight ~/ minCardHeight;
  return math.max(minPage, fit) + buffer;
}

/// Context-free page size for callers with no viewport to measure
/// (Riverpod notifiers fetching without a BuildContext): the page a
/// typical phone viewport computes (~670px logical height / 160px per
/// card = 4, floored to minPage 10, + buffer 5). Not exact — the same
/// conservative minimums, applied to an assumed screen instead of a
/// measured one.
const int defaultFeedPageSize = 15;

/// Convenience overload for a MediaQuery-derived viewport.
int feedPageSizeOf(BuildContext context) {
  final Size size = MediaQuery.sizeOf(context);
  return feedPageSize(BoxConstraints(maxHeight: size.height));
}
