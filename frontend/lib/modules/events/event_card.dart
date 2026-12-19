import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../feed/home_feed_provider.dart';
import 'event_time.dart';

class EventCard extends ConsumerStatefulWidget {
  const EventCard({
    super.key,
    required this.event,
    this.onOpen,
    this.roleLabel,
    this.onEdit,
    this.onDelete,
  });

  final LocalEvent event;
  final VoidCallback? onOpen;
  final String? roleLabel;
  final VoidCallback? onEdit;
  final VoidCallback? onDelete;

  @override
  ConsumerState<EventCard> createState() => _EventCardState();
}

class _EventCardState extends ConsumerState<EventCard> {
  bool _busy = false;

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

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final event = widget.event;
    final joined = event.ownStatus == 'accepted';
    final interested = event.ownStatus == 'tentative';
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
              Row(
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
                ],
              ),
            ],
            if (event.description.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space3),
              Text(event.description, style: HyfaeText.body),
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
                  if (widget.onEdit != null)
                    OutlinedButton.icon(
                      onPressed: widget.onEdit,
                      icon: const Icon(Icons.edit_outlined),
                      label: Text(l10n.eventEditTitle),
                    ),
                  if (widget.onDelete != null)
                    OutlinedButton.icon(
                      onPressed: widget.onDelete,
                      icon: const Icon(Icons.delete_outline),
                      label: Text(l10n.eventDeleteTitle),
                    ),
                ],
              ),
          ],
        ),
      ),
    );
  }
}
