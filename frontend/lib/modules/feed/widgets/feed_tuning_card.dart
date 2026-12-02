import 'package:flutter/material.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../feed_tuning_provider.dart';

/// One in-feed tuning prompt (feed tailoring): an occasional QUESTION
/// the feed asks about itself — never a silent adjustment. Both
/// answers are recorded so the same tag+kind never repeats, and the
/// affirmative actions are the visible mechanisms themselves: "Add to
/// Home" pins (one editable subscription list), "Show less" decays
/// the interest weight (ordering only — content never leaves All;
/// filter, not gate).
class FeedTuningCard extends StatelessWidget {
  const FeedTuningCard({
    super.key,
    required this.prompt,
    required this.onAnswer,
  });

  final FeedTuningPrompt prompt;

  /// Answers the prompt: (prompt, positive). The provider does the
  /// pin or the decay and records the answer.
  final void Function(FeedTuningPrompt prompt, bool positive) onAnswer;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool subscribe = prompt.kind == FeedTuningKind.subscribe;
    return Container(
      margin: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space2,
        vertical: HyfaeTokens.space1,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.spore,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Row(
        children: <Widget>[
          Icon(
            subscribe ? Icons.tune : Icons.visibility_off_outlined,
            size: 16,
            color: HyfaeTokens.textSecondary,
          ),
          const SizedBox(width: HyfaeTokens.space3),
          Expanded(
            child: Text(
              subscribe
                  ? l10n.feedTuningSubscribeBody(prompt.tag)
                  : l10n.feedTuningLessBody(prompt.tag),
              // The question the app is asking, on the spore fill: the
              // secondary tier measures 3.39 there, which clears the 3:1
              // bar this card's ICON has to clear and not the 4.5 bar its
              // TEXT has to clear. A question the user answers with a tap
              // is read or it is not asked.
              style: HyfaeText.body,
            ),
          ),
          const SizedBox(width: HyfaeTokens.space2),
          TextButton(
            onPressed: () => onAnswer(prompt, true),
            child: Text(
              subscribe ? l10n.feedTuningAddToHome : l10n.feedTuningShowLess,
            ),
          ),
          TextButton(
            onPressed: () => onAnswer(prompt, false),
            child: Text(l10n.feedTuningNotNow),
          ),
        ],
      ),
    );
  }
}
