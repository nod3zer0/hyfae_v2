# 07: wasm RenderFlex overflow (46 px)

Status: done
Blocked by: none

## Question

Browser session throws `A RenderFlex overflowed by 46 pixels on the bottom`:
a Column inside MediaQuery/Padding/SafeArea/Align inside an _InkFeatures
(Material likely a card/dialog). Find which screen renders that shape,
reproduce at browser viewport size, fix the layout (Expanded/scrollable),
keep it inside the design-doctrine guard tests' constraints.

## Closeout (2026-10-30)

**Root cause: a debug-only boot artifact of the web embedder, not a broken
layout.** The full dump (from the session transcript) gives the column's
constraints as `BoxConstraints(0.0<=w<=1.3, 0.0<=h<=1.3)` — the frame was
laid out on a ~1-pixel surface. The web embedder renders its first frame
before the canvas is sized to the window, so every fixed-height chrome
overflows that surface. The creator chain
`Column ← MediaQuery ← Padding ← SafeArea ← Align ← Semantics ←
DefaultTextStyle ← AnimatedDefaultTextStyle ← _InkFeatures` with
`mainAxisAlignment: spaceBetween, mainAxisSize: max` is the framework's own
**AppBar-with-a-TabBar header** (AppBar wraps its toolbar+bottom Column in
Align → SafeArea, the Scaffold re-wraps the appBar slot in
MediaQuery.removePadding, and the header itself is Material): our
wiki/bazaar/profile tab screens all use exactly
`Scaffold(appBar: AppBar(bottom: TabBar(...)))`, and the 46 pixels is the
tab strip's height overrunning a 1.3px frame. The shell mounts every tab
under one IndexedStack (app.dart:527/555), so a tabbed AppBar is in the tree
from frame one regardless of the landing tab.

**Why no code change is justified:** at any real viewport the identical
tree lays out clean, and the RenderFlex overflow report is assert-guarded
— in release wasm builds (what a browser user runs) nothing throws and the
frame is painted at the correct size on the next vsync. Chasing it would
mean removing the TabBar or wrapping framework chrome in scrollables —
both worse UI, trading a one-line debug-only boot log for a real
regression. With `-d chrome` (debug, `main.dart.mjs`) the single boot
block is expected noise; it appears once, is harmless, and says nothing
about the app at real sizes.

**Pins:** `frontend/test/wasm_startup_layout_test.dart` — (1) pumping a
pure-framework tabbed Scaffold at `Size(1.3, 1.3)` reproduces a bottom
RenderFlex overflow with no app widget in the tree, and the same tree is
clean at 1280×800; (2) the shared tabbed-header shape is clean at
1280×800, 800×500, and 390×844. Both green.

**Gates:** the new test file passes; no UI code changed, so the
design-doctrine guard tests are unaffected by construction (full suite run
below). Browser render not verified here (no browser in this environment) —
verified instead by the headless surface-size reproduction above.

**Follow-up for the user:** if this block ever appears PAST boot (after the
window has a real size), that would be a different bug — grab the full
creator chain again; the `BoxConstraints(...<=1.3)` signature is what
marks the boot artifact.
