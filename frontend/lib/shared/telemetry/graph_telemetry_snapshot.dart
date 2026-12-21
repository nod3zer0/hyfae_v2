/// Closed graph-metadata wire types. There are deliberately no name, pubkey,
/// note-id, or content-body fields: the reporter supplies random per-install
/// aliases, relay hosts, trust tags, and counts only.
class TelemetryGraphPerson {
  const TelemetryGraphPerson({
    required this.id,
    required this.followed,
    required this.follower,
    required this.trust,
    required this.trustFound,
    required this.trustTags,
    required this.agreement,
    required this.agreementFound,
    required this.following,
    required this.followers,
    required this.posts,
    required this.replies,
  });

  final String id;
  final bool followed;
  final bool follower;
  final double trust;
  final bool trustFound;
  final Map<String, double> trustTags;
  final double agreement;
  final bool agreementFound;
  final int following;
  final int followers;
  final int posts;
  final int replies;

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'followed': followed,
    'follower': follower,
    'trust': trust,
    'trustFound': trustFound,
    'trustTags': trustTags,
    'agreement': agreement,
    'agreementFound': agreementFound,
    'following': following,
    'followers': followers,
    'posts': posts,
    'replies': replies,
  };
}

class TelemetryGraphFollow {
  const TelemetryGraphFollow({required this.from, required this.to});

  final String from;
  final String to;

  Map<String, Object?> toJson() => <String, Object?>{'from': from, 'to': to};
}

class TelemetryGraphRelay {
  const TelemetryGraphRelay({
    required this.id,
    required this.host,
    required this.kind,
    required this.users,
    required this.disabled,
    required this.self,
  });

  final String id;
  final String host;
  final String kind;
  final List<String> users;
  final bool disabled;
  final bool self;

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'host': host,
    'kind': kind,
    'users': users,
    'disabled': disabled,
    'self': self,
  };
}

class TelemetryGraphSnapshot {
  const TelemetryGraphSnapshot({
    required this.people,
    required this.follows,
    required this.relays,
    this.relaysTruncated = 0,
  });

  final List<TelemetryGraphPerson> people;
  final List<TelemetryGraphFollow> follows;
  final List<TelemetryGraphRelay> relays;
  final int relaysTruncated;

  Map<String, Object?> toJson() => <String, Object?>{
    'people': people.map((TelemetryGraphPerson p) => p.toJson()).toList(),
    'follows': follows.map((TelemetryGraphFollow e) => e.toJson()).toList(),
    'relays': relays.map((TelemetryGraphRelay r) => r.toJson()).toList(),
    'relaysTruncated': relaysTruncated,
  };
}
