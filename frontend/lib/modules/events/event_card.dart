import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/local_event.dart';
import '../../shared/models/post.dart';
import '../../shared/models/profile.dart';
import '../../shared/providers/authored_delivery_provider.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/providers/saved_posts_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/action_button.dart';
import '../../shared/widgets/authored_delivery_chip.dart';
import '../../shared/widgets/compass_education.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/content_rating_mixin.dart';
import '../../shared/widgets/feed_card_header.dart';
import '../../shared/widgets/live_author.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/home_feed_provider.dart';
import '../feed/media_viewer_screen.dart';
import '../feed/widgets/community_tag_dialog.dart';
import '../feed/widgets/moderation_sheet.dart';
import '../feed/widgets/post_card.dart';
import '../profile/profile_screen.dart';
import 'event_create_screen.dart';
import 'event_delete.dart';
import 'event_time.dart';
import 'events_map_screen.dart';

String eventPersonalRoleLabel(
  AppLocalizations l10n,
  LocalEvent event,
  String? self,
) {
  if (self != null && event.author == self) return l10n.eventOrganizing;
  if (event.ownStatus == 'accepted') return l10n.eventsJoined;
  return l10n.eventsInterested;
}

class EventCard extends ConsumerStatefulWidget {
  const EventCard({
    super.key,
    required this.event,
    this.onOpen,
    this.roleLabel,
    this.onDeleted,
  });

  final LocalEvent event;
  final VoidCallback? onOpen;
  final String? roleLabel;
  final VoidCallback? onDeleted;

  @override
  ConsumerState<EventCard> createState() => _EventCardState();
}

class _EventCardState extends ConsumerState<EventCard>
    with ContentRatingMixin<EventCard> {
  bool _busy = false;

  @override
  Post get ratingSubject {
    final event = widget.event;
    return Post(
      id: event.id,
      author: Profile(pubkey: event.author),
      content: event.description.isEmpty
          ? event.title
          : '${event.title}\n\n${event.description}',
      timestamp: DateTime.fromMillisecondsSinceEpoch(event.createdAt * 1000),
      tags: event.tags,
      repostCount: event.repostCount,
    );
  }

  @override
  VoidCallback? get onRatedSelf => () {
    ref.invalidate(eventsProvider);
    ref.invalidate(agendaProvider);
    ref.invalidate(homeFeedProvider);
    ref.invalidate(eventDetailsProvider(widget.event.id));
    ref.invalidate(eventDetailsProvider(widget.event.coordinate));
  };

  Future<void> _rsvp(String status) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      await EventService.rsvp(
        ref.read(engineProvider),
        eventId: widget.event.id,
        status: status,
      );
      ref.invalidate(eventsProvider);
      ref.invalidate(agendaProvider);
      ref.invalidate(homeFeedProvider);
      ref.invalidate(eventDetailsProvider(widget.event.id));
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(error.toString())));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _openMedia(int index) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => MediaViewerScreen(
          media: widget.event.media,
          initialIndex: index,
          authorPubkey: widget.event.author,
        ),
      ),
    );
  }

  Future<void> _edit() async {
    await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => EventCreateScreen(initialEvent: widget.event),
      ),
    );
  }

  Future<void> _delete() async {
    final deleted = await deleteEventWithConfirmation(
      context,
      ref,
      widget.event,
    );
    if (deleted) widget.onDeleted?.call();
  }

  Future<void> _toggleSave() async {
    final event = widget.event;
    final saved =
        ref.read(postPinStateProvider(event.id)).value?.saved ?? false;
    final messenger = ScaffoldMessenger.of(context);
    try {
      await (saved
          ? unsavePost(ref.read(engineProvider), noteId: event.id)
          : savePost(ref.read(engineProvider), noteId: event.id));
      ref.invalidate(savedPostsProvider);
      ref.invalidate(postPinStateProvider(event.id));
    } catch (_) {
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            saved
                ? AppLocalizations.of(context).postUnsaveFailed
                : AppLocalizations.of(context).postSaveFailed,
          ),
        ),
      );
    }
  }

  Future<void> _report() async {
    final event = widget.event;
    final author =
        ref.read(authorProfileProvider(event.author)).name ??
        npub.shortPubkey(event.author);
    await ModerationSheet.show(
      context,
      postId: event.id,
      authorNickname: author,
      postTags: event.tags,
      postAuthorPubkey: event.author,
      media: event.media,
    );
  }

  Future<void> _suggestCommunityTag() async {
    final suggested = await CommunityTagDialog.show(
      context,
      postId: widget.event.id,
    );
    if (!mounted || !suggested) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(AppLocalizations.of(context).communityTagSubmitted),
      ),
    );
  }

  void _openAuthor() {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => ProfileScreen(authorPubkey: widget.event.author),
      ),
    );
  }

  void _openLocation() {
    final event = widget.event;
    if (event.geohash.isEmpty) return;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => Scaffold(
          appBar: AppBar(title: Text(AppLocalizations.of(context).eventsMap)),
          body: EventsMapScreen(
            placeTag: event.placeTag,
            initialGeohash: event.geohash,
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final event = widget.event;
    final authored = ref.watch(authoredDeliveryProvider);
    final deliveryAction = authoredActionForTarget(authored, event.id);
    final repostCount = authoredRepostCount(
      event.repostCount,
      authored,
      event.id,
    );
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    final own = self != null && event.author == self;
    final joined = event.ownStatus == 'accepted';
    final interested = event.ownStatus == 'tentative';
    final saved =
        ref.watch(postPinStateProvider(event.id)).value?.saved ?? false;
    final author = Profile(
      pubkey: event.author,
      nickname: npub.shortPubkey(event.author),
    );
    return InkWell(
      onTap: widget.onOpen,
      child: Container(
        margin: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space3,
          vertical: HyfaeTokens.space1,
        ),
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        decoration: BoxDecoration(
          color: HyfaeTokens.surfaceHigh,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            FeedCardHeader(
              avatar: LiveAuthorAvatar(author: author),
              name: LiveAuthorName(author: author),
              timestamp: DateTime.fromMillisecondsSinceEpoch(
                event.createdAt * 1000,
              ),
              onAuthorTap: _openAuthor,
            ),
            if (deliveryAction != null)
              Padding(
                padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                child: AuthoredDeliveryChip(action: deliveryAction),
              ),
            const SizedBox(height: HyfaeTokens.space3),
            if (widget.roleLabel != null)
              Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: Text(widget.roleLabel!, style: HyfaeText.caption),
              ),
            Text(event.title, style: HyfaeText.heading),
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              formatLocalEventTime(context, event),
              style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.accent),
            ),
            if (event.locations.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space2),
              InkWell(
                onTap: event.geohash.isEmpty ? null : _openLocation,
                child: Row(
                  children: [
                    const Icon(
                      Icons.place_outlined,
                      size: 16,
                      color: HyfaeTokens.textSecondary,
                    ),
                    const SizedBox(width: HyfaeTokens.space1),
                    Expanded(
                      child: Text(
                        event.locations.join(' · '),
                        style: HyfaeText.bodySmall,
                      ),
                    ),
                    if (event.geohash.isNotEmpty)
                      const Icon(
                        Icons.map_outlined,
                        size: 16,
                        color: HyfaeTokens.accent,
                      ),
                  ],
                ),
              ),
            ],
            if (event.distanceMeters > 0) ...[
              const SizedBox(height: HyfaeTokens.space1),
              Text(
                l10n.eventsDistance(
                  event.distanceMeters >= 1000
                      ? '${(event.distanceMeters / 1000).toStringAsFixed(event.distanceMeters < 10000 ? 1 : 0)} km'
                      : '${event.distanceMeters} m',
                ),
                style: HyfaeText.caption,
              ),
            ],
            if (event.description.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space3),
              Text(event.description, style: HyfaeText.body),
            ],
            if (event.media.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space3),
              SizedBox(
                height: 200,
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  itemCount: event.media.length,
                  separatorBuilder: (_, _) =>
                      const SizedBox(width: HyfaeTokens.space2),
                  itemBuilder: (context, index) => GestureDetector(
                    onTap: () => _openMedia(index),
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                      child: PlaneResolvedMedia(
                        media: event.media[index],
                        width: 280,
                        height: 200,
                        authorPubkey: event.author,
                      ),
                    ),
                  ),
                ),
              ),
            ],
            if (event.tags.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space3),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space1,
                children: [
                  for (final tag in event.tags)
                    Text('#$tag', style: HyfaeText.caption),
                ],
              ),
            ],
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              '${event.attending} ${l10n.eventsAttendingLabel} · '
              '${event.tentative} ${l10n.eventsTentativeLabel}',
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            if (showCompass) ...[
              const SizedBox(height: HyfaeTokens.space3),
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
                    final x = compassX;
                    final y = compassY;
                    setState(() => showCompass = false);
                    submitCompassRating(x, y);
                  },
                ),
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Text(
                l10n.compassDragHint,
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
                textAlign: TextAlign.center,
              ),
            ],
            const SizedBox(height: HyfaeTokens.space3),
            if (_busy)
              const SizedBox(
                width: 20,
                height: 20,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            else
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space1,
                children: [
                  FilledButton.icon(
                    onPressed: () => _rsvp(joined ? 'declined' : 'accepted'),
                    icon: Icon(joined ? Icons.check : Icons.event_available),
                    label: Text(joined ? l10n.eventsJoined : l10n.eventsJoin),
                  ),
                  OutlinedButton.icon(
                    onPressed: () =>
                        _rsvp(interested ? 'declined' : 'tentative'),
                    icon: Icon(interested ? Icons.check : Icons.star_outline),
                    label: Text(l10n.eventsInterested),
                  ),
                  ActionButton(
                    icon: Icons.tune,
                    label: event.numRaters > 0
                        ? l10n.postActionRateCount(event.numRaters)
                        : l10n.postActionRate,
                    onPressed: toggleRatingPanel,
                  ),
                  ActionButton(
                    icon: Icons.repeat,
                    label: '$repostCount',
                    onPressed: showQuoteDialog,
                  ),
                  ActionButton(
                    icon: saved ? Icons.bookmark : Icons.bookmark_border,
                    label: saved
                        ? l10n.postOptionsUnsave
                        : l10n.postOptionsSave,
                    onPressed: _toggleSave,
                  ),
                  ActionButton(
                    icon: Icons.flag_outlined,
                    label: l10n.postOptionsReport,
                    onPressed: _report,
                  ),
                  ActionButton(
                    icon: Icons.label_outlined,
                    label: l10n.communityTagSubmit,
                    onPressed: _suggestCommunityTag,
                  ),
                  if (own) ...[
                    OutlinedButton.icon(
                      onPressed: _edit,
                      icon: const Icon(Icons.edit_outlined),
                      label: Text(l10n.eventEditTitle),
                    ),
                    OutlinedButton.icon(
                      onPressed: _delete,
                      icon: const Icon(Icons.delete_outline),
                      label: Text(l10n.eventDeleteTitle),
                    ),
                  ],
                ],
              ),
          ],
        ),
      ),
    );
  }
}
