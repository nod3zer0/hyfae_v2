import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'location_picker_screen.dart';

class ProximityAlertsScreen extends ConsumerWidget {
  const ProximityAlertsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final alerts = ref.watch(proximityAlertsProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.eventsProximityAlerts)),
      body: alerts.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: CopyableErrorText(error.toString())),
        data: (rows) => rows.isEmpty
            ? Center(child: Text(l10n.eventsNoProximityAlerts))
            : ListView.builder(
                itemCount: rows.length,
                itemBuilder: (context, index) {
                  final alert = rows[index];
                  return ListTile(
                    leading: const Icon(Icons.notifications_active_outlined),
                    title: Text(alert.name),
                    subtitle: Text(
                      '${alert.geohash} · ${l10n.eventsRadiusKm((alert.radiusMeters / 1000).round())}',
                    ),
                    trailing: IconButton(
                      tooltip: l10n.commonDelete,
                      icon: const Icon(Icons.delete_outline),
                      onPressed: () async {
                        try {
                          await EventService.deleteProximityAlert(
                            ref.read(engineProvider),
                            alert.id,
                          );
                          ref.invalidate(proximityAlertsProvider);
                        } catch (error) {
                          if (context.mounted) {
                            ScaffoldMessenger.of(context).showSnackBar(
                              SnackBar(content: Text(error.toString())),
                            );
                          }
                        }
                      },
                    ),
                  );
                },
              ),
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () async {
          await Navigator.of(context).push<void>(
            MaterialPageRoute(builder: (_) => const ProximityAlertEditScreen()),
          );
          ref.invalidate(proximityAlertsProvider);
        },
        icon: const Icon(Icons.add),
        label: Text(l10n.eventsCreateProximityAlert),
      ),
    );
  }
}

class ProximityAlertEditScreen extends ConsumerStatefulWidget {
  const ProximityAlertEditScreen({
    super.key,
    this.initialGeohash = '',
    this.initialRadiusMeters = 25000,
  });

  final String initialGeohash;
  final int initialRadiusMeters;

  @override
  ConsumerState<ProximityAlertEditScreen> createState() =>
      _ProximityAlertEditScreenState();
}

class _ProximityAlertEditScreenState
    extends ConsumerState<ProximityAlertEditScreen> {
  final _name = TextEditingController();
  late String _geohash = widget.initialGeohash;
  late int _radius = widget.initialRadiusMeters;
  bool _saving = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _chooseLocation() async {
    final selection = await Navigator.of(context).push<EventLocationSelection>(
      MaterialPageRoute(builder: (_) => const LocationPickerScreen()),
    );
    if (selection != null && mounted) {
      setState(() => _geohash = selection.geohash);
    }
  }

  Future<void> _save() async {
    final l10n = AppLocalizations.of(context);
    if (_geohash.isEmpty) {
      setState(() => _error = l10n.eventsAlertLocationRequired);
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await EventService.setProximityAlert(
        ref.read(engineProvider),
        name: _name.text,
        geohash: _geohash,
        radiusMeters: _radius,
      );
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
      appBar: AppBar(title: Text(l10n.eventsCreateProximityAlert)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          TextField(
            controller: _name,
            decoration: InputDecoration(labelText: l10n.eventsAlertNameLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          OutlinedButton.icon(
            onPressed: _saving ? null : _chooseLocation,
            icon: const Icon(Icons.map_outlined),
            label: Text(l10n.eventsChooseLocation),
          ),
          if (_geohash.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space2),
              child: Text(
                l10n.geohashLabel(_geohash),
                style: HyfaeText.bodySmall,
              ),
            ),
          const SizedBox(height: HyfaeTokens.space3),
          DropdownButtonFormField<int>(
            initialValue: _radius,
            decoration: InputDecoration(labelText: l10n.eventsRadiusLabel),
            items: [
              for (final km in [1, 5, 25, 100, 250])
                DropdownMenuItem(
                  value: km * 1000,
                  child: Text(l10n.eventsRadiusKm(km)),
                ),
            ],
            onChanged: _saving
                ? null
                : (value) => setState(() => _radius = value ?? _radius),
          ),
          const SizedBox(height: HyfaeTokens.space4),
          if (_error != null) ...[
            CopyableErrorText(_error!),
            const SizedBox(height: HyfaeTokens.space3),
          ],
          FilledButton.icon(
            onPressed: _saving ? null : _save,
            icon: const Icon(Icons.notifications_active_outlined),
            label: Text(l10n.eventsCreateProximityAlert),
          ),
        ],
      ),
    );
  }
}
