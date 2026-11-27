# 09 — Objects screen + drawer section

`Type: task` `Status: resolved`

Drawer gains an Objects section opening `objects_screen.dart` (mirror of
TagsScreen): census busiest-first, subscribed rows leading, subscribe
toggle per row, blocked struck, tap pushes the object's feed slice.
Design-doctrine compliant (tokens, Semantics, no raw colors).

## Answer

Done. `objects_screen.dart` (census busiest-first, subscribed leading,
subscribe toggles writing the objects interest set, blocked struck from
the census but listed with undo, tap pushes the object feed slice);
drawer tile "Objects" beside Saved/Tags; L10n en+cs. Doctrine: token
text styles only (no new fontSize literals), Semantics labels. Tests:
`objects_screen_test.dart` (census/blocked/subscribe wire + snackbar).
