enum NegotiationState { pending, agreed, declined }

class NegotiationStatus {
  const NegotiationStatus({
    required this.friendPub,
    required this.friendNickname,
    required this.status,
    required this.proposedRelays,
    required this.createdAt,
  });

  final String friendPub;
  final String friendNickname;
  final NegotiationState status;
  final List<String> proposedRelays;
  final DateTime createdAt;
}
