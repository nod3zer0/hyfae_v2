import 'dart:async';

import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';

/// One-time, device-local explanation of the two rating axes. Seen is stored
/// on the first open, not only on dismissal: opening and closing the panel is
/// enough to keep this help from becoming a recurring interruption.
class CompassEducation extends StatefulWidget {
  const CompassEducation({super.key});

  @visibleForTesting
  static const String storageKey = 'compass_education_seen';

  @override
  State<CompassEducation> createState() => _CompassEducationState();
}

class _CompassEducationState extends State<CompassEducation> {
  bool _visible = false;

  @override
  void initState() {
    super.initState();
    unawaited(_recordFirstOpen());
  }

  Future<void> _recordFirstOpen() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      if (prefs.getBool(CompassEducation.storageKey) ?? false) return;
      await prefs.setBool(CompassEducation.storageKey, true);
      if (mounted) setState(() => _visible = true);
    } catch (error) {
      // A preference failure must not hide the explanation when it is most
      // needed. It may repeat on a later open, which is the honest degraded
      // behavior when this device cannot persist the seen flag.
      debugPrint('compass education preference failed: $error');
      if (mounted) setState(() => _visible = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!_visible) return const SizedBox.shrink();
    final l10n = AppLocalizations.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.spore,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.compassEducationAgreement, style: HyfaeText.body),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.compassEducationQuality, style: HyfaeText.body),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.compassEducationExample, style: HyfaeText.body),
          Align(
            alignment: Alignment.centerRight,
            child: TextButton(
              onPressed: () => setState(() => _visible = false),
              child: Text(l10n.compassEducationDismiss),
            ),
          ),
        ],
      ),
    );
  }
}
