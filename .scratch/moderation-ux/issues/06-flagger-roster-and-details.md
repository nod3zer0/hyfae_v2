# 06: Flagger roster screen + flagger detail

Type: task

Status: done (backend reads + tests; frontend roster screen, per-tag scope switches, detail screen, shared widgets; entries in settings, menu sheet, Flags-tab header; screenshot artifacts flagger_roster/flagger_detail)

## Settled design (grilling 2026-11-17, spec § Settled)

A full management page — every flagger this node holds labels from,
one row per flagger, all three label kinds (post, person, media).
Notification-center Flags tab stays the triage inbox; this is the
roster. Reached from: settings moderation section, menu sheet, and a
header link on the Flags tab.

## Row (the owner's vision)

Fetched avatar (`AvatarWidget`) + display name (profile cache, fallback
`shortPubkey`), clickable to the Shelf. Binary Switch = their flagging
influence everywhere (ticket 05 gate). Trust pair: overall trust + the
`flag`-axis flagging standing (`currentFlagTrust` semantics — today's
row-level `flaggerTrust` is overall trust only; the roster read must
carry both). Impact marker when any of their flags currently act on
this viewer. Impact ordering: acting-flag count desc, then flagging
standing desc.

## Expansion — granular per-tag control

Expanded row: per-tag Switches **only for tags where this flagger has
held flags** (post primary tags / the domains they actually act in;
person and media flags have no tag — they answer to the master only).
Per-tag state from the same `flagger_exclusions` storage; a per-tag
off implies nothing about other tags; master off shadows all.
Per-tag breakdown of the trust display (Q6 r1) sits beside the
switches — "where do we trust them" answered where it is asked.

## Detail view

"Click details and see which posts they flagged and it affected us":
a screen listing every held flag by this flagger, cross-target:

| field | meaning |
|---|---|
| target kind + ref | post id / subject pubkey / media hash |
| namespace + value | the verdict |
| reason | prose, if carried |
| cast | `RelativeTimestamp` |
| my vote | agree / disagree / none (8825, latest wins) |
| effect | what it did to *this viewer*: acting (blur / hide / feed-excluded / badge) or inert, plus the flagger's contribution weight when acting |

Flag rows link to their subject (post → thread, person → Shelf, media
→ the attachment's post). The same body, with the controls, becomes
the profile Moderation tab (ticket 07).

## Backend reads (both new; scouted 2026-11-17)

- `moderation.flaggerRoster {}` — group held labels across
  `post_labels` / `person_labels` / `media_labels` by `labeler_pubkey`
  (indexes exist: `idx_post_labels_labeler`, `idx_person_labels_labeler`,
  media analogous): per-flagger held/acting counts by kind, overall
  trust, `flag`-axis standing, excluded tags, impact marker.
- `moderation.flaggerDetail {labeler}` — their held labels
  cross-target with per-flag effect state (does this viewer's tally
  apply it, and did this flagger's weight contribute) and the viewer's
  stored vote. Bounded, newest-first; a management surface, not an
  archive — but the bound is generous (this is the complete view of
  one relationship, unlike the inbox's 30).

## Frontend conventions (scouted)

Provider pattern of `person_flag_inbox_provider.dart` (autoDispose
Notifier, generation-guarded refresh, `EngineHelper.sendQuery/
sendCommand`, constants in `backend_endpoints.dart` +
`backend_contracts_test.dart` + BACKEND_API.json regen). Screen pattern
of `hidden_content_log_screen.dart`. Rows: `_FlagInboxRow` shape,
`AvatarWidget`, `shortPubkey`, `RelativeTimestamp`, error path
`CopyableErrorText` snackbar. Tokens `HyfaeTokens`/`HyfaeText`
(`textMuted` = decoration tier only); no raw colors, no emoji, no
fontSize literals, no hand-rolled ago strings. l10n en+cs with `@key`
descriptions.

## Tests

Widget tests via `pumpLocalizedApp` (`person_flag_inbox_test.dart`
pattern): roster renders rows with switch states from fixture,
switch toggles send `setFlaggerExclusion` with the right
labeler/tag/excluded and reconciles state, expansion shows only held
tags, detail renders effect annotations. Guard tests stay green.
