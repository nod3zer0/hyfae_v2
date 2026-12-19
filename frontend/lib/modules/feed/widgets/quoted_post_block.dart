import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/models/post.dart';
import '../../../shared/models/serializers/post_serializer.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/providers/author_profiles_provider.dart';
import '../../../shared/services/post_pin_service.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../post_screen.dart';
import '../../events/event_mention_card.dart';

/// Fetch the original once, keyed by its event id. Only this outer
/// block expands a quote: the original is displayed as text and an
/// author row, never another PostCard, so quote-of-quote chains
/// cannot recursively expand.
final _quotedSourceProvider = FutureProvider.autoDispose.family<Post?, String>((
  ref,
  id,
) async {
  try {
    final Map<String, Object?> payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postGet,
          payload: <String, Object?>{'postId': id, '_priority': 'interactive'},
        );
    return PostSerializer.fromJson(payload);
  } on Exception {
    return null;
  }
});

/// The request-in-flight flag per quoted id (the owner's ask): the
/// Request button's spinner state, set while the network ask runs and
/// cleared when the re-read lands. Separate from the source provider —
/// a failed ask must return the button, not an error surface.
final _refetchingProvider = NotifierProvider.autoDispose
    .family<RefetchingFlag, bool, String>((String quoteId) => RefetchingFlag());

class RefetchingFlag extends Notifier<bool> {
  @override
  bool build() => false;

  void set(bool value) => state = value;
}

/// One-level embedded source for NIP-18's kind-1 `q` reference.
/// The outer post remains an ordinary feed row with its own controls.
/// A selected source opens the real thread screen so media and its
/// other interactions are still reachable without nesting controls.
class QuotedPostBlock extends ConsumerWidget {
  const QuotedPostBlock({
    super.key,
    required this.quoteId,
    this.relayHints = const [],
  });

  final String quoteId;
  final List<String> relayHints;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (quoteId.startsWith('31923:')) {
      return EventMentionCard(coordinate: quoteId);
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<Post?> source = ref.watch(_quotedSourceProvider(quoteId));
    final Widget visual = source.when(
      loading: () => const Padding(
        padding: EdgeInsets.all(HyfaeTokens.space3),
        child: Center(
          child: SizedBox(
            height: 18,
            width: 18,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      ),
      error: (_, _) => _UnavailableLabel(
        l10n,
        quoteId,
        ref.watch(_refetchingProvider(quoteId)),
        relayHints,
      ),
      data: (Post? original) => original == null
          ? _UnavailableLabel(
              l10n,
              quoteId,
              ref.watch(_refetchingProvider(quoteId)),
              relayHints,
            )
          : _OriginalPreview(original: original),
    );
    return Padding(
      padding: const EdgeInsets.only(top: HyfaeTokens.space3),
      child: Material(
        color: HyfaeTokens.surfaceHigh,
        shape: RoundedRectangleBorder(
          side: const BorderSide(color: HyfaeTokens.outline),
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
          onTap: source.asData?.value == null
              ? null
              : () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => PostScreen(postId: quoteId),
                  ),
                ),
          child: Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            child: visual,
          ),
        ),
      ),
    );
  }
}

class _UnavailableLabel extends ConsumerWidget {
  const _UnavailableLabel(
    this.l10n,
    this.quoteId,
    this.refetching,
    this.relayHints,
  );
  final AppLocalizations l10n;
  final String quoteId;
  final bool refetching;
  final List<String> relayHints;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Row(
      children: <Widget>[
        const Icon(Icons.link_off, size: 18, color: HyfaeTokens.textSecondary),
        const SizedBox(width: HyfaeTokens.space2),
        Expanded(
          child: Text(
            l10n.quotedSourceUnavailable,
            style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textPrimary),
          ),
        ),
        if (refetching)
          const SizedBox(
            height: 18,
            width: 18,
            child: CircularProgressIndicator(strokeWidth: 2),
          )
        else
          TextButton(
            // The owner's ask: the quoted source is a network post this
            // device simply does not HOLD — post.get reads the local
            // store only, so an unheld quote renders this state
            // forever. The request button asks the network for the
            // note (post.fetchById, the pin-then-act path: the explicit
            // fetch stores a not-currently-held note past the gate),
            // then re-runs the local read.
            onPressed: () => _requestFromNetwork(ref),
            child: Text(l10n.quotedSourceRequest),
          ),
      ],
    );
  }

  Future<void> _requestFromNetwork(WidgetRef ref) async {
    ref.read(_refetchingProvider(quoteId).notifier).set(true);
    try {
      await ensurePostHeld(
        ref.read(engineProvider),
        quoteId,
        relayHints: relayHints,
      );
    } finally {
      // The fetchById ask has landed (or failed); the local read
      // retries either way — a failed ask leaves the same unavailable
      // state (and its button), an answered one swaps it for the
      // original.
      ref.read(_refetchingProvider(quoteId).notifier).set(false);
      ref.invalidate(_quotedSourceProvider(quoteId));
    }
  }
}

class _OriginalPreview extends ConsumerWidget {
  const _OriginalPreview({required this.original});
  final Post original;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String key = original.author.pubkey;
    final AuthorProfile identity = ref.watch(avatarAwareAuthorProvider(key));
    final String name =
        identity.name ?? original.author.nickname ?? npub.shortPubkey(key);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Row(
          children: <Widget>[
            AvatarWidget(
              url: identity.avatarUrl ?? original.author.avatarUrl,
              avatarCid: identity.avatarCid,
              avatarSha256: identity.avatarSha256,
              radius: 12,
              name: name,
            ),
            const SizedBox(width: HyfaeTokens.space2),
            Expanded(
              child: Text(
                name,
                style: HyfaeText.label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
            const Icon(Icons.format_quote, size: 18, color: HyfaeTokens.accent),
          ],
        ),
        const SizedBox(height: HyfaeTokens.space2),
        Text(
          original.content,
          style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textPrimary),
          maxLines: 6,
          overflow: TextOverflow.ellipsis,
        ),
      ],
    );
  }
}
