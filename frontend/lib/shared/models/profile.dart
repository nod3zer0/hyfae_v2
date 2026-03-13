class Profile {
  const Profile({
    required this.pubkey,
    this.nickname,
    this.avatarUrl,
    this.wotScore,
  });

  final String pubkey;
  final String? nickname;
  final String? avatarUrl;
  final double? wotScore;
}
