/// One relay's sanitized operational evidence. Raw URLs and error strings
/// stay on the participant's device; the study receives the same salted alias
/// and host category as the graph plus closed error-class vocabulary.
class TelemetryNetworkRelayHealth {
  const TelemetryNetworkRelayHealth({
    required this.id,
    required this.host,
    required this.self,
    required this.connected,
    required this.alive,
    required this.userDisabled,
    required this.subscriptions,
    required this.latencyMs,
    required this.usefulness,
    required this.degraded,
    required this.temporary,
    required this.congested,
    required this.wipedForMe,
    required this.errorKind,
    this.lastAttemptTs,
    this.lastSuccessTs,
    this.lastPublishTs,
  });

  final String id;
  final String host;
  final bool self;
  final bool connected;
  final bool alive;
  final bool userDisabled;
  final int subscriptions;
  final int latencyMs;
  final double usefulness;
  final bool degraded;
  final bool temporary;
  final bool congested;
  final bool wipedForMe;
  final String errorKind;
  final int? lastAttemptTs;
  final int? lastSuccessTs;
  final int? lastPublishTs;

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'host': host,
    'self': self,
    'connected': connected,
    'alive': alive,
    'userDisabled': userDisabled,
    'subscriptions': subscriptions,
    'latencyMs': latencyMs,
    'usefulness': usefulness,
    'degraded': degraded,
    'temporary': temporary,
    'congested': congested,
    'wipedForMe': wipedForMe,
    'errorKind': errorKind,
    if (lastAttemptTs != null) 'lastAttemptTs': lastAttemptTs,
    if (lastSuccessTs != null) 'lastSuccessTs': lastSuccessTs,
    if (lastPublishTs != null) 'lastPublishTs': lastPublishTs,
  };
}

class TelemetryNetworkHealthSnapshot {
  const TelemetryNetworkHealthSnapshot({
    required this.relays,
    required this.wantedIds,
    required this.inFlightFetches,
    this.relaysTruncated = 0,
  });

  final List<TelemetryNetworkRelayHealth> relays;
  final int wantedIds;
  final int inFlightFetches;
  final int relaysTruncated;

  Map<String, Object?> toJson() => <String, Object?>{
    'relays': relays
        .map((TelemetryNetworkRelayHealth r) => r.toJson())
        .toList(),
    'wantedIds': wantedIds,
    'inFlightFetches': inFlightFetches,
    'relaysTruncated': relaysTruncated,
  };
}

String studyNetworkErrorKind(String? error) {
  final String value = (error ?? '').toLowerCase();
  if (value.isEmpty) return '';
  if (value.contains('read-only') || value.contains('read only')) {
    return 'read_only';
  }
  if (value.contains('rate-limited') ||
      value.contains('rate limited') ||
      value.contains('too many requests')) {
    return 'rate_limited';
  }
  if (value.contains('auth-required') ||
      value.contains('unauthorized') ||
      value.contains('forbidden')) {
    return 'unauthorized';
  }
  if (value.contains('certificate') || value.contains('tls')) return 'tls';
  if (value.contains('lookup') ||
      value.contains('no such host') ||
      value.contains('dns')) {
    return 'dns';
  }
  if (value.contains('deadline exceeded') || value.contains('timeout')) {
    return 'timeout';
  }
  if (value.contains('closed network connection') ||
      value.contains('connection lost') ||
      value.contains('connection reset')) {
    return 'connection_lost';
  }
  return 'network_error';
}
