class HiddenFeedTagSummary {
  const HiddenFeedTagSummary({required this.tag, required this.count});

  final String tag;
  final int count;
}

/// Local storage evidence accompanying a feed page, not a remote prevalence
/// estimate. Older/mock engines omit `hidden`, which decodes to an empty,
/// non-loading summary so their existing UI behavior remains unchanged.
class HiddenFeedSummary {
  const HiddenFeedSummary({
    this.total = 0,
    this.muted = 0,
    this.verdicts = 0,
    this.tags = const <HiddenFeedTagSummary>[],
  });

  factory HiddenFeedSummary.fromJson(Object? raw) {
    if (raw is! Map) return const HiddenFeedSummary();
    return HiddenFeedSummary(
      total: (raw['total'] as num?)?.toInt() ?? 0,
      muted: (raw['muted'] as num?)?.toInt() ?? 0,
      verdicts: (raw['verdicts'] as num?)?.toInt() ?? 0,
      tags: (raw['tags'] as List? ?? const <Object?>[])
          .whereType<Map>()
          .map(
            (Map tag) => HiddenFeedTagSummary(
              tag: tag['tag']?.toString() ?? '',
              count: (tag['count'] as num?)?.toInt() ?? 0,
            ),
          )
          .where((HiddenFeedTagSummary tag) => tag.tag.isNotEmpty)
          .toList(growable: false),
    );
  }

  final int total;
  final int muted;

  /// Held posts this read dropped because the viewer's applied-tier
  /// moderation tallies hide them (moderation ticket 12): the count the
  /// applied hide never had.
  final int verdicts;
  final List<HiddenFeedTagSummary> tags;
}
