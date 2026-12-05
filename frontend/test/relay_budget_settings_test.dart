// The relay budget tile, rebased on the design default (the 2026-12-05
// redesign of the "Budget posture" section): the tile reads what the
// node actually runs back through relay.state, starts with NO override
// sent, and the Default choice means "the app manages this". The two
// manual choices are the only things that go on the wire, and only
// when picked.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/settings/settings_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('tile reads state back: field prefilled from the queue, default note names the budget', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: <String, Map<String, Object?>>{
        'relay.state': <String, Object?>{
          'profile': 'foreground',
          'budget': 4,
          'capacity': 64,
        },
      },
    );
    await tester.pumpAndSettle();
    // The settings screen grew; drag the relay budget tile into view
    // (a tall surface renders most rows, the relay section sits low).
    await tester.drag(find.byType(ListView).first, const Offset(0, -1600));
    await tester.pumpAndSettle();
    // The plain-language label replaced the jargon ("Budget posture").
    expect(find.text('Budget posture'), findsNothing);
    expect(find.text('How hard should the app work on relays?'), findsOneWidget);
    // The design-default note reads back what the node actually runs,
    // not a hard-coded claim.
    expect(
      find.textContaining('Default right now: full speed (up to 4 relays)'),
      findsOneWidget,
    );
    // The capacity field holds the REAL running capacity, and the
    // helper names the default — the old tile prefilled a hard-coded
    // '64' string with no source.
    final TextField capacity = tester.widget<TextField>(
      find.widgetWithText(TextField, '64'),
    );
    expect(capacity.controller!.text, '64');
    expect(find.textContaining("The app’s default is 64"), findsOneWidget);
  });

  testWidgets('Default is selected and sends NO ops; save with no change sends nothing', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    final List<Object?> sent = <Object?>[];
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: <String, Map<String, Object?>>{
        'relay.state': <String, Object?>{
          'profile': 'foreground',
          'budget': 4,
          'capacity': 64,
        },
      },
      onSend: (request) => sent.add(request.operation),
    );
    await tester.pumpAndSettle();
    await tester.drag(find.byType(ListView).first, const Offset(0, -1600));
    await tester.pumpAndSettle();
    // Default is the selected radio: no override until the user picks
    // one. The 3.32 RadioGroup owns the group value; the tile's own
    // groupValue field is not the source.
    final RadioGroup<String?> group = tester.widget<RadioGroup<String?>>(
      find.byType(RadioGroup<String?>),
    );
    expect(
      group.groupValue,
      isNull,
      reason: 'Default (the app manages this) is the initial selection',
    );

    await tester.drag(find.byType(ListView).first, const Offset(0, -1600)); await tester.pumpAndSettle();
    await tester.tap(find.text('Apply'));
    await tester.pumpAndSettle();
    // A save with nothing changed sends NO profile op and NO capacity
    // op — "Apply" applied exactly the selection, which is none. The
    // old tile fired set_profile('foreground') on every open-save
    // cycle whether or not the user had asked for it.
    expect(
      sent.where((Object? op) => op == 'set_profile' || op == 'set_serve_capacity'),
      isEmpty,
    );
  });

  testWidgets('picking Bare minimum sends only the profile op', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    final List<Object?> sent = <Object?>[];
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: <String, Map<String, Object?>>{
        'relay.state': <String, Object?>{
          'profile': 'foreground',
          'budget': 4,
          'capacity': 64,
        },
      },
      onSend: (request) => sent.add(<String, Object?>{
        'op': request.operation,
        ...request.payload,
      }),
    );
    await tester.pumpAndSettle();
    await tester.drag(find.byType(ListView).first, const Offset(0, -1600));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Bare minimum — pinned relays only'));
    await tester.pump();
    await tester.drag(find.byType(ListView).first, const Offset(0, -1600)); await tester.pumpAndSettle();
    await tester.tap(find.text('Apply'));
    await tester.pumpAndSettle();
    final Map<Object?, Object?> profileSent = sent.singleWhere(
      (Object? row) => (row! as Map<Object?, Object?>)['op'] == 'set_profile',
    ) as Map<Object?, Object?>;
    expect(profileSent['profile'], 'background');
    // No capacity op rode along: the field was left at the read-back
    // value, untouched.
    expect(
      sent.where(
        (Object? row) => (row! as Map<Object?, Object?>)['op'] == 'set_serve_capacity',
      ),
      isEmpty,
      reason: 'an untouched field sends no op',
    );
  });

  testWidgets('unreadable state degrades to the working form, never a fake number', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      failures: <String, Map<String, Object?>>{
        'relay.state': <String, Object?>{'error': 'boom'},
      },
    );
    await tester.pumpAndSettle();
    await tester.drag(find.byType(ListView).first, const Offset(0, -1600));
    await tester.pumpAndSettle();
    // No design-default note (nothing was read), and the capacity
    // field is EMPTY — not prefilled with a plausible-looking number.
    expect(find.textContaining('Default right now'), findsNothing);
    expect(find.byType(TextField), findsOneWidget);
    final TextField capacity = tester.widget<TextField>(
      find.byType(TextField),
    );
    expect(capacity.controller!.text, isEmpty);
  });
}
