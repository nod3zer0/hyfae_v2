enum NegotiationState { pending, agreed, declined }

class NegotiationStatus {
  const NegotiationStatus({
    required this.friendPub,
    required this.friendNickname,
    required this.status,
    required this.proposedRelays,
    required this.createdAt,
  });

  factory NegotiationStatus.fromJson(Map<String, dynamic> json) {
    return NegotiationStatus(
      friendPub: json['friendPub'] as String,
      friendNickname: json['friendNickname'] as String? ?? '',
      status: NegotiationState.values.firstWhere(
        (e) => e.name == json['status'],
        orElse: () => NegotiationState.pending,
      ),
      proposedRelays: (json['proposedRelays'] as List<dynamic>?)
          ?.map((e) => e as String)
          .toList() ?? [],
      createdAt: DateTime.fromMillisecondsSinceEpoch(
        (json['createdAt'] as int?) ?? 0,
      ),
    );
  }

  final String friendPub;
  final String friendNickname;
  final NegotiationState status;
  final List<String> proposedRelays;
  final DateTime createdAt;
}
