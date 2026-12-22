import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/providers/data_saver_provider.dart';
import '../../shared/widgets/async_screen_view.dart';
import '../../shared/theme/app_theme.dart';
import '../../l10n/generated/app_localizations.dart';
import 'relay_capacity_section.dart';
import 'usage_chart.dart';

/// The data & battery screen (data-saver spec): how much of this device
/// the node may spend, per condition — the metered plan's posture, the
/// battery threshold's posture, the daily cap, and the serve switch.
///
/// One policy, one screen: the engine evaluates the posture from the
/// device condition the host pushes; this screen only edits the policy.
/// A control that reads nothing back would be lying about behavior, so
/// every write round-trips through net.dataSaver.set and the screen
/// re-renders from the engine's answer.
class DataSaverScreen extends ConsumerStatefulWidget {
  const DataSaverScreen({super.key, this.embedded = false});

  /// Embedded omits only this screen's Scaffold/AppBar for the simple sharing
  /// console. The engine-backed controls and their behavior stay identical.
  final bool embedded;

  @override
  ConsumerState<DataSaverScreen> createState() => _DataSaverScreenState();
}

class _DataSaverScreenState extends ConsumerState<DataSaverScreen> {
  bool _writing = false;
  String? _error;

  Future<void> _apply(ResourcePolicy policy) async {
    setState(() {
      _writing = true;
      _error = null;
    });
    try {
      await saveDataSaverPolicy(ref.read(engineProvider), policy);
      // The set's answer IS the fresh state; re-read it so the screen
      // renders what the engine holds, never what the form guessed.
      ref.invalidate(dataSaverProvider);
    } catch (e) {
      if (mounted) setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _writing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final reading = ref.watch(dataSaverProvider);
    final body = AsyncScreenView(
      value: reading.toViewValue(),
      onRetry: () => ref.invalidate(dataSaverProvider),
      errorBuilder: (context, error) => l10n.dataSaverUnavailable,
      data: (context, r) => _PolicyForm(
        reading: r,
        writing: _writing,
        error: _error,
        onApply: _apply,
      ),
    );
    if (widget.embedded) return body;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.dataSaverTitle)),
      body: body,
    );
  }
}

class _PolicyForm extends StatelessWidget {
  const _PolicyForm({
    required this.reading,
    required this.writing,
    required this.error,
    required this.onApply,
  });

  final DataSaverReading reading;
  final bool writing;
  final String? error;
  final ValueChanged<ResourcePolicy> onApply;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final policy = reading.policy;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            HyfaeTokens.space4,
            HyfaeTokens.space4,
            HyfaeTokens.space4,
            0,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(l10n.dataSaverIntro, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space2),
              _UsageRow(reading: reading),
            ],
          ),
        ),
        _PostureSection(
          title: l10n.dataSaverMeteredTitle,
          subtitle: l10n.dataSaverMeteredSubtitle,
          value: policy.meteredPosture,
          enabled: !writing,
          onChanged: (p) => onApply(
            ResourcePolicy(
              meteredPosture: p,
              unmeteredPosture: policy.unmeteredPosture,
              batteryPosture: policy.batteryPosture,
              batteryThresholdPct: policy.batteryThresholdPct,
              dailyCapBytes: policy.dailyCapBytes,
              relayCapacity: policy.relayCapacity,
              serveParticipation: policy.serveParticipation,
            ),
          ),
        ),
        _BatterySection(policy: policy, writing: writing, onApply: onApply),
        _CapSection(
          policy: policy,
          writing: writing,
          reading: reading,
          onApply: onApply,
        ),
        RelayCapacitySection(
          policy: policy,
          reading: reading,
          writing: writing,
          onApply: onApply,
        ),
        _ServeSwitch(policy: policy, writing: writing, onApply: onApply),
        if (error != null)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space4,
              vertical: HyfaeTokens.space2,
            ),
            child: Text(
              error!,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.red),
            ),
          ),
      ],
    );
  }
}

/// Today's spend row: the honest number, or nothing when no meter is
/// installed (no cap configured — the row then says what the cap field
/// already implies).
class _UsageRow extends StatelessWidget {
  const _UsageRow({required this.reading});

  final DataSaverReading reading;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final hasUsage = reading.usedBytes >= 0;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          hasUsage
              ? '${l10n.dataSaverUsageToday} ${formatDailyUsage(reading.usedBytes, capBytes: reading.policy.dailyCapBytes)}'
              : l10n.dataSaverNoCap,
          style: HyfaeText.label,
        ),
        if (reading.hourly.isNotEmpty) ...<Widget>[
          const SizedBox(height: HyfaeTokens.space3),
          UsageChart(buckets: reading.hourly),
        ],
      ],
    );
  }
}

/// The shared posture picker: three choices, the engine's vocabulary,
/// one segmented control per condition. The labels come from l10n so a
/// translation cannot drift from the wire values they name.
class _PostureSection extends StatelessWidget {
  const _PostureSection({
    required this.title,
    required this.subtitle,
    required this.value,
    required this.enabled,
    required this.onChanged,
  });

  final String title;
  final String subtitle;
  final int value;
  final bool enabled;
  final ValueChanged<int> onChanged;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        0,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(title, style: HyfaeText.heading),
          const SizedBox(height: HyfaeTokens.space1),
          Text(subtitle, style: HyfaeText.bodySmall),
          const SizedBox(height: HyfaeTokens.space2),
          SegmentedButton<int>(
            style: ButtonStyle(
              foregroundColor: WidgetStateProperty.resolveWith((states) {
                return states.contains(WidgetState.selected)
                    ? HyfaeColors.bg
                    : HyfaeColors.textDim;
              }),
              textStyle: const WidgetStatePropertyAll(HyfaeText.caption),
            ),
            segments: <ButtonSegment<int>>[
              ButtonSegment<int>(
                value: postureFull,
                label: Text(l10n.dataSaverPostureFull),
              ),
              ButtonSegment<int>(
                value: postureMaintenanceOff,
                label: Text(l10n.dataSaverPostureServeOnly),
              ),
              ButtonSegment<int>(
                value: postureQuiet,
                label: Text(l10n.dataSaverPostureQuiet),
              ),
            ],
            selected: <int>{value},
            onSelectionChanged: enabled
                ? (Set<int> selection) => onChanged(selection.single)
                : null,
          ),
        ],
      ),
    );
  }
}

class _BatterySection extends StatelessWidget {
  const _BatterySection({
    required this.policy,
    required this.writing,
    required this.onApply,
  });

  final ResourcePolicy policy;
  final bool writing;
  final ValueChanged<ResourcePolicy> onApply;

  ResourcePolicy _with({int? posture, int? threshold}) => ResourcePolicy(
    meteredPosture: policy.meteredPosture,
    unmeteredPosture: policy.unmeteredPosture,
    batteryPosture: posture ?? policy.batteryPosture,
    batteryThresholdPct: threshold ?? policy.batteryThresholdPct,
    dailyCapBytes: policy.dailyCapBytes,
    relayCapacity: policy.relayCapacity,
    serveParticipation: policy.serveParticipation,
  );

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final armed = policy.batteryThresholdPct > 0;
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        0,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.dataSaverBatteryTitle, style: HyfaeText.heading),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.dataSaverBatterySubtitle, style: HyfaeText.bodySmall),
          const SizedBox(height: HyfaeTokens.space2),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.dataSaverBatteryRule, style: HyfaeText.body),
            value: armed,
            onChanged: writing
                ? null
                : (bool on) => onApply(
                    on
                        ? _with(posture: postureMaintenanceOff, threshold: 30)
                        : _with(threshold: 0),
                  ),
          ),
          if (armed) ...<Widget>[
            Text(
              l10n.dataSaverBatteryThreshold(policy.batteryThresholdPct),
              style: HyfaeText.caption,
            ),
            Slider(
              value: policy.batteryThresholdPct.toDouble(),
              min: 10,
              max: 50,
              divisions: 8,
              label: '${policy.batteryThresholdPct}%',
              onChanged: writing
                  ? null
                  : (double v) => onApply(_with(threshold: v.round())),
            ),
            SegmentedButton<int>(
              segments: <ButtonSegment<int>>[
                ButtonSegment<int>(
                  value: postureMaintenanceOff,
                  label: Text(
                    l10n.dataSaverPostureServeOnly,
                    style: HyfaeText.caption,
                  ),
                ),
                ButtonSegment<int>(
                  value: postureQuiet,
                  label: Text(
                    l10n.dataSaverPostureQuiet,
                    style: HyfaeText.caption,
                  ),
                ),
              ],
              selected: <int>{
                policy.batteryPosture == postureQuiet
                    ? postureQuiet
                    : postureMaintenanceOff,
              },
              onSelectionChanged: writing
                  ? null
                  : (Set<int> selection) =>
                        onApply(_with(posture: selection.single)),
            ),
          ],
        ],
      ),
    );
  }
}

class _CapSection extends StatefulWidget {
  const _CapSection({
    required this.policy,
    required this.writing,
    required this.reading,
    required this.onApply,
  });

  final ResourcePolicy policy;
  final bool writing;
  final DataSaverReading reading;
  final ValueChanged<ResourcePolicy> onApply;

  @override
  State<_CapSection> createState() => _CapSectionState();
}

class _CapSectionState extends State<_CapSection> {
  late final TextEditingController _controller = TextEditingController(
    text: capToMb(widget.policy.dailyCapBytes) == 0
        ? ''
        : '${capToMb(widget.policy.dailyCapBytes)}',
  );

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _commit(String text) {
    final mb = int.tryParse(text.trim()) ?? 0;
    widget.onApply(
      ResourcePolicy(
        meteredPosture: widget.policy.meteredPosture,
        unmeteredPosture: widget.policy.unmeteredPosture,
        batteryPosture: widget.policy.batteryPosture,
        batteryThresholdPct: widget.policy.batteryThresholdPct,
        dailyCapBytes: mbToCap(mb),
        relayCapacity: widget.policy.relayCapacity,
        serveParticipation: widget.policy.serveParticipation,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        0,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.dataSaverCapTitle, style: HyfaeText.heading),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.dataSaverCapSubtitle, style: HyfaeText.bodySmall),
          const SizedBox(height: HyfaeTokens.space2),
          TextField(
            controller: _controller,
            keyboardType: TextInputType.number,
            enabled: !widget.writing,
            decoration: InputDecoration(
              hintText: l10n.dataSaverCapHint,
              suffixText: 'MB',
              isDense: true,
            ),
            onSubmitted: _commit,
          ),
        ],
      ),
    );
  }
}

class _ServeSwitch extends StatelessWidget {
  const _ServeSwitch({
    required this.policy,
    required this.writing,
    required this.onApply,
  });

  final ResourcePolicy policy;
  final bool writing;
  final ValueChanged<ResourcePolicy> onApply;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space2,
        HyfaeTokens.space4,
        0,
      ),
      child: SwitchListTile(
        contentPadding: EdgeInsets.zero,
        title: Text(l10n.dataSaverServeTitle, style: HyfaeText.body),
        subtitle: Text(l10n.dataSaverServeSubtitle, style: HyfaeText.bodySmall),
        value: policy.serveParticipation,
        onChanged: writing
            ? null
            : (bool on) => onApply(
                ResourcePolicy(
                  meteredPosture: policy.meteredPosture,
                  unmeteredPosture: policy.unmeteredPosture,
                  batteryPosture: policy.batteryPosture,
                  batteryThresholdPct: policy.batteryThresholdPct,
                  dailyCapBytes: policy.dailyCapBytes,
                  relayCapacity: policy.relayCapacity,
                  serveParticipation: on,
                ),
              ),
      ),
    );
  }
}
