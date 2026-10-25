import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/app/hyfae_error_widget.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';

import 'localized_app_harness.dart';

/// The render-error surface (user-testing ticket 07). The ticket's own test
/// is the first one below: a widget that throws during build must leave a
/// VISIBLE state and a recorded entry, never a blank gap.
DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  setUp(() => DiagnosticsStore.instance.reset());

  /// A two-line FormatException, the known leak shape: its second line is
  /// the offending INPUT, which in the feed's world is often a remote
  /// author's text. Anything the surface records must drop below line one.
  /// The marker proves the drop happened.
  FormatException offendingException() => FormatException(
        'Unexpected character (at offset 3)',
        'PRIVATE SOURCE MARKER',
        3,
      );

  testWidgets(
    'a thrown render error leaves a visible state and a recorded entry',
    (WidgetTester tester) async {
      final ErrorWidgetBuilder original = ErrorWidget.builder;
      ErrorWidget.builder = hyfaeErrorWidget;
      // The test binding asserts the builder is unchanged when the test
      // BODY ends - restoring in an addTearDown reads as "changed by the
      // test" and fails the run, so the restore happens here, ahead of the
      // expectations that bring the body to its end.
      addTearDown(() => ErrorWidget.builder = original);

      await pumpLocalizedApp(
        tester,
        Builder(
          builder: (BuildContext context) => throw offendingException(),
        ),
      );
      // Consume the reported throw so the test binding does not fail the
      // test for an unreported exception; the surface IS the handling.
      expect(tester.takeException(), isA<FormatException>());
      await tester.pump();
      await tester.pump();

      // Visible state, in the app's own words - not a blank area.
      expect(find.text('This screen failed to draw'), findsOneWidget);
      expect(
        find.textContaining('Settings - Diagnostics'),
        findsOneWidget,
      );

      // And the artifact: one renderError entry whose text never reached
      // the exception's second line.
      expect(store.length, 1);
      final DiagnosticsEntry entry = store.entries.single;
      expect(entry.kind, DiagnosticsKind.renderError);
      expect(entry.message, contains('Unexpected character'));
      expect(entry.detail, contains('FormatException'));
      expect(store.exportText(), isNot(contains('PRIVATE SOURCE MARKER')));

      // In-body, not only in addTearDown: see the comment by the assignment.
      ErrorWidget.builder = original;
    },
  );

  testWidgets('hyfaeErrorWidget records the entry exactly once per build',
      (WidgetTester tester) async {
    // Calling the builder straight (the way main.dart's assignment makes
    // the framework call it) is the deterministic path: one call, one entry.
    final FlutterErrorDetails details = FlutterErrorDetails(
      exception: offendingException(),
      stack: StackTrace.fromString(
        '#0  _broken (package:frontend/modules/twitter/sheet.dart:10:2)',
      ),
    );
    final Widget widget = hyfaeErrorWidget(details);
    expect(widget, isA<HyfaeRenderErrorSurface>());
    expect(store.length, 1);
    expect(store.entries.single.detail, contains('FormatException'));
    expect(store.entries.single.detail, contains('sheet.dart'));
    expect(store.exportText(), isNot(contains('PRIVATE SOURCE MARKER')));
  });

  testWidgets('the copy button puts the JSON bundle on the clipboard',
      (WidgetTester tester) async {
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
    );
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await pumpLocalizedApp(
      tester,
      // Wrapped in a Scaffold because that is the shape the surface always
      // lands inside in the app (a thrown screen gets replaced below its
      // own Scaffold) - and the snackbar needs one.
      Scaffold(
        body: hyfaeErrorWidget(
          FlutterErrorDetails(exception: StateError('boom')),
        ),
      ),
    );
    await tester.tap(find.text('Copy diagnostics'));
    await tester.pump();
    await tester.pump();

    final Iterable<MethodCall> copies = platformCalls.where(
      (MethodCall c) => c.method == 'Clipboard.setData',
    );
    expect(copies.length, 1);
    final String copied = (copies.single.arguments
        as Map<Object?, Object?>)['text']! as String;
    expect(copied, contains('"app": "hyfae"'));
    expect(copied, contains('relay unreachable'));
    // The snackbar names the clipboard's destination.
    expect(find.textContaining('paste them into your report'), findsOneWidget);
  });

  testWidgets('a box too small for sentences gets the mark, not an overflow',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      Center(
        child: SizedBox(
          width: 60,
          height: 40,
          child: hyfaeErrorWidget(
            FlutterErrorDetails(exception: StateError('boom')),
          ),
        ),
      ),
    );
    await tester.pump();
    await tester.pump();

    expect(find.byIcon(Icons.error_outline), findsOneWidget);
    expect(find.text('This screen failed to draw'), findsNothing);
    // An error widget that ITSELF overflows is the worst failure shape
    // this ticket can ship; the binding would have reported it.
    expect(tester.takeException(), isNull);
  });
}
