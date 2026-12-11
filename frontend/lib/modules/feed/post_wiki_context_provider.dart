import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/context_blocks/wiki_block.dart' show WikiBlock, wotScoreFromWire;

/// One-shot fetch of the wiki article(s) attached to a post (post.getContext,
/// ticket 27) — no live push event exists for "post got new wiki context"
/// yet, so a family FutureProvider (rather than a Notifier + subscription)
/// is the right weight.
///
/// The provider pins itself once an answer lands (ref.keepAlive): the
/// card remounts on every scroll pass, and a dropped cache meant every
/// remount re-fired the op — the 2026-12-11 22:1x live run: a reload's
/// feed built ~8 concurrent getContext reads against the single
/// connection, each 300-700ms of serialized queue time, the 4s ladder
/// burning on all of them ("post.getContext attempt 4s" ×8), and the
/// context block appearing/disappearing under the reader's finger as
/// answers landed and ladders died — the card heights changing, the
/// scroll position moving, the pagination trigger scrolling past
/// unfired. Pinned: the first answer (articles OR the honest empty
/// list) is what every later mount renders, no re-ask, no height
/// change on scroll-back, and the feed's own reads keep the
/// connection.
///
/// retries: 0 — the read is decorative (the attached-articles block),
/// and a retry ladder here competes with the feed's pagination for
/// the connection. An unanswered ask surfaces as the collapsed block
/// (maybeWhen's orElse), not an error the reader must see; the next
/// fresh mount of the session asks again only if the pin never landed.
final postWikiContextProvider = FutureProvider.autoDispose
    .family<List<WikiBlock>, String>((ref, postId) async {
      final Map<String, Object?> payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGetWikiContext,
        payload: <String, Object?>{'postId': postId},
        // Decorative read: no ladder (see the doc above).
        retries: 0,
        timeout: const Duration(seconds: 10),
      );
      // Pin the family: the answer outlives the card that asked for
      // it, so a scrolled-back card renders from cache at its settled
      // height instead of re-firing the op and changing size mid-read.
      ref.keepAlive();
      final Object? items = payload['contexts'];
      if (items is! List) return const <WikiBlock>[];
      return items
          .whereType<Map>()
          .map((raw) {
            final Map<String, Object?> m = raw.cast<String, Object?>();
            // ContextEntry: {context: PostWikiContext, wotScore}. The context card
            // keys on the pinned revision id, and the joined revision's content is
            // what renders (empty when this node only has the reference).
            final Map<String, Object?> ctx =
                (m['context'] as Map?)?.cast<String, Object?>() ??
                const <String, Object?>{};
            final Map<String, Object?>? rev = (ctx['revision'] as Map?)
                ?.cast<String, Object?>();
            return WikiBlock(
              id: ctx['revisionId']?.toString() ?? '',
              author: ctx['authorPubkey']?.toString() ?? 'anon',
              content: rev?['content']?.toString() ?? '',
              // GetScore is [0,1]; every renderer reads the 0-5 star scale, so
              // normalize at the parse boundary (PostSerializer's avgQuality*5
              // convention). WikiBlock.wotScore is non-nullable — an absent
              // score is a 0 (the card renders the badge's floor), not the
              // summary rows' "unrated".
              wotScore: wotScoreFromWire(m['wotScore']) ?? 0,
              title: rev?['title']?.toString() ?? '',
              // The fork affordance (post-improve-flow ticket 03) prefills the
              // editor from the pinned revision, tags included.
              tags:
                  (rev?['tags'] as List?)?.map((t) => t.toString()).toList() ??
                  const <String>[],
              // The check-vote coordinates (fact-checks ticket 09): the
              // article's d-tag plus the attacher's pubkey, with [author] the
              // article author — the triple community.vote's attachment target
              // names.
              dTag: ctx['dTag']?.toString(),
              attacher: ctx['attacherPubkey']?.toString(),
              // Post-improve-flow ticket 02: the row's verdict state — the
              // tier the community's votes earned, and the viewer's own cast
              // vote. Both omitted on the wire until voted.
              tier: m['tier']?.toString(),
              attachedByViewer: m['attachedByViewer'] == true,
              myVote: m['myVote'] as bool?,
            );
          })
          .toList(growable: false);
    });
