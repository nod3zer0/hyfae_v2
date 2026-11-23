# 09: In-feed agree/disagree prompts — flagged persons and tag aliases

Type: task
Status: resolved

## Question

Live ask (2026-11-21): "we should ask for things like tag aliases
agree/disagree, flagged person agree/disagree etc. in the feed,
similarly as we recommend those tags — this way more people will engage
with it. Don't put who flagged the person, just that someone flagged
him, and if you agree/disagree, to put less pressure."

## Landed

- **Flagged-person prompt**: one unanswered `personFlagInbox` row at
  the top of the feed — "Someone flagged {name} as "{value}". Agree?"
  — the flagger deliberately absent. Agree/disagree cast the signed
  `moderation.votePerson` verdict the inbox screen casts; either answer
  removes the card. Pinned by `feed_person_flag_prompt_test.dart`
  (anonymity asserted: the flagger's pubkey appears nowhere).
- **Alias prompt**: one pending alias suggestion from the overview's
  unfiltered read (`rating.aliasOverview` with an empty tag filter) —
  "Someone suggested #{a} and #{b} name the same community. Agree?" —
  agree casts `rating.acceptAliases`, disagree `rating.dismissAliases`
  (the same local-state ops the alias sheet casts; the engine verb the
  review thought missing already existed — `tag_alias_local_states`
  carries the dismissed state). Pinned in the same test file.
- Both prompts render only on the All/Home slices (`showingAll`), above
  the empty state, styled like the tag recommendations.

## Still open

- The alias disagree's WEIGHT at read time: a dismissed state is
  viewer-local; whether a viewer's dismissal should ever attenuate the
  declaration's aliasing score for OTHERS is a design call (today it
  does not — matching the mute locality principle).
