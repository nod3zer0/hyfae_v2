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
enum ModerationEffect { badge, blur, hide }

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

  ModerationEffect get effect => moderationEffectFor(value);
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
}

/// The labels on one post, read via moderation.postLabels. A
/// FutureProvider (not a Notifier) because there is nothing to write
/// here: the sheet's flag submission and the prompt's votes invalidate
/// this provider, and the next read picks up the change.
final postLabelsProvider = FutureProvider.autoDispose
    .family<PostLabelsView, String>((ref, postId) async {
      final engine = ref.watch(engineProvider);
      final payload = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationPostLabels,
        payload: <String, Object?>{'postId': postId},
        // Ticket 07: this read is purely store-local on the engine, so a
        // timeout is a dropped/congested answer, not a slow fetch — ask again.
        retries: 2,
      );
      return PostLabelsView.fromJson(payload);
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
  return EngineHelper.sendCommand(
    engine: engine,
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
  return EngineHelper.sendCommand(
    engine: engine,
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
  return EngineHelper.sendCommand(
    engine: engine,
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
