import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine/engine_helper.dart';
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

  try {
    final payload = await EngineHelper.sendQuery(
      engine: engine,
      module: 'chat',
      operation: 'list',
    );

    final List<dynamic> rawItems = payload['items'] as List<dynamic>? ?? [];
    return rawItems.map((e) => DmConversation.fromJson(Map<String, dynamic>.from(e))).toList();
  } on TimeoutException {
    return [];
  } catch (e) {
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

  try {
    final payload = await EngineHelper.sendQuery(
      engine: engine,
      module: 'chat',
      operation: 'get_messages',
      payload: {'pubkey': arg},
    );

    final List<dynamic> rawItems = payload['items'] as List<dynamic>? ?? [];
    return rawItems.map((e) => DmMessage.fromJson(Map<String, dynamic>.from(e))).toList();
  } on TimeoutException {
    return [];
  } catch (e) {
    return [];
  }
});
