# Report sheet: transparent checkboxes and CW flow cleanup

Status: resolved
Type: task
Reported: 2026-12-05, live run (owner)

## Report

1. "Report option is now transparent which is hard to read" — the
   Author / Post / Media checkboxes in the report sheet are nearly
   invisible on the dark fill.
2. "When I add custom warning it's not shown."
3. "The add content warning menu should not contain the report flags
   and options."

## Root causes traced (2026-12-05)

### 1 — checkbox unselected border is white70, invisible on dark

No `checkboxTheme` exists in `app_theme.dart`. Flutter's default
unselected checkbox paints `ThemeData.unselectedWidgetColor`, which
defaults to `Colors.white70` (theme_data.dart:484) at 2px — but the
screenshot shows the boxes washed out against `HyfaeColors.surface`
(#161814). The selected fill paints `_colors.secondary` = amber, which
is why "Post" reads but the unchecked boxes barely do. Same defect will
hit every Checkbox in the app.

Fix: add a `checkboxTheme` to `app_theme.dart` — unselected side
`HyfaeColors.borderActive` (or `textMuted`), selected fill the accent
pair, check color bg. Measure contrast like theme_contrast_test does.

### 2 — custom value renders nowhere as a chip

`ContentWarningPicker._add` (`content_warning_picker.dart:33`) calls
`widget.onSelected(category)` — the sheet stores `_cwCategory`, and the
submit sends `cw-$category` (`_resolvedValue`, moderation_sheet.dart:305).
But the picker's Wrap renders only `names` (starters + this device's held
labels from `seenCwCategoriesProvider`); a JUST-typed category is not in
`seen` yet (it lands on this device only after the flag is held and
re-read), so after tapping + the chip row shows nothing selected and the
typed value is invisible until submit succeeds and the labels re-read.

Fix: after `_add`, surface the pending category as a selected chip in the
picker (merge `_controller.text`-derived category into the displayed set,
selected), so the user sees what they picked.

### 3 — preselectCw keeps the report vocabulary and target checkboxes visible

`preselectCw` (moderation_sheet.dart:198) only presets the checkboxes;
the sheet still renders the Author/Post/Media checkbox block, the
Warnings group (Spam/Harassment/...), the Notes group, the custom value
field, the block-a-tag section — everything. The owner's entry intent
("add content warning") reads as a report form.

Fix: when `preselectCw` is set, render ONLY the CW picker + reason field
+ submit (no target checkboxes, no report vocabulary, no block section).
The post target is fixed and known (the sheet was opened from a post's
options). Keep the full form for the ordinary "Report" entry.

## Files

- `frontend/lib/shared/theme/app_theme.dart` (checkbox theme)
- `frontend/lib/modules/feed/widgets/content_warning_picker.dart` (pending chip)
- `frontend/lib/modules/feed/widgets/moderation_sheet.dart` (preselectCw layout)

## Comments

## Answer (2026-12-05)

All three implemented.

1. checkboxTheme on ThemeData (app_theme.dart): selected fill accent +
   bg check ink (the measured selected-chip pair), unselected side
   textDim 2px — no more white70 ghosts on #161814. Doctrine/contrast
   gates green.
2. CW pending chip: ContentWarningPicker merges the pending selection
   into the display set, so a just-typed, never-held category renders
   selected instead of vanishing (cw_picker_test.dart pins it).
3. preselectCw is its own frame: cwMode renders the CW picker + reason
   + "Attach warning" (title "Add content warning", its own intro
   sentence, warning glyph) and drops the target checkboxes, report
   vocabulary, custom-value field, and block-a-tag section. The
   ordinary Report entry keeps the full form (cw_picker_test.dart pins
   the layout).

