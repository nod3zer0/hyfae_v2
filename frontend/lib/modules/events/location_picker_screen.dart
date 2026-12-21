import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:latlong2/latlong.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'location_provider.dart';

class EventLocationSelection {
  const EventLocationSelection({required this.point, required this.geohash});
  final LatLng point;
  final String geohash;
}

class LocationPickerScreen extends StatefulWidget {
  const LocationPickerScreen({
    super.key,
    this.initialPoint,
    this.approximate = true,
  });

  final LatLng? initialPoint;
  final bool approximate;

  @override
  State<LocationPickerScreen> createState() => _LocationPickerScreenState();
}

class _LocationPickerScreenState extends State<LocationPickerScreen> {
  late LatLng _point = widget.initialPoint ?? const LatLng(50.0755, 14.4378);
  late final bool _approximate = widget.approximate;

  @override
  void initState() {
    super.initState();
    BuiltInMapCachingProvider.getOrCreateInstance(
      overrideFreshAge: const Duration(days: 7),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final geohash = encodeGeohash(
      _point.latitude,
      _point.longitude,
      _approximate ? 5 : 7,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.eventChooseMap)),
      body: Column(
        children: [
          Expanded(
            child: FlutterMap(
              options: MapOptions(
                initialCenter: _point,
                initialZoom: _approximate ? 11 : 15,
                onTap: (_, point) => setState(() => _point = point),
              ),
              children: [
                TileLayer(
                  urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                  userAgentPackageName: 'hyfae',
                  tileProvider: NetworkTileProvider(),
                ),
                MarkerLayer(
                  markers: [
                    Marker(
                      point: _point,
                      width: 44,
                      height: 44,
                      child: const Icon(
                        Icons.location_pin,
                        size: 42,
                        color: HyfaeTokens.accent,
                      ),
                    ),
                  ],
                ),
                SafeArea(
                  child: ExpandableAttributionLayer(
                    initialExpansionDuration: null,
                    forceInitialExpansionDurationElapse: false,
                    expandedBuilder: (_) =>
                        const Text('© OpenStreetMap contributors'),
                  ),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(l10n.geohashLabel(geohash), style: HyfaeText.body),
                const SizedBox(height: HyfaeTokens.space3),
                FilledButton.icon(
                  onPressed: () => Navigator.of(context).pop(
                    EventLocationSelection(point: _point, geohash: geohash),
                  ),
                  icon: const Icon(Icons.check),
                  label: Text(l10n.eventConfirmLocation),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
