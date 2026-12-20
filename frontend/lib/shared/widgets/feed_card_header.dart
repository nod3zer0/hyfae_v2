import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';
import 'relative_timestamp.dart';

/// Shared author header for ordinary and circle feed cards. The host supplies
/// its live avatar and name widgets; layout, timestamp, and language are shared.
class FeedCardHeader extends StatelessWidget {
  const FeedCardHeader({
    super.key,
    required this.avatar,
    required this.name,
    required this.timestamp,
    this.language,
    this.languageDetected = false,
    this.onAuthorTap,
    this.trailing = const [],
  });

  final Widget avatar;
  final Widget name;
  final DateTime timestamp;
  final String? language;
  final bool languageDetected;
  final VoidCallback? onAuthorTap;
  final List<Widget> trailing;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Row(
      children: [
        InkWell(onTap: onAuthorTap, child: avatar),
        const SizedBox(width: 8),
        Expanded(
          child: InkWell(
            onTap: onAuthorTap,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                name,
                RelativeTimestamp(
                  when: timestamp,
                  style: HyfaeText.caption,
                  compact: true,
                ),
                if (language case final String code) ...[
                  const SizedBox(width: 6),
                  Tooltip(
                    message: languageDetected
                        ? l10n.postLanguageDetectedSemantics(code)
                        : l10n.postLanguageSemantics(code),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 4,
                        vertical: 1,
                      ),
                      decoration: BoxDecoration(
                        color: HyfaeColors.spore,
                        borderRadius: BorderRadius.circular(3),
                        border: Border.all(
                          color: HyfaeColors.border,
                          width: 0.5,
                        ),
                      ),
                      child: Text(
                        code.toUpperCase(),
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.textPrimary,
                          letterSpacing: 0.5,
                        ),
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
        ...trailing,
      ],
    );
  }
}
