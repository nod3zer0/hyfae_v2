import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One label on one post, as this viewer sees it (moderation.postLabels).
///
/// The backend splits a post's labels by whether the viewer's WoT trusts
/// the labeler (score >= 0.1, the engine's own negligible-edge threshold);
/// untrusted labels remain inspectable and voteable but carry no positive
/// evidence into this viewer's tally (ADR 0022: a stranger's flag has no
/// effect). This model carries both sides so a surface can choose to show
/// the split — the post card's verdict review resolves exact carriers from both.
class PostLabelView {
  const PostLabelView({
    required this.namespace,
    required this.value,
    required this.reason,
    required this.labelerPubkey,
    required this.flaggerTrust,
    required this.weight,
    this.voteEligible = false,
    this.viewerVote,
    this.agreeCount = 0,
    this.disagreeCount = 0,
  });

  factory PostLabelView.fromJson(Map<String, Object?> row) {
    // The wire row embeds repository.PostLabel flattened alongside the
    // flaggerTrust wrapper field.
    String str(Object? key, Object? fallbackKey) =>
        (row[key] ?? row[fallbackKey]) as String? ?? '';
    return PostLabelView(
      namespace: str('Namespace', 'namespace'),
      value: str('Value', 'value'),
      reason: str('Reason', 'reason'),
      labelerPubkey: str('LabelerPubkey', 'labelerPubkey'),
      // The wrapper fields ride the backend's camelCase json tags
      // (TrustedLabel's flaggerTrust/weight), not the repository
      // struct's Go-cased names — the same wire-key rule the 'Lang'
      // fix pinned. Both spellings read for fixture tolerance.
      flaggerTrust: ((row['flaggerTrust'] ?? row['FlaggerTrust']) as num? ?? 0)
          .toDouble(),
      weight: ((row['weight'] ?? row['Weight']) as num? ?? 0).toDouble(),
      voteEligible: row['voteEligible'] == true,
      viewerVote: row['viewerVote'] as bool?,
      agreeCount:
          ((row['agreeCount'] ?? row['AgreeCount']) as num?)?.toInt() ?? 0,
      disagreeCount:
          ((row['disagreeCount'] ?? row['DisagreeCount']) as num?)?.toInt() ??
          0,
    );
  }

  /// One of "ugc" (warning), "annotation" (neutral note), "appreciation"
  /// (positive signal) — the mechanism-level severity, ADR 0022 as amended.
  final String namespace;

  /// Open vocabulary under the namespace: the starter set (spam,
  /// cw-violence, well-sourced, ...) is interoperable, any other string
  /// is valid and renders generically per ADR 0010's accept-and-normalise.
  final String value;
  final String reason;
  final String labelerPubkey;

  /// This node's overall trust in the labeler (0 = stranger/self), only
  /// meaningful on the trusted side of the split.
  final double flaggerTrust;

  /// The labeler's full tally weight (wayfinder ticket 02): overall
  /// trust, accrued flagging-trust, and the follow graph's benefit of
  /// the doubt.
  final double weight;

  /// Whether moderation.vote accepts this carrier as a target. False for
  /// the viewer's own persisted label; application never clears another
  /// flagger's eligibility.
  final bool voteEligible;

  /// Latest persisted signed verdict on this exact flag: true = agree,
  /// false = disagree, null = not voted. Never a local dismissal marker.
  final bool? viewerVote;

  /// Held verdicts on this exact flag (latest per voter included). The
  /// review sheet prints them beside the carrier list; zero stays zero.
  final int agreeCount;
  final int disagreeCount;

  bool get isWarning => namespace == 'ugc';
  bool get isPositive => namespace == 'appreciation';

  /// The acting value of this label (wayfinder ticket 02's value-based
  /// effects): nsfw and every cw-* content warning blur, spam
  /// hides-behind-reveal, `off-topic/<tag>` detaches (backend-side,
  /// feed assembly), anything else is a badge.
  ModerationEffect get effect => moderationEffectFor(value);
}

/// The value-based effect set (wayfinder ticket 02): what one applied
/// label does to the post's rendering. Unknown values are badge-only —
/// the extensible base set, open to extension without a wire change.
enum ModerationEffect {
  badge,
  blur,
  hide,
  collapse,
  detach,
  hideAuthor,
  hideAuthorTag,
}

/// Resolves one label value's acting effect. Content warnings are
/// value-based, not enumerated: the cw-* family (cw-violence,
/// cw-food, whatever tomorrow's vocabulary coins) all blur, because
/// these values evolve quickly and the set must not need a code
/// change per new warning.
ModerationEffect moderationEffectFor(String value) {
  if (value == 'nsfw' || value.startsWith('cw-')) {
    return ModerationEffect.blur;
  }
  if (value == 'spam') return ModerationEffect.hide;
  return ModerationEffect.badge;
}

/// One (namespace, value) tally as this viewer sees it
/// (moderation.postLabels, wayfinder ticket 02): the weighted sum of
/// every carrier's weight, classified into a render tier.
class AppliedLabelView {
  const AppliedLabelView({
    required this.namespace,
    required this.value,
    required this.tally,
    required this.flagCount,
    required this.selfLabel,
    this.disagreeCount = 0,
    this.suppressed = false,
    this.effectName = '',
  });

  factory AppliedLabelView.fromJson(Map<String, Object?> row) {
    return AppliedLabelView(
      namespace: row['namespace'] as String? ?? '',
      value: row['value'] as String? ?? '',
      tally: (row['tally'] as num? ?? 0).toDouble(),
      flagCount: (row['flagCount'] as num? ?? 0).toInt(),
      selfLabel: row['selfLabel'] as bool? ?? false,
      disagreeCount: (row['disagreeCount'] as num? ?? 0).toInt(),
      suppressed: row['suppressed'] as bool? ?? false,
      effectName: row['effect'] as String? ?? '',
    );
  }

  final String namespace;
  final String value;
  final double tally;
  final int flagCount;

  /// True when the post's own author carries this value — their
  /// own-content claim (nsfw, spoiler), never off-topic.
  final bool selfLabel;

  /// How many distinct deduped voters cast a disagree on this row
  /// (moderation ticket 09): display beside the prompt question so the
  /// viewer votes informed; the weighting lives in [tally] itself.
  final int disagreeCount;

  /// True when the viewer's show-anyaway verdict (moderation ticket 12)
  /// stops this row's acting effects for them: the tally still renders,
  /// the feed no longer hides/blurs/detaches on it.
  final bool suppressed;

  /// Backend-resolved ADR 0060 effect. Empty only in older/mock fixtures;
  /// those retain the built-in value table as a local fallback.
  final String effectName;

  ModerationEffect get effect => switch (effectName) {
    'blur' => ModerationEffect.blur,
    'hide' || 'hide_author' => ModerationEffect.hide,
    'collapse' => ModerationEffect.collapse,
    'detach' => ModerationEffect.detach,
    'hide_author_tag' => ModerationEffect.hideAuthorTag,
    'none' || 'badge' => ModerationEffect.badge,
    _ => moderationEffectFor(value),
  };
}

/// moderation.postLabels' full read: the trusted/untrusted split (the
/// badge row) plus the weighted tally's tiers — applied labels act
/// (blur, hide, badge), prompt labels surface the agree/disagree
/// question with the flag count — and the effects kill-switch.
class PostLabelsView {
  const PostLabelsView({
    required this.trusted,
    required this.untrusted,
    required this.applied,
    required this.prompt,
    required this.effectsEnabled,
    this.cwBlur = const <String>{},
  });

  factory PostLabelsView.fromJson(Map<String, Object?> payload) {
    List<PostLabelView> labelRows(String key) {
      final Object? rows = payload[key];
      if (rows is! List) return const <PostLabelView>[];
      return rows
          .whereType<Map>()
          .map((row) => PostLabelView.fromJson(row.cast<String, Object?>()))
          .toList(growable: false);
    }

    List<AppliedLabelView> appliedRows(String key) {
      final Object? rows = payload[key];
      if (rows is! List) return const <AppliedLabelView>[];
      return rows
          .whereType<Map>()
          .map((row) => AppliedLabelView.fromJson(row.cast<String, Object?>()))
          .toList(growable: false);
    }

    return PostLabelsView(
      trusted: labelRows('trusted'),
      untrusted: labelRows('untrusted'),
      applied: appliedRows('applied'),
      prompt: appliedRows('prompt'),
      effectsEnabled: payload['effectsEnabled'] as bool? ?? true,
      // The categories whose warnings blur (the flipped default: an
      // unlisted category shows). The engine's own verdict, so the
      // card gate cannot disagree with the feed's.
      cwBlur: <String>{
        for (final Object? row in payload['cwBlur'] as List? ?? const [])
          if (row != null) row.toString(),
      },
    );
  }

  static const PostLabelsView empty = PostLabelsView(
    trusted: <PostLabelView>[],
    untrusted: <PostLabelView>[],
    applied: <AppliedLabelView>[],
    prompt: <AppliedLabelView>[],
    effectsEnabled: true,
  );

  final List<PostLabelView> trusted;
  final List<PostLabelView> untrusted;
  final List<AppliedLabelView> applied;
  final List<AppliedLabelView> prompt;
  final bool effectsEnabled;

  /// The cw categories whose warnings blur for this viewer — the
  /// engine's resolved verdict (explicit demotions only; the flipped
  /// default leaves unlisted categories showing). The card's blur gate
  /// consults this, not the old value→effect guess.
  final Set<String> cwBlur;

  /// Whether one applied label's warning blurs for this viewer: a cw-*
  /// value blurs only when the viewer's settings demoted its category;
  /// every non-cw effect resolves from the value table as before.
  bool blursFor(AppliedLabelView label) {
    if (label.effect == ModerationEffect.blur &&
        label.value.startsWith('cw-')) {
      return cwBlur.contains(label.value.substring('cw-'.length).toLowerCase());
    }
    return label.effect == ModerationEffect.blur;
  }

  /// Carriers behind one applied/prompt tally. The review sheet votes on
  /// these exact rows rather than guessing a labeler from the first match.
  List<PostLabelView> carriersFor(AppliedLabelView label) {
    return <PostLabelView>[
      for (final PostLabelView row in trusted)
        if (row.namespace == label.namespace && row.value == label.value) row,
      for (final PostLabelView row in untrusted)
        if (row.namespace == label.namespace && row.value == label.value) row,
    ];
  }

  /// Current effective tally after a provider refresh, whichever tier it
  /// now occupies. Null is explicit when it has fallen below both tiers.
  AppliedLabelView? currentTallyFor(AppliedLabelView label) {
    for (final AppliedLabelView row in applied) {
      if (row.namespace == label.namespace && row.value == label.value) {
        return row;
      }
    }
    for (final AppliedLabelView row in prompt) {
      if (row.namespace == label.namespace && row.value == label.value) {
        return row;
      }
    }
    return null;
  }

  /// The first applied label with the given acting effect, or null —
  /// the post card's blur/hide checks.
  AppliedLabelView? firstAppliedWithEffect(ModerationEffect effect) {
    for (final AppliedLabelView label in applied) {
      // A suppressed verdict (moderation ticket 12) no longer acts: the
      // reveal affordance and the blur gate must not see it.
      if (label.suppressed) continue;
      if (label.effect == effect) return label;
    }
    return null;
  }

  /// The first applied label passing [predicate], or null — the blur
  /// gate's filter (the viewer's cw settings decide which warnings
  /// actually blur, not the value table alone).
  AppliedLabelView? firstAppliedWithEffectWhere(
    bool Function(AppliedLabelView label) predicate,
  ) {
    for (final AppliedLabelView label in applied) {
      if (label.suppressed) continue;
      if (predicate(label)) return label;
    }
    return null;
  }
}

/// The labels on one post, read via moderation.postLabels. A
/// FutureProvider (not a Notifier) because there is nothing to write
/// here: the sheet's flag submission and the prompt's votes invalidate
/// this provider, and the next read picks up the change.
///
/// This is the SHEET shape (the full response: trusted/untrusted with
/// viewer votes, applied, prompt, kill-switch). The CARD tier reads
/// through [postLabelsCardProvider] and the page batch
/// ([PostLabelsStore]) instead — the sweep's performance H6, ticket 11:
/// one visible page of cards used to fire one full tally per card
/// here, on top of the feed's own batched pass, and autoDispose
/// re-fired it on every scroll.
final postLabelsProvider = FutureProvider.autoDispose
    .family<PostLabelsView, String>((ref, postId) async {
      final engine = ref.watch(engineProvider);
      final payload = await engine.query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationPostLabels,
        payload: <String, Object?>{'postId': postId},
        // Ticket 07: this read is purely store-local on the engine, so a
        // timeout is a dropped/congested answer, not a slow fetch — ask again.
        retries: 2,
      );
      return PostLabelsView.fromJson(payload);
    });

/// PostLabelsStore is the card tier's coalescing cache (the sweep's
/// performance H6, ticket 11). Cards watching [postLabelsCardProvider]
/// register their post id; ids pending in the same frame flush as ONE
/// `moderation.postLabelsBatch` call, so a page of N cards costs one
/// batch read instead of N full tallies. Entries persist while any
/// card watches, and a sheet's post-vote refresh goes through
/// [drop] + [refresh] so the next card rebuild re-batches.
///
/// A batch item carrying an err caches as [PostLabelsView.empty]: the
/// card renders unfiltered, the same shape the per-post provider's
/// failure lands in after its retries, without one bad post wedging
/// the whole page's batch.
class PostLabelsStore extends Notifier<Map<String, PostLabelsView>> {
  final Set<String> _pending = <String>{};
  Timer? _flush;

  @override
  Map<String, PostLabelsView> build() {
    ref.onDispose(() {
      _flush?.cancel();
      _flush = null;
      _pending.clear();
    });
    return <String, PostLabelsView>{};
  }

  /// Registers a post id whose card needs labels. The flush is deferred
  /// one microtask-scale tick so every card built in the same frame
  /// lands in the same batch.
  void schedule(String postId) {
    _pending.add(postId);
    _flush ??= Timer(Duration.zero, _flushPending);
  }

  /// Drops one post's cached view and re-schedules it: the sheet-side
  /// invalidation, the same call the old `ref.invalidate` performed.
  void drop(String postId) {
    final next = Map.of(state)..remove(postId);
    state = next;
    schedule(postId);
  }

  /// Writes one freshly-read view into the cache: the sheet-side
  /// write-through. The sheets read the full per-post response for
  /// their own UI (trusted/untrusted with viewer votes) and push the
  /// result here so the card tier re-renders off the same verdict
  /// without re-batching.
  void put(String postId, PostLabelsView view) {
    state = Map.of(state)..[postId] = view;
  }

  Future<void> _flushPending() async {
    _flush = null;
    if (_pending.isEmpty) return;
    final ids = _pending.toList(growable: false);
    _pending.clear();
    try {
      final engine = ref.read(engineProvider);
      final payload = await engine.query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationPostLabelsBatch,
        payload: <String, Object?>{'postIds': ids},
        retries: 2,
      );
      final effectsEnabled = payload['effectsEnabled'] is bool
          ? payload['effectsEnabled']! as bool
          : true;
      final cwBlur = <String>{
        for (final Object? row in payload['cwBlur'] as List? ?? const [])
          if (row != null) row.toString(),
      };
      final merged = Map.of(state);
      for (final item in (payload['posts'] as List? ?? const [])) {
        final map = Map<String, Object?>.from(item as Map);
        final id = map['postId'];
        if (id is! String || id.isEmpty) continue;
        final err = map['err'];
        if (err is String && err.isNotEmpty) {
          // One unreadable post renders unfiltered, the same end shape
          // the per-post read's failure lands in — never a wedged page.
          merged[id] = PostLabelsView.empty;
          continue;
        }
        merged[id] = PostLabelsView.fromJson(map);
      }
      // The kill-switch and the cw blur set are page-constant: stamp
      // them on every cached view so the card's effect gates honor
      // exactly what the batch read answered. The blur set's equality
      // is a length-and-membership check by hand — no extra dependency
      // for one comparison.
      for (final id in merged.keys.toList()) {
        final v = merged[id]!;
        final bool sameBlur =
            v.cwBlur.length == cwBlur.length && cwBlur.every(v.cwBlur.contains);
        if (v.effectsEnabled == effectsEnabled && sameBlur) {
          continue;
        }
        merged[id] = PostLabelsView(
          trusted: v.trusted,
          untrusted: v.untrusted,
          applied: v.applied,
          prompt: v.prompt,
          effectsEnabled: effectsEnabled,
          cwBlur: cwBlur,
        );
      }
      state = merged;
    } catch (_) {
      // A failed batch leaves ids uncached: the cards keep their
      // loading shape and the next rebuild re-schedules. One failed
      // page read is a dropped answer, not a state to persist.
    } finally {
      if (_pending.isNotEmpty) {
        await _flushPending();
      }
    }
  }
}

final postLabelsStoreProvider =
    NotifierProvider.autoDispose<PostLabelsStore, Map<String, PostLabelsView>>(
      PostLabelsStore.new,
    );

/// The card tier's labels read: the store's cached view for one post,
/// with a miss scheduling the coalesced batch. The AsyncValue keeps the
/// card's `maybeWhen` shape intact — loading while the batch is in
/// flight, data once it lands.
final postLabelsCardProvider = Provider.autoDispose
    .family<AsyncValue<PostLabelsView>, String>((ref, postId) {
      final map = ref.watch(postLabelsStoreProvider);
      final cached = map[postId];
      if (cached != null) {
        return AsyncValue.data(cached);
      }
      ref.read(postLabelsStoreProvider.notifier).schedule(postId);
      return const AsyncValue<PostLabelsView>.loading();
    });

/// Ticket 11's per-flagger prompt budget: how many interactive prompt
/// rows each flagger has surfaced this session. A flagger past
/// [promptFlagBudgetPerFlagger] renders subsequent prompt rows as the
/// compact roster pointer instead: the attention budget the emission
/// limiter cannot bound.
class PromptFlagBudget extends Notifier<Map<String, int>> {
  @override
  Map<String, int> build() => <String, int>{};

  void count(String flagger) {
    state = <String, int>{...state, flagger: (state[flagger] ?? 0) + 1};
  }

  int surfaced(String flagger) => state[flagger] ?? 0;
}

final promptFlagBudgetProvider =
    NotifierProvider<PromptFlagBudget, Map<String, int>>(PromptFlagBudget.new);

/// Which (post, flagger) pairs already counted toward the budget —
/// card rebuilds must not double-count one surface.
class PromptFlagCounted extends Notifier<Set<String>> {
  @override
  Set<String> build() => <String>{};

  bool counted(String key) => state.contains(key);

  void mark(String key) => state = <String>{...state, key};
}

final promptFlagCountedProvider =
    NotifierProvider<PromptFlagCounted, Set<String>>(PromptFlagCounted.new);

/// The budget itself: three interactive prompt rows per flagger before
/// the aggregate roster pointer takes over (re-cut for ticket 11).
const int promptFlagBudgetPerFlagger = 3;

/// moderation.vote: a reversible verdict on one carrier's flag. Each call
/// publishes signed kind:8825, including after the label has applied. Agree
/// also writes the viewer's label; disagree lowers the original flagger's
/// trust without deleting signed history. Callers invalidate
/// moderation.unflag (moderation ticket 13): the viewer retracts their
/// own label — a signed kind:5 naming the original event, the row
/// leaving the tally. A flag you cast is a reading of your feed, not a
/// deletion of anyone's post.
Future<void> retractModerationFlag(
  HyfaeEngine engine, {
  required String postId,
  required String namespace,
  required String value,
}) {
  return engine.command(
    module: BackendEndpoints.moderationModule,
    operation: BackendEndpoints.moderationUnflag,
    payload: <String, Object?>{
      'postId': postId,
      'namespace': namespace,
      'value': value,
    },
  );
}

/// moderation.setLabelSuppression (moderation ticket 12): the viewer's
/// local "this applied verdict stops acting on my feeds" verdict — the
/// show-anyaway disagree's deterministic consequence. suppressed=false
/// is the undo; the tally itself is untouched either way.
Future<void> setModerationLabelSuppression(
  HyfaeEngine engine, {
  required String postId,
  required String namespace,
  required String value,
  required bool suppressed,
}) {
  return engine.command(
    module: BackendEndpoints.moderationModule,
    operation: BackendEndpoints.moderationSetLabelSuppression,
    payload: <String, Object?>{
      'postId': postId,
      'namespace': namespace,
      'value': value,
      'suppressed': suppressed,
    },
  );
}

/// [postLabelsProvider] so the selected verdict and tally come from a fresh
/// delivered-state read rather than local toggle state.
Future<void> castModerationVote(
  HyfaeEngine engine, {
  required String postId,
  required String labeler,
  required String namespace,
  required String value,
  required bool agree,
}) {
  return engine.command(
    module: BackendEndpoints.moderationModule,
    operation: BackendEndpoints.moderationVote,
    payload: <String, Object?>{
      'postId': postId,
      'labeler': labeler,
      'namespace': namespace,
      'value': value,
      'agree': agree,
    },
  );
}
