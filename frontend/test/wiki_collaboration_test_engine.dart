import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// Revision-aware fake backend for collaboration UI and provider tests.
/// Successful writes update the same read models the real backend exposes;
/// no UI-side optimistic rows are needed.
class WikiCollaborationTestEngine extends MockHyfaeEngine {
  WikiCollaborationTestEngine({List<Map<String, Object?>>? revisions})
    : revisions = revisions ?? <Map<String, Object?>>[];

  final List<Map<String, Object?>> revisions;
  final Map<String, List<Map<String, Object?>>> comments =
      <String, List<Map<String, Object?>>>{};
  final Map<String, Map<String, Object?>?> endorsements =
      <String, Map<String, Object?>?>{};
  final Map<String, Map<String, Object?>> blame =
      <String, Map<String, Object?>>{};
  final Map<String, String> failures = <String, String>{};
  final List<EngineRequest> requests = <EngineRequest>[];
  int _nextComment = 1;

  @override
  Future<int> send(EngineRequest request) async {
    requests.add(request);
    final String key = '${request.module}.${request.operation}';
    final String? failure = failures[key];
    if (failure != null) {
      emit(
        EngineEvent(
          type: 'error',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: <String, Object?>{'error': failure, 'message': failure},
        ),
      );
      return 0;
    }

    final Map<String, Object?> payload;
    switch (key) {
      case 'comment.list':
        final String rootId = request.payload['rootId']!.toString();
        payload = <String, Object?>{
          'comments': comments[rootId] ?? <Map<String, Object?>>[],
        };
        break;
      case 'comment.create':
        final String rootId = request.payload['rootId']!.toString();
        final String id = 'comment-${_nextComment++}';
        final String parentId =
            request.payload['parentId']?.toString() ?? rootId;
        final Map<String, Object?> comment = note(
          id: id,
          parentId: parentId,
          content: request.payload['content']!.toString(),
          author: 'viewer',
        );
        comments
            .putIfAbsent(rootId, () => <Map<String, Object?>>[])
            .add(comment);
        payload = <String, Object?>{'comment': comment, 'published': true};
        break;
      case 'wiki.blame':
        final String revisionId = request.payload['revisionId']!.toString();
        payload =
            blame[revisionId] ??
            <String, Object?>{
              'revisionId': revisionId,
              'lines': <Map<String, Object?>>[],
              'complete': true,
            };
        break;
      case 'wiki.viewerEndorsement':
        final String revisionId = request.payload['revisionId']!.toString();
        final Map<String, Object?>? endorsement = endorsements[revisionId];
        payload = <String, Object?>{
          'found': endorsement != null,
          if (endorsement != null) 'endorsement': endorsement,
        };
        break;
      case 'wiki.endorse':
        final String revisionId = request.payload['revisionId']!.toString();
        final Map<String, Object?> endorsement = <String, Object?>{
          'revisionId': revisionId,
          'labelerPubkey': 'a' * 64,
          'verdict': request.payload['verdict'],
          'reason': request.payload['reason'],
          'createdAt': 1770000200,
          'startLine': request.payload['startLine'] ?? 0,
          'endLine': request.payload['endLine'] ?? 0,
        };
        endorsements[revisionId] = endorsement;
        payload = <String, Object?>{
          'endorsement': endorsement,
          'published': true,
        };
        break;
      case 'wiki.listRevisions':
        payload = <String, Object?>{'revisions': revisions};
        break;
      case 'wiki.resolveCurrent':
        payload = <String, Object?>{
          if (revisions.isNotEmpty) 'revision': revisions.last,
          'basis': 'newest',
        };
        break;
      case 'wiki.backlinks':
        payload = <String, Object?>{'backlinks': <Object?>[]};
        break;
      case 'moderation.postLabels':
        payload = <String, Object?>{
          'trusted': <Object?>[],
          'untrusted': <Object?>[],
        };
        break;
      case 'wiki.dag':
        payload = <String, Object?>{
          'nodes': <Object?>[],
          'edges': <Object?>[],
          'resolutions': <Object?>[],
          'hasMoreRevisions': false,
          'hasMoreForks': false,
          'hasMoreResolutions': false,
        };
        break;
      case 'wiki.save':
        payload = <String, Object?>{'saved': true};
      default:
        payload = request.payload;
    }

    emit(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: payload,
      ),
    );
    return 0;
  }

  static Map<String, Object?> revision(
    String id, {
    String content = 'first line\nsecond line',
    String author = 'author',
    int createdAt = 1770000000,
    String forkOf = '',
  }) {
    return <String, Object?>{
      'id': id,
      'dTag': 'mycology-101',
      'title': 'Mycology 101',
      'content': content,
      'authorPubkey': author,
      'createdAt': createdAt,
      'tags': <String>['fungi'],
      'forkOf': forkOf,
    };
  }

  static Map<String, Object?> note({
    required String id,
    required String parentId,
    required String content,
    String author = 'alice',
    String timestamp = '2026-02-01T10:00:00Z',
  }) {
    return <String, Object?>{
      'ID': id,
      'ReplyTo': <String, Object?>{'ID': parentId},
      'Author': <String, Object?>{
        'Nickname': author,
        'Node': <String, Object?>{'Pubkey': '$author-pubkey'},
      },
      'Content': content,
      'Timestamp': timestamp,
    };
  }
}
