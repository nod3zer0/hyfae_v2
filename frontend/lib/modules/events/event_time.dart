import 'package:flutter/material.dart';

import '../../shared/models/local_event.dart';

String formatLocalEventTime(BuildContext context, LocalEvent event) {
  final localizations = MaterialLocalizations.of(context);
  final start = event.startTime;
  String dateTime(DateTime value) =>
      '${localizations.formatMediumDate(value)} · '
      '${localizations.formatTimeOfDay(TimeOfDay.fromDateTime(value))}';
  final end = event.endTime;
  if (end == null) return dateTime(start);
  final sameDay =
      start.year == end.year &&
      start.month == end.month &&
      start.day == end.day;
  if (sameDay) {
    return '${localizations.formatMediumDate(start)} · '
        '${localizations.formatTimeOfDay(TimeOfDay.fromDateTime(start))}'
        '–${localizations.formatTimeOfDay(TimeOfDay.fromDateTime(end))}';
  }
  return '${dateTime(start)} → ${dateTime(end)}';
}
