import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../events/location_provider.dart';
import '../events/location_picker_screen.dart';

class PostPlaceSelection {
  const PostPlaceSelection({required this.placeTag, this.geohash});
  final String placeTag;
  final String? geohash;
}

class PlaceSelectionScreen extends ConsumerStatefulWidget {
  const PlaceSelectionScreen({super.key, this.initialTag, this.initialGeohash});

  final String? initialTag;
  final String? initialGeohash;

  @override
  ConsumerState<PlaceSelectionScreen> createState() =>
      _PlaceSelectionScreenState();
}

class _PlaceSelectionScreenState extends ConsumerState<PlaceSelectionScreen> {
  late final _place = TextEditingController(text: widget.initialTag ?? '');
  late LatLng? _point = widget.initialGeohash == null
      ? null
      : decodeGeohash(widget.initialGeohash!);
  bool _approximate = true;
  bool _locating = false;

  @override
  void dispose() {
    _place.dispose();
    super.dispose();
  }

  String? get _geohash => _point == null
      ? null
      : encodeGeohash(
          _point!.latitude,
          _point!.longitude,
          _approximate ? 5 : 7,
        );

  Future<void> _gps() async {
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

  Future<void> _map() async {
    final selection = await Navigator.of(context).push<EventLocationSelection>(
      MaterialPageRoute(
        builder: (_) => LocationPickerScreen(
          initialPoint: _point,
          approximate: _approximate,
        ),
      ),
    );
    if (selection != null && mounted) setState(() => _point = selection.point);
  }

  void _confirm() {
    final place = _place.text.trim().toLowerCase().replaceAll(
      RegExp(r'\s+'),
      '-',
    );
    if (place.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(AppLocalizations.of(context).composePlaceRequired),
        ),
      );
      return;
    }
    Navigator.of(
      context,
    ).pop(PostPlaceSelection(placeTag: place, geohash: _geohash));
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.composeAddPlace)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          TextField(
            controller: _place,
            autofocus: true,
            decoration: InputDecoration(hintText: l10n.composePlaceHint),
            onSubmitted: (_) => _confirm(),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          Wrap(
            spacing: HyfaeTokens.space2,
            children: [
              TextButton.icon(
                onPressed: _locating ? null : _gps,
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
                onPressed: _map,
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
              padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space3),
              child: Text(l10n.geohashLabel(_geohash!), style: HyfaeText.body),
            ),
          const SizedBox(height: HyfaeTokens.space3),
          FilledButton.icon(
            onPressed: _confirm,
            icon: const Icon(Icons.check),
            label: Text(l10n.eventConfirmLocation),
          ),
        ],
      ),
    );
  }
}
