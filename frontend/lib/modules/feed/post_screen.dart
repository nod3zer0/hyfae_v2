import 'dart:async';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_education.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/fetch_plan_chip.dart';
import '../../shared/widgets/mention_backlinks_panel.dart';
import '../../shared/widgets/network_ask_consent.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import '../../shared/widgets/tag_chip.dart';
import '../../shared/providers/authored_delivery_provider.dart';
import '../../shared/providers/notice_subscriptions_provider.dart';
import '../../shared/providers/media_provider.dart';
import '../../shared/widgets/image_attachments.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/providers/blocked_tags_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/identity/identity_provider.dart';
import '../profile/profile_service.dart';
import '../settings/hidden_content_log_screen.dart';
import 'widgets/friend_split_badge.dart';
import 'widgets/tag_repair_sheet.dart';
import 'widgets/post_card.dart';
import 'feed_provider.dart';
import 'feed_filter_provider.dart';
import 'widgets/feed_filter_sheet.dart';

/// How far (in nesting levels) reply indentation grows visually before it's capped —
/// deep threads stay readable instead of marching off-screen. Purely cosmetic; the
/// underlying tree can be deeper (see backend's maxReplyTreeDepth).
const int _maxVisualIndentLevels = 6;
const double _indentPerLevel = 14.0;

Map<String, double> _readAgreementMap(Object? raw) {
  if (raw is! Map) return const <String, double>{};
  return <String, double>{
    for (final entry in raw.entries)
      if (entry.value is num)
        entry.key.toString(): (entry.value as num).toDouble(),
  };
}

/// Orders a thread into root reply subtrees. The backend has already curated
/// the root comments by trust; each subtree stays in its moderated chronological
/// order and can never precede its own parent.
List<Post> orderThreadRepliesForTrust(List<Post> replies, String rootId) {
  final children = <String, List<Post>>{};
  final nested = <Post>[];
  for (final reply in replies) {
    final parent = reply.parentId;
    if (parent == null || parent == rootId) {
      children.putIfAbsent(rootId, () => <Post>[]).add(reply);
    } else {
      children.putIfAbsent(parent, () => <Post>[]).add(reply);
      nested.add(reply);
    }
  }
  final result = <Post>[];
  final visited = <String>{};
  void appendSubtree(Post parent) {
    if (!visited.add(parent.id)) return;
    result.add(parent);
    for (final child in children[parent.id] ?? const <Post>[]) {
      appendSubtree(child);
    }
  }

  for (final root in children[rootId] ?? const <Post>[]) {
    appendSubtree(root);
  }
  for (final orphan in nested) {
    if (!visited.contains(orphan.id)) result.add(orphan);
  }
  return result;
}

class PostScreen extends ConsumerStatefulWidget {
  const PostScreen({
    super.key,
    required this.postId,
    this.autoFocusReply = false,
    this.initialEdition,
    this.relayHints = const [],
    this.onClose,
    this.rootHeader,
    this.imageController,
    this.debugArmContextPoll = false,
  });

  final String postId;
  final List<String> relayHints;
  final VoidCallback? onClose;
  final Widget? rootHeader;
  final ImageAttachmentsController? imageController;
  final bool autoFocusReply;

  /// A root edition to open the thread on (i18n ticket 06, scope 7):
  /// when the feed card that pushed this screen was displaying a
  /// non-default language edition, the thread opens displaying that
  /// same edition — the reading continues where the card left off.
  /// Null opens the precedence pick (viewer locale, else original).
  final Post? initialEdition;

  /// Arms the 3s context poll under a test binding. The poll is
  /// skipped there by default because a periodic timer never lets
  /// pumpAndSettle finish — which is also why the poll's own
  /// behaviors (failure budget, error wipe) were invisible to the
  /// tests that shipped the unbounded poll. A test that wants the
  /// real surface passes true and pumps explicit durations instead
  /// of settling.
  final bool debugArmContextPoll;
  @override
  ConsumerState<PostScreen> createState() => _PostScreenState();
}

class _PostScreenState extends ConsumerState<PostScreen> {
  ProviderSubscription<Map<String, BackfillQueryStatus>>? _backfillStatusSub;
  final TextEditingController _replyController = TextEditingController();
  final FocusNode _replyFocusNode = FocusNode();
  late final bool _ownsImageController = widget.imageController == null;
  late final ImageAttachmentsController _replyImages =
      widget.imageController ?? ImageAttachmentsController();

  // The compass is required for submission but visually overwhelming
  // before the reader has started writing (the reply field is small,
  // the 160px grid + education card pushed it offscreen). It renders
  // only once the composer is active — focused or non-empty — and
  // submission still enforces a placed mark.
  bool _composerActive = false;
  final PersonMentionsController _personMentions = PersonMentionsController();
  bool _submitting = false;
  Post? _rootPost;
  String? _notKeptReason;
  List<Post> _replies = [];
  List<dynamic> _tagRepairs = [];
  bool _loading = true;
  // The surface leg (the surface-following rendezvous): this screen's
  // realtime REQ for the thread's context - the replies, the ratings and
  // the labels by reference - stood when the screen opens and dropped
  // when it closes. While the leg is live and the replies have not
  // landed, the screen says so instead of showing a bare empty state.
  Timer? _contextPoll;
  bool _contextLegLive = false;
  HyfaeEngine? _engine;
  ShelfAskPhase _retrievalPhase = ShelfAskPhase.idle;
  String? _retrievalQueryId;
  bool _askStarting = false;
  double _intentX = 0.0;
  double _intentY = 0.0;
  Map<String, double> _commentAgreements = const <String, double>{};
  Map<String, double> _agreementMeans = const <String, double>{};
  int _hiddenReplyCount = 0;

  Object? _error;

  /// Consecutive poll passes that ended in failure. The context poll
  /// re-runs every 3s while the thread's replies are missing; under an
  /// engine storm every pass can time out, and an unbounded poll turns
  /// the screen into a spinner that outlives any patience (and wiped
  /// each pass's error before this budget existed). After
  /// [_contextPollMaxFailures] failed passes the poll stops and the
  /// error panel with its Retry button stands — the reader, not a
  /// timer, decides when to ask again (the outbox's bounded-attempts
  /// shape, pinned_tags_provider's rule).
  int _pollFailures = 0;
  static const int _contextPollMaxFailures = 5;
  String _requestedCommentSort = '';

  /// The shared feed filter's trust axis, mapped onto the comment module's
  /// existing curation. Quality/agreement/recency are feed-composition dials,
  /// not thread-order claims, so the thread does not pretend to honor them.
  static String _commentSort(FeedFilter filter) {
    if (filter.trust > 0.5) return 'trust';
    if (filter.trust < 0.5) return 'trustAsc';
    return 'recency';
  }

  void _openCommentFilter() {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (_) => const FeedFilterSheet(),
    );
  }

  /// The blocked tag behind this thread's dead reference (wayfinder
  /// ticket 03): set when post.get failed but the tombstone named a
  /// still-blocked tag, rendered as the rescue dialog instead of the
  /// generic error state.
  String? _blockedTag;

  // Which post/reply a send targets — defaults to the thread root, retargeted by
  // tapping "Thread" on any reply's card (see _setReplyTarget).
  late String _replyTargetId = widget.postId;
  String? _replyTargetLabel;

  @override
  void initState() {
    super.initState();
    _backfillStatusSub = ref.listenManual<Map<String, BackfillQueryStatus>>(
      backfillStatusProvider,
      (_, next) => _observeRequestStatus(next),
    );
    ref.listenManual<FeedFilterState>(feedFilterProvider, (_, next) {
      final String sort = _commentSort(next.filter);
      if (sort == _requestedCommentSort) return;
      _requestedCommentSort = sort;
      _fetchPostAndReplies();
    });
    _requestedCommentSort = _commentSort(ref.read(feedFilterProvider).filter);
    _fetchPostAndReplies();
    _standContextLeg();
    _replyFocusNode.addListener(_onComposerFocus);
    _replyImages.addListener(_onComposerFocus);
    if (widget.autoFocusReply) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) {
          _replyFocusNode.requestFocus();
          _composerActive = true;
        }
      });
    }
  }

  Future<void> _askNetwork() async {
    // Suppress duplicate taps before awaiting an identity and dialog.
    if (_askStarting || _retrievalPhase == ShelfAskPhase.waiting) return;
    _askStarting = true;
    try {
      // Approval must precede _fetchPostAndReplies: that method changes loading
      // and error state immediately, which a refused request must not disturb.
      if (!await confirmNetworkAsk(
            context,
            ref,
            action: NetworkAskAction.comments,
          ) ||
          !mounted) {
        return;
      }
      await _fetchPostAndReplies(askNetwork: true);
    } finally {
      _askStarting = false;
    }
  }

  void _observeRequestStatus(Map<String, BackfillQueryStatus> statuses) {
    final queryId = _retrievalQueryId;
    final observing =
        _retrievalPhase == ShelfAskPhase.waiting ||
        _retrievalPhase == ShelfAskPhase.coalesced;
    if (queryId == null || !observing) return;
    final status = statuses[queryId];
    if (status?.state == BackfillState.completed) {
      _retrievalQueryId = null;
      _retrievalPhase = ShelfAskPhase.arrived;
      if (mounted) setState(() {});
      unawaited(_fetchPostAndReplies());
    } else if (_retrievalPhase == ShelfAskPhase.waiting &&
        (status?.state == BackfillState.settled ||
            status?.state == BackfillState.timeout)) {
      _retrievalQueryId = null;
      _retrievalPhase = ShelfAskPhase.noResult;
      if (mounted) setState(() {});
    }
  }

  void _rejoinRequest(String queryId, {required bool askIssued}) {
    _retrievalQueryId = queryId;
    _retrievalPhase = ShelfAskPhase.waiting;
    final status = ref.read(backfillStatusProvider)[queryId];
    if (status == null) {
      if (askIssued) {
        ref.read(backfillStatusProvider.notifier).markStarted(queryId);
      } else {
        _retrievalPhase = ShelfAskPhase.coalesced;
      }
    } else if (status.state == BackfillState.completed) {
      _retrievalQueryId = null;
      _retrievalPhase = ShelfAskPhase.arrived;
    } else if (status.state == BackfillState.settled ||
        status.state == BackfillState.timeout) {
      if (askIssued) {
        _retrievalQueryId = null;
        _retrievalPhase = ShelfAskPhase.noResult;
      } else {
        // The visible 30-second wait ended, but the backend can retain the
        // original want for much longer. Keep observing its exact query ID
        // without restarting the timer or claiming another want was issued.
        _retrievalPhase = ShelfAskPhase.coalesced;
      }
    }
  }

  Widget _retrievalControls(AppLocalizations l10n) {
    final message = switch (_retrievalPhase) {
      ShelfAskPhase.waiting => l10n.networkAskingNewerReplies,
      ShelfAskPhase.coalesced => l10n.networkRepliesStillRunning,
      ShelfAskPhase.arrived => l10n.networkRepliesArrived,
      ShelfAskPhase.noResult => l10n.networkNoResultYet,
      ShelfAskPhase.failed => l10n.networkAskFailed,
      ShelfAskPhase.idle => null,
    };
    final waiting = _retrievalPhase == ShelfAskPhase.waiting;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (message != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Text(
              message,
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          ),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
            key: const ValueKey<String>('thread-load-more'),
            style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
            onPressed: waiting || _askStarting ? null : _askNetwork,
            icon: const Icon(Icons.expand_more, size: 18),
            label: Text(
              _retrievalPhase == ShelfAskPhase.failed ||
                      _retrievalPhase == ShelfAskPhase.noResult
                  ? l10n.networkAskRetry
                  : l10n.networkLoadNewerReplies,
            ),
          ),
        ),
      ],
    );
  }

  /// post.get for the root, comment.list for the thread's replies
  /// (ticket 11 unified replies into comments), rating.disputesFor for
  /// the tag-repair list. post.get returns PostWithEngagement;
  /// comment.list returns bare network.Notes.
  /// The dead-reference rescue runs at most once per post id: a failed
  /// fetchById must land in the ordinary error state, not loop.
  String? _rescueAttempted;

  /// Stands this screen's surface leg: a refs-scoped REQ onto the hub
  /// the post came from, asking for the replies, the ratings and the
  /// labels by reference. The leg lives exactly as long as this screen;
  /// while it is live and the replies have not landed, the poll re-reads
  /// the store on a slow cadence so the arrived context shows up without
  /// the reader doing anything.
  Future<void> _standContextLeg() async {
    _engine = ref.read(engineProvider);
    // Fire-and-forget by design (the tag feed's own rule): the send's
    // return value carries nothing the screen needs, and awaiting the
    // round trip makes teardown race the test zone.
    unawaited(
      _engine!
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.netModule,
              operation: BackendEndpoints.netSurfaceStand,
              type: EngineOperationType.command,
              payload: {
                'id': 'post:${widget.postId}',
                'kinds': [1111, 8801],
                'refs': [widget.postId],
              },
            ),
          )
          .then((_) {
            if (!mounted) return;
            _contextLegLive = true;
            // The poll is gated on the binding: a widget test's pumpAndSettle
            // cannot complete while a periodic timer is armed (it waits every
            // firing), and the tests pin the non-poll behaviors - the gather
            // affordance, the stand and the drop. The real surface: the poll
            // is what makes the arrived context show up without a gesture.
            if (WidgetsBinding.instance.runtimeType.toString().contains(
                  'TestWidgetsFlutterBinding',
                ) &&
                !widget.debugArmContextPoll) {
              return;
            }
            _contextPoll = Timer.periodic(const Duration(seconds: 3), (_) {
              if (!mounted || _replies.isNotEmpty) {
                _contextPoll?.cancel();
                _contextPoll = null;
                return;
              }
              // A pass still in flight: firing another would stack two
              // ladders of the same three reads.
              if (_loading) return;
              // The last pass failed: count it. Once the budget is spent
              // the poll stands down and the error panel shows — an
              // unbounded poll would wipe that panel every tick and spin
              // forever (the freeze the 2026-12-11 thread observation
              // reproduced).
              if (_error != null) {
                _pollFailures++;
                if (_pollFailures >= _contextPollMaxFailures) {
                  _contextPoll?.cancel();
                  _contextPoll = null;
                  return;
                }
              }
              _fetchPostAndReplies(viaPoll: true);
            });
          })
          .catchError((Object _) => null),
    );
  }

  Future<void> _dropContextLeg() async {
    if (!_contextLegLive || _engine == null) return;
    _contextLegLive = false;
    final engine = _engine!;
    // Best-effort cleanup: a closed engine (test teardown, process
    // exit) must not crash dispose — the engine's own surface legs die
    // with the connection anyway. The send is fire-and-forget, so the
    // unawaited future's failure is swallowed here.
    unawaited(
      engine
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.netModule,
              operation: BackendEndpoints.netSurfaceDrop,
              type: EngineOperationType.command,
              payload: {'id': 'post:${widget.postId}'},
            ),
          )
          .catchError((Object _) => 0),
    );
  }

  Future<void> _fetchPostAndReplies({
    bool askNetwork = false,
    bool viaPoll = false,
  }) async {
    // The reader acted: the poll's failure budget starts over.
    if (!viaPoll) _pollFailures = 0;
    setState(() {
      _loading = _rootPost == null && _replies.isEmpty;
      // A poll pass does not erase the previous pass's failure: the
      // 3s poll would otherwise wipe the sentence the reader just saw
      // and restart the spinner, forever, whenever the engine read
      // keeps timing out. Only an act of the reader (retry button,
      // ask-network, fetch-anyway) or a fresh navigation clears it.
      if (!viaPoll) _error = null;
      if (askNetwork) {
        _retrievalPhase = ShelfAskPhase.waiting;
      }
    });

    try {
      final engine = ref.read(engineProvider);

      // All three are store-local reads (ticket 07), so a timeout can
      // only be a dropped/congested answer — the retry asks again.
      final results = await Future.wait<dynamic>([
        if (widget.rootHeader == null)
          engine.query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postGet,
            payload: <String, Object?>{
              'postId': widget.postId,
              '_priority': 'interactive',
            },
            retries: 0,
          )
        else
          Future.value(<String, Object?>{
            'post': {
              'note': {
                'ID': widget.postId,
                'Content': '',
                'Author': {
                  'Node': {'Pubkey': ''},
                },
                'Timestamp': DateTime.now().toUtc().toIso8601String(),
              },
            },
          }),
        engine.query(
          module: BackendEndpoints.commentModule,
          operation: BackendEndpoints.commentList,
          payload: {
            'rootId': widget.postId,
            '_priority': 'interactive',
            // The "ask network" button's own fire (relays-as-trackers
            // ticket 21): omitted on every ordinary open, so a thread
            // never auto-asks — only an explicit tap does.
            if (askNetwork) 'askNetwork': true,
            'sort': _requestedCommentSort,
          },
          retries: 2,
        ),
        engine.query(
          module: BackendEndpoints.ratingModule,
          operation: BackendEndpoints.ratingDisputesFor,
          payload: <String, Object?>{
            'postId': widget.postId,
            '_priority': 'interactive',
          },
          retries: 2,
        ),
      ]);

      if (!mounted) return;
      final postPayload = results[0] as Map<String, dynamic>;
      final repliesPayload = results[1] as Map<String, dynamic>;
      final repairsPayload = results[2] as Map<String, dynamic>;

      setState(() {
        _rootPost = PostSerializer.fromJson(postPayload);
        _notKeptReason = null;
        if (repliesPayload['comments'] != null) {
          _replies = PostSerializer.fromNoteList(
            repliesPayload['comments'] as List,
          );
          _hiddenReplyCount = (repliesPayload['hidden'] as num?)?.toInt() ?? 0;
          _commentAgreements = _readAgreementMap(repliesPayload['agreements']);
          _agreementMeans = _readAgreementMap(repliesPayload['agreementMeans']);
        }
        if (repairsPayload['disputes'] != null) {
          _tagRepairs = repairsPayload['disputes'] as List<dynamic>;
        }
        if (repliesPayload['pending'] == true) {
          final queryId = repliesPayload['queryId']?.toString() ?? '';
          if (queryId.isEmpty) {
            _retrievalQueryId = null;
            _retrievalPhase = ShelfAskPhase.failed;
          } else {
            _rejoinRequest(
              queryId,
              askIssued: repliesPayload['askIssued'] == true,
            );
          }
        } else if (askNetwork) {
          _retrievalQueryId = null;
          _retrievalPhase = ShelfAskPhase.failed;
        }
        _loading = false;
      });
      // Author name/avatar backfill (kind-0-profiles ticket 03): the
      // thread's authors may never have been fetched (a comment section
      // is exactly where strangers surface). One best-effort ask for the
      // authors still on the npub fallback; whatever it ingests shows on
      // the next re-fetch of this thread.
      unawaited(
        _backfillProfiles(
          [
            _rootPost,
            ..._replies,
          ].where((p) => p != null).cast<Post>().toList(),
        ),
      );
    } catch (e) {
      // A dead reference under a blocked tag (wayfinder ticket 03):
      // post.get fails, but the tombstone read names the tag, and the
      // rescue dialog offers "fetch it anyway" / "unblock and fetch".
      // Any other failure keeps the ordinary error state — EXCEPT the
      // discovery half (user report: commenting on a stranger's post
      // failed "look up post: not found"): a note the standing pump
      // cached is visible in the feed but not durably held, so post.get
      // misses it. The dead-reference rescue IS the designed answer:
      // one fetchById stores it past the gate, and the ordinary load
      // re-runs over the now-held thread (once per id — a failed fetch
      // lands in the error state, not a loop).
      final bool rescuedHere = _rescueAttempted != widget.postId && !askNetwork;
      if (rescuedHere) {
        _rescueAttempted = widget.postId;
        await _fetchAnyway();
        if (_rootPost != null) return;
        // The auto-rescue failed: the dead reference may still be the
        // blocked-tag tombstone case (wayfinder ticket 03), so the read
        // continues into the tombstone check instead of stopping at the
        // generic error state.
      }
      final String? blockedTag = await _tombstoneTag();
      if (!mounted) return;
      if (blockedTag != null) {
        setState(() {
          _error = null;
          _loading = false;
          _blockedTag = blockedTag;
        });
        return;
      }
      setState(() {
        if (askNetwork) {
          _retrievalQueryId = null;
          _retrievalPhase = ShelfAskPhase.failed;
        } else {
          _error = e;
        }
        _loading = false;
      });
    }
  }

  /// The tombstone read behind the dead-reference dialog: null when the
  /// id has no blocked-tag tombstone (an ordinary not-found), the tag
  /// when it does and the verdict still stands. A tombstone whose tag
  /// was since unblocked reads as null — the rescue dialog has nothing
  /// to rescue.
  Future<String?> _tombstoneTag() async {
    try {
      final Map<String, dynamic> resp = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postTombstone,
            payload: <String, Object?>{
              'id': widget.postId,
              '_priority': 'interactive',
            },
          );
      if (resp['found'] == true && resp['stillBlocked'] == true) {
        return resp['tag']?.toString();
      }
      return null;
    } on Exception {
      return null; // the ordinary error state stands
    }
  }

  /// "Fetch it anyway" (wayfinder ticket 03): one explicit user request
  /// outranks the standing verdict — the note is stored past the gate
  /// and this screen re-renders the thread. When [unblockTag] is set
  /// (the "Unblock #x and fetch" leg), the verdict is removed first so
  /// the tag's future content returns with it.
  Future<void> _fetchAnyway({String? unblockTag}) async {
    final String? tag = unblockTag;
    setState(() {
      _loading = true;
      // Keep the tombstone and both recovery/deep-link actions mounted until
      // retrieval actually succeeds. A failed fetch is not evidence that the
      // standing verdict disappeared.
    });
    try {
      if (tag != null) {
        await ref.read(blockedTagsProvider.notifier).unblockTag(tag);
        ref.invalidate(tagCountsProvider);
      }
      final response = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postFetchById,
            payload: <String, Object?>{
              'id': widget.postId,
              if (widget.relayHints.isNotEmpty) 'relays': widget.relayHints,
              '_priority': 'interactive',
            },
          );
      if (response['found'] == true && response['transient'] == true) {
        if (!mounted) return;
        setState(() {
          _rootPost = PostSerializer.fromNote(
            (response['note'] as Map).cast<String, Object?>(),
          );
          _blockedTag = null;
          _notKeptReason = response['notKeptReason']?.toString();
          _loading = false;
          _error = null;
        });
        // Do not immediately re-read a transient object through durable
        // post.get: that would erase the current content and can create a
        // fetch/render/evict loop. The explicit read is already on screen.
      } else {
        await _fetchPostAndReplies();
      }
    } on Exception catch (e) {
      if (mounted) {
        setState(() {
          _error = e;
          _loading = false;
        });
      }
    }
  }

  /// The feed provider's own backfill idiom (kind-0-profiles ticket 03):
  /// authors whose nickname came back as the npub fallback are worth one
  /// best-effort network ask, then a re-fetch of the thread renders the
  /// ingested kind-0s.
  ///
  /// live-app-fixes ticket 05: [_profileAsked] is what makes the re-fetch
  /// terminate — without it an author whose kind-0 never arrives (a
  /// stranger on an unreachable relay) loops ask -> re-fetch -> still
  /// npub -> ask again, one network round trip and full thread reload
  /// forever.
  final Set<String> _profileAsked = <String>{};

  Future<void> _backfillProfiles(List<Post> posts) async {
    final Set<String> missing = <String>{};
    for (final Post post in posts) {
      if (post.author.nickname == null ||
          post.author.nickname!.startsWith('npub1')) {
        if (post.author.pubkey.isNotEmpty &&
            !post.author.pubkey.startsWith('hyfae:') &&
            !_profileAsked.contains(post.author.pubkey)) {
          missing.add(post.author.pubkey);
        }
      }
    }
    if (missing.isEmpty) return;
    _profileAsked.addAll(missing);
    await ProfileService.fetchMissing(
      engine: ref.read(engineProvider),
      pubkeys: missing.toList(growable: false),
    );
    if (mounted) _fetchPostAndReplies();
  }

  void _setReplyTarget(Post target) {
    setState(() {
      _replyTargetId = target.id;
      _replyTargetLabel = target.id == widget.postId
          ? null
          : (target.author.nickname ?? 'anon');
    });
    FocusScope.of(context).requestFocus(_replyFocusNode);
    _onComposerFocus();
  }

  // The composer becomes active on focus or non-empty text; losing
  // focus while text remains keeps the compass visible — the reader
  // is mid-draft, hiding it would read as the mark being optional.
  void _onComposerFocus() {
    final bool active =
        _replyFocusNode.hasFocus ||
        _replyController.text.trim().isNotEmpty ||
        _replyImages.hasContent;
    if (active != _composerActive && mounted) {
      setState(() => _composerActive = active);
    }
  }

  void _clearReplyTarget() {
    setState(() {
      _replyTargetId = widget.postId;
      _replyTargetLabel = null;
    });
  }

  Map<String, List<Post>> _childrenOf(List<Post> replies) {
    final map = <String, List<Post>>{};
    for (final r in replies) {
      map.putIfAbsent(r.parentId ?? widget.postId, () => []).add(r);
    }
    return map;
  }

  List<Widget> _buildReplyTree(
    String parentId,
    Map<String, List<Post>> childrenOf,
    int depth,
  ) {
    final children = childrenOf[parentId] ?? const [];
    return [
      for (final reply in children) ...[
        Padding(
          padding: EdgeInsets.only(
            left: (depth * _indentPerLevel).clamp(
              0,
              _maxVisualIndentLevels * _indentPerLevel,
            ),
          ),
          child: PostCard(
            post: reply.copyWith(replyCount: childrenOf[reply.id]?.length ?? 0),
            commenterAgreement: _commentAgreements[reply.id],
            replyAgreementMean: _agreementMeans[reply.id],
            onOpen: () {},
            onStartThread: (Post displayed) => _setReplyTarget(displayed),
            onRated: _fetchPostAndReplies,
            // Deleting a reply re-fetches the thread — a deleted
            // subtree's siblings and the root's reply count need the
            // reconciliation; the card's optimistic removal already
            // handled the immediate vanish in the feed below this
            // route.
            onDeleted: _fetchPostAndReplies,
          ),
        ),
        ..._buildReplyTree(reply.id, childrenOf, depth + 1),
      ],
    ];
  }

  Future<void> _sendReply() async {
    if (_replyController.text.trim().isEmpty && !_replyImages.hasContent) {
      return;
    }
    // Captured before the awaits below: the snack-bars show after them,
    // and the context would be stale by then (lint).
    final AppLocalizations l10n = AppLocalizations.of(context);

    setState(() => _submitting = true);
    try {
      final media = await _replyImages.upload(ref.read(mediaPlaneProvider));
      final completion = ref
          .read(authoredDeliveryProvider.notifier)
          .publishComment(
            rootId: widget.postId,
            parentId: _replyTargetId,
            content: _replyController.text,
            media: media,
            mentionPubkeys: List<String>.of(_personMentions.pubkeys),
            agreement: _intentX.clamp(-1.0, 1.0),
            quality: ((_intentY + 1) / 2).clamp(0.0, 1.0),
            baseTargetCount: _childrenOf(_replies)[widget.postId]?.length ?? 0,
          );
      if (mounted) {
        _replyController.clear();
        _replyImages.clear();
        setState(() {
          _intentX = 0.0;
          _intentY = 0.0;
        });
        _personMentions.clear();
        _clearReplyTarget();
        FocusScope.of(context).unfocus();
        final messenger = ScaffoldMessenger.of(context);
        unawaited(
          completion.then((action) async {
            if (!mounted) return;
            await _fetchPostAndReplies();
            if (!mounted) return;
            messenger.showSnackBar(
              SnackBar(
                content: Text(
                  action.status == AuthoredDeliveryStatus.sent
                      ? l10n.threadReplySent
                      : l10n.threadReplyFailed(
                          action.error ?? l10n.authoredPublicationFailed,
                        ),
                ),
              ),
            );
          }),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.threadReplyFailed('$e'))));
      }
    } finally {
      if (mounted) {
        setState(() => _submitting = false);
      }
    }
  }

  @override
  void dispose() {
    _backfillStatusSub?.close();
    _contextPoll?.cancel();
    _dropContextLeg();
    _replyFocusNode.removeListener(_onComposerFocus);
    _replyImages.removeListener(_onComposerFocus);
    if (_ownsImageController) _replyImages.dispose();
    _replyController.dispose();
    _replyFocusNode.dispose();
    _personMentions.dispose();
    super.dispose();
  }

  /// Whether the viewer is the disputed post's author — the only party
  /// ADR 0039 lets resolve a tag-dispute claim (their judgment is the
  /// ground truth over the tag they originally attached).
  bool get _isPostAuthor {
    if (_rootPost == null) return false;
    final identity = ref.watch(identityProvider);
    final String? viewerPubkey = identity.value?['pubkey']?.toString();
    if (viewerPubkey == null || viewerPubkey.isEmpty) return false;
    return _rootPost!.author.pubkey == viewerPubkey;
  }

  /// Resolves one tag-dispute claim (ADR 0039): valid confirms the repair,
  /// invalid halves the disputer's trust in the disputed tag. The dispute
  /// list and the trust readout refresh after the engine applies the
  /// verdict.
  Future<void> _resolveDispute(
    String postId,
    String tag,
    String disputerPubkey,
    bool valid,
  ) async {
    try {
      await ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.ratingModule,
            operation: BackendEndpoints.ratingResolveDispute,
            payload: <String, Object?>{
              'postId': postId,
              'tag': tag,
              'disputerPubkey': disputerPubkey,
              'valid': valid,
            },
          );
      if (!mounted) return;
      // Re-read the dispute list so the resolved row moves to its
      // resolved status.
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.ratingModule,
            operation: BackendEndpoints.ratingDisputesFor,
            payload: <String, Object?>{'postId': postId},
          );
      if (mounted && payload['disputes'] != null) {
        setState(() {
          _tagRepairs = payload['disputes'] as List<dynamic>;
        });
      }
    } catch (e) {
      debugPrint('dispute resolve failed: $e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final authored = ref.watch(authoredDeliveryProvider);
    final authoredReplies = authored.values
        .where(
          (action) =>
              action.kind == AuthoredActionKind.comment &&
              action.rootId == widget.postId &&
              action.post != null,
        )
        .map((action) => action.post!);
    final replies = mergeAuthoredPosts(_replies, authoredReplies);
    final orderedReplies = orderThreadRepliesForTrust(replies, widget.postId);
    final Map<String, List<Post>> childrenOf = _childrenOf(orderedReplies);
    final bool filterActive = !ref.watch(feedFilterProvider).filter.isNeutral;

    return Scaffold(
      appBar: AppBar(
        leading: widget.onClose == null
            ? null
            : IconButton(
                icon: const Icon(Icons.arrow_back),
                onPressed: widget.onClose,
              ),
        title: Text(l10n.threadTitle),
        actions: <Widget>[
          IconButton(
            tooltip: filterActive
                ? l10n.feedFilteredTooltip
                : l10n.feedFilterTooltip,
            onPressed: _openCommentFilter,
            icon: Icon(filterActive ? Icons.filter_alt : Icons.tune),
          ),
        ],
      ),
      resizeToAvoidBottomInset: true,
      body: Column(
        children: <Widget>[
          Flexible(
            child: SingleChildScrollView(
              child: Column(
                children: <Widget>[
                  if (_blockedTag != null)
                    Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        children: <Widget>[
                          const Icon(
                            Icons.block,
                            size: 40,
                            color: HyfaeColors.textDim,
                          ),
                          const SizedBox(height: 8),
                          Text(
                            l10n.threadBlockedTagTitle(_blockedTag!),
                            textAlign: TextAlign.center,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 13,
                            ),
                          ),
                          const SizedBox(height: 12),
                          Text(
                            l10n.threadBlockedTagBody(_blockedTag!),
                            textAlign: TextAlign.center,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 11,
                            ),
                          ),
                          const SizedBox(height: 12),
                          Wrap(
                            spacing: 8,
                            runSpacing: 4,
                            alignment: WrapAlignment.center,
                            children: <Widget>[
                              TextButton.icon(
                                onPressed: () => _fetchAnyway(),
                                icon: const Icon(
                                  Icons.download,
                                  size: 16,
                                  color: HyfaeColors.accent,
                                ),
                                label: Text(
                                  l10n.threadFetchAnyway,
                                  style: const TextStyle(
                                    color: HyfaeColors.accent,
                                  ),
                                ),
                              ),
                              TextButton.icon(
                                onPressed: () => Navigator.of(context).push(
                                  MaterialPageRoute<void>(
                                    settings: const RouteSettings(
                                      name: 'hidden-content-log',
                                    ),
                                    builder: (_) =>
                                        const HiddenContentLogScreen(
                                          initialSection:
                                              HiddenContentLogSection
                                                  .blockedTags,
                                        ),
                                  ),
                                ),
                                icon: const Icon(
                                  Icons.manage_search_outlined,
                                  size: 16,
                                  color: HyfaeColors.accent,
                                ),
                                label: Text(
                                  l10n.hiddenFeedOpenLog,
                                  style: const TextStyle(
                                    color: HyfaeColors.accent,
                                  ),
                                ),
                              ),
                              TextButton.icon(
                                onPressed: () =>
                                    _fetchAnyway(unblockTag: _blockedTag),
                                icon: const Icon(
                                  Icons.block_flipped,
                                  size: 16,
                                  color: HyfaeColors.accent,
                                ),
                                label: Text(
                                  l10n.threadUnblockTagAndFetch(_blockedTag!),
                                  style: const TextStyle(
                                    color: HyfaeColors.accent,
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    )
                  else if (_error != null)
                    Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        children: <Widget>[
                          const Icon(
                            Icons.error_outline,
                            size: 40,
                            color: HyfaeColors.red,
                          ),
                          const SizedBox(height: 8),
                          Text(
                            '$_error',
                            textAlign: TextAlign.center,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 13,
                            ),
                          ),
                          const SizedBox(height: 12),
                          TextButton.icon(
                            onPressed: _fetchPostAndReplies,
                            icon: const Icon(
                              Icons.refresh,
                              size: 18,
                              color: HyfaeColors.accent,
                            ),
                            label: Text(
                              l10n.commonRetry,
                              style: const TextStyle(color: HyfaeColors.accent),
                            ),
                          ),
                        ],
                      ),
                    )
                  else if (_loading && _rootPost == null)
                    const Padding(
                      padding: EdgeInsets.all(24),
                      child: Center(
                        child: CircularProgressIndicator(
                          color: HyfaeColors.accent,
                        ),
                      ),
                    )
                  else if (_rootPost != null) ...[
                    if (_notKeptReason?.isNotEmpty == true)
                      Padding(
                        padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
                        child: Semantics(
                          liveRegion: true,
                          child: Row(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: <Widget>[
                              const Icon(
                                Icons.info_outline,
                                size: 18,
                                color: HyfaeTokens.amber,
                              ),
                              const SizedBox(width: HyfaeTokens.space2),
                              Expanded(
                                child: Text(
                                  l10n.storageNotKept,
                                  style: HyfaeText.bodySmall,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    Builder(
                      builder: (BuildContext context) {
                        final Post root = _rootPost!;
                        return widget.rootHeader ??
                            PostCard(
                              post: root.copyWith(
                                replyCount:
                                    childrenOf[widget.postId]?.length ?? 0,
                              ),
                              // The thread opens displaying the edition the feed
                              // card was showing (initialEdition, scope 7) — reading
                              // continues across the navigation.
                              initialEdition: widget.initialEdition,
                              replyAgreementMean: _agreementMeans[root.id],
                              onOpen: () {},
                              // Replying targets the edition being read (scope 7):
                              // a Czech reader replying to the Czech edition threads
                              // under that edition, not silently under the English
                              // original. The card tells this screen which edition
                              // is displayed at the moment "Thread" was tapped.
                              onStartThread: (Post displayed) =>
                                  _setReplyTarget(displayed),
                              onRated: _fetchPostAndReplies,
                              // Deleting the thread's root post leaves this screen
                              // nothing to show — the delete handler already
                              // refreshed whatever feed lies beneath this route;
                              // popping returns to it rather than to a "post not
                              // found" error state.
                              onDeleted: () {
                                if (mounted) {
                                  Navigator.of(context).pop();
                                }
                              },
                            );
                      },
                    ),
                    // The friend-split badge (subjective-logic ticket 09): one
                    // quiet line under the post card reporting this reader's
                    // own perception of conflict among their friends' stated
                    // stances. Thread view, not the rating sheet - surfacing
                    // it mid-rating would anchor the very stance it reports.
                    if (widget.rootHeader == null)
                      FriendSplitBadge(postId: widget.postId),
                    // The "not specified" reading (i18n ticket 03): the card's
                    // language chip shows only a declared language, so the
                    // thread view carries the unobtrusive counterpart — a
                    // muted line naming what an absent label means, rather
                    // than the card rendering a silent default.
                    if (widget.rootHeader == null &&
                        (_rootPost!.lang == null || _rootPost!.lang!.isEmpty))
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 16),
                        child: Text(
                          l10n.postLanguageNotSpecified,
                          style: const TextStyle(
                            color: HyfaeColors.textDim,
                            fontSize: 10,
                          ),
                        ),
                      ),
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          if (_tagRepairs.isNotEmpty) ...[
                            const SizedBox(height: 4),
                            Text(
                              l10n.threadTagRepairTitle,
                              style: const TextStyle(
                                color: HyfaeColors.textMuted,
                                fontSize: 11,
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                            const SizedBox(height: 4),
                            ..._tagRepairs.map((repair) {
                              final r = repair as Map<String, dynamic>;
                              final disputer =
                                  (r['disputerPubkey']?.toString() ?? 'anon');
                              final disputerShort = npub.shortPubkey(disputer);
                              final tag = r['tag']?.toString() ?? '';
                              final status = r['status']?.toString() ?? '';
                              return Container(
                                margin: const EdgeInsets.only(bottom: 4),
                                padding: const EdgeInsets.all(8),
                                decoration: BoxDecoration(
                                  color: HyfaeColors.card,
                                  borderRadius: BorderRadius.circular(6),
                                  border: Border.all(
                                    color: HyfaeColors.border,
                                    width: 0.5,
                                  ),
                                ),
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Row(
                                      children: [
                                        const Icon(
                                          Icons.label_outline,
                                          size: 12,
                                          color: HyfaeColors.accent,
                                        ),
                                        const SizedBox(width: 4),
                                        Text(
                                          disputerShort,
                                          style: const TextStyle(
                                            color: HyfaeColors.textMuted,
                                            fontSize: 10,
                                          ),
                                        ),
                                        Text(
                                          l10n.threadDisputesWord,
                                          style: const TextStyle(
                                            color: HyfaeColors.textMuted,
                                            fontSize: 10,
                                          ),
                                        ),
                                        TagChip(tag: tag),
                                      ],
                                    ),
                                    if (status.isNotEmpty) ...[
                                      const SizedBox(height: 4),
                                      Text(
                                        status,
                                        style: const TextStyle(
                                          color: HyfaeColors.textDim,
                                          fontSize: 11,
                                        ),
                                      ),
                                    ],
                                    // ADR 0039's resolve path: the post's
                                    // author judges a pending repair claim —
                                    // valid spares the disputer, wrong halves
                                    // their trust in this tag. The buttons
                                    // only exist for pending rows on the
                                    // author's own view of the post.
                                    if (_isPostAuthor &&
                                        status == 'pending') ...[
                                      const SizedBox(height: 6),
                                      Text(
                                        l10n.threadDisputeResolveHint,
                                        style: const TextStyle(
                                          color: HyfaeColors.textMuted,
                                          fontSize: 10,
                                        ),
                                      ),
                                      const SizedBox(height: 4),
                                      Row(
                                        children: [
                                          Expanded(
                                            child: OutlinedButton(
                                              onPressed: () => _resolveDispute(
                                                widget.postId,
                                                tag,
                                                disputer,
                                                true,
                                              ),
                                              child: Text(
                                                l10n.threadDisputeResolveValid,
                                                style: const TextStyle(
                                                  fontSize: 11,
                                                ),
                                              ),
                                            ),
                                          ),
                                          const SizedBox(width: 8),
                                          Expanded(
                                            child: OutlinedButton(
                                              onPressed: () => _resolveDispute(
                                                widget.postId,
                                                tag,
                                                disputer,
                                                false,
                                              ),
                                              child: Text(
                                                l10n.threadDisputeResolveInvalid,
                                                style: const TextStyle(
                                                  fontSize: 11,
                                                ),
                                              ),
                                            ),
                                          ),
                                        ],
                                      ),
                                    ],
                                  ],
                                ),
                              );
                            }),
                          ],
                          const SizedBox(height: 4),
                          GestureDetector(
                            onTap: () => TagRepairSheet.show(
                              context,
                              postId: widget.postId,
                              currentTags: _rootPost!.tags,
                              postContent: _rootPost!.content,
                            ),
                            child: Text(
                              l10n.threadSuggestTagRepair,
                              style: const TextStyle(
                                color: HyfaeColors.accent,
                                fontSize: 11,
                              ),
                            ),
                          ),
                          const SizedBox(height: 4),

                          // "N posts mention this" (story 17): the backlinks panel
                          // for this post, collapsible on the chip.
                          MentionBacklinksPanel(
                            postId: widget.postId,
                            onOpenPost: (post) {
                              Navigator.of(context).push(
                                MaterialPageRoute<void>(
                                  builder: (_) => PostScreen(postId: post.id),
                                ),
                              );
                            },
                          ),
                        ],
                      ),
                    ),
                  ],
                  const Divider(height: 1),
                ],
              ),
            ),
          ),
          Flexible(
            child: _loading && replies.isEmpty
                ? const Center(
                    child: CircularProgressIndicator(color: HyfaeColors.accent),
                  )
                : ListView(
                    padding: const EdgeInsets.symmetric(vertical: 4),
                    children: <Widget>[
                      // The thread subscription's one compact state
                      // (notification-forwarding ticket 09), where the
                      // replies are listed: watching carries the same
                      // relay-fetch plan chip the tag subscriptions do,
                      // and the row is the only watch control on the
                      // surface - no join buttons sprinkled per reply.
                      _ThreadWatchRow(rootId: widget.postId),
                      if (replies.isEmpty && _hiddenReplyCount > 0)
                        Center(
                          child: Padding(
                            padding: const EdgeInsets.all(HyfaeTokens.space3),
                            child: Text(
                              l10n.threadHiddenReplies(_hiddenReplyCount),
                              style: HyfaeText.caption,
                              textAlign: TextAlign.center,
                            ),
                          ),
                        )
                      else if (replies.isEmpty)
                        Center(
                          child: Padding(
                            padding: const EdgeInsets.all(16),
                            child: _contextLegLive
                                ? Column(
                                    children: <Widget>[
                                      Text(
                                        l10n.surfaceGatheringTitle,
                                        style: const TextStyle(
                                          color: HyfaeColors.textMuted,
                                        ),
                                        textAlign: TextAlign.center,
                                      ),
                                      const SizedBox(height: 4),
                                      Text(
                                        l10n.surfaceGatheringHint,
                                        style: const TextStyle(
                                          color: HyfaeColors.textMuted,
                                        ),
                                        textAlign: TextAlign.center,
                                      ),
                                    ],
                                  )
                                : Text(
                                    l10n.threadNoReplies,
                                    style: const TextStyle(
                                      color: HyfaeColors.textDim,
                                    ),
                                  ),
                          ),
                        )
                      else ...<Widget>[
                        ..._buildReplyTree(widget.postId, childrenOf, 1),
                        if (_hiddenReplyCount > 0)
                          Padding(
                            padding: const EdgeInsets.all(HyfaeTokens.space3),
                            child: Text(
                              l10n.threadHiddenReplies(_hiddenReplyCount),
                              style: HyfaeText.caption,
                              textAlign: TextAlign.center,
                            ),
                          ),
                      ],
                      _retrievalControls(l10n),
                    ],
                  ),
          ),

          PersonMentionsBar(
            controller: _personMentions,
            textController: _replyController,
            focusNode: _replyFocusNode,
          ),

          // Required compass: its axes are submitted atomically with the
          // reply. Hidden behind composer activity — see _composerActive.
          if (_composerActive) ...[
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeColors.border, width: 0.5),
                ),
              ),
              child: Column(
                children: [
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Text(
                      // The compass rates the reply being composed, not
                      // the thread root: when the reader is replying to
                      // a COMMENT, 'Rate this post' read as targeting
                      // the main post and they rated the wrong thing
                      // (the live report). The label names the target
                      // the moment it differs from the root.
                      _replyTargetLabel != null
                          ? l10n.threadRateYourReply
                          : l10n.threadRateThisPost,
                      style: HyfaeText.caption,
                    ),
                  ),
                  const SizedBox(height: 4),
                  const CompassEducation(),
                  const SizedBox(height: HyfaeTokens.space2),
                  CompassGrid(
                    x: _intentX,
                    y: _intentY,
                    size: 160,
                    axisLabels: CompassAxisLabels(
                      highQuality: l10n.compassAxisHighQuality,
                      lowQuality: l10n.compassAxisLowQuality,
                      disagree: l10n.compassAxisDisagree,
                      agree: l10n.compassAxisAgree,
                    ),
                    onPositionChanged: (x, y) => setState(() {
                      _intentX = x;
                      _intentY = y;
                    }),
                  ),
                ],
              ),
            ),
          ],

          // "Replying to @x" indicator, only when targeting a nested reply
          if (_replyTargetLabel != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
              child: Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      l10n.threadReplyingTo(_replyTargetLabel!),
                      style: const TextStyle(
                        color: HyfaeColors.textMuted,
                        fontSize: 11,
                      ),
                    ),
                  ),
                  GestureDetector(
                    onTap: _clearReplyTarget,
                    child: const Icon(
                      Icons.close,
                      size: 14,
                      color: HyfaeColors.textMuted,
                    ),
                  ),
                ],
              ),
            ),

          // Reply images use the same content-addressed media plane as posts.
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Align(
              alignment: Alignment.centerLeft,
              child: ImageAttachmentField(
                controller: _replyImages,
                enabled: !_submitting,
              ),
            ),
          ),

          // Reply bar
          Padding(
            padding: const EdgeInsets.all(12.0),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: TextField(
                    controller: _replyController,
                    focusNode: _replyFocusNode,
                    decoration: InputDecoration(hintText: l10n.threadReplyHint),
                  ),
                ),
                const SizedBox(width: 8),
                FilledButton(
                  onPressed: _submitting ? null : _sendReply,
                  child: _submitting
                      ? const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(
                            strokeWidth: 2,
                            color: HyfaeColors.accent,
                          ),
                        )
                      : Text(l10n.threadReplyButton),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// The thread subscription's one compact state (notification-forwarding
/// ticket 09): watch / watching above the reply list, with the same
/// relay-fetch plan chip the subscription home's rows carry. The whole
/// row is the watch toggle; the chip inside it toggles only the plan.
/// While the subscription list has not answered, the row renders
/// nothing - a Watch affordance that flips to Watching a frame later
/// would assert a state it has not read yet.
class _ThreadWatchRow extends ConsumerWidget {
  const _ThreadWatchRow({required this.rootId});

  final String rootId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<List<NoticeSubscriptionRow>> notices = ref.watch(
      noticeSubscriptionsProvider,
    );
    if (!notices.hasValue) return const SizedBox.shrink();
    final NoticeSubscriptionRow? row = (notices.value ?? const [])
        .where(
          (NoticeSubscriptionRow r) =>
              r.kind == 'thread-content' && r.value == rootId,
        )
        .firstOrNull;
    final bool watching = row != null;
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: Icon(
        watching ? Icons.bookmark : Icons.bookmark_border,
        color: watching ? HyfaeTokens.accent : HyfaeTokens.textSecondary,
      ),
      title: Text(
        watching ? l10n.threadWatchingLabel : l10n.threadWatchAction,
        style: HyfaeText.body,
      ),
      trailing: const Icon(Icons.chevron_right, color: HyfaeColors.textMuted),
      onTap: () => setThreadWatch(
        ref: ref,
        context: context,
        rootId: rootId,
        watch: !watching,
      ),
    );
  }
}
