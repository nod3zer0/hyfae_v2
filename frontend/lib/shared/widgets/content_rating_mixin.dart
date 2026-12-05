import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/profile/expertise_provider.dart';
import '../../modules/trust/rating_service.dart';
import '../../modules/feed/feed_tuning_provider.dart';
import '../../modules/feed/interest_profile_provider.dart';
import '../../modules/feed/post_screen.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../services/post_pin_service.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../models/post.dart';
import '../models/trust_compass_result.dart';
import '../theme/app_theme.dart';
import 'copyable_error_text.dart';
import 'quote_commentary_field.dart';
import 'compass_education.dart';
import 'compass_grid.dart';

/// A rating below this quality is treated as a clear enough signal to offer
/// improving the content through the wiki - an arbitrary but reasonable default.
const double lowQualityThreshold = 0.3;

/// The shared rate/escalate/repost behavior every content item (post, reply, quote)
/// needs — previously duplicated across `PostCard` and `post_screen.dart`.
/// A widget mixing this in provides [ratingSubject]; everything else (compass state,
/// submitting a rating, the low-quality/disagree nudges and their Improve-sheet
/// route, reposting) is shared code.
mixin ContentRatingMixin<T extends ConsumerStatefulWidget> on ConsumerState<T> {
  bool showCompass = false;
  double compassX = 0.0;
  double compassY = 0.0;

  /// The post/reply/quote this rating targets.
  Post get ratingSubject;

  /// Called after a successful compass rating so the host can refresh
  /// whatever backing store the rating invalidated. Mixin users that are
  /// plain cards (not hosted in a refreshing screen) leave this null.
  VoidCallback? get onRatedSelf => null;

  /// The tag set a rating speaks about: the post's author tags plus
  /// its applied community tags (the owner's unification — a community
  /// tag is rateable like any other tag, and the backend credits the
  /// author's trust under it; the interest bump here mirrors that
  /// credited set). Empty inherits the `general` fallback as before.
  List<String> get ratingTags => <String>[
        ...ratingSubject.tags,
        for (final CommunityTag community in ratingSubject.communityTags)
          community.tag,
      ];

  /// Opens/closes the compass panel. Opening reads this node's own
  /// stored rating back at full precision (rating.get) so the marker
  /// re-appears exactly where the user left it — both axes, agreement
  /// included. Until the read lands the marker sits at a neutral
  /// center (an unrated post legitimately starts there); the previous
  /// behavior always reset X to 0 and derived Y from the community
  /// average, which read to the user as "left/right is ignored"
  /// (the stored agreement was never shown back anywhere).
  void toggleRatingPanel() {
    setState(() {
      showCompass = !showCompass;
      compassX = 0.0;
      compassY = 0.0;
    });
    if (!showCompass) return;
    RatingService.ownRating(
          engine: ref.read(engineProvider),
          postId: ratingSubject.id,
        )
        .then((own) {
          if (!mounted || !showCompass || own == null) return;
          setState(() {
            compassX = own.agreement.clamp(-1.0, 1.0);
            // Stored quality is 0..1; the grid's Y is -1..1.
            compassY = (own.quality * 2) - 1;
          });
        })
        .catchError((_) {}); // a failed read-back leaves the neutral center
  }

  void updateCompassPosition(double x, double y) => setState(() {
    compassX = x;
    compassY = y;
  });

  Future<void> submitCompassRating(double x, double y) async {
    final double weight = TrustCompassResult.weightFromY(y);
    // Captured before the await; the catch-side snackbar runs afterwards.
    final AppLocalizations l10n = AppLocalizations.of(context);

    try {
      final updatedTrust = await RatingService.rate(
        engine: ref.read(engineProvider),
        postId: ratingSubject.id,
        agreement: x,
        quality: weight,
      );
      if (mounted) {
        // The rating persisted; the on-screen wotScore/compass is now
        // stale. The host re-queries (feed or post.get) so the badge
        // re-renders from the new aggregate instead of never changing —
        // lvp-finishing ticket 03's symptom A: the backend was right,
        // only nothing invalidated the old number.
        onRatedSelf?.call();
        // Same staleness for the author's per-tag trust (trust-surfacing
        // ticket 01): rating a post recomputes the author's trust under
        // its tags, so the profile radar/cloud and any other live
        // expertise read of this author must refetch. Invalidating the
        // family drops every cached instance, keyed as they are by
        // person — over-broad only in that other authors' caches go too.
        ref.invalidate(expertiseProvider);
        // Feed tailoring: a rating is the strongest reading signal there
        // is — the post's own tags get an interest bump, and a clearly
        // low-quality one also counts toward the "show less?" prompt's
        // candidate counter. Raw tags, not the 'general' fallback: a
        // synthetic interest in "general" would be noise. Both signals
        // are device-local and ordering-only. The set is [ratingTags] —
        // author tags plus applied community tags, the same set the
        // backend's rate credited trust under.
        if (ratingTags.isNotEmpty) {
          ref
              .read(interestProfileProvider.notifier)
              .notedRated(ratingTags);
          if (weight < lowQualityThreshold) {
            ref
                .read(feedTuningProvider.notifier)
                .notedLowRated(ratingTags);
          }
        }
        showRatingNudges(
          weight: weight,
          agreement: x,
          updatedTags: updatedTrust.keys.toList(growable: false),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(l10n.ratingSubmitFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  // Non-modal, dismissible nudges toward the two escalation paths this compass
  // rating maps onto — never a forced action, matching the rest of the app's
  // "manual, social escalation" stance.
  void showRatingNudges({
    required double weight,
    required double agreement,
    List<String> updatedTags = const <String>[],
  }) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool lowQuality = weight < lowQualityThreshold;
    final bool disagree = agreement < 0;
    final tags = updatedTags.where((tag) => tag.isNotEmpty).toList()..sort();
    final String? causality = tags.isEmpty
        ? null
        : l10n.ratingTrustUpdated(
            ratingSubject.author.nickname ?? ratingSubject.author.pubkey,
            tags.map((tag) => '#$tag').join(', '),
          );

    if (!lowQuality && !disagree) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(causality ?? l10n.ratingConfirmed),
          duration: const Duration(seconds: 1),
        ),
      );
      return;
    }

    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        duration: const Duration(seconds: 5),
        content: Row(
          children: <Widget>[
            Expanded(
              child: Text(
                [
                  if (causality != null) causality,
                  lowQuality && disagree
                      ? l10n.ratingNudgeLowQualityDisagree
                      : lowQuality
                      ? l10n.ratingNudgeLowQuality
                      : l10n.ratingNudgeDisagree,
                ].whereType<String>().join('\n'),
              ),
            ),
            if (disagree)
              TextButton(
                onPressed: navigateToThread,
                child: Text(l10n.ratingNudgeReply),
              ),
          ],
        ),
      ),
    );
  }

  /// Default "Start Thread" target — pushes a full-screen thread view rooted at
  /// [ratingSubject]. Widgets that already render inside a thread screen (e.g. a
  /// reply's own card) should override this to retarget the existing compose bar
  /// in place instead of navigating.
  void navigateToThread() {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) =>
            PostScreen(postId: ratingSubject.id, autoFocusReply: true),
      ),
    );
  }

  Future<void> submitRepost(
    String? content, {
    double? intentX,
    double? intentY,
    List<String>? tags,
  }) async {
    // Captured before the awaits; the catch-side snackbar runs afterwards.
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      if (content != null && content.isNotEmpty) {
        // NIP-18 quote: an ordinary kind-1 post carrying the source's
        // q tag. A thread comment would put it in the source's replies
        // and omit the embedded-original reading surface entirely.
        // ADR 0029 applies to the quote's own post: an untagged source
        // cannot donate topics, so the dialog's tag field supplies them
        // ([tags]); inheriting the source's own tags stays the default.
        // The inherited set INCLUDES the post's community tags (the
        // owner's unification: a community tag behaves as any other
        // tag — a repost carries it like a real tag, not just the
        // author's claim).
        final List<String> inherited = <String>[
          ...ratingSubject.tags,
          for (final CommunityTag community in ratingSubject.communityTags)
            community.tag,
        ];
        final List<String> quoteTags =
            tags ??
            (inherited.isNotEmpty
                ? inherited
                : const <String>['general']);
        final EngineEvent event = await ref.read(engineProvider).request(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postCreate,
          type: EngineOperationType.command,
          payload: <String, Object?>{
            'content': content,
            'quoteId': ratingSubject.id,
            'tags': quoteTags,
          },
        );
        if (event.type == 'error') {
          throw Exception(event.payload['message'] ?? 'quote failed');
        }
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(l10n.quotePosted),
              backgroundColor: HyfaeColors.surface,
            ),
          );
        }
      } else {
        // Pin-then-act (implicit-endorsement ticket 08): the boost's
        // own op verifies the target with notes.Get — a discovery
        // sample trimmed between card and press failed as "post does
        // not exist". The fetch stores the note if it slipped.
        await ensurePostHeld(ref.read(engineProvider), ratingSubject.id);
        final EngineEvent event = await ref.read(engineProvider).request(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postRepost,
          type: EngineOperationType.command,
          payload: <String, Object?>{'postId': ratingSubject.id},
        );
        if (event.type == 'error') {
          throw Exception(event.payload['message'] ?? 'repost failed');
        }
        // The op distinguishes "stored and signed" from "signed but the
        // wire refused" (Published:false, the handleFlag split): a boost
        // that never left the device must say so, not vanish.
        final bool published = event.payload['published'] == true;
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(
                published ? l10n.boostDone : l10n.boostQueuedOffline,
              ),
              backgroundColor: HyfaeColors.surface,
            ),
          );
        }
      }
      // Quoting/reposting with a TOUCHED compass is also an evaluation
      // of the original post, not just tone-tagging the new one — same
      // signal the rating panel sends, so the algorithm hears it either
      // way. An opened-but-untouched compass passes nulls: (0, 0) is
      // the grid's resting coordinate, not an opinion the user gave.
      if (intentX != null && intentY != null) {
        await RatingService.rate(
          engine: ref.read(engineProvider),
          postId: ratingSubject.id,
          agreement: intentX,
          quality: TrustCompassResult.weightFromY(intentY),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(l10n.repostFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  void showQuoteDialog() {
    String commentary = '';
    double intentX = 0.0;
    double intentY = 0.0;
    // The compass expresses an opinion only after the user has moved
    // it. An opened-but-untouched grid sits at (0, 0) — a real
    // coordinate, not a rating — and rating from it stored
    // `agreement 0, quality 0.5` the moment the toggle was opened
    // (the "auto-rates with no opinion" report). onFirstTouch fires
    // on the user's first pan or tap; intentTouched is the gate.
    bool intentTouched = false;
    // ADR 0029 applies to the quote's own post: an untagged subject
    // (a nostr user's untagged note) cannot donate its topics, so the
    // dialog grows a tag input the author must fill before submit.
    // The inherited set INCLUDES the post's community tags (the owner's
    // unification: a community tag behaves as any other tag). An
    // author-tagged post donates both; a community-only post counts as
    // tagged and donates its applied tags instead of demanding input.
    final List<String> inheritedTags = <String>[
      ...ratingSubject.tags,
      for (final CommunityTag community in ratingSubject.communityTags)
        community.tag,
    ];
    final List<String> quoteTags = List<String>.of(inheritedTags);

    // QuoteCommentaryField owns the controller until the actual widget
    // is destroyed, after the exit animation, not at route completion.
    unawaited(
      showModalBottomSheet(
        context: context,
        isScrollControlled: true,
        builder: (ctx) => StatefulBuilder(
          builder: (ctx, setSheetState) => Padding(
            padding: EdgeInsets.only(
              left: HyfaeTokens.space4,
              right: HyfaeTokens.space4,
              top: HyfaeTokens.space4,
              bottom: MediaQuery.of(ctx).viewInsets.bottom + HyfaeTokens.space4,
            ),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  AppLocalizations.of(ctx).quoteDialogTitle,
                  style: HyfaeText.heading.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                Container(
                  padding: const EdgeInsets.all(HyfaeTokens.space2),
                  decoration: BoxDecoration(
                    color: HyfaeTokens.spore,
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    border: Border.all(color: HyfaeTokens.outline, width: 0.5),
                  ),
                  child: Text(
                    ratingSubject.content.length > 100
                        ? '${ratingSubject.content.substring(0, 100)}...'
                        : ratingSubject.content,
                    style: HyfaeText.caption,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                if (inheritedTags.isEmpty) ...[
                  TextField(
                    onChanged: (String value) => setSheetState(() {
                      quoteTags
                        ..clear()
                        ..addAll(
                          value
                              .split(',')
                              .map((String t) => t.trim().toLowerCase())
                              .where((String t) => t.isNotEmpty),
                        );
                    }),
                    decoration: InputDecoration(
                      hintText: AppLocalizations.of(ctx).quoteTagHint,
                      hintStyle: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textTertiary,
                      ),
                      border: const OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                ],
                QuoteCommentaryField(
                  onChanged: (String value) => commentary = value,
                  style: HyfaeText.body,
                  decoration: InputDecoration(
                    hintText: AppLocalizations.of(ctx).quoteCommentaryHint,
                    hintStyle: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textTertiary,
                    ),
                    border: const OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                // The compass is the sheet's required act, not an
                // optional extra (owner's call: quote and boost both
                // evaluate the original, so the opinion is forced —
                // visible always, no toggle). The submit buttons stay
                // disabled until the marker is placed: an untouched
                // grid sits at (0, 0), a coordinate, not an opinion,
                // and the old open-toggle path stored exactly that
                // non-opinion as a neutral rating.
                const CompassEducation(),
                const SizedBox(height: HyfaeTokens.space2),
                CompassGrid(
                  x: intentX,
                  y: intentY,
                  size: 160,
                  axisLabels: CompassAxisLabels(
                    highQuality: AppLocalizations.of(
                      ctx,
                    ).compassAxisHighQuality,
                    lowQuality: AppLocalizations.of(
                      ctx,
                    ).compassAxisLowQuality,
                    disagree: AppLocalizations.of(ctx).compassAxisDisagree,
                    agree: AppLocalizations.of(ctx).compassAxisAgree,
                  ),
                  onPositionChanged: (x, y) => setSheetState(() {
                    intentX = x;
                    intentY = y;
                  }),
                  onFirstTouch: () => setSheetState(() {
                    intentTouched = true;
                  }),
                ),
                const SizedBox(height: HyfaeTokens.space3),
                Builder(
                  builder: (BuildContext ctx) => Row(
                    children: [
                      Expanded(
                        child: OutlinedButton(
                          onPressed: intentTouched
                              ? () {
                                  Navigator.pop(ctx);
                                  // The compass verdict rides the plain
                                  // boost too — quote and boost both
                                  // evaluate the original, and the
                                  // marker is placed (the buttons are
                                  // disabled until it is), so the
                                  // opinion is real.
                                  submitRepost(
                                    null,
                                    intentX: intentX,
                                    intentY: intentY,
                                  );
                                }
                              : null,
                          child: Text(AppLocalizations.of(ctx).quoteBoost),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: FilledButton(
                          onPressed: intentTouched
                              ? () {
                                  Navigator.pop(ctx);
                                  final text = commentary.trim();
                                  if (inheritedTags.isEmpty &&
                                      quoteTags.isEmpty) {
                                    ScaffoldMessenger.of(ctx).showSnackBar(
                                      SnackBar(
                                        content: Text(
                                          AppLocalizations.of(
                                            ctx,
                                          ).quoteTagMissing,
                                        ),
                                      ),
                                    );
                                    return;
                                  }
                                  submitRepost(
                                    text.isEmpty ? null : text,
                                    intentX: intentX,
                                    intentY: intentY,
                                    tags: quoteTags.isNotEmpty
                                        ? quoteTags
                                        : null,
                                  );
                                }
                              : null,
                          child: Text(AppLocalizations.of(ctx).quoteSubmit),
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
