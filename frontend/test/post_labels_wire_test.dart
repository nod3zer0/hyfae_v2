// Pins the PostLabelView wire decode against the backend's actual
// emission shape (codebase-review round 1, the uncovered-modules
// reviewer's finding 4): moderation.postLabels' trusted/untrusted
// rows are TrustedLabel wrappers — the repository.PostLabel fields
// ride Go-cased keys (LabelerPubkey, Namespace, ...) while the two
// wrapper fields FlaggerTrust/Weight ride the struct's own camelCase
// json tags (flaggerTrust, weight), exactly like network.Note's one
// lowercase 'lang' key. The old reader consumed 'FlaggerTrust'/
// 'Weight', so both decoded as 0 on every real row.
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/providers/post_labels_provider.dart';

void main() {
  test('PostLabelView decodes the backend-shaped wrapper keys', () {
    final PostLabelView view = PostLabelView.fromJson(<String, Object?>{
      'PostID': 'post1',
      'LabelerPubkey': 'flaggerpk',
      'Namespace': 'ugc',
      'Value': 'spam',
      'Reason': 'looks like spam',
      'CreatedAt': 1,
      'flaggerTrust': 0.42,
      'weight': 0.7,
    });
    expect(view.labelerPubkey, 'flaggerpk');
    expect(view.namespace, 'ugc');
    expect(view.value, 'spam');
    expect(view.reason, 'looks like spam');
    expect(
      view.flaggerTrust,
      0.42,
      reason: 'the wrapper field rides its camelCase json tag',
    );
    expect(
      view.weight,
      0.7,
      reason: 'the wrapper field rides its camelCase json tag',
    );
  });

  test('absent wrapper keys stay zero, not an error', () {
    final PostLabelView view = PostLabelView.fromJson(<String, Object?>{
      'LabelerPubkey': 'flaggerpk',
      'Namespace': 'ugc',
      'Value': 'spam',
      'Reason': '',
    });
    expect(view.flaggerTrust, 0);
    expect(view.weight, 0);
  });

  test('AppliedLabelView decodes the dispute count (moderation ticket 09)', () {
    final AppliedLabelView view = AppliedLabelView.fromJson(<String, Object?>{
      'namespace': 'ugc',
      'value': 'spam',
      'tally': 0.6,
      'flagCount': 1,
      'selfLabel': false,
      'disagreeCount': 2,
    });
    expect(view.disagreeCount, 2);
    expect(
      AppliedLabelView.fromJson(<String, Object?>{
        'namespace': 'ugc',
        'value': 'spam',
      }).disagreeCount,
      0,
      reason: 'absent dispute key stays zero, not an error',
    );
  });
}
