import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Tag suggestion for the composer (tag-suggestion ticket 02): the
/// debounce + wire glue around post.suggestTags. The op ranks the
/// device's own corpus tags by similarity to the draft and answers
/// empty on every model-side absence (no model artifact, OOV draft,
/// empty corpus) — so this controller's failure mode is "no
/// suggestions", never a surfaced error. The composer renders the
/// empty list as nothing at all, per the op contract.
/// Not autoDispose: a disposed mid-flight notifier would cancel the
/// debounce timer without completing suggest()'s awaiter (the read
/// side has no listener to keep it alive), and a composer-less app
/// keeping six strings alive is the cheaper failure mode.
final tagSuggestProvider =
    NotifierProvider<TagSuggestController, List<String>>(
  TagSuggestController.new,
);

/// The request's size cap. The op clamps 1..20 itself (default 5);
/// 6 keeps the chip row a single compact line.
const _limit = 6;

class TagSuggestController extends Notifier<List<String>> {
  /// How long the draft must settle before one ask rides the wire.
  /// Instance-level and @visibleForTesting so tests can shrink it
  /// below real time without perturbing other providers' clocks.
  @visibleForTesting
  static Duration debounce = const Duration(milliseconds: 400);

  Timer? _timer;

  /// Tags excluded from the next answered suggestion list — the
  /// draft's selected tags at request time, plus anything accepted
  /// while the request was in flight (the op's exclusion rode the
  /// older list). Re-seeded on every suggest.
  Set<String> _excluded = const <String>{};

  @override
  List<String> build() {
    ref.onDispose(() => _timer?.cancel());
    return const <String>[];
  }

  /// Records a tag the user just added to the draft, filtering it out
  /// of the standing suggestions now and of the answer still in
  /// flight — a suggestion answered before the tap rode an older
  /// exclusion list, so the client-side set is the source of truth.
  void accepted(String tag) {
    final normalized = tag.trim().toLowerCase();
    if (normalized.isEmpty) return;
    _excluded = {..._excluded, normalized};
    state = state.where((t) => t != normalized).toList(growable: false);
  }

  /// Suggests for the current draft. Debounced: rapid re-invocations
  /// (every keystroke) coalesce into one request carrying the newest
  /// content. Empty/whitespace content cancels the pending ask and
  /// clears — an empty draft has nothing to embed.
  Future<void> suggest(String content, List<String> selectedTags) async {
    final normalized = content.trim();
    _timer?.cancel();
    if (normalized.isEmpty) {
      state = const <String>[];
      return;
    }
    final completer = Completer<void>();
    _timer = Timer(debounce, () async {
      if (!ref.mounted) {
        completer.complete();
        return;
      }
      // Union, not replace: a tag accepted while a previous request
      // was in flight must survive into this request's filtering.
      _excluded = {..._excluded, ...selectedTags};
      try {
        final payload = await ref.read(engineProvider).query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postSuggestTags,
          payload: <String, Object?>{
            'content': normalized,
            'tags': selectedTags,
            'limit': _limit,
          },
          // Boot-window congestion: the read re-issues idempotently.
          retries: 2,
        );
        if (!ref.mounted) return;
        final Object? rows = payload['suggestions'];
        state = (rows is! List)
            ? const <String>[]
            : rows
                .whereType<Map>()
                .map((row) => row['tag'])
                .whereType<String>()
                .where((tag) => !_excluded.contains(tag))
                .toList(growable: false);
      } catch (_) {
        // Every model-side absence is an empty answer by contract;
        // transport trouble gets the same silence (a suggestion row is
        // never worth an error surface).
        if (ref.mounted) state = const <String>[];
      } finally {
        completer.complete();
      }
    });
    await completer.future;
  }
}
