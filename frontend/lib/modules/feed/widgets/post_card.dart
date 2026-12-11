import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/l10n/locale_provider.dart';
import '../../../shared/l10n/relative_time.dart';
import '../../../shared/models/post.dart';
import '../../../shared/models/profile.dart';
import '../../../shared/providers/author_profiles_provider.dart';
import '../../../src/core/modules/active_modules_provider.dart';
import '../../../shared/providers/post_editions_provider.dart';
import '../../../shared/providers/saved_posts_provider.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/providers/media_labels_provider.dart';
import '../../../shared/providers/media_provider.dart';
import '../../../src/core/ffi/media_bytes_seam.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/action_button.dart';
import '../../../shared/widgets/relative_timestamp.dart';
import '../../settings/flagger_detail_screen.dart';
import 'moderation_sheet.dart';
import 'quoted_post_block.dart';
import 'moderation_vote_sheet.dart';
import 'community_tag_dialog.dart';
import 'tag_repair_sheet.dart';
import '../../trust/trust_breakdown_sheet.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/compass_education.dart';
import '../../../shared/widgets/compass_grid.dart';
import '../../../shared/widgets/content_rating_mixin.dart';
import '../../../shared/widgets/context_list_widget.dart';
import '../../../shared/widgets/feed_video_player.dart';
import '../../../shared/widgets/tag_chip.dart';
import '../../../shared/widgets/object_chip.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../trending_objects_provider.dart';
import '../../profile/profile_screen.dart';
import '../../../src/core/identity/identity_provider.dart';
import '../../../shared/utils/npub.dart';
import '../../../shared/context_blocks/wiki_block.dart';
import '../edition_display.dart';
import 'block_mute_sheet.dart';
import '../media_viewer_screen.dart';
import '../post_debug_screen.dart';
import '../compose_screen.dart';
import '../post_mutations.dart';
import '../post_screen.dart';
import '../post_wiki_context_provider.dart';

class PostCard extends ConsumerStatefulWidget {
  const PostCard({
    super.key,
    required this.post,
    this.onOpen,
    this.onStartThread,
    this.onReplyTo,
    this.onTapAuthor,
    this.onTapTag,
    this.onTapObject,
    this.onRated,
    this.onDeleted,
    this.onVerdict,
    this.initialEdition,
    this.commenterAgreement,
    this.replyAgreementMean,
  });

  /// Explicit agreement by this comment's author with its immediate parent.
  /// Null means unknown, and is not rendered as a neutral vote.
  final double? commenterAgreement;

  /// Mean agreement of this post's direct replies with a known explicit vote.
  /// Null means no known votes contribute to the mean.
  final double? replyAgreementMean;

  final Post post;
  final VoidCallback? onOpen;

  /// Overrides where "Thread" navigates to — defaults to pushing a full-screen
  /// thread view (see [ContentRatingMixin.navigateToThread]). Used when this card
  /// renders as a reply inside an already-open thread, so tapping "Thread" retargets
  /// the existing compose bar instead of pushing another screen. The argument is
  /// the edition being displayed when the tap landed (i18n ticket 06): a reply is
  /// addressed to the edition being read, not the group root.
  final void Function(Post displayed)? onStartThread;

  /// The reply-target callback for hosts that retarget an existing
  /// compose bar in place (the thread screen's reply bar). Receives
  /// the displayed edition for the same reason as [onStartThread];
  /// when both are set, [onStartThread] wins (it owns navigation).
  final void Function(Post displayed)? onReplyTo;

  /// An edition to display from the first build (i18n ticket 06):
  /// when a feed card that navigated here was displaying a non-default
  /// language edition, this seeds the card's initial display so the
  /// reading continues. The switcher still works normally on top.
  final Post? initialEdition;
  final void Function(Profile author)? onTapAuthor;
  final void Function(String tag)? onTapTag;

  /// The objects feature's doorway (grilling Q13): fired when the
  /// reader taps a "More in network" chip on a card carrying a link or
  /// media object. Null where no object slice can open.
  final void Function(ObjectRef target)? onTapObject;

  /// Fired after the compass's own rating on this card succeeded (the
  /// card's copy of the post is final — the host owns refreshing whatever
  /// feed/provider the card came from, so the badge re-renders from the
  /// post's new aggregate instead of the stale one; lvp-finishing
  /// ticket 03's symptom A).
  final VoidCallback? onRated;

  /// Fired when a block/mute verdict from the options sheet stuck
  /// (block-and-report ticket 03): the host swaps this card for its
  /// placeholder — "Post blocked"/"Post muted" with Undo and Report —
  /// instead of letting the row vanish on the next refresh. Null on
  /// hosts with no placeholder contract.
  final void Function(PostVerdictAction action)? onVerdict;

  /// Fired after the options sheet's Delete confirmed and the engine
  /// applied it (post-lifecycle ticket 02). The host owns the removal
  /// UX — the feed screens refresh their provider (the post, its
  /// comments, and any engagement ripple vanish with one re-fetch),
  /// the thread screen pops itself (the post it was showing is gone).
  /// Nullable: cards hosted without one (the profile shelf) simply
  /// leave the delete's effect to the next natural re-fetch.
  final VoidCallback? onDeleted;

  @override
  ConsumerState<PostCard> createState() => _PostCardState();
}

class _PostCardState extends ConsumerState<PostCard>
    with ContentRatingMixin<PostCard> {
  /// Set once the viewer tapped through a hide (spam) or blur (nsfw)
  /// effect (wayfinder ticket 02) — the reveal. The label still shows
  /// as a badge; only the acting effect is lifted.
  bool _revealed = false;

  /// Per-attachment reveal is independent: a warning on one image never
  /// reveals or blurs its siblings, and cannot be conflated with prose reveal.
  final Set<String> _revealedMedia = <String>{};

  /// Set when the viewer answers or dismisses the middle tier's
  /// agree/disagree prompt: answering casts the vote (the provider
  /// invalidation refreshes the tiers), and the row goes away either
  /// way — the question was asked and answered.
  bool _dismissedPrompt = false;

  /// Long posts start clamped to a text window with a "show more"
  /// affordance (the user's report: wall-of-text posts in the feed).
  /// False until the prose actually overflows the window — a post
  /// that fits renders with no affordance at all.
  bool _expanded = false;
  bool _proseOverflows = false;

  /// The clamp window: lines of prose shown before the fold. Chosen
  /// so a typical two-screen mobile card stays roughly card-sized
  /// rather than scrolling the feed past the fold.
  static const int _proseClampLines = 8;

  /// The applied label carrying the hide effect, from the labels read.
  /// Null when no applied spam label exists or the kill-switch is off.
  AppliedLabelView? _hideLabel(AsyncValue<PostLabelsView> labels) {
    return labels.maybeWhen(
      data: (view) => view.effectsEnabled
          ? view.firstAppliedWithEffect(ModerationEffect.hide)
          : null,
      orElse: () => null,
    );
  }

  /// Whether an applied blur-effect label blurs this post's prose,
  /// from the labels read: effects enabled, an applied blur-effect
  /// label the viewer's own CW settings did not demote to blur, and
  /// the viewer has not revealed it. The blur set rides the labels
  /// read (the engine's verdict), so the card and the feed's
  /// FeedEffects cannot disagree about which warnings act.
  bool _nsfwBlurred(AsyncValue<PostLabelsView> labels) {
    return labels.maybeWhen(
      data: (view) =>
          view.effectsEnabled &&
          view.firstAppliedWithEffectWhere(view.blursFor) != null &&
          !_revealed,
      orElse: () => false,
    );
  }

  /// The applied spam label hiding this post, when its reveal has not
  /// been tapped.
  AppliedLabelView? _spamHidden(AsyncValue<PostLabelsView> labels) =>
      _revealed ? null : _hideLabel(labels);

  /// The card's edition group (i18n ticket 06): members as they arrive
  /// from the lazy [postEditionsProvider] side-load, null while loading
  /// or for a post with no editions at all (which render unchanged —
  /// one member, the post itself, no switcher). Watching means a late
  /// fetch answer re-renders this card into its grouped shape in
  /// place; the per-card switch state is below.
  List<Post>? _editions;

  /// The edition this card currently shows: null means the precedence
  /// pick (locale hit -> earliest member), which is where every card
  /// starts and where it returns if the member list changes under it.
  /// A non-null value is the viewer's per-card switch, and deliberately
  /// not a global preference — switching one card must not re-language
  /// the whole feed.
  Post? _selectedEdition;

  @override
  Post get ratingSubject => _displayPost;

  @override
  VoidCallback? get onRatedSelf => widget.onRated;

  @override
  void initState() {
    super.initState();
    // Reading continues across navigation (scope 7): a thread pushed
    // from a card displaying a non-default edition opens displaying
    // that edition.
    _selectedEdition = widget.initialEdition;
  }

  @override
  void didUpdateWidget(covariant PostCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    // The feed's list builds without keys, so a recycled State can be
    // handed a different post — drop the per-card switch rather than
    // re-languaging the next post's card (the _PlaneResolvedMedia
    // re-resolve precedent).
    if (oldWidget.post.id != widget.post.id) {
      _selectedEdition = widget.initialEdition;
    } else if (widget.initialEdition != null &&
        oldWidget.initialEdition?.id != widget.initialEdition!.id) {
      _selectedEdition = widget.initialEdition;
    }
  }

  /// The edition actually rendered: the switched-to member when the
  /// viewer picked one, else the precedence pick over the group. The
  /// single source for content, chip, and every action below — the
  /// mismatch bug (chip says CS while English text renders) is
  /// unwritable when there is one field and everything reads it.
  Post get _displayPost => _selectedEdition ?? _autoEdition ?? widget.post;

  /// The precedence pick over the loaded group (scope 3's ladder):
  /// the edition matching the viewer's resolved locale (exact, then
  /// primary-subtag — a reader in cs-CZ reads cs), else the earliest
  /// member. There is no "author default" rung on the wire: an author's
  /// default language for a group would be a marker no note carries,
  /// so the ladder bottoms out at the original — recorded in the
  /// ticket file as a deviation from the scope's middle rung, not
  /// silently dropped.
  Post? get _autoEdition {
    final List<Post>? members = _editions;
    if (members == null || members.length < 2) return null;
    final String locale = ref.read(effectiveLocaleProvider).toLanguageTag();
    return pickDisplayEdition(members, viewerLocaleTag: locale);
  }

  /// The interaction counts shown on a grouped card, summed over the
  /// whole edition group (scope 5): ratings, replies and reposts
  /// belong to the thought, not the translation — a reader must not see
  /// "3 likes" on the English card and "1 like" on the Czech card of
  /// one post. This is also why editions being ordinary kind:1 notes
  /// (spec decision 1) is compatible with the existing rating and
  /// comment machinery: each edition carries its own counters, and the
  /// sum is what a group is worth. Each member's own counters come
  /// from the post.editions side-load (its EditionSummary rows carry
  /// repost count and rating summary); the card's own member still
  /// reads the feed row's live counters — fresher than the
  /// side-load's copy — so the merged count never falls below what
  /// the feed row itself showed.
  int get _groupReplyCount => _countOverGroup((Post m) => m.replyCount);

  int get _groupRepostCount => _countOverGroup((Post m) => m.repostCount);

  /// How many rater rows this node has seen on the post (the wire's
  /// numRaters, parsed into Post.likeCount) — the popularity deck other
  /// networks keep next to the action. Like the other counters it sums
  /// over the edition group: ratings belong to the thought, not the
  /// translation.
  int get _groupRaterCount => _countOverGroup((Post m) => m.likeCount);

  /// The trust badge a grouped card renders: the rater-weighted mean
  /// of the members' quality means (the same 0-5 scale the feed row's
  /// wotScore uses), null when NO member has any rating — unrated is
  /// the honest absence, not a lying zero-star badge.
  double? get _groupWotScore {
    final List<Post>? members = _editions;
    if (members == null || members.length < 2) return widget.post.wotScore;
    double weighted = 0;
    int raters = 0;
    for (final Post m in members) {
      final double? score = m.id == widget.post.id
          ? widget.post.wotScore
          : m.wotScore;
      final int count = m.id == widget.post.id
          ? widget.post.likeCount
          : m.likeCount;
      if (score == null || count <= 0) continue;
      weighted += score * count;
      raters += count;
    }
    return raters == 0 ? null : weighted / raters;
  }

  /// Sums a counter over the held group: the card's own post
  /// substitutes for its member row (the feed row's counters are
  /// fresher than the side-load's copy). Ungrouped cards read their
  /// own post's count.
  int _countOverGroup(int Function(Post member) read) {
    final List<Post>? members = _editions;
    if (members == null || members.length < 2) return read(widget.post);
    return members.fold<int>(
      0,
      (int sum, Post m) =>
          sum + (m.id == widget.post.id ? read(widget.post) : read(m)),
    );
  }

  /// The prose, clamped to [_proseClampLines] when it overflows, with a
  /// "show more"/"show less" affordance. Overflow is measured, not
  /// guessed from character count: a TextPainter pass at the card's
  /// real width says whether the fold exists, so a post that fits the
  /// window renders with no affordance at all and a long one folds.
  String _commenterAgreementLabel() {
    final double agreement = widget.commenterAgreement!;
    final l10n = AppLocalizations.of(context);
    if (agreement > 0) return l10n.commentAgreementPositive;
    if (agreement < 0) return l10n.commentAgreementNegative;
    return l10n.commentAgreementNeutral;
  }

  Widget _buildProse() {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final Text prose = Text(
      _displayPost.content,
      style: HyfaeText.body,
      maxLines: _expanded ? null : _proseClampLines,
      overflow: _expanded ? TextOverflow.visible : TextOverflow.clip,
    );
    if (!_proseOverflows && !_expanded) {
      // Measure once on first build whether the fold exists; the
      // result is a layout constant for this post's width, so the
      // post-build callback only ever fires for a state change.
      return LayoutBuilder(
        builder: (BuildContext context, BoxConstraints constraints) {
          final TextPainter painter = TextPainter(
            text: TextSpan(text: _displayPost.content, style: HyfaeText.body),
            textDirection: TextDirection.ltr,
            maxLines: _proseClampLines,
          )..layout(maxWidth: constraints.maxWidth);
          final bool overflows = painter.didExceedMaxLines;
          if (overflows) {
            WidgetsBinding.instance.addPostFrameCallback((_) {
              if (mounted) setState(() => _proseOverflows = true);
            });
          }
          return prose;
        },
      );
    }
    if (!_proseOverflows) return prose;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        prose,
        GestureDetector(
          // Tapping the affordance must not fall through to the
          // card's own open gesture.
          behavior: HitTestBehavior.opaque,
          onTap: () => setState(() => _expanded = !_expanded),
          child: Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text(
              _expanded ? l10n.postShowLess : l10n.postShowMore,
              style: const TextStyle(color: HyfaeColors.accent, fontSize: 12),
            ),
          ),
        ),
      ],
    );
  }

  @override
  void navigateToThread() {
    if (widget.onStartThread != null) {
      // The host owns the retarget (thread screens keep one compose
      // bar); hand it the edition being read so the reply threads
      // under that edition (scope 7).
      widget.onStartThread!(_displayPost);
      return;
    }
    if (widget.onReplyTo != null) {
      widget.onReplyTo!(_displayPost);
      return;
    }
    // The default push opens the thread displaying the same edition
    // the card was showing — reading continues, it does not restart in
    // another language.
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        settings: const RouteSettings(name: 'post'),
        builder: (_) => PostScreen(
          postId: _displayPost.id,
          autoFocusReply: true,
          initialEdition: _displayPost,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The edition group side-load (scope 4's lazy ask), asked ONLY
    // when the feed row itself says the post is multilingual
    // (editionRoot): a monolingual card never issues the op — the
    // feed's own payload is the whole group it has, and one op per
    // card in every feed is a network cost the ticket never asked
    // for (ticket 04 added editionRoot to feed rows precisely so
    // grouping needs no per-card ask). A grouped card asks once,
    // family-cached, so a re-render does not re-ask and two cards
    // for the same root share one fetch. While loading or absent the
    // card stands exactly as it did before this ticket — the honest
    // "show only what is held" rule.
    List<Post>? editions = hasEditionRoot(widget.post)
        ? ref.watch(postEditionsProvider(widget.post.id)).value
        : null;
    // Membership clamp: the group answer is only THIS card's group when
    // it contains the card's own post (post.editions of a monolingual
    // post answers just that post, so a real backend always includes
    // it — the clamp guards against a foreign or drifted payload
    // re-languaging a card it does not describe).
    if (editions != null && !editions.any((Post m) => m.id == widget.post.id)) {
      editions = null;
    }
    _editions = editions;
    // A switch can outlive its member (a re-fetch answered a smaller
    // group): fall back to the precedence pick rather than rendering a
    // post the group no longer holds.
    if (_selectedEdition != null &&
        (_editions == null ||
            !_editions!.any((Post m) => m.id == _selectedEdition!.id))) {
      _selectedEdition = null;
    }
    final Post display = _displayPost;

    // The media-hash objects (the objects feature): the attachment
    // hashes this card renders chips for, deduplicated and capped by
    // the chip row. The display edition's attachments, never the
    // original's — an edition can carry different media.
    final List<String> displayHashes = <String>{
      for (final MediaAttachment m in display.media)
        if (m.sha256 != null && m.sha256!.isNotEmpty) m.sha256!,
    }.toList(growable: false);

    // The labels read (wayfinder ticket 02): one watch for every
    // acting effect — the spam hide over the prose, the nsfw blur, the
    // prompt row, the badge row. Watching (not reading) so the async
    // data arriving re-renders the card into its acted-upon shape.
    final AsyncValue<PostLabelsView> labels = ref.watch(
      postLabelsCardProvider(widget.post.id),
    );
    final AppliedLabelView? spamHidden = _spamHidden(labels);
    final bool nsfwBlurred = _nsfwBlurred(labels);

    return InkWell(
      onTap: () {
        if (showCompass) {
          setState(() => showCompass = false);
        } else {
          widget.onOpen?.call();
        }
      },
      child: Container(
        margin: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space2,
          vertical: HyfaeTokens.space1,
        ),
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surfaceHigh,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(
            color: showCompass ? HyfaeTokens.accent : HyfaeTokens.outline,
            width: showCompass ? 1.0 : 0.5,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            // Header
            Row(
              children: <Widget>[
                InkWell(
                  onTap: () {
                    if (widget.onTapAuthor != null) {
                      widget.onTapAuthor!(widget.post.author);
                    }
                  },
                  child: _LiveAuthorAvatar(
                    post: widget.post,
                    onTapAuthor: widget.onTapAuthor,
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: InkWell(
                    onTap: () {
                      if (widget.onTapAuthor != null) {
                        widget.onTapAuthor!(widget.post.author);
                      } else {
                        _showAuthorTrustSheet();
                      }
                    },
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        _LiveAuthorName(post: widget.post),
                        // The shared, localized timestamp seam - not
                        // `DateTimeUtils.timeAgo`, which hardcoded
                        // `290d ago` in English whatever the UI language
                        // was (the Czech build's cards said so, and the
                        // card timestamp is the most-seen string in the
                        // app). Compact because this row is dense; the
                        // short tables carry the locale's own plurals.
                        RelativeTimestamp(
                          when: display.timestamp,
                          style: HyfaeText.caption,
                          compact: true,
                        ),
                        // language chip (i18n ticket 03 + automatic recognition):
                        // the author's declared NIP-32 label when one exists; else the
                        // on-device detection. Uppercase two-letter form. Absent stays
                        // absent — no silent default, because no label and no confident
                        // detection means "unknown", not English.
                        if (effectivePostLanguage(display)
                            case final String language) ...<Widget>[
                          const SizedBox(width: 6),
                          Tooltip(
                            message: isLangUnspecified(display)
                                ? l10n.postLanguageDetectedSemantics(language)
                                : l10n.postLanguageSemantics(language),
                            child: Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 4,
                                vertical: 1,
                              ),
                              decoration: BoxDecoration(
                                color: HyfaeColors.spore,
                                borderRadius: BorderRadius.circular(3),
                                border: Border.all(
                                  color: HyfaeColors.border,
                                  width: 0.5,
                                ),
                              ),
                              child: Text(
                                language.toUpperCase(),
                                // Three defects stacked in one style, and
                                // the artifact showed all three: `fontSize:
                                // 8` (under the app's own 11px floor, the
                                // compass legend's mistake again), the
                                // decoration tier on the chip's spore fill
                                // (theme_contrast_test.dart prints the pair),
                                // and both on the one mark whose entire job
                                // is to be noticed by a reader who does not
                                // read this language. A "EN"/"cs" flag is
                                // information, not ornament, so it wears the
                                // tier that holds AA on the fill it sits on.
                                style: HyfaeText.caption.copyWith(
                                  color: HyfaeTokens.textPrimary,
                                  letterSpacing: 0.5,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
                // The badge is group-merged (scope 5): ratings belong
                // to the thought, not the translation.
                if (_groupWotScore != null && !showCompass)
                  WotScoreBadge(score: _groupWotScore!),
                IconButton(
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(),
                  iconSize: 16,
                  color: HyfaeColors.textMuted,
                  icon: const Icon(Icons.more_vert),
                  onPressed: _showPostOptionsSheet,
                ),
              ],
            ),
            const SizedBox(height: 7),

            // The edition switcher (scope 4): a compact row of language
            // chips, one per held member, rendered ONLY on a card whose
            // group holds more than one edition — a single-language post
            // shows no switcher at all (absent, not disabled and grey;
            // that distinction is "this post is monolingual" vs "this
            // app is broken"). The affordance never promises more than
            // the node holds: ticket 05's bounded fetch may still be
            // widening the group, and what is not held is not listed.
            // Selecting switches THIS card in place (per-card state),
            // never a global language preference.
            if (_editions != null && _editions!.length > 1) ...<Widget>[
              Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: Semantics(
                  label: l10n.postSwitchLanguage,
                  child: Wrap(
                    spacing: 4,
                    runSpacing: 2,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: <Widget>[
                      for (final Post member in _editions!)
                        _EditionChip(
                          label: (member.lang ?? '?').toUpperCase(),
                          active: member.id == display.id,
                          semanticsLabel: l10n.postLanguageSemantics(
                            member.lang ?? '',
                          ),
                          onTap: () =>
                              setState(() => _selectedEdition = member),
                        ),
                      // The group's size in the viewer's language
                      // (scope 8): one muted count after the chips,
                      // the plural the ARB shapes per locale (cs
                      // =1/few/other). The chips already show WHICH
                      // languages; this says how many exist without
                      // counting chips by eye.
                      Padding(
                        padding: const EdgeInsets.only(left: 2),
                        child: Text(
                          l10n.postEditionsCount(_editions!.length),
                          // The comment above argues for this line existing
                          // ("says how many exist without counting chips by
                          // eye") and the style contradicted it: a raw 10px
                          // under the 11px floor, in the decoration tier, on
                          // the card's surfaceHigh. A number the design
                          // asks the reader to use is content, so it gets
                          // the token style and a tier that survives the
                          // card fill.
                          style: HyfaeText.caption.copyWith(
                            color: HyfaeTokens.textPrimary,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],

            if (widget.commenterAgreement != null ||
                widget.replyAgreementMean != null)
              Padding(
                padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    if (widget.commenterAgreement != null)
                      Text(
                        _commenterAgreementLabel(),
                        style: HyfaeText.caption,
                      ),
                    if (widget.replyAgreementMean != null)
                      Text(
                        l10n.commentReplyAgreementMean(
                          widget.replyAgreementMean!.toStringAsFixed(2),
                        ),
                        style: HyfaeText.caption,
                      ),
                  ],
                ),
              ),

            // Post text — selectable for copy. Hidden behind a
            // reveal when an applied spam label carries the hide effect
            // (wayfinder ticket 02), never removed — the reveal is one
            // tap away. Blurred for nsfw until tapped.
            //
            // But the SelectionArea claims single taps that land ON the
            // glyphs, so a reader tapping the post body got nothing —
            // the card's InkWell never saw it (probed in both bindings:
            // prose tap opened=0, margin tap opened=1). The open gesture
            // therefore wraps the prose explicitly, innermost in the
            // arena; long-press and drag selection stay with the
            // SelectableRegion, which a bare onTap detector never
            // contests.
            if (spamHidden != null)
              _HiddenPostReveal(
                flagCount: spamHidden.flagCount,
                onReveal: () => setState(() => _revealed = true),
              )
            else
              SelectionArea(
                child: nsfwBlurred
                    ? GestureDetector(
                        onTap: () => setState(() => _revealed = true),
                        child: ImageFiltered(
                          imageFilter: ui.ImageFilter.blur(
                            sigmaX: 12,
                            sigmaY: 12,
                          ),
                          child: Text(display.content, style: HyfaeText.body),
                        ),
                      )
                    : GestureDetector(
                        // Explicit, innermost-in-arena open tap — see the
                        // comment above. Null onOpen leaves no recognizer,
                        // so embedded quote cards keep their old tap life.
                        behavior: HitTestBehavior.opaque,
                        onTap: widget.onOpen,
                        child: _buildProse(),
                      ),
              ),

            if (spamHidden == null && (widget.post.quoteId ?? '').isNotEmpty)
              QuotedPostBlock(quoteId: widget.post.quoteId!),
            // Applied and prompted labels on this post (moderation,
            // wayfinder ticket 02): the value-based effects — the
            // agree/disagree prompt row for the middle tier, then a
            // compact badge row for applied labels (warnings amber,
            // positives green). Blur and hide act above, in the prose
            // and media rendering; off-topic detaches backend-side in
            // feed assembly. All effects respect the kill-switch the
            // backend applies at read time.
            if (!showCompass)
              Consumer(
                builder: (context, ref, _) {
                  final AsyncValue<PostLabelsView> labels = ref.watch(
                    postLabelsCardProvider(widget.post.id),
                  );
                  return labels.maybeWhen(
                    data: (view) => Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        if (view.prompt.isNotEmpty && !_dismissedPrompt)
                          for (final AppliedLabelView label in view.prompt)
                            _FlagPromptRow(
                              label: label,
                              postId: widget.post.id,
                              onDismiss: () =>
                                  setState(() => _dismissedPrompt = true),
                            ),
                        if (view.applied.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(
                              top: HyfaeTokens.space2,
                            ),
                            child: Wrap(
                              spacing: HyfaeTokens.space1,
                              runSpacing: HyfaeTokens.space1,
                              children: <Widget>[
                                for (final AppliedLabelView label
                                    in view.applied)
                                  _TrustedLabelBadge(
                                    label: label,
                                    postId: widget.post.id,
                                  ),
                              ],
                            ),
                          ),
                        // The show-anyaway flow (ticket 12): once the
                        // viewer revealed a hidden or blurred post, its
                        // acting verdicts ask the agree/disagree question
                        // right here — disagree records the suppression.
                        if (_revealed)
                          for (final AppliedLabelView label in view.applied)
                            if (!label.suppressed &&
                                label.effect != ModerationEffect.badge)
                              _FlagPromptRow(
                                label: label,
                                postId: widget.post.id,
                                acting: true,
                                onDismiss: () =>
                                    setState(() => _revealed = false),
                              ),
                      ],
                    ),
                    orElse: () => const SizedBox.shrink(),
                  );
                },
              ),

            if (display.media.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              if (display.media.length == 1)
                ClipRRect(
                  borderRadius: BorderRadius.circular(8),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxHeight: 300),
                    child: _buildMediaTile(display.media.first, 0),
                  ),
                )
              else
                SizedBox(
                  height: 160,
                  child: ListView.separated(
                    scrollDirection: Axis.horizontal,
                    itemCount: display.media.length,
                    separatorBuilder: (_, __) =>
                        const SizedBox(width: HyfaeTokens.space2),
                    itemBuilder: (_, i) => ClipRRect(
                      borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                      child: _buildMediaTile(
                        display.media[i],
                        i,
                        width: 160,
                        height: 160,
                      ),
                    ),
                  ),
                ),
              if (display.media.any(
                (m) => m.sha256 != null && m.sha256!.isNotEmpty,
              ))
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      const Icon(
                        Icons.hub,
                        size: 10,
                        color: HyfaeColors.textMuted,
                      ),
                      const SizedBox(width: 3),
                      Text(
                        l10n.postMediaP2pAddressable,
                        style: const TextStyle(
                          color: HyfaeColors.textMuted,
                          fontSize: 9,
                        ),
                      ),
                    ],
                  ),
                ),
            ],

            if (display.isBoostedByNetwork) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                l10n.postRankedByNetwork,
                style: const TextStyle(color: HyfaeColors.accent, fontSize: 10),
              ),
            ],

            if (display.tags.isNotEmpty) ...<Widget>[
              const SizedBox(height: 6),
              Wrap(
                spacing: 4,
                runSpacing: 4,
                children: display.tags
                    .map(
                      (tag) => TagChip(
                        tag: tag,
                        // Author expertise next to the tag
                        // (trust-surfacing ticket 01): the viewer's
                        // trust in this post's author under this tag.
                        // Absent when unrated — never zero.
                        trust: display.authorTrustPerTag[tag],
                        onTap: widget.onTapTag != null
                            ? () => widget.onTapTag!(tag)
                            : null,
                        // The block fast path (wayfinder ticket 03):
                        // confirm dialog, then the backend purges and
                        // gates. The card's host screen invalidates
                        // its feeds; the sheet-shaped confirm keeps
                        // the destructive action off a single slip of
                        // the thumb.
                        onLongPress: () => _confirmBlockTag(tag),
                      ),
                    )
                    .toList(),
              ),
            ],

            // The objects feature's doorway (grilling Q13): one "More
            // in network" chip per link object the post carries, then
            // one per distinct media hash — the tap pushes that
            // object's feed slice, the same funnel a tag chip's tap
            // runs. Capped at three: a post past three objects is
            // spam-shaped, and the slice itself is the complete view.
            // The chips render wherever the post renders (the tags'
            // own rule); the tap is wired only where a host can open
            // the slice.
            if (display.urls.isNotEmpty || displayHashes.isNotEmpty)
              ...<Widget>[
                const SizedBox(height: 6),
                Wrap(
                  spacing: 4,
                  runSpacing: 4,
                  children: <Widget>[
                    for (final String link in display.urls.take(3))
                      ObjectChip(
                        isLink: true,
                        label: Uri.tryParse(link)?.host ?? link,
                        tooltip: l10n.moreInNetwork,
                        onTap: widget.onTapObject == null
                            ? null
                            : () => widget.onTapObject!(
                                ObjectRef(kind: 'url', value: link),
                              ),
                      ),
                    for (final String hash in displayHashes.take(3))
                      ObjectChip(
                        isLink: false,
                        // A short fixture hash is not a truncation
                        // crime; the head is all there is.
                        label: hash.length <= 8
                            ? hash
                            : '${hash.substring(0, 8)}…',
                        tooltip: l10n.moreInNetwork,
                        onTap: widget.onTapObject == null
                            ? null
                            : () => widget.onTapObject!(
                                ObjectRef(kind: 'sha256', value: hash),
                              ),
                      ),
                  ],
                ),
              ],

            if (display.communityTags.isNotEmpty) ...<Widget>[
              const SizedBox(height: 6),
              Wrap(
                spacing: 4,
                runSpacing: 4,
                children: display.communityTags
                    .map(
                      (tag) => TagChip(
                        tag: tag.tag,
                        community: true,
                        // An applied tag acts as any other tag: the tap
                        // opens the tag slice exactly like a plain tag
                        // chip, and the long-press keeps the same block
                        // fast path - same visual class, same gestures.
                        // The provenance (who applied it) belongs on the
                        // tag slice's own surface, which is where the
                        // vote belongs too; until the engine's tag reads
                        // include label-applied tags, that slice
                        // assembles from the literal tag rows it holds.
                        onTap: widget.onTapTag != null
                            ? () => widget.onTapTag!(tag.tag)
                            : null,
                        onLongPress: () => _confirmBlockTag(tag.tag),
                      ),
                    )
                    .toList(),
              ),
            ],

            // The attached-check marker (fact-checks tickets 07/09):
            // the strongest-supported wiki article attached to this
            // post on this node, with this viewer's own verdict. A
            // hidden-tier check renders nothing — hiding the check
            // from this viewer is exactly what that tier means; the
            // article is still reachable through the context list.
            if (!showCompass &&
                widget.post.attachedCheck != null &&
                widget.post.attachedCheck!.tier != 'hidden')
              _AttachedCheckMarker(check: widget.post.attachedCheck!),

            // Inline rating compass
            if (showCompass) ...<Widget>[
              const SizedBox(height: 12),
              const CompassEducation(),
              const SizedBox(height: HyfaeTokens.space2),
              Center(
                child: CompassGrid(
                  x: compassX,
                  y: compassY,
                  size: 180,
                  axisLabels: CompassAxisLabels(
                    highQuality: l10n.compassAxisHighQuality,
                    lowQuality: l10n.compassAxisLowQuality,
                    disagree: l10n.compassAxisDisagree,
                    agree: l10n.compassAxisAgree,
                  ),
                  onPositionChanged: updateCompassPosition,
                  onDragEnd: () {
                    final double x = compassX;
                    final double y = compassY;
                    setState(() => showCompass = false);
                    submitCompassRating(x, y);
                  },
                ),
              ),
              // Releasing the drag IS the submission - there is no
              // button - so the panel says so. A grid with a dot on it
              // and no instruction reads as decoration, and the
              // screenshot pass saw exactly that.
              const SizedBox(height: HyfaeTokens.space2),
              Text(
                l10n.compassDragHint,
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
                textAlign: TextAlign.center,
              ),
            ],

            // Attached wiki article(s), if this post has been escalated to wiki
            if (!showCompass)
              Consumer(
                builder: (context, ref, _) {
                  final AsyncValue<List<WikiBlock>> ctx = ref.watch(
                    postWikiContextProvider(widget.post.id),
                  );
                  return ctx.maybeWhen(
                    data: (blocks) => ContextListWidget(
                      blocks: blocks,
                      postId: widget.post.id,
                    ),
                    orElse: () => const SizedBox.shrink(),
                  );
                },
              ),

            // Actions row
            const SizedBox(height: 4),
            Container(
              padding: const EdgeInsets.only(top: 4),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeTokens.outline, width: 0.5),
                ),
              ),
              // A Wrap, not a horizontally scrolling Row. A strip of
              // labeled actions never fits a phone, and a scroll viewport of
              // fixed-width children cuts WHICHEVER button straddles the
              // card edge - at rest, at every width, with no fade to
              // explain it. At 280 the screenshot showed "Imp" for
              // Improve with the three entries behind it (wiki escalation
              // and tag repair, i.e. the idea-space doors) reachable
              // only by guessing that the row scrolls. Wrapping costs a
              // line or two of height on narrow screens and makes every
              // entry visible on all of them.
              child: Wrap(
                spacing: 12,
                runSpacing: 2,
                children: <Widget>[
                  // Rate button (opens the compass); the count is how
                  // many rater rows this node has seen — recreated bare
                  // when unrated, like the repost count's zero absence.
                  ActionButton(
                    icon: Icons.tune,
                    label: _groupRaterCount > 0
                        ? l10n.postActionRateCount(_groupRaterCount)
                        : l10n.postActionRate,
                    onPressed: toggleRatingPanel,
                  ),
                  // Thread (was "Reply") — always visible, opens/retargets the thread
                  ActionButton(
                    icon: Icons.chat_bubble_outline,
                    label: l10n.postActionThread(_groupReplyCount),
                    onPressed: navigateToThread,
                  ),
                  // Quote/Repost
                  ActionButton(
                    icon: Icons.repeat,
                    label: '$_groupRepostCount',
                    onPressed: showQuoteDialog,
                  ),
                  // Tag Repair
                  ActionButton(
                    icon: Icons.label_outline,
                    label: l10n.postActionTags,
                    onPressed: () => TagRepairSheet.show(
                      context,
                      postId: widget.post.id,
                      currentTags: widget.post.tags,
                      postContent: _displayPost.content,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  void _openMediaViewer(int index) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => MediaViewerScreen(
          media: widget.post.media,
          initialIndex: index,
          authorPubkey: widget.post.author.pubkey,
          // The objects feature's doorway (grilling Q13): the viewer's
          // toolbar action lands in the host — the card knows which
          // screen can host an object slice, the viewer does not.
          onOpenObject: widget.onTapObject,
        ),
      ),
    );
  }

  // Wraps the raw media widget with the "make it bigger" affordance.
  // Images: tapping anywhere opens the fullscreen viewer, since they have no
  // other interaction. Videos: the tile's own tap already means play/pause,
  // so an explicit corner icon opens the viewer instead of overloading that
  // gesture. Applies equally to url-served and plane-resolved (cid-only)
  // attachments — the viewer resolves those itself.
  Widget _buildMediaTile(
    MediaAttachment media,
    int index, {
    double? width,
    double? height,
  }) {
    return Consumer(
      builder: (context, ref, _) {
        final hash = media.sha256;
        final flags = hash == null || hash.isEmpty
            ? null
            : ref.watch(mediaFlagsProvider(hash)).value;
        // The warning the viewer's own settings still hold blurred: a
        // cw-* label blurs only when its category is in the blur set
        // (the flipped default — an unlisted category shows).
        MediaLabelView? warning;
        if (flags != null) {
          for (final label in flags.trusted) {
            if (flags.blurs(label)) {
              warning = label;
              break;
            }
          }
        }
        // The card tier's batched view carries effectsEnabled (the
        // batch read stamps it on every cached entry); reading the
        // per-post provider here fired a FULL postLabels read per
        // media card per build — the idle retry storm's biggest
        // contributor (30 timeouts/30s in the 17:0x live run).
        final effectsEnabled =
            ref
                .read(postLabelsCardProvider(widget.post.id))
                .value
                ?.effectsEnabled ??
            true;
        var content = _buildMediaImage(
          media,
          width: width,
          height: height,
          authorPubkey: widget.post.author.pubkey,
        );
        if (warning != null &&
            effectsEnabled &&
            hash != null &&
            !_revealedMedia.contains(hash)) {
          content = Stack(
            fit: StackFit.passthrough,
            children: <Widget>[
              ImageFiltered(
                imageFilter: ui.ImageFilter.blur(sigmaX: 12, sigmaY: 12),
                child: content,
              ),
              Positioned.fill(
                child: Center(
                  child: Padding(
                    padding: const EdgeInsets.all(HyfaeTokens.space2),
                    child: FilledButton.icon(
                      onPressed: () => setState(() => _revealedMedia.add(hash)),
                      icon: const Icon(Icons.visibility_outlined, size: 16),
                      label: Text(
                        AppLocalizations.of(
                          context,
                        ).mediaContentWarning(warning.value),
                        textAlign: TextAlign.center,
                      ),
                    ),
                  ),
                ),
              ),
            ],
          );
        }

        if (media.isVideo) {
          return Stack(
            children: [
              content,
              Positioned(
                top: 4,
                right: 4,
                child: GestureDetector(
                  onTap: () => _openMediaViewer(index),
                  child: Container(
                    padding: const EdgeInsets.all(4),
                    decoration: BoxDecoration(
                      color: Colors.black.withValues(alpha: 0.45),
                      shape: BoxShape.circle,
                    ),
                    child: const Icon(
                      Icons.fullscreen,
                      color: Colors.white,
                      size: 16,
                    ),
                  ),
                ),
              ),
            ],
          );
        }

        return GestureDetector(
          onTap: () => _openMediaViewer(index),
          child: content,
        );
      },
    );
  }

  Widget _buildMediaImage(
    MediaAttachment media, {
    double? width,
    double? height,
    String? authorPubkey,
  }) {
    // An attachment can have neither a usable url nor a fallbackUrl —
    // still valid (see MediaAttachment.cid), and the media plane may be
    // able to resolve it (local store, P2P, then HTTP, all
    // sha256-verified). Fall back to a placeholder only when the plane
    // can't supply it either.
    final primaryUrl = media.url ?? media.fallbackUrl;
    if (primaryUrl == null) {
      return _PlaneResolvedMedia(
        media: media,
        width: width,
        height: height,
        authorPubkey: authorPubkey,
      );
    }
    if (media.isVideo) {
      return FeedVideoPlayer(
        url: primaryUrl,
        width: width,
        height: height ?? 300,
      );
    }
    // webHtmlElementStrategy.fallback: imeta urls are arbitrary hosts that
    // mostly send no Access-Control-Allow-Origin — the byte fetch's XHR
    // then dies in preflight even where the URL serves fine (an <img>
    // tag needs no such header). Bytes-first keeps decode+cacheWidth for
    // CORS-friendly hosts; a fetch failure re-resolves through an <img>
    // element (a platform view under the wasm renderer).
    return Image.network(
      primaryUrl,
      fit: BoxFit.cover,
      width: width ?? double.infinity,
      height: height,
      webHtmlElementStrategy: WebHtmlElementStrategy.fallback,
      errorBuilder: (_, __, ___) {
        final fallback = media.fallbackUrl;
        if (fallback != null && fallback != primaryUrl) {
          return Image.network(
            fallback,
            fit: BoxFit.cover,
            width: width ?? double.infinity,
            height: height,
            webHtmlElementStrategy: WebHtmlElementStrategy.fallback,
            errorBuilder: (_, __, ___) => const SizedBox.shrink(),
          );
        }
        return const SizedBox.shrink();
      },
    );
  }

  Future<void> _suggestCommunityTag() async {
    final suggested = await CommunityTagDialog.show(
      context,
      postId: _displayPost.id,
    );
    if (!mounted || !suggested) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(AppLocalizations.of(context).communityTagSubmitted),
      ),
    );
    // The host owns the feed/post refresh; the newly written own label then
    // arrives through the ordinary batched engagement read.
    widget.onRated?.call();
  }

  void _showPostOptionsSheet() {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // "Translate this" is offered on own posts only (scope 6): the
    // author is translating their own words. On a stranger's post the
    // affordance would invite a machine-translation flow this spec
    // explicitly excludes, so the row is absent, not disabled.
    final String? selfPubkey =
        (ref.read(identityProvider).value?['pubkey']) as String?;
    final bool isOwn =
        selfPubkey != null && selfPubkey == _displayPost.author.pubkey;
    showModalBottomSheet<void>(
      context: context,
      backgroundColor: HyfaeColors.card,
      // The save row joined the tiles (pins-and-saves ticket 02); the
      // sheet scrolls rather than overflowing when the tile stack
      // meets a short viewport.
      isScrollControlled: true,
      builder: (sheetContext) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.heightOf(sheetContext) * 0.8,
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                // The save tile (pins-and-saves ticket 02): every post can
                // be saved — the bookmark is the reader's custody, not the
                // author's. The label reads the pin state; saving and
                // unsaving both invalidate the Saved list and this state
                // read.
                Consumer(
                  builder: (context, sheetRef, _) {
                    final pinState = sheetRef.watch(
                      postPinStateProvider(_displayPost.id),
                    );
                    final saved = pinState.value?.saved ?? false;
                    // Captured before the await: the sheet is popped first,
                    // so the builder's context is gone by the time the
                    // command answers.
                    final messenger = ScaffoldMessenger.of(context);
                    return ListTile(
                      leading: Icon(
                        saved ? Icons.bookmark : Icons.bookmark_border,
                        color: HyfaeColors.textMuted,
                      ),
                      title: Text(
                        saved ? l10n.postOptionsUnsave : l10n.postOptionsSave,
                        style: const TextStyle(
                          color: HyfaeColors.text,
                          fontSize: 13,
                        ),
                      ),
                      onTap: () async {
                        Navigator.of(sheetContext).pop();
                        try {
                          if (saved) {
                            await unsavePost(
                              ref.read(engineProvider),
                              noteId: _displayPost.id,
                            );
                          } else {
                            await savePost(
                              ref.read(engineProvider),
                              noteId: _displayPost.id,
                            );
                          }
                          ref.invalidate(savedPostsProvider);
                          ref.invalidate(postPinStateProvider(_displayPost.id));
                        } catch (_) {
                          // A failed save leaves the post unmarked; the
                          // next sheet open re-reads the state. Named,
                          // never silent.
                          messenger.showSnackBar(
                            SnackBar(
                              content: Text(
                                saved
                                    ? l10n.postUnsaveFailed
                                    : l10n.postSaveFailed,
                              ),
                            ),
                          );
                        }
                      },
                    );
                  },
                ),
                // "Edit" is own-posts-only, like translate: the author is
                // correcting their own words. The composer opens in edit
                // mode — same prefill as translate except the language
                // chip keeps the displayed edition's language, so the
                // correction lands in the same edition group and the
                // group's newest-wins display rule surfaces it.
                if (isOwn)
                  ListTile(
                    leading: const Icon(
                      Icons.edit_outlined,
                      color: HyfaeColors.textMuted,
                    ),
                    title: Text(
                      l10n.postOptionsEdit,
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 13,
                      ),
                    ),
                    onTap: () {
                      Navigator.of(sheetContext).pop();
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) =>
                              ComposeScreen(editOf: _displayPost),
                        ),
                      );
                    },
                  ),
                if (isOwn)
                  ListTile(
                    leading: const Icon(
                      Icons.translate,
                      color: HyfaeColors.textMuted,
                    ),
                    title: Text(
                      l10n.postOptionsTranslate,
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 13,
                      ),
                    ),
                    onTap: () {
                      Navigator.of(sheetContext).pop();
                      // Prefill, not blank-on-reference: the author is
                      // translating, not starting over. The composer gets
                      // the displayed edition's text, translateOf pinned to
                      // it, and the language chip defaulted to a DIFFERENT
                      // language than the source (an edition in the same
                      // language as its original is noise on the wire).
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) =>
                              ComposeScreen(translateOf: _displayPost),
                        ),
                      );
                    },
                  ),
                // "Delete" is own-posts-only, and destructive: a confirm
                // dialog (the block-tag precedent — one tap on this row is
                // one slip of the thumb away from permanent). The backend
                // removes the post, its held comment tree, and its
                // edition edges, then publishes a NIP-09 kind:5 asking
                // relays to forget.
                if (isOwn)
                  ListTile(
                    leading: const Icon(
                      Icons.delete_outline,
                      color: HyfaeColors.red,
                    ),
                    title: Text(
                      l10n.postOptionsDelete,
                      style: const TextStyle(
                        color: HyfaeColors.red,
                        fontSize: 13,
                      ),
                    ),
                    onTap: () {
                      Navigator.of(sheetContext).pop();
                      _confirmDeletePost();
                    },
                  ),
                ListTile(
                  leading: const Icon(
                    Icons.sell_outlined,
                    color: HyfaeColors.textMuted,
                  ),
                  title: Text(
                    l10n.postOptionsSuggestCommunityTag,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                    ),
                  ),
                  onTap: () {
                    Navigator.of(sheetContext).pop();
                    _suggestCommunityTag();
                  },
                ),
                ListTile(
                  leading: const Icon(
                    Icons.flag_outlined,
                    color: HyfaeColors.textMuted,
                  ),
                  title: Text(
                    l10n.postOptionsReport,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                    ),
                  ),
                  onTap: () {
                    Navigator.of(sheetContext).pop();
                    ModerationSheet.show(
                      context,
                      postId: widget.post.id,
                      authorNickname: widget.post.author.nickname ?? 'anon',
                      postTags: widget.post.tags,
                      postAuthorPubkey: widget.post.author.pubkey,
                      media: widget.post.media,
                    );
                  },
                ),
                // The separate "add content warning" entry (the owner's
                // ask: attaching a warning is a different intent from
                // reporting — the sheet opens straight on the category
                // chooser, and a CW is annotation-namespace vocabulary
                // that never hides by tally alone).
                ListTile(
                  leading: const Icon(
                    Icons.warning_amber_outlined,
                    color: HyfaeColors.textMuted,
                  ),
                  title: Text(
                    l10n.postOptionsAddCw,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                    ),
                  ),
                  onTap: () {
                    Navigator.of(sheetContext).pop();
                    ModerationSheet.show(
                      context,
                      postId: widget.post.id,
                      authorNickname: widget.post.author.nickname ?? 'anon',
                      postTags: widget.post.tags,
                      postAuthorPubkey: widget.post.author.pubkey,
                      media: widget.post.media,
                      preselectCw: true,
                    );
                  },
                ),
                // The block/mute sheet (block-and-report ticket 03): two
                // rows, one per tier. The sheet asks which scope the
                // verdict names — this author, one of the post's tags,
                // or the cross — because "block" without a scope is
                // ambiguous on exactly the axis the verdict stores. On
                // the reader's own post the rows are absent, not
                // disabled: verdicts target other people's content, and
                // a self-verdict is the one thing the gates refuse.
                if (!isOwn) ...<Widget>[
                  ListTile(
                    leading: const Icon(
                      Icons.block_outlined,
                      color: HyfaeColors.textMuted,
                    ),
                    title: Text(
                      l10n.postOptionsBlock,
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 13,
                      ),
                    ),
                    onTap: () {
                      Navigator.of(sheetContext).pop();
                      showVerdictScopeSheet(
                        context,
                        tier: VerdictTier.blocked,
                        authorPubkey: widget.post.author.pubkey,
                        authorLabel:
                            widget.post.author.nickname ??
                            shortPubkey(widget.post.author.pubkey),
                        postTags: widget.post.tags,
                        postId: widget.post.id,
                        onVerdict: widget.onVerdict,
                      );
                    },
                  ),
                  ListTile(
                    leading: const Icon(
                      Icons.visibility_off_outlined,
                      color: HyfaeColors.textMuted,
                    ),
                    title: Text(
                      l10n.postOptionsMute,
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 13,
                      ),
                    ),
                    onTap: () {
                      Navigator.of(sheetContext).pop();
                      showVerdictScopeSheet(
                        context,
                        tier: VerdictTier.muted,
                        authorPubkey: widget.post.author.pubkey,
                        authorLabel:
                            widget.post.author.nickname ??
                            shortPubkey(widget.post.author.pubkey),
                        postTags: widget.post.tags,
                        postId: widget.post.id,
                        onVerdict: widget.onVerdict,
                      );
                    },
                  ),
                ],
                ListTile(
                  leading: const Icon(
                    Icons.data_object,
                    color: HyfaeColors.textMuted,
                  ),
                  title: Text(
                    l10n.postOptionsViewRawEvent,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                    ),
                  ),
                  onTap: () {
                    Navigator.of(sheetContext).pop();
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => PostDebugScreen(postId: widget.post.id),
                      ),
                    );
                  },
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  /// The long-press fast path (wayfinder ticket 03): confirm, then the
  /// backend purges held content carrying the tag (own posts excepted)
  /// and arms the ingest gate. The destructive action gets a dialog —
  /// a long-press is one slip of the thumb away.
  Future<void> _confirmBlockTag(String tag) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        backgroundColor: HyfaeColors.card,
        title: Text(
          l10n.blockTagConfirmTitle(tag),
          style: const TextStyle(color: HyfaeColors.text, fontSize: 15),
        ),
        content: Text(
          l10n.blockTagConfirmBody,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(
              l10n.commonCancel,
              style: const TextStyle(color: HyfaeColors.textMuted),
            ),
          ),
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(
              l10n.blockTagConfirmAction,
              style: const TextStyle(color: HyfaeColors.red),
            ),
          ),
        ],
      ),
    );
    if (ok != true) return;
    final bool blocked = await ref
        .read(blockedTagsProvider.notifier)
        .blockTag(tag);
    if (!mounted) return;
    if (blocked) {
      // Blocking unpins (mutual exclusion, ticket 03).
      ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
      ref.invalidate(tagCountsProvider);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.blockTagBlocked(tag))));
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.blockTagFailed),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }

  /// The own-post delete (post-lifecycle ticket 02): confirm, then
  /// post.delete — the engine removes the post and its held comment
  /// tree locally and publishes a NIP-09 kind:5 naming it. A delete
  /// that applied locally but failed to publish still counts as
  /// deleted (local state is authoritative, the create/repost
  /// lesson); only an engine rejection (someone else's post, an
  /// unheld id, a timeout) surfaces as failure.
  Future<void> _confirmDeletePost() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        backgroundColor: HyfaeColors.card,
        title: Text(
          l10n.postDeleteConfirmTitle,
          style: const TextStyle(color: HyfaeColors.text, fontSize: 15),
        ),
        content: Text(
          l10n.postDeleteConfirmBody,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(
              l10n.commonCancel,
              style: const TextStyle(color: HyfaeColors.textMuted),
            ),
          ),
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(
              l10n.postDeleteConfirmAction,
              style: const TextStyle(color: HyfaeColors.red),
            ),
          ),
        ],
      ),
    );
    if (ok != true) return;
    final bool deleted = await deletePostById(
      engine: ref.read(engineProvider),
      postId: _displayPost.id,
    );
    if (!mounted) return;
    if (deleted) {
      widget.onDeleted?.call();
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.postDeleted)));
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.postDeleteFailed),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }

  void _showAuthorTrustSheet() {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      builder: (context) => _AuthorTrustSheet(
        author: widget.post.author,
        // The axes the wire already carries per tag (Post.authorTrustPerTag)
        // - the breakdown sheet reruns the explain for whichever the
        // reader picks. Empty means the entry hides: there is no number
        // anywhere to explain, and a button that opens "nothing to
        // explain" on every axis would be an affordance that lies.
        trustTags: widget.post.authorTrustPerTag.keys.toList()..sort(),
      ),
    );
  }
}

/// One applied label rendered as a compact badge on a post card: the
/// namespace severity picks the color (warning amber, neutral outline,
/// positive green), the open-vocabulary value is the text. Acting effects
/// (blur, hide, detach) apply where they act, not here. Whenever an original
/// flagger remains a legal vote target, selecting the badge opens persisted
/// verdict controls: application never locks an agreed vote irreversibly.
class _TrustedLabelBadge extends ConsumerWidget {
  const _TrustedLabelBadge({required this.label, required this.postId});

  final AppliedLabelView label;
  final String postId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final Color fg;
    final Color bg;
    if (label.namespace == 'ugc') {
      fg = HyfaeTokens.amber;
      bg = HyfaeTokens.amberDim;
    } else if (label.namespace == 'appreciation') {
      fg = HyfaeTokens.accent;
      bg = HyfaeTokens.accentGlow;
    } else {
      fg = HyfaeTokens.textSecondary;
      bg = HyfaeTokens.surface;
    }
    final Widget badge = Container(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space2,
        vertical: 2,
      ),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
        border: Border.all(color: fg.withValues(alpha: 0.3), width: 0.5),
      ),
      child: Text(
        label.selfLabel ? '${label.value} (self)' : label.value,
        style: HyfaeText.label.copyWith(color: fg, fontSize: 10),
      ),
    );
    final bool canReview = ref
        .watch(postLabelsProvider(postId))
        .maybeWhen(
          data: (PostLabelsView view) => view
              .carriersFor(label)
              .any((PostLabelView row) => row.voteEligible),
          orElse: () => false,
        );
    if (!canReview) return badge;
    return Tooltip(
      message: AppLocalizations.of(context).postFlagReview,
      child: InkWell(
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
        onTap: () =>
            ModerationVoteSheet.show(context, postId: postId, label: label),
        child: badge,
      ),
    );
  }
}

/// The spam reveal (wayfinder ticket 02): an applied hide-effect label
/// collapses the post's prose behind this row — one tap reveals it.
/// The post is never removed; the label still badges the card, and the
/// reveal is the reader's own decision, exactly the boundary the
/// kill-switch draws.
class _HiddenPostReveal extends StatelessWidget {
  const _HiddenPostReveal({required this.flagCount, required this.onReveal});

  final int flagCount;
  final VoidCallback onReveal;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surface,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(color: HyfaeTokens.amberDim, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              l10n.postHiddenFlaggedAsSpam(flagCount),
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed: onReveal,
                icon: const Icon(
                  Icons.visibility_outlined,
                  size: 14,
                  color: HyfaeTokens.accent,
                ),
                label: Text(l10n.postHiddenShowAnyway),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// The middle tier's question (wayfinder ticket 02): a prompt-tier
/// (namespace, value) tally renders as the interactive agree/disagree
/// row with the flag count. Agreeing casts a signed vote that applies
/// the label for this viewer and raises the flagger's flagging-trust;
/// disagreeing lowers it — the distributed undo. Either answer (or the
/// dismiss) removes the row: the question was asked and answered.
class _FlagPromptRow extends ConsumerStatefulWidget {
  const _FlagPromptRow({
    required this.label,
    required this.postId,
    required this.onDismiss,
    this.acting = false,
  });

  final AppliedLabelView label;
  final String postId;
  final VoidCallback onDismiss;

  /// True when the row votes on an ALREADY-ACTING applied verdict (the
  /// show-anyaway flow, ticket 12): a disagree must then also record
  /// the suppression, not only the vote.
  final bool acting;

  @override
  ConsumerState<_FlagPromptRow> createState() => _FlagPromptRowState();
}

class _FlagPromptRowState extends ConsumerState<_FlagPromptRow> {
  bool _sending = false;
  bool _overBudget = false;
  int _suppressed = 0;
  String _budgetFlagger = '';

  @override
  void initState() {
    super.initState();
    // Mutating a provider mid-build is illegal; the budget decision
    // lands after the first frame — one quiet frame of the interactive
    // row before the pointer takes over, invisible in practice.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _countBudget();
    });
  }

  /// Ticket 11's per-flagger prompt budget: the first carrier (the same
  /// flagger the vote names) surfaces at most
  /// [promptFlagBudgetPerFlagger] interactive prompt rows per session;
  /// further rows render as the compact roster pointer instead of one
  /// more question competing for attention. The counted-key set keeps
  /// card rebuilds from double-counting one surface.
  void _countBudget() {
    final String flagger = _labeler();
    if (flagger.isEmpty) return;
    final String key = '${widget.postId}|$flagger';
    final PromptFlagCounted counted = ref.read(
      promptFlagCountedProvider.notifier,
    );
    if (!counted.counted(key)) {
      counted.mark(key);
      ref.read(promptFlagBudgetProvider.notifier).count(flagger);
    }
    final int surfaced = ref
        .read(promptFlagBudgetProvider.notifier)
        .surfaced(flagger);
    if (surfaced > promptFlagBudgetPerFlagger) {
      setState(() {
        _overBudget = true;
        _budgetFlagger = flagger;
        _suppressed = surfaced - promptFlagBudgetPerFlagger;
      });
    }
  }

  Future<void> _vote(bool agree) async {
    if (_sending) return;
    final String labeler = _labeler();
    // No carrier row means the vote has no target: the tally said this
    // value prompted but no labeler's row backs it (a labels read
    // racing a re-query). Sending an empty labeler would only draw a
    // backend validation error; staying quiet keeps the row for a
    // retry after the read settles.
    if (labeler.isEmpty) return;
    setState(() => _sending = true);
    try {
      // The agree vote applies the label for this viewer; the
      // provider invalidation refreshes the card's tiers, and the
      // dismiss clears the row. An acting verdict's disagree (the
      // show-anyaway flow, ticket 12) also records the suppression —
      // the deterministic consequence, not a hope the W mass arrives.
      await castModerationVote(
        ref.read(engineProvider),
        postId: widget.postId,
        labeler: labeler,
        namespace: widget.label.namespace,
        value: widget.label.value,
        agree: agree,
      );
      if (!agree && widget.acting) {
        await setModerationLabelSuppression(
          ref.read(engineProvider),
          postId: widget.postId,
          namespace: widget.label.namespace,
          value: widget.label.value,
          suppressed: true,
        );
      }
    } catch (_) {
      // A failed vote leaves the row in place — the question stays
      // unanswered, the same honesty the sheet's error snackbar has.
      if (mounted) setState(() => _sending = false);
      return;
    }
    ref.invalidate(postLabelsProvider(widget.postId));
    if (mounted) widget.onDismiss();
  }

  /// The labeler the vote names: the first carrier of this value the
  /// trusted/untrusted rows hold. The tally aggregates carriers; the
  /// vote's target is one flagger's current label (the backend's vote
  /// op resolves the labeler's row, and any carrier's row is a valid
  /// target — the trust adjustment accrues to that flagger). Empty
  /// when no carrier row is visible yet.
  String _labeler() {
    // The card tier's store-backed read (the sweep's ticket 11): the
    // batch item carries the carrier rows, so the prompt row resolves
    // its vote target from the same read every other card surface
    // uses — no second per-post fetch behind the prompt.
    final AsyncValue<PostLabelsView> labels = ref.read(
      postLabelsCardProvider(widget.postId),
    );
    return labels.maybeWhen(
      data: (view) {
        for (final PostLabelView row in view.trusted) {
          if (row.value == widget.label.value) return row.labelerPubkey;
        }
        for (final PostLabelView row in view.untrusted) {
          if (row.value == widget.label.value) return row.labelerPubkey;
        }
        return '';
      },
      orElse: () => '',
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (_overBudget) {
      // The aggregate roster pointer (ticket 11): this flagger's
      // interactive questions are spent for the session; the row stays
      // honest about the flag and hands the decision to the roster's
      // detail view instead of asking again here.
      return Padding(
        padding: const EdgeInsets.only(top: HyfaeTokens.space2),
        child: InkWell(
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => FlaggerDetailScreen(labeler: _budgetFlagger),
            ),
          ),
          child: Container(
            width: double.infinity,
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            decoration: BoxDecoration(
              color: HyfaeTokens.surface,
              borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
              border: Border.all(color: HyfaeTokens.outline, width: 0.5),
            ),
            child: Row(
              children: <Widget>[
                Icon(
                  Icons.flag_outlined,
                  size: 16,
                  color: HyfaeTokens.textSecondary,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    l10n.postFlagPromptBudgetSummary(
                      _suppressed,
                      npub.shortPubkey(_budgetFlagger),
                    ),
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                ),
                Icon(
                  Icons.chevron_right,
                  size: 16,
                  color: HyfaeTokens.textSecondary,
                ),
              ],
            ),
          ),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surface,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(color: HyfaeTokens.amberDim, width: 0.5),
        ),
        child: Row(
          children: <Widget>[
            Icon(Icons.help_outline, size: 16, color: HyfaeTokens.amber),
            const SizedBox(width: HyfaeTokens.space2),
            Expanded(
              child: Text(
                widget.label.disagreeCount > 0
                    ? l10n.postFlagPromptDisputed(
                        widget.label.value,
                        widget.label.flagCount,
                        widget.label.disagreeCount,
                      )
                    : l10n.postFlagPrompt(
                        widget.label.value,
                        widget.label.flagCount,
                      ),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ),
            TextButton(
              onPressed: _sending ? null : () => _vote(true),
              child: Text(l10n.postFlagAgree),
            ),
            TextButton(
              onPressed: _sending ? null : () => _vote(false),
              child: Text(l10n.postFlagDisagree),
            ),
          ],
        ),
      ),
    );
  }
}

/// An attachment with no url/fallbackUrl: ask the media plane to resolve it
/// by cid/sha256 (its fixed-priority source walk — local store, P2P sources,
/// HTTP hints — with every fetched byte sha256-verified). While resolving or
/// unresolved it shows an honest placeholder, not a spinner pretending the
/// bytes are on their way.
class _PlaneResolvedMedia extends ConsumerStatefulWidget {
  const _PlaneResolvedMedia({
    required this.media,
    this.width,
    this.height,
    this.authorPubkey,
  });

  final MediaAttachment media;
  final double? width;
  final double? height;

  /// The post's author key, passed to the media plane as the strongest
  /// P2P holder hint. The backend still verifies the returned bytes.
  final String? authorPubkey;

  @override
  ConsumerState<_PlaneResolvedMedia> createState() =>
      _PlaneResolvedMediaState();
}

class _PlaneResolvedMediaState extends ConsumerState<_PlaneResolvedMedia> {
  ResolvedMedia? _media;
  bool _resolved = false;
  // The didUpdateWidget guard below covers the recycled State that
  // arrives BEFORE the answer; this counter covers the one that arrives
  // after. On the native tier the gap was microseconds; on the browser
  // tier a blob read is a real await, so discarding a stale answer is
  // load-bearing, not hygiene.
  int _generation = 0;
  Timer? _retryTimer;

  /// Failed WebRTC fetches are asynchronous by design: the first resolve
  /// may land while candidate discovery is still empty or the holder has
  /// not answered yet. These bounded retries keep the feed tile honest
  /// without turning it into a spinner; a later version bump from another
  /// surface retries immediately.
  static const List<Duration> _retryDelays = <Duration>[
    Duration(seconds: 5),
    Duration(seconds: 15),
    Duration(seconds: 30),
    Duration(seconds: 60),
  ];
  int _retryIndex = 0;
  late final MediaPlane _mediaPlane = ref.read(mediaPlaneProvider);

  @override
  void initState() {
    super.initState();
    _mediaPlane.lastResolvedKey.addListener(_onMediaResolved);
    _resolve();
  }

  @override
  void didUpdateWidget(covariant _PlaneResolvedMedia oldWidget) {
    super.didUpdateWidget(oldWidget);
    // The feed's list builds without keys, so a recycled State can be
    // handed a different post's attachment — re-resolve rather than
    // showing the previous image.
    final String oldKey = oldWidget.media.cid ?? oldWidget.media.sha256 ?? '';
    final String newKey = widget.media.cid ?? widget.media.sha256 ?? '';
    if (oldKey != newKey) {
      _resolve();
    }
  }

  void _onMediaResolved() {
    // Only the failed tile whose exact blob just became renderable
    // retries; a global "some media resolved" signal must not fan out
    // into a burst of every placeholder's fetch.
    if (_media != null) return;
    final String key = widget.media.cid ?? widget.media.sha256 ?? '';
    if (key.isEmpty || key != _mediaPlane.lastResolvedKey.value) return;
    _resolve();
  }

  Future<void> _resolve() async {
    final int generation = ++_generation;
    _cancelRetry();
    setState(() {
      _resolved = false;
      _media = null;
    });
    final ResolvedMedia? media = await _mediaPlane.resolveRenderable(
      widget.media,
      author: widget.authorPubkey,
    );
    if (!mounted || generation != _generation) return;
    setState(() {
      _media = media;
      _resolved = true;
    });
    if (media == null) _scheduleRetry();
  }

  void _scheduleRetry() {
    if (_retryIndex >= _retryDelays.length) return;
    final Duration delay = _retryDelays[_retryIndex++];
    _retryTimer = Timer(delay, () {
      if (!mounted || _media != null) return;
      _resolve();
    });
  }

  void _cancelRetry() {
    _retryTimer?.cancel();
    _retryTimer = null;
  }

  @override
  void dispose() {
    _mediaPlane.lastResolvedKey.removeListener(_onMediaResolved);
    _cancelRetry();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ResolvedMedia? resolved = _media;
    if (resolved != null) {
      if (widget.media.isVideo) {
        // The video player takes a url; a local resolved file plays from
        // its file:// url. On the browser tier the resolved artifact is
        // bytes with no file to name, and handing FeedVideoPlayer bytes
        // means a blob: URL with a lifetime it cannot revoke — the
        // recorded follow-up, so this arm shows the honest placeholder.
        if (resolved.bytes != null) return _placeholder();
        return _withNotKeptNotice(
          FeedVideoPlayer(
            url: 'file://${resolved.path}',
            width: widget.width,
            height: widget.height ?? 300,
          ),
          resolved,
        );
      }
      if (resolved.bytes != null) {
        // The browser tier: verified bytes straight from the engine's
        // store (ADR 0038's byte door). MemoryImage keys on byte
        // identity, which is why MediaPlane hands out one memoized
        // Uint8List per blob and scroll recycling never re-decodes.
        return _withNotKeptNotice(
          Image.memory(
            resolved.bytes!,
            fit: BoxFit.cover,
            width: widget.width ?? double.infinity,
            height: widget.height,
            errorBuilder: (_, __, ___) => _placeholder(),
          ),
          resolved,
        );
      }
      return _withNotKeptNotice(
        Image.file(
          File(resolved.path!),
          fit: BoxFit.cover,
          width: widget.width ?? double.infinity,
          height: widget.height,
          errorBuilder: (_, __, ___) => _placeholder(),
        ),
        resolved,
      );
    }
    return _placeholder(resolving: !_resolved);
  }

  Widget _withNotKeptNotice(Widget child, ResolvedMedia resolved) {
    if (!resolved.transient || resolved.notKeptReason?.isNotEmpty != true) {
      return child;
    }
    return Stack(
      children: <Widget>[
        child,
        Positioned(
          left: 0,
          right: 0,
          bottom: 0,
          child: Semantics(
            liveRegion: true,
            child: ColoredBox(
              color: HyfaeTokens.surface,
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space2),
                child: Text(
                  AppLocalizations.of(context).storageNotKept,
                  style: HyfaeText.caption,
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }

  Widget _placeholder({bool resolving = false}) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      width: widget.width ?? double.infinity,
      height: widget.height ?? 160,
      color: HyfaeColors.card,
      alignment: Alignment.center,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(
            resolving ? Icons.downloading : Icons.cloud_off_outlined,
            color: HyfaeColors.textMuted,
          ),
          const SizedBox(height: 4),
          Text(
            resolving ? l10n.postMediaResolving : l10n.postMediaUnavailable,
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 9),
          ),
        ],
      ),
    );
  }
}

class _AuthorTrustSheet extends StatelessWidget {
  const _AuthorTrustSheet({required this.author, required this.trustTags});

  final Profile author;

  /// The per-tag axes the post's engagement payload carried, sorted -
  /// the "Why this score" entry opens the fan-in map for these, and
  /// stays hidden when there is no axis to explain.
  final List<String> trustTags;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                // A raw Material `CircleAvatar` was the ninth avatar in the app
                // and the only one speaking a different dialect: an `accentGlow`
                // fill where every other circle is `spore`, no ring, and its own
                // `?? 'A'` fallback. Same fact about the same person, drawn in a
                // second dialect on the screen that says the most about them.
                AvatarWidget(
                  url: author.avatarUrl,
                  radius: 24,
                  name: author.nickname,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        author.nickname ?? 'Anonymous',
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                          color: HyfaeColors.text,
                        ),
                      ),
                      Text(
                        npub.shortPubkey(author.pubkey),
                        style: const TextStyle(
                          fontSize: 10,
                          color: HyfaeColors.textMuted,
                          fontFamily: 'monospace',
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 16),
            Text(
              l10n.authorTrustOverallScore,
              style: const TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: HyfaeColors.textDim,
              ),
            ),
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.spore,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Row(
                children: [
                  const Icon(Icons.star, color: HyfaeColors.accent, size: 24),
                  const SizedBox(width: 8),
                  Text(
                    author.wotScore != null
                        ? '${author.wotScore!.toStringAsFixed(1)} / 5.0'
                        : l10n.authorTrustNoData,
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.bold,
                      color: HyfaeColors.text,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 16),
            if (trustTags.isNotEmpty)
              OutlinedButton.icon(
                onPressed: () {
                  Navigator.pop(context);
                  // Same navigator as the profile tap below uses: the
                  // sheet's own route is popped, but the context reaches
                  // the root navigator the new modal mounts onto.
                  showTrustBreakdownSheet(
                    context,
                    author: author,
                    tags: trustTags,
                  );
                },
                icon: const Icon(Icons.account_tree_outlined, size: 18),
                label: Text(l10n.trustBreakdownWhyEntry),
              ),
            if (trustTags.isNotEmpty) const SizedBox(height: 8),
            FilledButton.icon(
              onPressed: () {
                Navigator.pop(context);
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => ProfileScreen(authorPubkey: author.pubkey),
                  ),
                );
              },
              icon: const Icon(Icons.person_outline, size: 18),
              label: Text(l10n.authorTrustViewProfile),
            ),
          ],
        ),
      ),
    );
  }
}

/// The attached-check marker row (fact-checks tickets 07/09): the
/// strongest-supported wiki article attached to this post on this
/// node, named by its d-tag with this viewer's verdict tier. Tapping
/// opens the article reader at that article. The tier is the viewer's
/// own graph's verdict — prominent renders accented with the tier
/// chip; plain and unknown tiers render muted without one (a check
/// with no tally yet is still a check).
class _AttachedCheckMarker extends StatelessWidget {
  const _AttachedCheckMarker({required this.check});

  final AttachedCheck check;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool prominent = check.tier == 'prominent';
    final Color color = prominent ? HyfaeColors.accent : HyfaeColors.textMuted;
    // The revision time reads through the localized seam, not a hand-rolled
    // `Xh ago`: this marker landed here after the shared formatter replaced
    // the private helper that used to print English in the Czech build, and
    // `Localizations.localeOf` is the locale the tree is actually rendering
    // in (app.dart feeds it from the same preference the seam's provider
    // resolves), so a widget with no `ref` still cannot drift from it.
    final String? revisedAgo = check.revisedAt > 0
        ? formatRelative(
            DateTime.fromMillisecondsSinceEpoch(check.revisedAt * 1000),
            languageCode: Localizations.localeOf(context).languageCode,
          )
        : null;
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      // The marker's tap used to open the wiki article — retired with the
      // wiki module; the chip is now a non-navigating status badge.
      child: Container(
        decoration: const BoxDecoration(),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
          decoration: BoxDecoration(
            color: prominent ? HyfaeColors.accentGlow : HyfaeTokens.surface,
            borderRadius: BorderRadius.circular(6),
            border: Border.all(
              color: prominent ? HyfaeColors.accent : HyfaeTokens.outline,
              width: 0.5,
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Icon(Icons.fact_check_outlined, size: 12, color: color),
              const SizedBox(width: 6),
              Flexible(
                child: Text(
                  l10n.postAttachedCheckLabel(check.dTag),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: HyfaeText.caption.copyWith(color: color),
                ),
              ),
              if (revisedAgo != null) ...<Widget>[
                const SizedBox(width: 6),
                Text(
                  l10n.postAttachedCheckUpdated(revisedAgo),
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeColors.textMuted,
                  ),
                ),
              ],
              if (prominent) ...<Widget>[
                const SizedBox(width: 6),
                Text(
                  l10n.checkTierProminent,
                  style: HyfaeText.label.copyWith(color: HyfaeColors.accent),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// One language chip in a grouped card's edition switcher (i18n ticket
/// 06): the member's declared language, uppercase, visually distinct
/// when it is the edition being rendered. Tapping it switches that one
/// card's content in place.
class _EditionChip extends StatelessWidget {
  const _EditionChip({
    required this.label,
    required this.active,
    required this.semanticsLabel,
    required this.onTap,
  });

  final String label;
  final bool active;
  final String semanticsLabel;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
        decoration: BoxDecoration(
          color: active ? HyfaeColors.accentDim : HyfaeColors.spore,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(
            color: active ? HyfaeColors.accent : HyfaeColors.border,
            width: 0.5,
          ),
        ),
        child: Text(
          label,
          // Two defects in one line, both found by measuring rather than
          // looking. `fontSize: 9` was an off-scale override of a token
          // style, below the app's own 11px floor, on a TAPPABLE control
          // that reports which edition you are reading. And the active
          // state painted `accent` on an `accentDim` fill - 2.17:1, the
          // selected-chip pairing (theme_contrast_test.dart), on the one
          // chip whose whole job is to be distinguishable.
          style: HyfaeText.caption.copyWith(
            letterSpacing: 0.5,
            color: active
                ? HyfaeTokens.chipLabelSelected
                : HyfaeColors.textMuted,
            fontWeight: active ? FontWeight.w600 : FontWeight.w400,
          ),
        ),
      ),
    );
  }
}

/// The card's avatar, patched live from the shared author-profile
/// cache (identity-presentation ticket 02): when a kind-0 lands after
/// the page rendered, the avatar updates in place — no reopen, no
/// refetch. The cache's value wins when fetched; the post's embedded
/// profile (the serializer's nodes-table copy) is the warm fallback.
class _LiveAuthorAvatar extends ConsumerWidget {
  const _LiveAuthorAvatar({required this.post, this.onTapAuthor});

  final Post post;
  final void Function(Profile author)? onTapAuthor;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AuthorProfile profile = ref.watch(
      avatarAwareAuthorProvider(post.author.pubkey),
    );
    return AvatarWidget(
      url: profile.avatarUrl ?? post.author.avatarUrl,
      avatarCid: profile.avatarCid,
      avatarSha256: profile.avatarSha256,
      radius: 14,
      // No name held → the person glyph. The row used to draw the
      // first two CHARACTERS of the nickname ("Marta Vosahlova" →
      // "MA": a truncation, not initials) and `?? 'AN'` for an
      // author with no kind-0 — placeholder letters with no word
      // behind them, in the app's most repeated element.
      name: profile.name ?? post.author.nickname,
    );
  }
}

/// The card's author name, the same live-patch rule as the avatar: the
/// cache's fetched name wins, the embedded copy is the fallback, and a
/// profile.updated event re-renders this row alone.
class _LiveAuthorName extends ConsumerWidget {
  const _LiveAuthorName({required this.post});

  final Post post;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AuthorProfile profile = ref.watch(
      authorProfileProvider(post.author.pubkey),
    );
    // The network-issue stamp (identity-presentation ticket 02, the
    // owner's amended rule): when the identity fetch ERRORED and no
    // name exists, the npub stays but says why - the row never
    // pretends everything is fine, and it patches away the moment a
    // retry lands.
    final Widget? issueMark = (profile.failed && (profile.name ?? '').isEmpty)
        ? Padding(
            padding: const EdgeInsets.only(left: 6),
            child: Text(
              AppLocalizations.of(context).networkIssueLabel,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          )
        : null;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Flexible(
          child: Text(
            profile.name ?? post.author.nickname ?? 'anon',
            style: HyfaeText.heading.copyWith(height: 1.2),
            overflow: TextOverflow.ellipsis,
          ),
        ),
        if (issueMark != null) issueMark,
      ],
    );
  }
}
