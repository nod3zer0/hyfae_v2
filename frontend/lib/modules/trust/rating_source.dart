import 'package:flutter/material.dart';

/// Rating-row provenance values (implicit-endorsement spec Q7), the
/// Dart-side mirror of the backend's rating source column. Raw string
/// literals at call sites were how the two history screens drifted
/// apart on icons before this; the constants keep every consumer on
/// the same spellings the backend serializes.
abstract final class RatingSource {
  /// A first-person compass rating.
  static const String compass = 'compass';

  /// A row derived from a kind:6 repost (NIP-18).
  static const String repost = 'repost';

  /// A row derived from a kind:7 reaction (NIP-25).
  static const String reaction = 'reaction';
}

/// The source-aware icon for a history row (spec Q5): star variants
/// for compass (self-judged), repeat for repost, heart for reaction —
/// tinted by the caller's score color so the lean reads at a glance.
/// The one shared implementation; both history surfaces render it.
Icon ratingSourceIcon({
  required String source,
  required Color positive,
  required Color negative,
  double quality = 0,
}) {
  final Color tint = quality >= 0.5 ? positive : negative;
  switch (source) {
    case RatingSource.repost:
      return Icon(Icons.repeat, size: 16, color: tint);
    case RatingSource.reaction:
      return Icon(Icons.favorite_border, size: 16, color: tint);
    default:
      // Compass rows keep the star family: full star at high quality,
      // half at middling, outline otherwise.
      final IconData star = quality >= 0.75
          ? Icons.star
          : quality >= 0.5
              ? Icons.star_half
              : Icons.star_outline;
      return Icon(star, size: 16, color: tint);
  }
}
