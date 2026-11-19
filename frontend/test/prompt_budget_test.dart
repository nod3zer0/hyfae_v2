import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/providers/post_labels_provider.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;

import 'localized_app_harness.dart';

const String _flagger =
    '2222222222222222222222222222222222222222222222222222222222222222';

// Moderation ticket 11: the per-flagger prompt budget. A flagger past
// three surfaced prompt rows renders the compact roster pointer instead
// of one more interactive question.
class _SeededBudget extends PromptFlagBudget {
  @override
  Map<String, int> build() => <String, int>{
    _flagger: promptFlagBudgetPerFlagger,
  };
}

Post _post() => Post(
  id: 'post-1',
  author: const Profile(pubkey: 'author-pubkey', nickname: 'Author'),
  content: 'A post',
  timestamp: DateTime.utc(2026),
);

void main() {
  test('budget notifier counts per flagger and rebuilds stay counted', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final PromptFlagCounted counted = container.read(
      promptFlagCountedProvider.notifier,
    );
    final PromptFlagBudget budget = container.read(
      promptFlagBudgetProvider.notifier,
    );
    for (final String key in <String>['p1|x', 'p2|x', 'p3|x']) {
      counted.mark(key);
      budget.count('x');
    }
    expect(budget.surfaced('x'), promptFlagBudgetPerFlagger);
    counted.mark('p4|x');
    budget.count('x');
    expect(budget.surfaced('x'), promptFlagBudgetPerFlagger + 1);
    // A rebuild of an already-counted surface must not double-count.
    expect(counted.counted('p1|x'), isTrue);
  });

  testWidgets(
    'a flagger over budget renders the roster pointer, not another question',
    (WidgetTester tester) async {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        const Locale('en'),
      );
      await pumpLocalizedApp(
        tester,
        Scaffold(body: TwitterPostCard(post: _post())),
        responses: <String, Map<String, Object?>>{
          'profile.get': <String, Object?>{'name': 'Author'},
          'moderation.postLabelsBatch': <String, Object?>{
            'posts': <Object>[
              <String, Object?>{
                'postId': 'post-1',
                'trusted': <Object?>[],
                'untrusted': <Object?>[
                  <String, Object?>{
                    'PostID': 'post-1',
                    'LabelerPubkey': _flagger,
                    'Namespace': 'ugc',
                    'Value': 'spam',
                    'flaggerTrust': 0.4,
                    'weight': 0.5,
                  },
                ],
                'applied': <Object?>[],
                'prompt': <Object?>[
                  <String, Object?>{
                    'namespace': 'ugc',
                    'value': 'spam',
                    'tally': 0.6,
                    'flagCount': 1,
                    'selfLabel': false,
                    'disagreeCount': 0,
                  },
                ],
              },
            ],
            'effectsEnabled': true,
          },
          'moderation.postLabels': <String, Object?>{
            'trusted': <Object?>[],
            'untrusted': <Object?>[
              <String, Object?>{
                'PostID': 'post-1',
                'LabelerPubkey': _flagger,
                'Namespace': 'ugc',
                'Value': 'spam',
                'flaggerTrust': 0.4,
                'weight': 0.5,
              },
            ],
            'applied': <Object?>[],
            'prompt': <Object?>[
              <String, Object?>{
                'namespace': 'ugc',
                'value': 'spam',
                'tally': 0.6,
                'flagCount': 1,
                'selfLabel': false,
                'disagreeCount': 0,
              },
            ],
            'effectsEnabled': true,
          },
        },
        overrides: <Override>[
          promptFlagBudgetProvider.overrideWith(_SeededBudget.new),
        ],
      );
      await tester.pumpAndSettle();

      // The aggregate pointer replaces the interactive question.
      expect(
        find.text(
          l10n.postFlagPromptBudgetSummary(1, npub.shortPubkey(_flagger)),
        ),
        findsOneWidget,
      );
      expect(find.text(l10n.postFlagAgree), findsNothing);
      expect(find.text(l10n.postFlagDisagree), findsNothing);
    },
  );
}
