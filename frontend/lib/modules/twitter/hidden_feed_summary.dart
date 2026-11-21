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
    this.entries = const <HiddenFeedEntrySummary>[],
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
      entries: (raw['entries'] as List? ?? const <Object?>[])
          .whereType<Map>()
          .map(
            (Map entry) => HiddenFeedEntrySummary(
              id: entry['id']?.toString() ?? '',
              reason: entry['reason']?.toString() ?? '',
              tag: entry['tag']?.toString(),
            ),
          )
          .where((HiddenFeedEntrySummary e) => e.id.isNotEmpty)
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

  /// Each muted row's placeholder line (block-and-report ticket 03):
  /// the wire's `entries` name the note id, the verdict kind that
  /// removed it ('person' | 'tag' | 'cross') and the tag the
  /// topic-scoped kinds named. Empty on older engines - the counts
  /// stay the whole contract then.
  final List<HiddenFeedEntrySummary> entries;
}

/// One hidden row's placeholder data off the wire.
class HiddenFeedEntrySummary {
  const HiddenFeedEntrySummary({
    required this.id,
    required this.reason,
    this.tag,
    this.author,
  });

  final String id;

  /// 'person' | 'tag' | 'cross' - the undo target each maps to.
  final String reason;
  final String? tag;

  /// The removed row's author: the person kind's undo unmutes exactly
  /// this key, the cross kind's undo names the cross's author side.
  final String? author;
}
