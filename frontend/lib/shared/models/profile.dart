class Profile {
  const Profile({
    required this.pubkey,
    this.nickname,
    this.avatarUrl,
    this.about,
    this.website,
    // The avatar's P2P identity (identity-presentation ticket 03's
    // parity fix): the same content-addressed extensions post imeta
    // carries — when avatarUrl is empty and avatarSha256 is set, the
    // avatar renders through the media plane.
    this.avatarCid,
    this.avatarSha256,
    this.wotScore,
    // The pubkey's published kind-11004 protocol set (network-pooling
    // ticket 10): non-empty means this is a hyfae node, and the list
    // names what it speaks. The profile's hyfae-node line renders it.
    this.capabilities,
  });

  final String pubkey;
  final String? nickname;
  final String? avatarUrl;
  final String? about;
  final String? website;
  final String? avatarCid;
  final String? avatarSha256;
  final double? wotScore;
  final List<String>? capabilities;
}
