import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/providers/media_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/image_attachments.dart';
import '../../shared/widgets/tag_selection_field.dart';
import '../../shared/models/local_event.dart';
import '../feed/home_feed_provider.dart';
import 'location_provider.dart';
import 'location_picker_screen.dart';

class EventCreateScreen extends ConsumerStatefulWidget {
  const EventCreateScreen({super.key, this.initialEvent, this.imageController});

  final LocalEvent? initialEvent;
  final ImageAttachmentsController? imageController;

  @override
  ConsumerState<EventCreateScreen> createState() => _EventCreateScreenState();
}

class _EventCreateScreenState extends ConsumerState<EventCreateScreen> {
  final _title = TextEditingController();
  final _description = TextEditingController();
  final _location = TextEditingController();
  final _place = TextEditingController();
  final List<String> _tags = [];
  LatLng? _point;
  bool _approximate = true;
  bool _locating = false;
  late DateTime _start;
  DateTime? _end;
  bool _saving = false;
  String? _error;
  late final bool _ownsImageController = widget.imageController == null;
  late final ImageAttachmentsController _images =
      widget.imageController ??
      ImageAttachmentsController(
        initial: widget.initialEvent?.media ?? const [],
      );

  @override
  void initState() {
    super.initState();
    final initial = widget.initialEvent;
    if (initial != null) {
      _title.text = initial.title;
      _description.text = initial.description;
      _location.text = initial.locations.join(' · ');
      _place.text = initial.placeTag;
      _tags.addAll(initial.tags.where((tag) => tag != initial.placeTag));
      _start = initial.startTime;
      _end = initial.endTime;
      if (initial.geohash.isNotEmpty) {
        _point = decodeGeohash(initial.geohash);
        _approximate = initial.geohash.length <= 5;
      }
      return;
    }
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
    if (_ownsImageController) _images.dispose();
    super.dispose();
  }

  String? get _geohash {
    final point = _point;
    if (point == null) return null;
    return encodeGeohash(point.latitude, point.longitude, _approximate ? 5 : 7);
  }

  Future<void> _useGps() async {
    if (_locating) return;
    setState(() => _locating = true);
    try {
      final point = await ref.read(currentLocationProvider)();
      if (mounted) setState(() => _point = point);
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(AppLocalizations.of(context).eventLocationFailed),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _locating = false);
    }
  }

  Future<void> _chooseOnMap() async {
    final selection = await Navigator.of(context).push<EventLocationSelection>(
      MaterialPageRoute(
        builder: (_) => LocationPickerScreen(
          initialPoint: _point,
          approximate: _approximate,
        ),
      ),
    );
    if (selection != null && mounted) {
      setState(() => _point = selection.point);
    }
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
      final media = await _images.upload(ref.read(mediaPlaneProvider));
      await EventService.create(
        ref.read(engineProvider),
        d: widget.initialEvent?.d,
        title: _title.text,
        description: _description.text,
        media: media,
        location: _location.text,
        geohash: _geohash,
        placeTag: _place.text,
        tags: _tags,
        start: _start.millisecondsSinceEpoch ~/ 1000,
        end: _end == null ? null : _end!.millisecondsSinceEpoch ~/ 1000,
      );
      ref.invalidate(eventsProvider);
      ref.invalidate(agendaProvider);
      ref.invalidate(homeFeedProvider);
      final edited = widget.initialEvent;
      if (edited != null) {
        ref.invalidate(eventDetailsProvider(edited.id));
        ref.invalidate(eventDetailsProvider(edited.coordinate));
      }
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
      appBar: AppBar(
        title: Text(
          widget.initialEvent == null
              ? l10n.eventCreateTitle
              : l10n.eventEditTitle,
        ),
      ),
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
          ImageAttachmentField(controller: _images, enabled: !_saving),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _location,
            decoration: InputDecoration(labelText: l10n.eventLocationLabel),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Wrap(
            spacing: HyfaeTokens.space2,
            children: [
              TextButton.icon(
                onPressed: _locating ? null : _useGps,
                icon: _locating
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.my_location),
                label: Text(l10n.eventUseGps),
              ),
              TextButton.icon(
                onPressed: _chooseOnMap,
                icon: const Icon(Icons.map_outlined),
                label: Text(l10n.eventChooseMap),
              ),
            ],
          ),
          SegmentedButton<bool>(
            segments: [
              ButtonSegment(
                value: true,
                label: Text(l10n.eventApproximate),
                icon: const Icon(Icons.location_searching),
              ),
              ButtonSegment(
                value: false,
                label: Text(l10n.eventPrecise),
                icon: const Icon(Icons.location_pin),
              ),
            ],
            selected: {_approximate},
            onSelectionChanged: (selection) =>
                setState(() => _approximate = selection.first),
          ),
          if (_geohash != null)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space2),
              child: Text(
                l10n.eventGeohashPrecision(
                  _geohash!,
                  _approximate ? l10n.eventApproximate : l10n.eventPrecise,
                ),
                style: HyfaeText.caption,
              ),
            ),
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _place,
            decoration: InputDecoration(labelText: l10n.eventPlaceTagLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          TagSelectionField(
            key: const ValueKey('event-tag-selector'),
            selectedTags: _tags,
            onChanged: (tags) => setState(() {
              _tags
                ..clear()
                ..addAll(tags);
            }),
            addButtonLabel: l10n.composeAddTagsButton,
            searchHint: l10n.composeTagSearchHint,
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
            label: Text(
              widget.initialEvent == null ? l10n.eventPublish : l10n.eventSave,
            ),
          ),
        ],
      ),
    );
  }
}
