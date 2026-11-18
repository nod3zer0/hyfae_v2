import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:frontend/modules/wiki/revision_context_provider.dart';
import 'package:frontend/modules/wiki/wiki_anchors.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// The wire parse of anchored context notes (live-testing audit): Note's
/// Go struct serializes Author/Node/Content/Timestamp as-is, but its two
/// tagged fields serialize lowercase — the anchor under "anchor" and the
/// language under "lang". The provider used to read m['Anchor'], so every
/// anchored note parsed with an empty anchor and no highlight ever
/// rendered. This pins the lowercase key end to end through the real
/// controller.
void main() {
  // The article controller's refresh touches the pinned-revision store
  // (SharedPreferences), so the binding and mock prefs must exist.
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{});

  test(
    'comment.list notes parse their anchor from the lowercase key',
    () async {
      const String author = 'author-key';
      const String dTag = 'anchored-article';
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'wiki.listRevisions': <String, Object?>{
            'revisions': <Object?>[
              <String, Object?>{
                'id': 'rev-1',
                'dTag': dTag,
                'title': 'Anchored',
                'content': 'the quoted span sits here',
                'authorPubkey': author,
                'createdAt': 1770000000,
              },
            ],
          },
          'comment.list': <String, Object?>{
            'comments': <Object?>[
              <String, Object?>{
                'ID': 'comment-1',
                'Content': 'a note about one span',
                'Timestamp': '2026-01-01T00:00:00Z',
                'Author': <String, Object?>{
                  'Node': <String, Object?>{'Pubkey': 'commenter-key'},
                },
                'anchor': <String, Object?>{
                  'quote': 'quoted span',
                  'prefix': 'the ',
                  'suffix': ' sits here',
                },
              },
            ],
          },
        },
      );
      await engine.initialize();
      addTearDown(engine.shutdown);

      final ProviderContainer container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final WikiArticleRef article = WikiArticleRef(
        authorPubkey: author,
        dTag: dTag,
      );
      // Loading the article populates the selected revision, which the
      // context controller keys its first refresh off.
      await container.read(wikiArticleProvider(article).notifier).refresh();
      final RevisionContextState state = await _readContext(container, article);

      expect(state.notes, hasLength(1));
      final AnchoredNote note = state.notes.single;
      expect(note.authorPubkey, 'commenter-key');
      expect(note.content, 'a note about one span');
      expect(
        note.anchor.quote,
        'quoted span',
        reason: 'the anchor must parse from the lowercase "anchor" key',
      );
      expect(note.anchor.prefix, 'the ');
      expect(note.anchor.suffix, ' sits here');
    },
  );
}

/// The context controller refreshes asynchronously after the article
/// state lands; poll until it stops loading, then read it.
Future<RevisionContextState> _readContext(
  ProviderContainer container,
  WikiArticleRef article,
) async {
  final RevisionContextController controller = container.read(
    revisionContextProvider(article).notifier,
  );
  await controller.refresh(revisionId: 'rev-1');
  return container.read(revisionContextProvider(article));
}
