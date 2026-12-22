import 'profile.dart';

class MediaAttachment {
  const MediaAttachment({
    this.url,
    this.cid,
    this.fallbackUrls = const [],
    this.sha256,
    this.mimeType,
    this.width,
    this.height,
    this.blurhash,
  });

  factory MediaAttachment.fromJson(Map<String, Object?> json) {
    final url = json['url']?.toString();
    return MediaAttachment(
      url: (url == null || url.isEmpty) ? null : url,
      cid: json['cid']?.toString(),
      fallbackUrls: (json['fallbackUrls'] as List? ?? const [])
          .whereType<String>()
          .toList(growable: false),
      sha256: json['sha256']?.toString(),
      mimeType: json['mimeType']?.toString(),
      width: (json['width'] as num?)?.toInt(),
      height: (json['height'] as num?)?.toInt(),
      blurhash: json['blurhash']?.toString(),
    );
  }

  // url is nullable: an attachment can be known only by its cid/sha256 —
  // still valid and still postable; the media plane resolves it on render
  // (local store, P2P, HTTP fallback; see media_provider.dart).
  final String? url;
  final String? cid;
  final List<String> fallbackUrls;
  final String? sha256;
  final String? mimeType;
  final int? width;
  final int? height;
  final String? blurhash;

  bool get isVideo => mimeType?.startsWith('video/') ?? false;

  /// The direct HTTP URL used for inline display and explicit downloads.
  /// The engine's media ladder tries every fallback before this primary URL.
  String? get primaryHttpUrl =>
      url ?? (fallbackUrls.isEmpty ? null : fallbackUrls.first);

  MediaAttachment copyWith({List<String>? fallbackUrls}) => MediaAttachment(
    url: url,
    cid: cid,
    fallbackUrls: fallbackUrls ?? this.fallbackUrls,
    sha256: sha256,
    mimeType: mimeType,
    width: width,
    height: height,
    blurhash: blurhash,
  );

  Map<String, Object?> toJson() => {
    if (url != null) 'url': url,
    if (cid != null) 'cid': cid,
    if (fallbackUrls.isNotEmpty) 'fallbackUrls': fallbackUrls,
    if (sha256 != null) 'sha256': sha256,
    if (mimeType != null) 'mimeType': mimeType,
    if (width != null) 'width': width,
    if (height != null) 'height': height,
    if (blurhash != null) 'blurhash': blurhash,
  };
}

class CommunityTag {
  const CommunityTag({required this.tag, required this.addedBy});

  factory CommunityTag.fromWire(Map<String, Object?> row) => CommunityTag(
    tag: row['tag']?.toString() ?? '',
    addedBy: row['addedBy']?.toString() ?? '',
  );

  final String tag;
  final String addedBy;
}

enum RecommendationLocality { near, wider, explore }

class Post {
  const Post({
    required this.id,
    required this.author,
    required this.content,
    required this.timestamp,
    this.media = const [],
    this.wotScore,
    this.replyCount = 0,
    this.repostCount = 0,
    this.likeCount = 0,
    this.avgAgreement,
    this.authorTrustPerTag = const {},
    this.boostedBy = const [],
    this.boostedAt = 0,
    this.tags = const [],
    this.urls = const [],
    this.contentWarnings = const [],
    this.communityTags = const [],
    this.parentId,
    this.quoteId,
    this.lang,
    this.editionRoot,
    this.locality,
    this.eventCoordinate,
    this.geohash = '',
    this.collapsed = false,
  });

  final String id;
  final Profile author;
  final String content;
  final DateTime timestamp;
  final List<MediaAttachment> media;
  final double? wotScore;
  final int replyCount;
  final int repostCount;
  final int likeCount;

  /// Mean stated agreement over the post's ratings (avgAgreement on the
  /// wire, -1..1). Null = unrated. Kept distinct from wotScore (quality
  /// display) — the feed-filter's agreement axis ranks consensus
  /// strength, not direction (ui-rework ticket 05).
  final double? avgAgreement;

  /// The *viewer's* trust in this post's author, per tag the post
  /// carries (authorTrust on the wire, 0..1, trust-surfacing ticket 01).
  /// A tag the viewer never rated the author under is absent — the
  /// tag-chip expertise read; an empty map means "rated nothing under
  /// any of this post's tags".
  final Map<String, double> authorTrustPerTag;
  final List<String> boostedBy;
  final int boostedAt;
  final List<String> tags;

  /// The post's link objects (the objects feature): the normalized URLs
  /// the backend stamped as r tags at compose time. Empty for a post
  /// with no links — the "more in network" affordance and the object
  /// feed slices key off exactly these values.
  final List<String> urls;

  /// Author-signed NIP-36 categories, without the cw- prefix. These are
  /// native post metadata, not community votes.
  final List<String> contentWarnings;

  /// Trusted, viewer-relative tag proposals. Kept separate from [tags], the
  /// author's immutable claim on this row, so provenance stays visible.
  final List<CommunityTag> communityTags;

  /// Non-null when this Post is itself a reply — the id of the post/reply it's a
  /// direct child of. Lets a reply tree be represented and rendered (recursively, via
  /// PostCard) as ordinary Posts instead of a separate model.
  final String? parentId;

  /// NIP-18 target of a kind-1 quote post. Separate from [parentId]:
  /// a quote is not a thread reply.
  final String? quoteId;

  /// The post's self-declared language (i18n ticket 03): a NIP-32 label
  /// the author asserted, already normalized to lowercase by the
  /// backend. Null means unspecified — never "English": an absent label
  /// is an honest "the author didn't say", not a claim. Shown as the
  /// language chip on the post card.
  final String? lang;

  /// The id of the post's language-edition group's oldest member
  /// (i18n tickets 04/06): present on every feed row whose post has
  /// editions, the grouping key that lets a card know it belongs to a
  /// group without an op call. Null when the post is monolingual (or
  /// the payload is from a path that does not carry engagement rows —
  /// post.get and comment.list rows included, where the feed's
  /// editionRoot is absent; the card's lazy side-load covers those).
  final String? editionRoot;

  /// Viewer-local exposure reason assigned by the composed backend feed.
  /// Null on recency, author-history, and explicit legacy-quota reads.
  final RecommendationLocality? locality;
  final String? eventCoordinate;
  final String geohash;

  /// Viewer-local read-time moderation presentation (ADR 0060). The row
  /// remains visible behind an explicit reveal; it is not a deleted note.
  final bool collapsed;

  /// The feed card's attached-check marker (fact-checks ticket 07):
  /// null when no wiki article is attached to this post on this node.

  String? get imageUrl => media.isNotEmpty ? media.first.url : null;

  Post copyWith({
    String? id,
    Profile? author,
    String? content,
    DateTime? timestamp,
    List<MediaAttachment>? media,
    double? wotScore,
    int? replyCount,
    int? repostCount,
    int? likeCount,
    double? avgAgreement,
    Map<String, double>? authorTrustPerTag,
    List<String>? boostedBy,
    int? boostedAt,
    List<String>? tags,
    List<String>? urls,
    List<String>? contentWarnings,
    List<CommunityTag>? communityTags,
    String? parentId,
    String? quoteId,
    String? lang,
    String? editionRoot,
    RecommendationLocality? locality,
    String? eventCoordinate,
    String? geohash,
    bool? collapsed,
  }) {
    return Post(
      id: id ?? this.id,
      author: author ?? this.author,
      content: content ?? this.content,
      timestamp: timestamp ?? this.timestamp,
      media: media ?? this.media,
      wotScore: wotScore ?? this.wotScore,
      replyCount: replyCount ?? this.replyCount,
      repostCount: repostCount ?? this.repostCount,
      likeCount: likeCount ?? this.likeCount,
      avgAgreement: avgAgreement ?? this.avgAgreement,
      authorTrustPerTag: authorTrustPerTag ?? this.authorTrustPerTag,
      boostedBy: boostedBy ?? this.boostedBy,
      boostedAt: boostedAt ?? this.boostedAt,
      tags: tags ?? this.tags,
      urls: urls ?? this.urls,
      contentWarnings: contentWarnings ?? this.contentWarnings,
      communityTags: communityTags ?? this.communityTags,
      parentId: parentId ?? this.parentId,
      quoteId: quoteId ?? this.quoteId,
      lang: lang ?? this.lang,
      editionRoot: editionRoot ?? this.editionRoot,
      locality: locality ?? this.locality,
      eventCoordinate: eventCoordinate ?? this.eventCoordinate,
      geohash: geohash ?? this.geohash,
      collapsed: collapsed ?? this.collapsed,
    );
  }
}
