import 'post.dart';

class LocalEvent {
  const LocalEvent({
    required this.id,
    required this.author,
    required this.d,
    required this.coordinate,
    required this.title,
    required this.summary,
    required this.description,
    required this.locations,
    required this.geohash,
    required this.start,
    required this.end,
    required this.tags,
    required this.placeTag,
    required this.createdAt,
    required this.attending,
    required this.tentative,
    this.media = const [],
    this.numRaters = 0,
    this.repostCount = 0,
    this.repostedBySelf = false,
    this.fromNetwork = false,
    this.friendAttending = false,
    this.friendBoosted = false,
    this.distanceMeters = 0,
    this.ownStatus,
  });

  factory LocalEvent.fromJson(Map<String, Object?> json) {
    final own = json['ownStatus']?.toString() ?? '';
    return LocalEvent(
      id: json['id']?.toString() ?? '',
      author: json['author']?.toString() ?? '',
      d: json['d']?.toString() ?? '',
      coordinate: json['coordinate']?.toString() ?? '',
      title: json['title']?.toString() ?? '',
      summary: json['summary']?.toString() ?? '',
      description: json['description']?.toString() ?? '',
      locations: (json['locations'] as List? ?? const [])
          .whereType<String>()
          .toList(growable: false),
      geohash: json['g']?.toString() ?? '',
      start: (json['start'] as num?)?.toInt() ?? 0,
      end: (json['end'] as num?)?.toInt(),
      tags: (json['tags'] as List? ?? const []).whereType<String>().toList(
        growable: false,
      ),
      placeTag: json['placeTag']?.toString() ?? '',
      createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
      attending: (json['attending'] as num?)?.toInt() ?? 0,
      tentative: (json['tentative'] as num?)?.toInt() ?? 0,
      media: (json['media'] as List? ?? const [])
          .whereType<Map>()
          .map((row) => MediaAttachment.fromJson(row.cast<String, Object?>()))
          .toList(growable: false),
      numRaters: (json['numRaters'] as num?)?.toInt() ?? 0,
      repostCount: (json['repostCount'] as num?)?.toInt() ?? 0,
      repostedBySelf: json['repostedBySelf'] == true,
      fromNetwork: json['fromNetwork'] == true,
      friendAttending: json['friendAttending'] == true,
      friendBoosted: json['friendBoosted'] == true,
      distanceMeters: (json['distanceMeters'] as num?)?.toInt() ?? 0,
      ownStatus: own.isEmpty ? null : own,
    );
  }

  /// Decodes the bare `network.Note` shape returned by post.savedList.
  /// ExtraTags preserves the signed NIP-52 fields without another query.
  factory LocalEvent.fromNote(Map<String, Object?> note) {
    final wireTags = (note['ExtraTags'] as List? ?? const [])
        .whereType<List>()
        .toList(growable: false);
    String first(String name) {
      for (final tag in wireTags) {
        if (tag.length >= 2 && tag[0] == name) return tag[1].toString();
      }
      return '';
    }

    final authorNode =
        ((note['Author'] as Map?)?['Node'] as Map?)?.cast<String, Object?>() ??
        const <String, Object?>{};
    final author = authorNode['Pubkey']?.toString() ?? '';
    final d = note['DTag']?.toString().isNotEmpty == true
        ? note['DTag'].toString()
        : first('d');
    final end = int.tryParse(first('end'));
    return LocalEvent(
      id: note['ID']?.toString() ?? '',
      author: author,
      d: d,
      coordinate: '31923:$author:$d',
      title: first('title'),
      summary: first('summary'),
      description: note['Content']?.toString() ?? '',
      locations: [
        for (final tag in wireTags)
          if (tag.length >= 2 && tag[0] == 'location') tag[1].toString(),
      ],
      geohash: first('g'),
      start: int.tryParse(first('start')) ?? 0,
      end: end == 0 ? null : end,
      tags: (note['Tags'] as List? ?? const []).whereType<String>().toList(
        growable: false,
      ),
      placeTag: (note['Tags'] as List? ?? const [])
          .whereType<String>()
          .firstWhere((_) => true, orElse: () => ''),
      createdAt:
          (DateTime.tryParse(note['Timestamp']?.toString() ?? '') ??
                  DateTime.fromMillisecondsSinceEpoch(0))
              .millisecondsSinceEpoch ~/
          1000,
      attending: 0,
      tentative: 0,
      media: (note['Media'] as List? ?? const [])
          .whereType<Map>()
          .map((row) => MediaAttachment.fromJson(row.cast<String, Object?>()))
          .toList(growable: false),
    );
  }

  final String id;
  final String author;
  final String d;
  final String coordinate;
  final String title;
  final String summary;
  final String description;
  final List<String> locations;
  final String geohash;
  final int start;
  final int? end;
  final List<String> tags;
  final String placeTag;
  final int createdAt;
  final int attending;
  final int tentative;
  final List<MediaAttachment> media;
  final int numRaters;
  final int repostCount;
  final bool repostedBySelf;
  final bool fromNetwork;
  final bool friendAttending;
  final bool friendBoosted;
  final int distanceMeters;
  final String? ownStatus;

  DateTime get startTime => DateTime.fromMillisecondsSinceEpoch(start * 1000);
  DateTime? get endTime =>
      end == null ? null : DateTime.fromMillisecondsSinceEpoch(end! * 1000);
}
