import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';

class EventCreateScreen extends ConsumerStatefulWidget {
  const EventCreateScreen({super.key});

  @override
  ConsumerState<EventCreateScreen> createState() => _EventCreateScreenState();
}

class _EventCreateScreenState extends ConsumerState<EventCreateScreen> {
  final _title = TextEditingController();
  final _description = TextEditingController();
  final _location = TextEditingController();
  final _place = TextEditingController();
  final _tags = TextEditingController();
  late DateTime _start;
  DateTime? _end;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final tomorrow = DateTime.now().add(const Duration(days: 1));
    _start = DateTime(tomorrow.year, tomorrow.month, tomorrow.day, 18);
    _end = _start.add(const Duration(hours: 2));
  }

  @override
  void dispose() {
    _title.dispose();
    _description.dispose();
    _location.dispose();
    _place.dispose();
    _tags.dispose();
    super.dispose();
  }

  Future<void> _pickTime(bool start) async {
    final current = start
        ? _start
        : _end ?? _start.add(const Duration(hours: 1));
    final date = await showDatePicker(
      context: context,
      initialDate: current,
      firstDate: DateTime.now().subtract(const Duration(days: 365)),
      lastDate: DateTime.now().add(const Duration(days: 365 * 5)),
    );
    if (date == null || !mounted) return;
    final time = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(current),
    );
    if (time == null || !mounted) return;
    final selected = DateTime(
      date.year,
      date.month,
      date.day,
      time.hour,
      time.minute,
    );
    setState(() {
      if (start) {
        _start = selected;
        if (_end != null && !_end!.isAfter(_start)) {
          _end = _start.add(const Duration(hours: 2));
        }
      } else {
        _end = selected;
      }
    });
  }

  String _timeLabel(DateTime value) {
    final localizations = MaterialLocalizations.of(context);
    return '${localizations.formatMediumDate(value)} · '
        '${localizations.formatTimeOfDay(TimeOfDay.fromDateTime(value))}';
  }

  Future<void> _submit() async {
    final l10n = AppLocalizations.of(context);
    if (_title.text.trim().isEmpty || _place.text.trim().isEmpty) {
      setState(() => _error = l10n.eventRequiredFields);
      return;
    }
    if (_end != null && !_end!.isAfter(_start)) {
      setState(() => _error = l10n.eventEndBeforeStart);
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final tags = _tags.text
          .split(',')
          .map((tag) => tag.trim())
          .where((tag) => tag.isNotEmpty)
          .toList(growable: false);
      await EventService.create(
        ref.read(engineProvider),
        title: _title.text,
        description: _description.text,
        location: _location.text,
        placeTag: _place.text,
        tags: tags,
        start: _start.millisecondsSinceEpoch ~/ 1000,
        end: _end == null ? null : _end!.millisecondsSinceEpoch ~/ 1000,
      );
      ref.invalidate(eventsProvider);
      if (mounted) Navigator.of(context).pop(true);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.eventCreateTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          TextField(
            controller: _title,
            decoration: InputDecoration(labelText: l10n.eventTitleLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _description,
            minLines: 3,
            maxLines: 6,
            decoration: InputDecoration(labelText: l10n.eventDescriptionLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _location,
            decoration: InputDecoration(labelText: l10n.eventLocationLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _place,
            decoration: InputDecoration(labelText: l10n.eventPlaceTagLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _tags,
            decoration: InputDecoration(labelText: l10n.eventTagsLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.schedule),
            title: Text(l10n.eventStart),
            subtitle: Text(_timeLabel(_start)),
            onTap: () => _pickTime(true),
          ),
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.schedule_send),
            title: Text(l10n.eventEnd),
            subtitle: Text(_end == null ? '—' : _timeLabel(_end!)),
            trailing: _end == null
                ? null
                : IconButton(
                    tooltip: l10n.eventClearEnd,
                    icon: const Icon(Icons.close),
                    onPressed: () => setState(() => _end = null),
                  ),
            onTap: () => _pickTime(false),
          ),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: HyfaeTokens.space3),
              child: CopyableErrorText(_error!),
            ),
          FilledButton.icon(
            onPressed: _saving ? null : _submit,
            icon: const Icon(Icons.publish),
            label: Text(l10n.eventPublish),
          ),
        ],
      ),
    );
  }
}
