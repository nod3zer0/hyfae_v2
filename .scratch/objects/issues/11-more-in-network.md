# 11 — More in network affordance

`Type: task` `Status: resolved`

Post cards carrying link/media objects render an explicit "More in
network" chip pushing that object's feed slice; the image viewer gains the
same action in its toolbar. L10n strings for both.

## Answer

Done. `ObjectChip` ("More in network" tooltip, link glyph + host /
hash-head label) on post cards carrying urls or attachment hashes,
wired through `onTapObject` into the in-place object slice; the media
viewer's toolbar gains the same action for the shown attachment's
hash, popping the viewer and opening the slice in the host. Search
rows name the matched hosts in their subtitle. Tests:
`object_feed_wire_test.dart` pins the slice request shape.
