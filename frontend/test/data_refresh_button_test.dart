import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/widgets/data_refresh_button.dart';

void main() {
  testWidgets('explicit refresh action runs once until the read settles', (
    tester,
  ) async {
    final completer = Completer<void>();
    var calls = 0;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          appBar: AppBar(
            actions: [
              DataRefreshButton(
                onRefresh: () {
                  calls++;
                  return completer.future;
                },
              ),
            ],
          ),
        ),
      ),
    );

    await tester.tap(find.byType(DataRefreshButton));
    await tester.pump();
    expect(calls, 1);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);

    await tester.tap(find.byType(DataRefreshButton));
    await tester.pump();
    expect(calls, 1, reason: 'the busy action cannot start a duplicate read');

    completer.complete();
    await tester.pump();
    expect(find.byType(CircularProgressIndicator), findsNothing);
    expect(find.byIcon(Icons.refresh), findsOneWidget);
  });
}
