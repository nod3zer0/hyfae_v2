// live-app-fixes ticket 07: the wasm boot logged a one-time
// "RenderFlex overflowed by 46 pixels on the bottom" whose creator chain
// ends at a `spaceBetween` Column inside a Material ink renderer:
//     Column ← MediaQuery ← Padding ← SafeArea ← Align ← Semantics ←
//     DefaultTextStyle ← AnimatedDefaultTextStyle ← _InkFeatures
// That is the framework's AppBar-with-a-TabBar header (the AppBar wraps
// its toolbar+bottom Column in Align → SafeArea, the Scaffold re-wraps
// the appBar slot per preference in MediaQuery.removePadding, and the
// whole header is Material), laid out with
// `constraints: BoxConstraints(0.0<=w<=1.3, 0.0<=h<=1.3)` — a degenerate
// ~1px surface. The web embedder boots the first frame before it has
// sized the canvas to the window, so the tab strip (46px) overruns a
// 1.3px surface by exactly the amount the console printed. These tests
// pin the diagnosis in both directions: the degenerate frame reproduces
// the overflow headlessly with no app widget involved (so the artifact
// is canvas boot, not our layout), and at real browser viewport sizes
// the same shape never overflows.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

/// The tabbed header shape every tab screen in the shell shares
/// (wiki/bazaar/profile all compose Scaffold + AppBar(bottom: TabBar)).
Widget _tabbedShell() {
  return const MaterialApp(
    home: DefaultTabController(
      length: 3,
      child: Scaffold(
        appBar: _TabbedAppBar(),
        body: TabBarView(
          children: <Widget>[SizedBox(), SizedBox(), SizedBox()],
        ),
      ),
    ),
  );
}

class _TabbedAppBar extends StatelessWidget implements PreferredSizeWidget {
  const _TabbedAppBar();

  @override
  Size get preferredSize =>
      const Size.fromHeight(kToolbarHeight + kTextTabBarHeight);

  @override
  Widget build(BuildContext context) {
    return AppBar(
      title: const Text('tabbed'),
      bottom: const TabBar(
        tabs: <Widget>[
          Tab(text: 'a'),
          Tab(text: 'b'),
          Tab(text: 'c'),
        ],
      ),
    );
  }
}

void main() {
  testWidgets('the degenerate wasm boot frame reproduces the bottom overflow '
      'with no app widget in the tree', (WidgetTester tester) async {
    tester.view.physicalSize = const Size(1.3, 1.3);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);

    await tester.pumpWidget(_tabbedShell());
    final Object? error = tester.takeException();
    expect(error, isNotNull, reason: 'the artifact must reproduce here');
    expect(error.toString(), contains('RenderFlex overflowed'));
    expect(error.toString(), contains('bottom'));

    // The same tree, the same frame later, once the canvas has a real
    // size: no overflow. This is why the console shows it once at boot
    // and never again.
    tester.view.physicalSize = const Size(1280, 800);
    await tester.pumpWidget(_tabbedShell());
    expect(tester.takeException(), isNull);
  });

  testWidgets('the tabbed header never overflows at real browser sizes', (
    WidgetTester tester,
  ) async {
    addTearDown(tester.view.reset);
    for (final Size size in <Size>[
      const Size(1280, 800),
      const Size(800, 500), // short landscape browser window
      const Size(390, 844), // portrait phone-class viewport
    ]) {
      tester.view.physicalSize = size;
      await tester.pumpWidget(_tabbedShell());
      expect(tester.takeException(), isNull, reason: 'no overflow at $size');
    }
  });
}
