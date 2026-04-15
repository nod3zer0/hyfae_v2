/// Data models for the Aggregated Context feature.
///
/// [AggregatedContext] is attached to a [Post] to surface community-sourced
/// evaluations from the user's Web-of-Trust network.
///
/// Backend hook: populate these by calling `GET /wot/context/:postId` and
/// deserialising the JSON response into [AggregatedContext.fromJson].

class ContextNote {
  const ContextNote({
    required this.authorId,
    required this.authorName,
    required this.text,
    this.authorAvatarUrl,
    this.trustScore = 0.5,
  });

  /// Unique identifier of the note author (e.g. npub).
  final String authorId;

  /// Display name of the note author.
  final String authorName;

  /// The context text they wrote.
  final String text;

  /// Optional remote avatar URL – falls back to initials if null.
  final String? authorAvatarUrl;

  /// How much the current user trusts this author (0.0 – 1.0).
  final double trustScore;

  factory ContextNote.fromJson(Map<String, dynamic> json) {
    return ContextNote(
      authorId: json['authorId'] as String,
      authorName: json['authorName'] as String,
      text: json['text'] as String,
      authorAvatarUrl: json['authorAvatarUrl'] as String?,
      trustScore: (json['trustScore'] as num?)?.toDouble() ?? 0.5,
    );
  }
}

class AggregatedContext {
  const AggregatedContext({
    required this.notes,
    required this.dominantLabel,
    required this.count,
  });

  /// All context notes, sorted by trustScore descending before passing in.
  final List<ContextNote> notes;

  /// Human-readable dominant evaluation label, e.g. "Destructive".
  final String dominantLabel;

  /// Total number of evaluations (may be > notes.length if paginated).
  final int count;

  /// The most-trusted note (first after sorting by trustScore).
  ContextNote? get topNote => notes.isEmpty ? null : notes.first;

  /// The remaining notes shown in the expandable section.
  List<ContextNote> get extraNotes => notes.length > 1 ? notes.sublist(1) : [];

  factory AggregatedContext.fromJson(Map<String, dynamic> json) {
    final rawNotes = (json['notes'] as List<dynamic>? ?? [])
        .map((e) => ContextNote.fromJson(e as Map<String, dynamic>))
        .toList();

    // Sort by trust score so the most-trusted appears first.
    rawNotes.sort((a, b) => b.trustScore.compareTo(a.trustScore));

    return AggregatedContext(
      notes: rawNotes,
      dominantLabel: json['dominantLabel'] as String? ?? 'Negative',
      count: (json['count'] as num?)?.toInt() ?? rawNotes.length,
    );
  }
}
