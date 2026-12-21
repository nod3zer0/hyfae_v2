import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../src/core/identity/identity_provider.dart';
import 'event_card.dart';
import 'event_details_screen.dart';

class CalendarScreen extends ConsumerStatefulWidget {
  const CalendarScreen({super.key});

  @override
  ConsumerState<CalendarScreen> createState() => _CalendarScreenState();
}

class _CalendarScreenState extends ConsumerState<CalendarScreen> {
  late DateTime _month = _monthOf(DateTime.now());
  late DateTime _selectedDay = DateUtils.dateOnly(DateTime.now());

  static DateTime _monthOf(DateTime value) => DateTime(value.year, value.month);

  void _moveMonth(int delta) {
    setState(() {
      _month = DateTime(_month.year, _month.month + delta);
      _selectedDay = _month;
    });
  }

  void _today() {
    final now = DateTime.now();
    setState(() {
      _month = _monthOf(now);
      _selectedDay = DateUtils.dateOnly(now);
    });
  }

  List<LocalEvent> _eventsOn(List<LocalEvent> events, DateTime day) {
    final nextDay = DateTime(day.year, day.month, day.day + 1);
    return events
        .where((event) {
          final start = event.startTime;
          final end =
              event.endTime ?? start.add(const Duration(microseconds: 1));
          return start.isBefore(nextDay) && end.isAfter(day);
        })
        .toList(growable: false);
  }

  @override
  Widget build(BuildContext context) {
    final events = ref.watch(agendaProvider);
    return events.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(child: CopyableErrorText(error.toString())),
      data: (items) => _buildCalendar(context, items),
    );
  }

  Widget _buildCalendar(BuildContext context, List<LocalEvent> items) {
    final l10n = AppLocalizations.of(context);
    final locale = Localizations.localeOf(context).toLanguageTag();
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    final first = DateTime(_month.year, _month.month, 1);
    final leading = (first.weekday - DateTime.monday) % 7;
    final gridStart = DateTime(first.year, first.month, first.day - leading);
    final selectedEvents = _eventsOn(items, _selectedDay);

    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(agendaProvider);
        await ref.read(agendaProvider.future);
      },
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space3,
              vertical: HyfaeTokens.space2,
            ),
            child: Row(
              children: [
                IconButton(
                  tooltip: l10n.eventsPreviousMonth,
                  onPressed: () => _moveMonth(-1),
                  icon: const Icon(Icons.chevron_left),
                ),
                Expanded(
                  child: Text(
                    DateFormat.yMMMM(locale).format(_month),
                    style: HyfaeText.heading,
                    textAlign: TextAlign.center,
                  ),
                ),
                IconButton(
                  tooltip: l10n.eventsNextMonth,
                  onPressed: () => _moveMonth(1),
                  icon: const Icon(Icons.chevron_right),
                ),
              ],
            ),
          ),
          Center(
            child: TextButton(onPressed: _today, child: Text(l10n.eventsToday)),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space2),
            child: Row(
              children: [
                for (var i = 0; i < 7; i++)
                  Expanded(
                    child: Text(
                      DateFormat.E(locale).format(DateTime(2024, 1, 1 + i)),
                      style: HyfaeText.caption,
                      textAlign: TextAlign.center,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          GridView.builder(
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space2),
            gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
              crossAxisCount: 7,
              mainAxisExtent: 80,
            ),
            itemCount: 42,
            itemBuilder: (context, index) {
              final day = DateTime(
                gridStart.year,
                gridStart.month,
                gridStart.day + index,
              );
              final dayEvents = _eventsOn(items, day);
              final selected = DateUtils.isSameDay(day, _selectedDay);
              final inMonth = day.month == _month.month;
              final today = DateUtils.isSameDay(day, DateTime.now());
              return Padding(
                padding: const EdgeInsets.all(2),
                child: Material(
                  color: selected
                      ? HyfaeTokens.accentGlow
                      : HyfaeTokens.surface,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    side: BorderSide(
                      color: selected ? HyfaeTokens.accent : HyfaeColors.border,
                    ),
                  ),
                  child: InkWell(
                    onTap: () => setState(() => _selectedDay = day),
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          '${day.day}',
                          style: HyfaeText.bodySmall.copyWith(
                            color: inMonth
                                ? HyfaeColors.text
                                : HyfaeColors.textMuted,
                            fontWeight: today ? FontWeight.w700 : null,
                          ),
                        ),
                        if (dayEvents.isNotEmpty) ...[
                          const SizedBox(height: 2),
                          Row(
                            mainAxisAlignment: MainAxisAlignment.center,
                            children: [
                              Container(
                                width: 6,
                                height: 6,
                                decoration: const BoxDecoration(
                                  color: HyfaeTokens.accent,
                                  shape: BoxShape.circle,
                                ),
                              ),
                              const SizedBox(width: 3),
                              Text(
                                '${dayEvents.length}',
                                style: HyfaeText.caption.copyWith(
                                  color: HyfaeTokens.textSecondary,
                                ),
                              ),
                            ],
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              );
            },
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              HyfaeTokens.space4,
              HyfaeTokens.space4,
              HyfaeTokens.space4,
              HyfaeTokens.space2,
            ),
            child: Text(
              DateFormat.yMMMMd(locale).format(_selectedDay),
              style: HyfaeText.bodySmall.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
          for (final event in selectedEvents)
            EventCard(
              event: event,
              roleLabel: eventPersonalRoleLabel(l10n, event, self),
              onOpen: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => EventDetailsScreen(eventId: event.id),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
