enum EngineOperationType { command, query, job }

class EngineRequest {
  const EngineRequest({
    required this.requestId,
    required this.module,
    required this.operation,
    required this.type,
    this.payload = const <String, Object?>{},
  });

  final int requestId;
  final String module;
  final String operation;
  final EngineOperationType type;
  final Map<String, Object?> payload;

  Map<String, Object?> toJson() {
    return <String, Object?>{
      'requestId': requestId,
      'module': module,
      'operation': operation,
      'type': type.name,
      'payload': payload,
    };
  }
}

class EngineEvent {
  const EngineEvent({
    required this.type,
    required this.module,
    required this.operation,
    this.requestId,
    this.jobId,
    this.payload = const <String, Object?>{},
  });

  final String type;
  final String module;
  final String operation;
  final int? requestId;
  final String? jobId;
  final Map<String, Object?> payload;

  factory EngineEvent.fromJson(Map<String, Object?> json) {
    final Object? rawPayload = json['payload'];
    return EngineEvent(
      type: json['type']?.toString() ?? 'unknown',
      module: json['module']?.toString() ?? 'core',
      operation: json['operation']?.toString() ?? 'unknown',
      requestId: _asInt(json['requestId']),
      jobId: json['jobId']?.toString(),
      // Several backend handlers (e.g. swarm's mediaCached/statsCommunity)
      // return a bare JSON array rather than an object — wrap it under
      // 'result' rather than falling through to the stringified-'raw'
      // fallback below, since callers on the Dart side already expect a
      // top-level list payload to show up at event.payload['result'].
      payload: rawPayload is Map<String, Object?>
          ? rawPayload
          : rawPayload is List<Object?>
              ? <String, Object?>{'result': rawPayload}
              : <String, Object?>{'raw': rawPayload?.toString()},
    );
  }

  static int? _asInt(Object? value) {
    if (value is int) {
      return value;
    }
    if (value is String) {
      return int.tryParse(value);
    }
    return null;
  }
}
