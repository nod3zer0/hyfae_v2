import '../../utils/npub.dart' as npub;
import '../../utils/type_casting.dart';
import '../post.dart';
import '../profile.dart';

/// Serializer for Post objects from v3 backend JSON.
///
/// The wire shape is `post.PostWithEngagement`: a Go-cased `note`
/// (network.Note marshals without JSON tags — `ID`, `Content`,
/// `Author.Node.Pubkey`, `Timestamp` RFC3339) plus flat engagement
/// fields. The friends feed and this serializer share the shape; keep
/// both in mind when it changes.
class PostSerializer {
  /// Deserializes a single PostWithEngagement from JSON payload.
  static Post fromJson(Map<String, Object?> json) {
    // The post.get shape nests the engagement fields INSIDE its "post"
    // wrapper, siblings of the note — fromEngagement reads them there.
    final Map? postWrapper = json['post'] as Map?;
    return fromEngagement(
      noteFromWire(json),
      postWrapper?.cast<String, Object?>() ?? json,
    );
  }

  /// Deserializes a bare network.Note (comment.list returns these) into
  /// a Post with zeroed engagement.
  static Post fromNote(Map<String, Object?> json) {
    return fromEngagement(noteFromWire(json), const {});
  }

  static Map<String, Object?> noteFromWire(Map<String, Object?> json) {
    // post.get wraps the note twice — "post" (PostWithEngagement) around
    // its "note" — while post.feed's rows wrap it as "note" directly and
    // comment.list returns it bare. Accept every spelling so the post
    // screen's root post (the post.get shape) never deserializes from an
    // empty object.
    final Map? post = json['post'] as Map?;
    if (post != null) {
      // The PostWithEngagement wrapper: the note is one level deeper.
      final Map? inner = post['note'] as Map?;
      return inner?.cast<String, Object?>() ?? post.cast<String, Object?>();
    }
    final Map? wrapped = json['note'] as Map?;
    return wrapped?.cast<String, Object?>() ?? json;
  }

  static Post fromEngagement(
    Map<String, Object?> note,
    Map<String, Object?> engagement,
  ) {
    final Map<String, Object?> authorNode =
        ((note['Author'] as Map?)?['Node'] as Map?)?.cast<String, Object?>() ??
        {};

    final String pubkey = authorNode['Pubkey']?.toString() ?? '';

    // Media attachments: NIP-92 imeta shape, url/cid/fallbackUrl...
    List<MediaAttachment> media = const [];
    final mediaData = note['Media'];
    if (mediaData is List && mediaData.isNotEmpty) {
      media = mediaData
          .whereType<Map>()
          .map((m) {
            final url = m['url']?.toString();
            return MediaAttachment(
              url: (url == null || url.isEmpty) ? null : url,
              cid: m['cid']?.toString(),
              fallbackUrls: (m['fallbackUrls'] as List? ?? const [])
                  .whereType<String>()
                  .toList(growable: false),
              sha256: m['sha256']?.toString(),
              mimeType: m['mimeType']?.toString(),
              width: TypeCasting.asIntOrNull(m['width']),
              height: TypeCasting.asIntOrNull(m['height']),
              blurhash: m['blurhash']?.toString(),
            );
          })
          .where((m) => m.url != null || (m.cid?.isNotEmpty ?? false))
          .toList();
    }

    final List<String> tags = TypeCasting.asStringList(note['Tags']);
    // Link objects (the objects feature): network.Note marshals `urls`
    // via its json tag; absent means no r tags.
    final List<String> urls = TypeCasting.asStringList(note['urls']);
    final communityTags =
        (engagement['communityTags'] as List<Object?>? ?? const <Object?>[])
            .whereType<Map>()
            .map((row) => CommunityTag.fromWire(row.cast<String, Object?>()))
            .where((tag) => tag.tag.isNotEmpty)
            .toList(growable: false);

    // The viewer's per-tag trust in the author (trust-surfacing ticket
    // 01): absent tags mean "never rated under this tag", an absent
    // map means the backend carried none at all.
    final Map<String, double> authorTrust = <String, double>{};
    final Object? rawTrust = engagement['authorTrust'];
    if (rawTrust is Map) {
      rawTrust.forEach((key, value) {
        if (value is num) authorTrust[key.toString()] = value.toDouble();
      });
    }

    return Post(
      id: note['ID']?.toString() ?? '',
      content: note['Content']?.toString() ?? '',
      timestamp:
          DateTime.tryParse(note['Timestamp']?.toString() ?? '') ??
          DateTime.now(),
      media: media,
      // PostWithEngagement carries no reply count; the post screen fills
      // this in from comment.list, feeds honestly render 0.
      repostCount: TypeCasting.asInt(engagement['repostCount']),
      // No explicit "like" surface exists (Q12 deferred emission), but
      // numRaters counts everyone's ratings on either axis combined —
      // including the repost/reaction-derived rows the endorsement
      // path writes (implicit-endorsement spec Q5/Q11a), so a stranger's
      // mirror-bot repost of this post still moves this number.
      likeCount: TypeCasting.asInt(engagement['numRaters']),
      // The badge renders 0-5 stars; avgQuality is 0-1. Unrated is
      // null (no badge), not a lying zero-star post. The viewer's
      // confidence-weighted projection (subjective-logic ticket 15)
      // is the ORDER's quality term; the badge shows the crowd mean
      // it always showed — two named answers, kept distinct here.
      wotScore: TypeCasting.asInt(engagement['numRaters']) == 0
          ? null
          : ((engagement['avgQuality'] as num?)?.toDouble() ?? 0) * 5.0,
      // Mean stated agreement, -1..1; null when unrated (the feed
      // filter's agreement axis ranks consensus strength, not direction).
      avgAgreement: TypeCasting.asInt(engagement['numRaters']) == 0
          ? null
          : (engagement['avgAgreement'] as num?)?.toDouble(),
      authorTrustPerTag: authorTrust,
      isBoostedByNetwork: engagement['repostedBySelf'] as bool? ?? false,
      tags: tags,
      urls: urls,
      communityTags: communityTags,
      parentId: ((note['ReplyTo'] as Map?)?['ID'])?.toString(),
      // NIP-18 has its own q target; keeping it off ReplyTo is what
      // stops a quoted source becoming a thread comment.
      quoteId: (note['quoteId']?.toString().isEmpty ?? true)
          ? null
          : note['quoteId'].toString(),
      // The self-declared language (i18n ticket 03): network.Note is
      // Go-cased on the wire EXCEPT its two tagged fields — json:"lang"
      // and json:"anchor" — so the key here is lowercase. Absent means
      // unspecified — never "English".
      lang: (note['lang']?.toString().isEmpty ?? true)
          ? null
          : note['lang']?.toString(),
      // The edition-group key (i18n tickets 04/06): a flat engagement
      // sibling of the note, present only on feed rows whose post has
      // editions. Absent means monolingual — or a payload from a path
      // that carries no engagement rows (post.get nests them under
      // "post", which fromEngagement receives as the engagement map,
      // so post.get rows resolve here too).
      editionRoot: (engagement['editionRoot']?.toString().isEmpty ?? true)
          ? null
          : engagement['editionRoot']?.toString(),
      locality: switch (engagement['locality']) {
        'near' => RecommendationLocality.near,
        'wider' => RecommendationLocality.wider,
        'explore' => RecommendationLocality.explore,
        _ => null,
      },
      eventCoordinate: note['eventCoordinate']?.toString().isEmpty ?? true
          ? null
          : note['eventCoordinate']?.toString(),
      // Real kind-0 metadata when the backend ingested it
      // (kind-0-profiles ticket 03); the npub spelling of the pubkey
      // otherwise — never the old fabricated 8-hex stub, which made
      // every author look like a truncated key regardless of what
      // the network knew about them.
      author: Profile(
        pubkey: pubkey,
        nickname: (authorNode['Name']?.toString() ?? '').isNotEmpty
            ? authorNode['Name'].toString()
            : npub.shortPubkey(pubkey),
        avatarUrl: (authorNode['AvatarURL']?.toString() ?? '').isNotEmpty
            ? authorNode['AvatarURL'].toString()
            : null,
        wotScore: null,
      ),
    );
  }

  /// Deserializes a list of PostWithEngagement from a JSON array.
  static List<Post> fromJsonList(List<dynamic> items) {
    return items.map((item) => fromJson(item as Map<String, Object?>)).toList();
  }

  /// Deserializes a list of bare network.Notes (comment.list) from a
  /// JSON array.
  static List<Post> fromNoteList(List<dynamic> items) {
    return items.map((item) => fromNote(item as Map<String, Object?>)).toList();
  }
}
