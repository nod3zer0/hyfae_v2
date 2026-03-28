import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/engine_provider.dart';

class DmConversation {
  final String peerPub;
  final String lastActivity;

  DmConversation({required this.peerPub, required this.lastActivity});

  factory DmConversation.fromJson(Map<String, dynamic> json) {
    return DmConversation(
      peerPub: json['peerPub'] as String? ?? 'unknown',
      lastActivity: json['lastActivity'] as String? ?? '',
    );
  }
}

final dmListProvider = FutureProvider<List<DmConversation>>((ref) async {
  final engine = ref.watch(engineProvider);
  final reqId = DateTime.now().millisecondsSinceEpoch;
  
  engine.send(EngineRequest(
    module: 'chat',
    operation: 'list',
    requestId: reqId,
    type: EngineOperationType.query,
  ));
  
  try {
    final event = await engine.events.firstWhere(
      (e) => e.module == 'chat' && e.operation == 'list' && e.requestId == reqId && (e.type == 'result' || e.type == 'error')
    ).timeout(const Duration(seconds: 4));
    
    if (event.type == 'error') return [];
    final List<dynamic> rawItems = event.payload['items'] as List<dynamic>? ?? [];
    return rawItems.map((e) => DmConversation.fromJson(Map<String, dynamic>.from(e))).toList();
  } on TimeoutException {
    return [];
  }
});

class DmMessage {
  final String id;
  final String senderPub;
  final String content;
  final String createdAt;

  DmMessage({
    required this.id,
    required this.senderPub,
    required this.content,
    required this.createdAt,
  });

  factory DmMessage.fromJson(Map<String, dynamic> json) {
    return DmMessage(
      id: json['id'] as String? ?? '',
      senderPub: json['senderPub'] as String? ?? '',
      content: json['content'] as String? ?? '',
      createdAt: json['createdAt'] as String? ?? '',
    );
  }
}

final dmMessagesProvider = FutureProvider.family<List<DmMessage>, String>((ref, arg) async {
  final engine = ref.watch(engineProvider);
  final reqId = DateTime.now().millisecondsSinceEpoch;

  engine.send(EngineRequest(
    module: 'chat',
    operation: 'get_messages',
    requestId: reqId,
    type: EngineOperationType.query,
    payload: {'pubkey': arg},
  ));
  
  try {
    final event = await engine.events.firstWhere(
      (e) => e.module == 'chat' && e.operation == 'get_messages' && e.requestId == reqId && (e.type == 'result' || e.type == 'error')
    ).timeout(const Duration(seconds: 4));
    
    if (event.type == 'error') return [];
    final List<dynamic> rawItems = event.payload['items'] as List<dynamic>? ?? [];
    return rawItems.map((e) => DmMessage.fromJson(Map<String, dynamic>.from(e))).toList();
  } on TimeoutException {
    return [];
  }
});
