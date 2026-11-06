// Ticket 05: the reader's half of compromise and migration (ADR 0041).
//
// The Go side already pins what the engine will and will not derive. What could
// only be pinned here is what a person ends up *reading*: that the tally renders
// as a pair, so a payload carrying a big reassuring number says something
// different from what it would have said in a UI that rendered one figure; that a
// flagged profile keeps its content; that the two states "the successor signed
// this" and "somebody else signed this" get two sentences; and that the three
// irreversible verbs each ask first, then report what actually happened on the
// wire rather than that they themselves finished.
//
// Nothing here measured a rendered pixel. The ux-ui kit's render gates cannot run
// on this host (no browser), so contrast and overflow over these new states are
// asserted by `theme_contrast_test` and `design_doctrine_guard_test` over the
// token values, which is not the same claim - see the ticket's open items.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/profile/identity_state_section.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/src/app/account_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/shared/providers/identity_status_provider.dart';
import 'package:frontend/shared/utils/npub.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

final String _selfHex = 'b' * 64;
final String _oldHex = 'c' * 64;
final String _newHex = 'd' * 64;

/// One migration row, as this viewer's `identityStatus` answer would carry it.
Map<String, Object?> _row({
  String oldPubkey = '',
  String newPubkey = '',
  bool oldCompromised = false,
  bool claimedBySuccessor = true,
  int attestations = 0,
  int trustedAttestations = 0,
}) => <String, Object?>{
  'oldPubkey': oldPubkey.isEmpty ? _oldHex : oldPubkey,
  'newPubkey': newPubkey.isEmpty ? _newHex : newPubkey,
  'oldCompromised': oldCompromised,
  'claimedBySuccessor': claimedBySuccessor,
  'attestations': attestations,
  'trustedAttestations': trustedAttestations,
};

Map<String, Object?> _status({
  bool compromised = false,
  List<Map<String, Object?>> continues = const <Map<String, Object?>>[],
  List<Map<String, Object?>> succeededBy = const <Map<String, Object?>>[],
}) => <String, Object?>{
  'compromised': compromised,
  'continues': continues,
  'succeededBy': succeededBy,
};

/// What a write op answers when the store kept the label: the label itself and
/// the relay's verdict, which is the field every one of these three screens
/// chooses its sentence from.
Map<String, Object?> _signed({bool published = true}) => <String, Object?>{
  'label': <String, Object?>{},
  'published': published,
};

/// `identity.state`, plus the read the account screen now makes about its own
/// key: the live notice under the compromise row comes from the same derivation
/// everyone else uses, so the fixture set has to carry it.
Map<String, Map<String, Object?>> _account({Map<String, Object?>? status}) =>
    <String, Map<String, Object?>>{
      'identity.state': <String, Object?>{
        'pubkey': _selfHex,
        'npub': 'npub1diplomateexample',
        'custody': 'local',
        'revealable': true,
      },
      'moderation.identityStatus': status ?? _status(),
      'moderation.declareCompromised': _signed(),
      'moderation.claimMigration': _signed(),
    };

/// The account screen, which is a lazy list: everything below the passphrase
/// form is not merely off screen but unbuilt.
Future<List<EngineRequest>> _pumpAccount(
  WidgetTester tester, {
  Map<String, Map<String, Object?>>? responses,
  Map<String, Map<String, Object?>>? failures,
}) async {
  final List<EngineRequest> sent = <EngineRequest>[];
  await pumpLocalizedApp(
    tester,
    const AccountScreen(),
    responses: responses,
    failures: failures,
    onSend: sent.add,
    appTheme: true,
  );
  await tester.pumpAndSettle();
  return sent;
}

Future<void> _reveal(WidgetTester tester, Finder target) async {
  await tester.dragUntilVisible(
    target,
    find.byType(ListView),
    const Offset(0, -240),
  );
  await tester.pumpAndSettle();
}

/// The profile surface, on its own: the section is what this file is about, and
/// mounting the whole tabbed profile to reach it would put five unrelated
/// round trips between the test and its assertion.
Future<List<EngineRequest>> _pumpSection(
  WidgetTester tester, {
  Map<String, Object?>? status,
  Map<String, Map<String, Object?>>? failures,
  Map<String, Map<String, Object?>>? extra,
  String pubkey = '',
}) async {
  final List<EngineRequest> sent = <EngineRequest>[];
  await pumpLocalizedApp(
    tester,
    Scaffold(
      body: SingleChildScrollView(
        child: IdentityStateSection(
          authorPubkey: pubkey.isEmpty ? _newHex : pubkey,
        ),
      ),
    ),
    responses: <String, Map<String, Object?>>{
      if (status != null) 'moderation.identityStatus': status,
      'moderation.attestMigration': _signed(),
      ...?extra,
    },
    failures: failures,
    onSend: sent.add,
    appTheme: true,
  );
  await tester.pumpAndSettle();
  return sent;
}

/// Walks the fake clock past riverpod's ten retries, which is how long a failing
/// provider takes to surface as an error rather than as permanent loading.
Future<void> _exhaustRetries(WidgetTester tester) async {
  for (int i = 0; i < 12; i++) {
    await tester.pump(const Duration(seconds: 4));
  }
}

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  group('the tally', () {
    testWidgets(
      'the pair renders, so a big number cannot arrive as reassurance',
      (WidgetTester tester) async {
        // Five hundred signatures is what an attacker can afford. The card shows
        // "you trust 0 of the 500 people who signed for it", and the only place
        // the bare denominator appears is inside that sentence.
        await _pumpSection(
          tester,
          status: _status(
            continues: <Map<String, Object?>>[
              _row(attestations: 500, trustedAttestations: 0),
            ],
          ),
        );

        expect(find.text(l10n.profileMigrationTally(0, 500)), findsOneWidget);
        expect(find.textContaining('500'), findsOneWidget);
      },
    );

    testWidgets('a count the payload invented is not rendered', (
      WidgetTester tester,
    ) async {
      // The derivation is local, so the only way a number like this reaches the
      // screen is a field the parse decides to believe. It believes two.
      await _pumpSection(
        tester,
        status: _status(
          continues: <Map<String, Object?>>[
            <String, Object?>{
              ..._row(attestations: 3, trustedAttestations: 2),
              'attested': 9999,
              'trusted': 9999,
              'networkWideAttested': 9999,
            },
          ],
        ),
      );

      expect(find.textContaining('9999'), findsNothing);
      expect(find.text(l10n.profileMigrationTally(2, 3)), findsOneWidget);
    });

    testWidgets('nobody having signed yet is a sentence, not an empty card', (
      WidgetTester tester,
    ) async {
      await _pumpSection(
        tester,
        status: _status(continues: <Map<String, Object?>>[_row()]),
      );

      expect(find.text(l10n.profileMigrationNone), findsOneWidget);
      expect(find.text(l10n.profileMigrationTally(0, 0)), findsNothing);
      // Still a card with a verb on it: an unattested migration on day one is
      // normal, and the reader in front of it can still be the first signature.
      expect(find.text(l10n.profileVouchAction), findsOneWidget);
    });
  });

  group('who signed what', () {
    testWidgets('a claim the successor never signed reads as a claim', (
      WidgetTester tester,
    ) async {
      await _pumpSection(
        tester,
        status: _status(
          continues: <Map<String, Object?>>[
            _row(
              claimedBySuccessor: false,
              attestations: 4,
              trustedAttestations: 1,
            ),
          ],
        ),
      );

      expect(find.text(l10n.profileMigrationUnclaimed), findsOneWidget);
      // And the tally next to it, because "somebody else signed this, and one
      // person you trust agrees" is the whole readable state.
      expect(find.text(l10n.profileMigrationTally(1, 4)), findsOneWidget);
    });

    testWidgets('a successor of a flagged key is called a flight', (
      WidgetTester tester,
    ) async {
      await _pumpSection(
        tester,
        status: _status(
          continues: <Map<String, Object?>>[_row(oldCompromised: true)],
        ),
      );

      expect(find.text(l10n.profileMigrationFlight), findsOneWidget);
    });

    testWidgets('the account being left behind is not asked to vouch', (
      WidgetTester tester,
    ) async {
      // The old key's signature is excluded by the engine, so the card on the OLD
      // profile has to say where the confirmation the reader is looking for is
      // not, instead of leaving its absence to be read as silence.
      await _pumpSection(
        tester,
        pubkey: _oldHex,
        status: _status(
          succeededBy: <Map<String, Object?>>[
            _row(attestations: 2, trustedAttestations: 2),
          ],
        ),
      );

      expect(find.text(l10n.profileMigrationTo), findsOneWidget);
      expect(find.text(l10n.profileMigrationOldKeySilent), findsOneWidget);
      // The successor-side header belongs to the other profile, not this one.
      expect(find.text(l10n.profileMigrationFrom), findsNothing);
      expect(find.text(l10n.profileMigrationTally(2, 2)), findsOneWidget);
    });

    testWidgets('both keys are printed, because a comparison needs two', (
      WidgetTester tester,
    ) async {
      await _pumpSection(
        tester,
        status: _status(continues: <Map<String, Object?>>[_row()]),
      );

      expect(
        find.text(
          l10n.profileMigrationPair(shortPubkey(_oldHex), shortPubkey(_newHex)),
        ),
        findsOneWidget,
      );
    });
  });

  group('attesting', () {
    testWidgets('it asks first, signs the pair, and reports the relay', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpSection(
        tester,
        status: _status(
          continues: <Map<String, Object?>>[
            _row(attestations: 1, trustedAttestations: 1),
          ],
        ),
      );

      await tester.tap(find.text(l10n.profileVouchAction));
      await tester.pumpAndSettle();

      // Before the signature: that it is public, permanent, and the reader's own.
      expect(find.text(l10n.profileVouchConfirmTitle), findsOneWidget);
      expect(find.text(l10n.profileVouchConfirmBody), findsOneWidget);
      expect(
        sent.where((EngineRequest r) => r.operation == 'attestMigration'),
        isEmpty,
      );

      await tester.tap(
        find.widgetWithText(FilledButton, l10n.profileVouchAction),
      );
      await tester.pumpAndSettle();

      final EngineRequest req = sent.firstWhere(
        (EngineRequest r) => r.operation == 'attestMigration',
      );
      expect(req.module, 'moderation');
      // The pair, from the row - not this profile's key twice.
      expect(req.payload['newPubkey'], _newHex);
      expect(req.payload['fromPubkey'], _oldHex);
      expect(find.text(l10n.profileVouchSent), findsOneWidget);
    });

    testWidgets('a signature no relay took is not reported as belief', (
      WidgetTester tester,
    ) async {
      // The store kept it and the relay refused it. For the person waiting to be
      // believed those are different worlds, and only one of them is "signed".
      await _pumpSection(
        tester,
        status: _status(continues: <Map<String, Object?>>[_row()]),
        extra: <String, Map<String, Object?>>{
          'moderation.attestMigration': _signed(published: false),
        },
      );

      await tester.tap(find.text(l10n.profileVouchAction));
      await tester.pumpAndSettle();
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.profileVouchAction),
      );
      await tester.pumpAndSettle();

      expect(find.text(l10n.profileVouchSent), findsNothing);
      expect(
        find.text(l10n.accountCompromisedStoredNotPublished),
        findsOneWidget,
      );
    });

    testWidgets('an attestation that failed says so with the engine line', (
      WidgetTester tester,
    ) async {
      await _pumpSection(
        tester,
        status: _status(continues: <Map<String, Object?>>[_row()]),
        failures: <String, Map<String, Object?>>{
          'moderation.attestMigration': <String, Object?>{
            'message':
                'moderation: an account cannot attest that it is its own successor',
          },
        },
      );

      await tester.tap(find.text(l10n.profileVouchAction));
      await tester.pumpAndSettle();
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.profileVouchAction),
      );
      await tester.pumpAndSettle();

      expect(
        find.textContaining('cannot attest that it is its own'),
        findsOneWidget,
      );
      expect(find.text(l10n.profileVouchSent), findsNothing);
      // The card is still there to be retried: a failed signature is not a
      // half-signed one.
      expect(find.text(l10n.profileVouchAction), findsOneWidget);
    });

    testWidgets('declining signs nothing and leaves the card alone', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpSection(
        tester,
        status: _status(continues: <Map<String, Object?>>[_row()]),
      );

      await tester.tap(find.text(l10n.profileVouchAction));
      await tester.pumpAndSettle();
      await tester.tap(find.text(l10n.commonCancel));
      await tester.pumpAndSettle();

      expect(
        sent.where((EngineRequest r) => r.operation == 'attestMigration'),
        isEmpty,
      );
      expect(find.text(l10n.profileVouchAction), findsOneWidget);
      expect(
        tester
            .widget<ButtonStyleButton>(
              find.ancestor(
                of: find.text(l10n.profileVouchAction),
                matching: find.bySubtype<ButtonStyleButton>(),
              ),
            )
            .onPressed,
        isNotNull,
      );
    });
  });

  group('what is not shown', () {
    testWidgets('a key with nothing to report adds nothing to the page', (
      WidgetTester tester,
    ) async {
      await _pumpSection(tester, status: _status());

      expect(find.byType(IdentityStateSection), findsOneWidget);
      expect(find.text(l10n.profileCompromisedTitle), findsNothing);
      expect(find.text(l10n.profileVouchAction), findsNothing);
    });

    testWidgets('a lookup that failed says nothing about the person', (
      WidgetTester tester,
    ) async {
      // The deliberate cost, stated in the widget's own comment: this is the
      // state where no banner is not evidence. The alternative - warning on
      // every failed read - puts an outage-shaped flag on an innocent author.
      await _pumpSection(
        tester,
        failures: <String, Map<String, Object?>>{
          'moderation.identityStatus': <String, Object?>{
            'message': 'moderation: store unreachable',
          },
        },
      );
      await _exhaustRetries(tester);

      expect(find.text(l10n.profileCompromisedTitle), findsNothing);
      expect(find.textContaining('store unreachable'), findsNothing);
    });
  });

  group('a flagged profile stays a profile', () {
    testWidgets('the warning is above the follow action, not instead of it', (
      WidgetTester tester,
    ) async {
      await pumpLocalizedApp(
        tester,
        ProfileScreen(authorPubkey: _oldHex),
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'success': true,
            'pubkey': _selfHex,
            'npub': 'npub1localidentity0000000000000000000000',
          },
          'follow.list': <String, Object?>{
            'success': true,
            'pubkeys': <String>[],
          },
          'profile.get': <String, Object?>{
            'success': true,
            'name': '',
            'avatarUrl': '',
          },
          'moderation.identityStatus': _status(compromised: true),
        },
        appTheme: true,
      );
      await tester.pumpAndSettle();

      expect(find.text(l10n.profileCompromisedTitle), findsOneWidget);
      expect(find.text(l10n.profileCompromisedBody), findsOneWidget);
      // The feed drop, named as a feed drop: what the reader notices is that the
      // posts stopped arriving, and the page has to say why without implying the
      // person vanished.
      expect(find.text(l10n.profileCompromisedFeedNote), findsOneWidget);
      // And the page still reads as a person you can act on. Flagged is not
      // deleted, and the difference is only visible if the rest of the profile
      // is still here.
      expect(find.text(l10n.commonFollow), findsOneWidget);
      expect(find.text('Send Friend Request'), findsNothing);
      expect(find.text(l10n.profileFollowsSection), findsNothing);
    });
  });

  group('the account screen', () {
    testWidgets('the alarm row asks first, then reports the wire', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpAccount(
        tester,
        responses: _account(),
      );

      final Finder row = find.text(l10n.accountCompromisedRow);
      await _reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();

      // The consequence, before the signature: no undo, no retroactive
      // retraction, other clients do not read it.
      expect(find.text(l10n.accountCompromisedConfirmTitle), findsOneWidget);
      expect(find.text(l10n.accountCompromisedConfirmBody), findsOneWidget);
      expect(
        sent.where((EngineRequest r) => r.operation == 'declareCompromised'),
        isEmpty,
      );

      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountCompromisedConfirmAction),
      );
      await tester.pumpAndSettle();

      final EngineRequest req = sent.firstWhere(
        (EngineRequest r) => r.operation == 'declareCompromised',
      );
      expect(req.module, 'moderation');
      expect(find.text(l10n.accountCompromisedSent), findsOneWidget);
      expect(
        find.text(l10n.accountCompromisedStoredNotPublished),
        findsNothing,
      );
    });

    testWidgets('an alarm no relay took is not told as a warning sent', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpAccount(
        tester,
        responses: <String, Map<String, Object?>>{
          ..._account(),
          'moderation.declareCompromised': _signed(published: false),
        },
      );

      final Finder row = find.text(l10n.accountCompromisedRow);
      await _reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountCompromisedConfirmAction),
      );
      await tester.pumpAndSettle();

      expect(
        sent.any((EngineRequest r) => r.operation == 'declareCompromised'),
        isTrue,
      );
      expect(find.text(l10n.accountCompromisedSent), findsNothing);
      expect(
        find.text(l10n.accountCompromisedStoredNotPublished),
        findsOneWidget,
      );
      // The row survives it, enabled: this is the one failure the reader can fix
      // by trying again with a network, and taking the row away would leave them
      // holding an alarm only this device has ever seen.
      expect(
        tester
            .widget<ListTile>(
              find.ancestor(of: row, matching: find.byType(ListTile)),
            )
            .onTap,
        isNotNull,
      );
    });

    testWidgets('a signed alarm is remembered on this device', (
      WidgetTester tester,
    ) async {
      await _pumpAccount(
        tester,
        responses: _account(status: _status(compromised: true)),
      );

      final Finder live = find.text(l10n.accountCompromisedLive);
      await _reveal(tester, live);
      // The notice, and the row still there under it: a label that never reached
      // a relay is exactly the state a person needs to be able to act on again.
      expect(live, findsOneWidget);
      expect(find.text(l10n.accountCompromisedRow), findsOneWidget);
    });

    testWidgets('declining the alarm signs nothing', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpAccount(
        tester,
        responses: _account(),
      );

      final Finder row = find.text(l10n.accountCompromisedRow);
      await _reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      await tester.tap(find.text(l10n.commonCancel));
      await tester.pumpAndSettle();

      expect(
        sent.where((EngineRequest r) => r.operation == 'declareCompromised'),
        isEmpty,
      );
      expect(find.text(l10n.accountCompromisedSent), findsNothing);
      // And the row is live again: declining must not leave the one control that
      // matters greyed out.
      expect(
        tester
            .widget<ListTile>(
              find.ancestor(of: row, matching: find.byType(ListTile)),
            )
            .onTap,
        isNotNull,
      );
    });

    testWidgets('the alarm cannot be confirmed twice over', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpAccount(
        tester,
        responses: _account(),
      );

      final Finder row = find.text(l10n.accountCompromisedRow);
      await _reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      // The row is disabled while its own dialog is open - the mechanism that
      // keeps a second tap from stacking another confirmation over the first.
      // (Asserted rather than tapped: a tap here would land on the dialog's
      // barrier, and the barrier's job is to close the dialog.)
      expect(
        tester
            .widget<ListTile>(
              find.ancestor(of: row, matching: find.byType(ListTile)),
            )
            .onTap,
        isNull,
      );
      expect(find.text(l10n.accountCompromisedConfirmTitle), findsOneWidget);
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountCompromisedConfirmAction),
      );
      await tester.pumpAndSettle();

      // One dialog, and one signature - not one per tap.
      expect(
        sent.where((EngineRequest r) => r.operation == 'declareCompromised'),
        hasLength(1),
      );
    });

    testWidgets('a refusal says nothing was signed, in words', (
      WidgetTester tester,
    ) async {
      await _pumpAccount(
        tester,
        responses: _account(),
        failures: <String, Map<String, Object?>>{
          'moderation.declareCompromised': <String, Object?>{
            'message': 'moderation: identity unavailable',
          },
        },
      );

      final Finder row = find.text(l10n.accountCompromisedRow);
      await _reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountCompromisedConfirmAction),
      );
      await tester.pumpAndSettle();

      expect(find.text(l10n.accountMigrationFailed), findsOneWidget);
      expect(find.textContaining('identity unavailable'), findsOneWidget);
      expect(find.text(l10n.accountCompromisedSent), findsNothing);
    });

    testWidgets('a pasted npub is sent as the key it names', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpAccount(
        tester,
        responses: _account(),
      );

      await _reveal(
        tester,
        find.widgetWithText(FilledButton, l10n.accountContinueOldAction),
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, l10n.accountContinueOldField),
        encodeNpub(_oldHex)!,
      );
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountContinueOldAction),
      );
      await tester.pumpAndSettle();

      expect(find.text(l10n.accountContinueOldConfirmTitle), findsOneWidget);
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountCompromisedConfirmAction),
      );
      await tester.pumpAndSettle();

      final EngineRequest req = sent.firstWhere(
        (EngineRequest r) => r.operation == 'claimMigration',
      );
      // Hex, not the pasted bech32: the label's value is what every reader's
      // derivation compares against, and the two spellings never match.
      expect(req.payload['fromPubkey'], _oldHex);
      expect(find.text(l10n.accountContinueOldSent), findsOneWidget);
    });

    testWidgets('a field that is not a key is caught before anything leaves', (
      WidgetTester tester,
    ) async {
      final List<EngineRequest> sent = await _pumpAccount(
        tester,
        responses: _account(),
      );

      await _reveal(
        tester,
        find.widgetWithText(FilledButton, l10n.accountContinueOldAction),
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, l10n.accountContinueOldField),
        'npub1probablyatypo',
      );
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountContinueOldAction),
      );
      await tester.pump();

      expect(find.text(l10n.accountBadNpub), findsOneWidget);
      expect(
        sent.where((EngineRequest r) => r.operation == 'claimMigration'),
        isEmpty,
      );
    });
  });

  group('the parse', () {
    test('a row that omits its numbers reads as zero, not as an exception', () {
      // Empty slices are the personFlags convention; a half-filled row is what a
      // version-skewed engine answer looks like, and a badge builder is the wrong
      // place to discover it.
      final IdentityStatusView view = IdentityStatusView.fromJson(
        <String, Object?>{
          'continues': <Object?>[
            <String, Object?>{'oldPubkey': _oldHex},
          ],
        },
      );

      expect(view.compromised, isFalse);
      expect(view.continues.single.attestations, 0);
      expect(view.continues.single.trustedAttestations, 0);
      expect(view.continues.single.claimedBySuccessor, isFalse);
      expect(view.continues.single.oldPubkey, _oldHex);
      expect(view.hasMigration, isTrue);
    });

    test('cs counts the tally the way Czech says it', () {
      // Four CLDR categories where English has two, and a numeral that has to
      // appear at all: a sentence that pluralises into "z lidí, kteří" without
      // the number in front of it is the one bug this repo's plural seam exists
      // for. `#` does not survive codegen here, so the count is a named
      // placeholder - pinned for the new message rather than trusted.
      final AppLocalizations l = lookupAppLocalizations(const Locale('cs'));
      expect(l.profileMigrationTally(1, 1), contains('1 člověka, který'));
      expect(l.profileMigrationTally(1, 2), contains('2 lidí, kteří'));
      expect(l.profileMigrationTally(1, 5), contains('5 lidí, kteří'));
      expect(l.profileMigrationTally(0, 500), contains('500'));
    });

    test(
      'the Go field names read too, so a fixture can be written either way',
      () {
        final IdentityStatusView view = IdentityStatusView.fromJson(
          <String, Object?>{
            'Compromised': true,
            'SucceededBy': <Object?>[
              <String, Object?>{
                'OldPubkey': _oldHex,
                'NewPubkey': _newHex,
                'Attestations': 7,
                'TrustedAttestations': 1,
                'ClaimedBySuccessor': true,
              },
            ],
          },
        );

        expect(view.compromised, isTrue);
        expect(view.succeededBy.single.attestations, 7);
        expect(view.succeededBy.single.trustedAttestations, 1);
      },
    );
  });
}
