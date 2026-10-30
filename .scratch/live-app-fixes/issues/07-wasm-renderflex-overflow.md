# 07: wasm RenderFlex overflow (46 px)

Status: open
Blocked by: none

## Question

Browser session throws `A RenderFlex overflowed by 46 pixels on the bottom`:
a Column inside MediaQuery/Padding/SafeArea/Align inside an _InkFeatures
(Material likely a card/dialog). Find which screen renders that shape,
reproduce at browser viewport size, fix the layout (Expanded/scrollable),
keep it inside the design-doctrine guard tests' constraints.
