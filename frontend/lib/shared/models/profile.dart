class Profile {
  const Profile({
    required this.pubkey,
    this.nickname,
    this.avatarUrl,
    // The avatar's P2P identity (identity-presentation ticket 03's
    // parity fix): the same content-addressed extensions post imeta
    // carries — when avatarUrl is empty and avatarSha256 is set, the
    // avatar renders through the media plane.
    this.avatarCid,
    this.avatarSha256,
    this.wotScore,
  });

  final String pubkey;
  final String? nickname;
  final String? avatarUrl;
  final String? avatarCid;
  final String? avatarSha256;
  final double? wotScore;
}
