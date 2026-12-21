import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'data_saver_screen.dart';

class SharingNetworkScreen extends StatelessWidget {
  const SharingNetworkScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return const Column(
      children: <Widget>[
        _SharingBandwidthCard(),
        Expanded(child: DataSaverScreen(embedded: true)),
      ],
    );
  }
}

class _SharingBandwidthCard extends ConsumerStatefulWidget {
  const _SharingBandwidthCard();

  @override
  ConsumerState<_SharingBandwidthCard> createState() =>
      _SharingBandwidthCardState();
}

class _SharingBandwidthCardState extends ConsumerState<_SharingBandwidthCard> {
  final _uploadKb = TextEditingController();
  bool _dirty = false;
  bool _busy = false;

  @override
  void dispose() {
    _uploadKb.dispose();
    super.dispose();
  }

  void _showPolicy(SharingPolicy policy) {
    if (_dirty) return;
    _uploadKb.text = policy.uploadBytesPerSecond <= 0
        ? ''
        : '${policy.uploadBytesPerSecond ~/ 1024}';
  }

  Future<void> _save(SharingPolicy policy) async {
    final l10n = AppLocalizations.of(context);
    final text = _uploadKb.text.trim();
    final kb = text.isEmpty ? 0 : int.tryParse(text) ?? -1;
    if (kb < 0) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.sharingUploadRateInvalid)));
      return;
    }
    setState(() => _busy = true);
    try {
      final saved = await ref
          .read(sharingPolicyProvider.notifier)
          .save(
            SharingPolicy(
              revision: policy.revision,
              enabled: policy.enabled,
              maxConcurrent: policy.maxConcurrent,
              perRequesterConcurrent: policy.perRequesterConcurrent,
              uploadBytesPerSecond: kb * 1024,
              rules: policy.rules,
            ),
          );
      if (!mounted) return;
      _dirty = false;
      _showPolicy(saved);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.sharingPolicySaved)));
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.sharingPolicySaveFailed('$error'))),
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _reset() async {
    final l10n = AppLocalizations.of(context);
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(l10n.sharingResetDefaults),
        content: Text(l10n.sharingResetConfirmation),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(l10n.sharingResetDefaults),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    setState(() => _busy = true);
    try {
      final saved = await ref.read(sharingPolicyProvider.notifier).reset();
      if (!mounted) return;
      _dirty = false;
      _showPolicy(saved);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.sharingResetDone)));
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.sharingPolicySaveFailed('$error'))),
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final policy = ref.watch(sharingPolicyProvider);
    return Card(
      margin: const EdgeInsets.all(HyfaeTokens.space4),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: policy.when(
          loading: () => const Center(
            child: Padding(
              padding: EdgeInsets.all(HyfaeTokens.space3),
              child: CircularProgressIndicator(),
            ),
          ),
          error: (error, _) => Column(
            children: <Widget>[
              Text(l10n.sharingError('$error')),
              OutlinedButton(
                onPressed: () =>
                    ref.read(sharingPolicyProvider.notifier).refresh(),
                child: Text(l10n.sharingRetry),
              ),
            ],
          ),
          data: (value) {
            _showPolicy(value);
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Text(l10n.sharingBandwidthTitle, style: HyfaeText.title),
                const SizedBox(height: HyfaeTokens.space1),
                Text(l10n.sharingUploadRateHint, style: HyfaeText.bodySmall),
                const SizedBox(height: HyfaeTokens.space2),
                TextField(
                  controller: _uploadKb,
                  enabled: !_busy,
                  keyboardType: TextInputType.number,
                  onChanged: (_) => _dirty = true,
                  decoration: InputDecoration(
                    labelText: l10n.sharingUploadRateKb,
                    isDense: true,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space3),
                Wrap(
                  spacing: HyfaeTokens.space2,
                  runSpacing: HyfaeTokens.space2,
                  children: <Widget>[
                    FilledButton.icon(
                      onPressed: _busy ? null : () => _save(value),
                      icon: const Icon(Icons.save_outlined),
                      label: Text(l10n.sharingSaveBandwidth),
                    ),
                    OutlinedButton.icon(
                      onPressed: _busy ? null : _reset,
                      icon: const Icon(Icons.restart_alt),
                      label: Text(l10n.sharingResetDefaults),
                    ),
                  ],
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}
