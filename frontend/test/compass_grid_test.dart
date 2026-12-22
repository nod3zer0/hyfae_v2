import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';

void main() {
  testWidgets('vertical marker drag moves the compass instead of the feed', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final scroll = ScrollController();
    addTearDown(scroll.dispose);
    var x = 0.0;
    var y = 0.0;
    var firstTouches = 0;
    var dragEnds = 0;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ListView(
            controller: scroll,
            children: <Widget>[
              CompassGrid(
                x: x,
                y: y,
                size: 180,
                onPositionChanged: (nextX, nextY) {
                  x = nextX;
                  y = nextY;
                },
                onFirstTouch: () => firstTouches++,
                onDragEnd: () => dragEnds++,
              ),
              const SizedBox(height: 1200),
            ],
          ),
        ),
      ),
    );

    final gesture = await tester.startGesture(
      tester.getCenter(find.byType(CompassGrid)),
    );
    await gesture.moveBy(const Offset(0, 60));
    await gesture.up();
    await tester.pump();

    expect(y, lessThan(-0.5));
    expect(scroll.offset, 0);
    expect(firstTouches, 1);
    expect(dragEnds, 1);
    expect(tester.takeException(), isNull);
  });
}
