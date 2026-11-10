import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One ordinary comment in the thread rooted at an immutable wiki revision.
class WikiDebateComment {
  const WikiDebateComment({
    required this.id,
    required this.parentId,
    required this.authorPubkey,
    required this.authorNickname,
    required this.content,
    required this.createdAt,
  });

  final String id;
  final String parentId;
  final String authorPubkey;
  final String authorNickname;
  final String content;
  final DateTime createdAt;

  static WikiDebateComment fromWire(Map<dynamic, dynamic> item) {
    final Map<String, Object?> note = item.cast<String, Object?>();
    final Map<String, Object?> author = _map(note['Author']);
    final Map<String, Object?> node = _map(author['Node']);
    final Map<String, Object?> replyTo = _map(note['ReplyTo']);
    final String pubkey = node['Pubkey']?.toString() ?? '';
    final String nickname = author['Nickname']?.toString() ?? '';
    return WikiDebateComment(
      id: note['ID']?.toString() ?? '',
      parentId: replyTo['ID']?.toString() ?? '',
      authorPubkey: pubkey,
      authorNickname: nickname,
      content: note['Content']?.toString() ?? '',
      createdAt:
          DateTime.tryParse(note['Timestamp']?.toString() ?? '') ??
          DateTime.fromMillisecondsSinceEpoch(0),
    );
  }
}

class WikiDebateState {
  const WikiDebateState({
    this.comments = const <WikiDebateComment>[],
    this.loading = true,
    this.error,
  });

  final List<WikiDebateComment> comments;
  final bool loading;
  final String? error;

  static const Object _errorUnset = Object();

  WikiDebateState copyWith({
    List<WikiDebateComment>? comments,
    bool? loading,
    Object? error = _errorUnset,
  }) {
    return WikiDebateState(
      comments: comments ?? this.comments,
      loading: loading ?? this.loading,
      error: error == _errorUnset ? this.error : error as String?,
    );
  }
}

/// The provider key is the immutable root itself. Switching versions therefore
/// cannot reuse comments, pending loads, or a reply target from another root.
final wikiDebateProvider = NotifierProvider.autoDispose
    .family<WikiDebateController, WikiDebateState, String>(
      WikiDebateController.new,
    );

class WikiDebateController extends Notifier<WikiDebateState> {
  WikiDebateController(this.revisionId);

  final String revisionId;
  int _generation = 0;

  @override
  WikiDebateState build() {
    unawaited(refresh());
    return const WikiDebateState();
  }

  Future<void> refresh() async {
    final int generation = ++_generation;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentList,
        payload: <String, Object?>{'rootId': revisionId},
      );
      if (!ref.mounted || generation != _generation) return;
      final Object? raw = payload['comments'];
      if (raw is! List) {
        throw StateError('comment.list returned no comments list');
      }
      state = WikiDebateState(
        comments: raw
            .whereType<Map<dynamic, dynamic>>()
            .map(WikiDebateComment.fromWire)
            .toList(growable: false),
        loading: false,
      );
    } catch (error) {
      if (!ref.mounted || generation != _generation) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }

  Future<void> post(String content, {String? parentId}) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.commentModule,
      operation: BackendEndpoints.commentCreate,
      payload: <String, Object?>{
        'rootId': revisionId,
        if (parentId != null) 'parentId': parentId,
        'content': content,
      },
    );
    await refresh();
  }
}

class WikiBlameLine {
  const WikiBlameLine({
    required this.number,
    required this.content,
    required this.authorPubkey,
    required this.revisionId,
  });

  final int number;
  final String content;
  final String authorPubkey;
  final String revisionId;

  static WikiBlameLine fromWire(Map<dynamic, dynamic> item) {
    final Map<String, Object?> line = item.cast<String, Object?>();
    return WikiBlameLine(
      number: (line['number'] as num?)?.toInt() ?? 0,
      content: line['content']?.toString() ?? '',
      authorPubkey: line['authorPubkey']?.toString() ?? '',
      revisionId: line['revisionId']?.toString() ?? '',
    );
  }
}

class WikiBlameState {
  const WikiBlameState({
    this.lines = const <WikiBlameLine>[],
    this.complete = false,
    this.loading = true,
    this.error,
  });

  final List<WikiBlameLine> lines;
  final bool complete;
  final bool loading;
  final String? error;

  static const Object _errorUnset = Object();

  WikiBlameState copyWith({
    List<WikiBlameLine>? lines,
    bool? complete,
    bool? loading,
    Object? error = _errorUnset,
  }) {
    return WikiBlameState(
      lines: lines ?? this.lines,
      complete: complete ?? this.complete,
      loading: loading ?? this.loading,
      error: error == _errorUnset ? this.error : error as String?,
    );
  }
}

final wikiBlameProvider = NotifierProvider.autoDispose
    .family<WikiBlameController, WikiBlameState, String>(
      WikiBlameController.new,
    );

class WikiBlameController extends Notifier<WikiBlameState> {
  WikiBlameController(this.revisionId);

  final String revisionId;
  int _generation = 0;

  @override
  WikiBlameState build() {
    unawaited(refresh());
    return const WikiBlameState();
  }

  Future<void> refresh() async {
    final int generation = ++_generation;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiBlame,
        payload: <String, Object?>{'revisionId': revisionId},
      );
      if (!ref.mounted || generation != _generation) return;
      final Object? raw = payload['lines'];
      if (raw is! List) {
        throw StateError('wiki.blame returned no lines list');
      }
      state = WikiBlameState(
        lines: raw
            .whereType<Map<dynamic, dynamic>>()
            .map(WikiBlameLine.fromWire)
            .toList(growable: false),
        complete: payload['complete'] == true,
        loading: false,
      );
    } catch (error) {
      if (!ref.mounted || generation != _generation) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }
}

class WikiViewerEndorsement {
  const WikiViewerEndorsement({
    required this.revisionId,
    required this.labelerPubkey,
    required this.verdict,
    required this.reason,
    required this.createdAt,
    required this.startLine,
    required this.endLine,
  });

  final String revisionId;
  final String labelerPubkey;
  final String verdict;
  final String reason;
  final DateTime createdAt;
  final int startLine;
  final int endLine;

  bool get isWholeRevision => startLine == 0 && endLine == 0;

  static WikiViewerEndorsement fromWire(Map<dynamic, dynamic> item) {
    final Map<String, Object?> value = item.cast<String, Object?>();
    final Object? created = value['createdAt'];
    return WikiViewerEndorsement(
      revisionId: value['revisionId']?.toString() ?? '',
      labelerPubkey: value['labelerPubkey']?.toString() ?? '',
      verdict: value['verdict']?.toString() ?? '',
      reason: value['reason']?.toString() ?? '',
      createdAt: created is num
          ? DateTime.fromMillisecondsSinceEpoch(created.toInt() * 1000)
          : DateTime.tryParse(created?.toString() ?? '') ??
                DateTime.fromMillisecondsSinceEpoch(0),
      startLine: (value['startLine'] as num?)?.toInt() ?? 0,
      endLine: (value['endLine'] as num?)?.toInt() ?? 0,
    );
  }
}

class WikiViewerEndorsementState {
  const WikiViewerEndorsementState({
    this.endorsement,
    this.loading = true,
    this.error,
    this.submitting = false,
  });

  /// Null means the backend explicitly reported no verdict, or no successful
  /// response has arrived yet. [loading] distinguishes those cases in the UI.
  final WikiViewerEndorsement? endorsement;
  final bool loading;
  final String? error;
  final bool submitting;

  static const Object _errorUnset = Object();
  static const Object _endorsementUnset = Object();

  WikiViewerEndorsementState copyWith({
    Object? endorsement = _endorsementUnset,
    bool? loading,
    Object? error = _errorUnset,
    bool? submitting,
  }) {
    return WikiViewerEndorsementState(
      endorsement: endorsement == _endorsementUnset
          ? this.endorsement
          : endorsement as WikiViewerEndorsement?,
      loading: loading ?? this.loading,
      error: error == _errorUnset ? this.error : error as String?,
      submitting: submitting ?? this.submitting,
    );
  }
}

final wikiViewerEndorsementProvider = NotifierProvider.autoDispose
    .family<
      WikiViewerEndorsementController,
      WikiViewerEndorsementState,
      String
    >(WikiViewerEndorsementController.new);

class WikiViewerEndorsementController
    extends Notifier<WikiViewerEndorsementState> {
  WikiViewerEndorsementController(this.revisionId);

  final String revisionId;
  int _generation = 0;

  @override
  WikiViewerEndorsementState build() {
    unawaited(refresh());
    return const WikiViewerEndorsementState();
  }

  Future<void> refresh() async {
    final int generation = ++_generation;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiViewerEndorsement,
        payload: <String, Object?>{'revisionId': revisionId},
      );
      if (!ref.mounted || generation != _generation) return;
      final Object? raw = payload['endorsement'];
      final bool found = payload['found'] == true && raw is Map;
      state = state.copyWith(
        endorsement: found ? WikiViewerEndorsement.fromWire(raw) : null,
        loading: false,
        error: null,
      );
    } catch (error) {
      if (!ref.mounted || generation != _generation) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }

  /// Publishes endorse only. Omitting both line keys is the wire-level whole-
  /// revision scope; a passage always includes both inclusive, one-based keys.
  Future<void> endorse({int? startLine, int? endLine}) async {
    final bool whole = startLine == null && endLine == null;
    final bool passage =
        startLine != null &&
        endLine != null &&
        startLine > 0 &&
        startLine <= endLine;
    if (!whole && !passage) {
      throw ArgumentError('an endorsement needs a whole or valid line scope');
    }
    state = state.copyWith(submitting: true, error: null);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiEndorse,
        payload: <String, Object?>{
          'revisionId': revisionId,
          'verdict': 'endorse',
          'reason': '',
          if (!whole) 'startLine': startLine,
          if (!whole) 'endLine': endLine,
        },
      );
      await refresh();
    } finally {
      if (ref.mounted) state = state.copyWith(submitting: false);
    }
  }
}

Map<String, Object?> _map(Object? value) =>
    value is Map ? value.cast<String, Object?>() : const <String, Object?>{};

/// Converts a real text-selection range into the inclusive content-line scope
/// understood by wiki.endorse. A trailing selected newline does not elect the
/// following line.
(int, int)? wikiSelectionLineRange(String content, int start, int end) {
  if (start < 0 || end <= start || end > content.length) return null;
  int effectiveEnd = end;
  while (effectiveEnd > start && content.codeUnitAt(effectiveEnd - 1) == 10) {
    effectiveEnd--;
  }
  if (effectiveEnd == start) return null;
  final int startLine = '\n'.allMatches(content.substring(0, start)).length + 1;
  final int endLine =
      '\n'.allMatches(content.substring(0, effectiveEnd)).length + 1;
  return (startLine, endLine);
}
