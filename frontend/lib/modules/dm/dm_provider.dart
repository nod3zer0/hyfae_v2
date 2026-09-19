import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';

// `chat` has no v3 module (ticket 31 owns the port), so failures here are
// permanent by construction: propagate them to the consumer's error branch
// (both render one) instead of squashing to empty lists that read as "no
// conversations", and skip Riverpod's default backoff-retry — it just hammers
// a module that can only answer `unknown module`. Refreshes happen through
// explicit invalidation (dm_chat_screen after sends).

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
  final payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: 'chat',
    operation: 'list',
  );

  final List<dynamic> rawItems = payload['items'] as List<dynamic>? ?? [];
  return rawItems.map((e) => DmConversation.fromJson(Map<String, dynamic>.from(e))).toList();
}, retry: (_, _) => null);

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
  final payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: 'chat',
    operation: 'get_messages',
    payload: {'pubkey': arg},
  );

  final List<dynamic> rawItems = payload['items'] as List<dynamic>? ?? [];
  return rawItems.map((e) => DmMessage.fromJson(Map<String, dynamic>.from(e))).toList();
}, retry: (_, _) => null);
