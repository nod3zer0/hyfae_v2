import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/data_saver_provider.dart';
import '../../shared/theme/app_theme.dart';

class RelayCapacitySection extends StatelessWidget {
  const RelayCapacitySection({
    super.key,
    required this.policy,
    required this.reading,
    required this.writing,
    required this.onApply,
  });

  final ResourcePolicy policy;
  final DataSaverReading reading;
  final bool writing;
  final ValueChanged<ResourcePolicy> onApply;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final health = reading.relayCapacity;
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
          Text(l10n.resourceRelayCapacityTitle, style: HyfaeText.heading),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.resourceRelayCapacitySubtitle, style: HyfaeText.bodySmall),
          const SizedBox(height: HyfaeTokens.space2),
          DropdownButtonFormField<int>(
            initialValue: policy.relayCapacity,
            decoration: const InputDecoration(isDense: true),
            items: <DropdownMenuItem<int>>[
              DropdownMenuItem<int>(
                value: 0,
                child: Text(l10n.resourceRelayCapacityAutomatic),
              ),
              for (final capacity in <int>[4, 8, 16, 24, 32, 64])
                DropdownMenuItem<int>(
                  value: capacity,
                  child: Text('$capacity'),
                ),
            ],
            onChanged: writing
                ? null
                : (value) {
                    if (value == null) return;
                    onApply(
                      ResourcePolicy(
                        meteredPosture: policy.meteredPosture,
                        unmeteredPosture: policy.unmeteredPosture,
                        batteryPosture: policy.batteryPosture,
                        batteryThresholdPct: policy.batteryThresholdPct,
                        dailyCapBytes: policy.dailyCapBytes,
                        relayCapacity: value,
                        serveParticipation: policy.serveParticipation,
                      ),
                    );
                  },
          ),
          if (health.limit > 0) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              l10n.resourceRelayCapacityCurrent(health.active, health.limit),
              style: HyfaeText.caption,
            ),
            if (health.reduced)
              Text(
                l10n.resourceRelayCapacityReduced,
                style: HyfaeText.caption.copyWith(color: HyfaeTokens.amber),
              ),
          ],
        ],
      ),
    );
  }
}
