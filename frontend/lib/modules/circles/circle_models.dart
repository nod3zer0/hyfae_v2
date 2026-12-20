import 'dart:convert';
import 'dart:typed_data';

/// The private-circle module's Dart half: wire models for shared circles
/// (ADR 0058's roster/policy/key-epoch artifacts), the delivered post
/// envelopes, and the device-local group records that ride the shared
/// sync plane.
///
/// Every shape mirrors backend/pkg/v3/modules/circle/types.go and
/// sync.go; the models keep the camelCase field names the JSON wire
/// uses so a response row deserializes without renaming.

/// One member of a shared circle's derived roster.
class CircleMember {
  const CircleMember({
    required this.pubkey,
    required this.role,
    required this.addedSeq,
  });

  factory CircleMember.fromJson(Map<String, Object?> json) => CircleMember(
    pubkey: json['pubkey']?.toString() ?? '',
    role: json['role']?.toString() ?? 'member',
    addedSeq: (json['addedSeq'] as num?)?.toInt() ?? 0,
  );

  final String pubkey;
  final String role;
  final int addedSeq;

  bool get isAdmin => role == 'manager';
  bool get canWrite => role == 'manager' || role == 'writer';
}

/// A shared circle as the backend reports it: the signed roster's
/// derived current state.
class CircleInfo {
  const CircleInfo({
    required this.circleId,
    required this.name,
    required this.publicMailbox,
    required this.founder,
    required this.members,
    required this.membershipEpoch,
    required this.keyEpoch,
    this.outboundSharing = 'disabled',
    this.visibility = 'private',
  });

  factory CircleInfo.fromJson(Map<String, Object?> json) => CircleInfo(
    circleId: json['circleId']?.toString() ?? '',
    name: json['name']?.toString() ?? '',
    publicMailbox: json['publicMailbox'] == true,
    founder: json['founder']?.toString() ?? '',
    members: (json['members'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => CircleMember.fromJson(row.cast<String, Object?>()))
        .toList(growable: false),
    membershipEpoch: (json['membershipEpoch'] as num?)?.toInt() ?? 0,
    keyEpoch: (json['keyEpoch'] as num?)?.toInt() ?? 0,
    outboundSharing: json['outboundSharing']?.toString() ?? 'disabled',
    visibility: json['visibility']?.toString() ?? 'private',
  );

  final String circleId;
  final String name;
  final bool publicMailbox;
  final String founder;
  final List<CircleMember> members;
  final int membershipEpoch;
  final int keyEpoch;
  final String outboundSharing;
  final String visibility;

  bool get isPublic => visibility == 'public';

  bool hasMember(String pubkey) =>
      members.any((member) => member.pubkey == pubkey);

  CircleMember? member(String pubkey) {
    for (final member in members) {
      if (member.pubkey == pubkey) return member;
    }
    return null;
  }

  String roleFor(String pubkey) => member(pubkey)?.role ?? '';
  bool canWriteFor(String pubkey) => member(pubkey)?.canWrite ?? false;
  bool canManageFor(String pubkey) => member(pubkey)?.isAdmin ?? false;
}

class MemberGrant {
  const MemberGrant({required this.pubkey, this.role = 'writer'});

  final String pubkey;
  final String role;

  Map<String, Object?> toJson() => {'pubkey': pubkey, 'role': role};
}

class CircleInvitation {
  const CircleInvitation({
    required this.inviteId,
    required this.circleId,
    required this.circleName,
    required this.visibility,
    required this.inviter,
    required this.invitee,
    required this.role,
    required this.status,
    required this.createdAt,
    required this.updatedAt,
    this.responseAt = 0,
  });

  factory CircleInvitation.fromJson(Map<String, Object?> json) =>
      CircleInvitation(
        inviteId: json['inviteId']?.toString() ?? '',
        circleId: json['circleId']?.toString() ?? '',
        circleName: json['circleName']?.toString() ?? '',
        visibility: json['visibility']?.toString() ?? 'private',
        inviter: json['inviter']?.toString() ?? '',
        invitee: json['invitee']?.toString() ?? '',
        role: json['role']?.toString() ?? 'writer',
        status: json['status']?.toString() ?? 'pending',
        createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
        updatedAt: (json['updatedAt'] as num?)?.toInt() ?? 0,
        responseAt: (json['responseAt'] as num?)?.toInt() ?? 0,
      );

  final String inviteId;
  final String circleId;
  final String circleName;
  final String visibility;
  final String inviter;
  final String invitee;
  final String role;
  final String status;
  final int createdAt;
  final int updatedAt;
  final int responseAt;
}

class JoinRequest {
  const JoinRequest({
    required this.requestId,
    required this.circleId,
    required this.circleName,
    required this.requester,
    required this.role,
    required this.message,
    required this.status,
    required this.createdAt,
    required this.updatedAt,
    this.responseAt = 0,
    this.reviewer = '',
  });

  factory JoinRequest.fromJson(Map<String, Object?> json) => JoinRequest(
    requestId: json['requestId']?.toString() ?? '',
    circleId: json['circleId']?.toString() ?? '',
    circleName: json['circleName']?.toString() ?? '',
    requester: json['requester']?.toString() ?? '',
    role: json['role']?.toString() ?? 'writer',
    message: json['message']?.toString() ?? '',
    status: json['status']?.toString() ?? 'pending',
    createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
    updatedAt: (json['updatedAt'] as num?)?.toInt() ?? 0,
    responseAt: (json['responseAt'] as num?)?.toInt() ?? 0,
    reviewer: json['reviewer']?.toString() ?? '',
  );

  final String requestId;
  final String circleId;
  final String circleName;
  final String requester;
  final String role;
  final String message;
  final String status;
  final int createdAt;
  final int updatedAt;
  final int responseAt;
  final String reviewer;
}

class MembershipState {
  const MembershipState({required this.invitations, required this.requests});

  final List<CircleInvitation> invitations;
  final List<JoinRequest> requests;
}

class CircleShareResult {
  const CircleShareResult({
    this.post,
    this.publicPostId = '',
    this.published = false,
  });

  factory CircleShareResult.fromJson(Map<String, Object?> json) =>
      CircleShareResult(
        post: json['post'] is Map
            ? CirclePost.fromJson((json['post'] as Map).cast<String, Object?>())
            : null,
        publicPostId: json['publicPostId']?.toString() ?? '',
        published: json['published'] == true,
      );

  final CirclePost? post;
  final String publicPostId;
  final bool published;
}

/// One attachment reference inside a post envelope. Every field
/// addresses CIPHERTEXT; the descriptor the decryptor needs (nonce,
/// per-media key, plaintext hash) rides the encrypted post payload.
class CircleMediaDescriptor {
  const CircleMediaDescriptor({
    required this.sha256,
    this.cid = '',
    this.nonce = '',
    this.size = 0,
    this.mimeType = '',
    this.width = 0,
    this.height = 0,
    this.name = '',
    this.decryptedSha256 = '',
  });

  factory CircleMediaDescriptor.fromJson(Map<String, Object?> json) =>
      CircleMediaDescriptor(
        sha256: json['sha256']?.toString() ?? '',
        cid: json['cid']?.toString() ?? '',
        nonce: json['nonce']?.toString() ?? '',
        size: (json['size'] as num?)?.toInt() ?? 0,
        mimeType: json['mimeType']?.toString() ?? '',
        width: (json['width'] as num?)?.toInt() ?? 0,
        height: (json['height'] as num?)?.toInt() ?? 0,
        name: json['name']?.toString() ?? '',
        decryptedSha256: json['decryptedSha256']?.toString() ?? '',
      );

  final String sha256;
  final String cid;
  final String nonce;
  final int size;
  final String mimeType;
  final int width;
  final int height;
  final String name;
  final String decryptedSha256;

  Map<String, Object?> toJson() => <String, Object?>{
    'sha256': sha256,
    if (cid.isNotEmpty) 'cid': cid,
    if (nonce.isNotEmpty) 'nonce': nonce,
    if (size > 0) 'size': size,
    if (mimeType.isNotEmpty) 'mimeType': mimeType,
    if (width > 0) 'width': width,
    if (height > 0) 'height': height,
    if (name.isNotEmpty) 'name': name,
    if (decryptedSha256.isNotEmpty) 'decryptedSha256': decryptedSha256,
  };

  /// The media op's addressing pair: the get resolves by cid when one
  /// exists, by ciphertext sha256 otherwise.
  Map<String, Object?> addressFor(String circleId) => <String, Object?>{
    'circleId': circleId,
    if (cid.isNotEmpty) 'cid': cid,
    if (cid.isEmpty) 'sha256': sha256,
  };
}

class CircleRatingSummary {
  const CircleRatingSummary({
    required this.numRaters,
    required this.avgQuality,
    required this.avgAgreement,
  });

  factory CircleRatingSummary.fromJson(Map<String, Object?> json) =>
      CircleRatingSummary(
        numRaters: (json['numRaters'] as num?)?.toInt() ?? 0,
        avgQuality: (json['avgQuality'] as num?)?.toDouble() ?? 0,
        avgAgreement: (json['avgAgreement'] as num?)?.toDouble() ?? 0,
      );

  final int numRaters;
  final double avgQuality;
  final double avgAgreement;
}

class CircleTranslation {
  const CircleTranslation({required this.lang, required this.content});

  factory CircleTranslation.fromJson(Map<String, Object?> json) =>
      CircleTranslation(
        lang: json['lang']?.toString() ?? '',
        content: json['content']?.toString() ?? '',
      );

  final String lang;
  final String content;

  Map<String, Object?> toJson() => {'lang': lang, 'content': content};
}

/// A decrypted post in a shared circle's feed, as the backend stores it.
class CirclePost {
  const CirclePost({
    required this.id,
    required this.groupId,
    required this.author,
    required this.body,
    required this.createdAt,
    this.tags = const [],
    this.media = const [],
    this.eventId = '',
    this.keyEpoch = 0,
    this.lang = '',
    this.translations = const [],
    this.mentionPubkeys = const [],
    this.geohash = '',
    this.eventCoordinate = '',
    this.quoteId = '',
    this.repostOf = '',
    this.parentId = '',
    this.numRaters = 0,
    this.avgQuality = 0,
    this.avgAgreement = 0,
  });

  factory CirclePost.fromJson(Map<String, Object?> json) => CirclePost(
    id: json['id']?.toString() ?? '',
    groupId: json['groupId']?.toString() ?? '',
    author: json['author']?.toString() ?? '',
    body: json['body']?.toString() ?? '',
    tags: (json['tags'] as List? ?? const []).whereType<String>().toList(
      growable: false,
    ),
    media: (json['media'] as List? ?? const [])
        .whereType<Map>()
        .map(
          (row) => CircleMediaDescriptor.fromJson(row.cast<String, Object?>()),
        )
        .toList(growable: false),
    createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
    eventId: json['eventId']?.toString() ?? '',
    keyEpoch: (json['keyEpoch'] as num?)?.toInt() ?? 0,
    lang: json['lang']?.toString() ?? '',
    translations: (json['translations'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => CircleTranslation.fromJson(row.cast<String, Object?>()))
        .toList(growable: false),
    mentionPubkeys: (json['mentionPubkeys'] as List? ?? const [])
        .whereType<String>()
        .toList(growable: false),
    geohash: json['geohash']?.toString() ?? '',
    eventCoordinate: json['eventCoordinate']?.toString() ?? '',
    quoteId: json['quoteId']?.toString() ?? '',
    repostOf: json['repostOf']?.toString() ?? '',
    parentId: json['parentId']?.toString() ?? '',
    numRaters: (json['numRaters'] as num?)?.toInt() ?? 0,
    avgQuality: (json['avgQuality'] as num?)?.toDouble() ?? 0,
    avgAgreement: (json['avgAgreement'] as num?)?.toDouble() ?? 0,
  );

  final String id;
  final String groupId;
  final String author;
  final String body;
  final List<String> tags;
  final List<CircleMediaDescriptor> media;
  final int createdAt;

  DateTime get createdAtDateTime =>
      DateTime.fromMillisecondsSinceEpoch(createdAt * 1000);

  final String eventId;
  final int keyEpoch;
  final String lang;
  final List<CircleTranslation> translations;
  final List<String> mentionPubkeys;
  final String geohash;
  final String eventCoordinate;
  final String quoteId;
  final String repostOf;
  final String parentId;
  final int numRaters;
  final double avgQuality;
  final double avgAgreement;
}

/// One record of the shared sync plane's `local-groups` stream: a
/// device-local group the owner's devices keep in step through
/// account sync. Payload is {name, members:[pubkey]} plus the optional
/// trust-lens criteria {trustTags:[tag], minimumTrust}; deleted records
/// are tombstones. Local groups are owner-private lenses over public
/// posts — they carry no outbound-sharing policy of their own.
class LocalGroup {
  const LocalGroup({
    required this.recordId,
    required this.name,
    required this.members,
    required this.revision,
    required this.deviceId,
    required this.deleted,
    required this.createdAt,
    this.trustTags = const [],
    this.minimumTrust = 0.5,
  });

  factory LocalGroup.fromRecord(Map<String, Object?> record) {
    final payload =
        (record['payload'] as Map?)?.cast<String, Object?>() ??
        const <String, Object?>{};
    return LocalGroup(
      recordId: record['recordId']?.toString() ?? '',
      name: payload['name']?.toString() ?? '',
      members: (payload['members'] as List? ?? const [])
          .whereType<String>()
          .toList(growable: false),
      revision: (record['revision'] as num?)?.toInt() ?? 0,
      deviceId: record['deviceId']?.toString() ?? '',
      deleted: record['deleted'] == true,
      createdAt: (record['createdAt'] as num?)?.toInt() ?? 0,
      trustTags: (payload['trustTags'] as List? ?? const [])
          .whereType<String>()
          .toList(growable: false),
      minimumTrust: (payload['minimumTrust'] as num?)?.toDouble() ?? 0.5,
    );
  }

  final String recordId;
  final String name;
  final List<String> members;
  final int revision;
  final String deviceId;
  final bool deleted;
  final int createdAt;
  final List<String> trustTags;
  final double minimumTrust;

  /// The groupId used by author-lens queries for this group.
  String get groupId => recordId;
}

/// A conflicting record the sync plane kept beside the canonical one:
/// two devices wrote divergent revisions for the same recordId. Shown
/// honestly in the groups list, never silently dropped.
class LocalGroupConflict {
  const LocalGroupConflict({required this.record, required this.error});

  factory LocalGroupConflict.fromJson(Map<String, Object?> json) =>
      LocalGroupConflict(
        record: (json['record'] as Map?)?.cast<String, Object?>() ?? const {},
        error: json['error']?.toString() ?? '',
      );

  final Map<String, Object?> record;
  final String error;

  LocalGroup get group => LocalGroup.fromRecord(record);
}

/// The decoded bytes circle.media returned, base64 over the FFI wire.
Uint8List circleMediaBytes(Map<String, Object?> payload) {
  final String base64Data = payload['dataBase64']?.toString() ?? '';
  if (base64Data.isEmpty) return Uint8List(0);
  return base64Decode(base64Data);
}

/// A 64-hex pubkey, the only member spelling the backend accepts.
final RegExp pubkeyPattern = RegExp(r'^[0-9a-fA-F]{64}$');

bool isValidPubkey(String value) => pubkeyPattern.hasMatch(value);

/// Parses a member list out of one textarea line per key: trims,
/// lowercases, drops blanks, dedupes preserving first order, and
/// returns the first invalid key (null when every line is a pubkey).
({List<String> members, String? invalid}) parseMemberKeys(String raw) {
  final List<String> members = <String>[];
  String? invalid;
  for (final String line in raw.split(RegExp(r'[\n,]'))) {
    final String key = line.trim().toLowerCase();
    if (key.isEmpty) continue;
    if (!isValidPubkey(key)) {
      invalid ??= key;
      continue;
    }
    if (!members.contains(key)) members.add(key);
  }
  return (members: members, invalid: invalid);
}
