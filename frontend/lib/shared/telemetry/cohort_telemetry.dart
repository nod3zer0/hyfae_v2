class CohortIdentity {
  const CohortIdentity({
    required this.pubkey,
    required this.name,
    this.about = '',
    this.website = '',
    this.avatarUrl = '',
  });

  final String pubkey;
  final String name;
  final String about;
  final String website;
  final String avatarUrl;

  factory CohortIdentity.fromJson(Map<dynamic, dynamic> json) => CohortIdentity(
    pubkey: json['pubkey']?.toString() ?? '',
    name: json['name']?.toString() ?? '',
    about: json['about']?.toString() ?? '',
    website: json['website']?.toString() ?? '',
    avatarUrl: json['avatarUrl']?.toString() ?? '',
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'pubkey': pubkey,
    'name': name,
    'about': about,
    'website': website,
    'avatarUrl': avatarUrl,
  };
}

class CohortFollow {
  const CohortFollow({required this.from, required this.to});

  final String from;
  final String to;

  factory CohortFollow.fromJson(Map<dynamic, dynamic> json) => CohortFollow(
    from: json['from']?.toString() ?? '',
    to: json['to']?.toString() ?? '',
  );

  Map<String, Object?> toJson() => <String, Object?>{'from': from, 'to': to};
}

class CohortRelay {
  const CohortRelay({
    required this.url,
    required this.kind,
    required this.users,
    required this.own,
    required this.disabled,
  });

  final String url;
  final String kind;
  final List<String> users;
  final bool own;
  final bool disabled;

  factory CohortRelay.fromJson(
    Map<dynamic, dynamic> json, {
    required bool own,
  }) => CohortRelay(
    url: json['url']?.toString() ?? '',
    kind: json['kind']?.toString() ?? 'both',
    users: <String>[
      for (final user in json['users'] as List? ?? const <Object?>[])
        user.toString(),
    ],
    own: own,
    disabled: json['disabled'] == true,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'url': url,
    'kind': kind,
    'users': users,
    'own': own,
    'disabled': disabled,
  };
}

class CohortPost {
  const CohortPost({
    required this.id,
    required this.author,
    required this.kind,
    required this.tags,
    required this.text,
    required this.createdAt,
    required this.seenOn,
    this.title = '',
    this.location = '',
    this.start = 0,
    this.end = 0,
    this.targetId = '',
    this.targetKind = 0,
    this.targetAuthor = '',
  });

  final String id;
  final String author;
  final int kind;
  final List<String> tags;
  final String text;
  final int createdAt;
  final List<String> seenOn;
  final String title;
  final String location;
  final int start;
  final int end;
  final String targetId;
  final int targetKind;
  final String targetAuthor;

  factory CohortPost.fromJson(Map<dynamic, dynamic> json) => CohortPost(
    id: json['id']?.toString() ?? '',
    author: json['author']?.toString() ?? '',
    kind: (json['kind'] as num?)?.toInt() ?? 1,
    tags: <String>[
      for (final tag in json['tags'] as List? ?? const <Object?>[])
        tag.toString(),
    ],
    text: json['text']?.toString() ?? '',
    createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
    seenOn: <String>[
      for (final relay in json['seenOn'] as List? ?? const <Object?>[])
        relay.toString(),
    ],
    title: json['title']?.toString() ?? '',
    location: json['location']?.toString() ?? '',
    start: (json['start'] as num?)?.toInt() ?? 0,
    end: (json['end'] as num?)?.toInt() ?? 0,
    targetId: json['targetId']?.toString() ?? '',
    targetKind: (json['targetKind'] as num?)?.toInt() ?? 0,
    targetAuthor: json['targetAuthor']?.toString() ?? '',
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'author': author,
    'kind': kind,
    'tags': tags,
    'text': text,
    'createdAt': createdAt,
    'seenOn': seenOn,
    if (title.isNotEmpty) 'title': title,
    if (location.isNotEmpty) 'location': location,
    if (start != 0) 'start': start,
    if (end != 0) 'end': end,
    if (targetId.isNotEmpty) 'targetId': targetId,
    if (targetKind != 0) 'targetKind': targetKind,
    if (targetAuthor.isNotEmpty) 'targetAuthor': targetAuthor,
  };
}

class CohortSnapshot {
  const CohortSnapshot({
    required this.self,
    required this.follows,
    required this.relays,
    required this.postCounts,
    required this.posts,
  });

  final CohortIdentity self;
  final List<CohortFollow> follows;
  final List<CohortRelay> relays;
  final Map<String, int> postCounts;
  final List<CohortPost> posts;

  factory CohortSnapshot.fromJson(Map<dynamic, dynamic> json) => CohortSnapshot(
    self: CohortIdentity.fromJson(json['self'] as Map? ?? const {}),
    follows: <CohortFollow>[
      for (final row in json['follows'] as List? ?? const <Object?>[])
        if (row is Map) CohortFollow.fromJson(row),
    ],
    relays: <CohortRelay>[
      for (final row in json['relays'] as List? ?? const <Object?>[])
        if (row is Map) CohortRelay.fromJson(row, own: false),
      for (final row in json['ownRelays'] as List? ?? const <Object?>[])
        if (row is Map) CohortRelay.fromJson(row, own: true),
    ],
    postCounts: <String, int>{
      for (final entry in (json['postCounts'] as Map? ?? const {}).entries)
        entry.key.toString(): (entry.value as num?)?.toInt() ?? 0,
    },
    posts: <CohortPost>[
      for (final row in json['posts'] as List? ?? const <Object?>[])
        if (row is Map) CohortPost.fromJson(row),
    ],
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'self': self.toJson(),
    'follows': follows.map((CohortFollow e) => e.toJson()).toList(),
    'relays': relays.map((CohortRelay r) => r.toJson()).toList(),
    'postCounts': postCounts,
    'posts': posts.map((CohortPost p) => p.toJson()).toList(),
  };
}
