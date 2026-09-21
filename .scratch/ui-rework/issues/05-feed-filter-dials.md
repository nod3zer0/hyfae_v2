# 05: Feed filter dials (Component 1)

Type: task
Blocked by: 01, 02, 03

The four sketched dials are a **feed filter**, not a rating (map decision,
Q4): axes along which the feed can be filtered/ranked, with saveable
presets (`save` button in the sketch). The two-axis compass is out of
scope and untouched. Opened via the `+` action in the feed chrome.

## Scope

- Dial widget with four axes (labels from the sketch; final semantics
  chosen during implementation from what the backend supports — see the
  open question), `presets` row, `save` action.
- Preset persistence: saved preset sets of axis values, applied to the
  feed's sort/filter.
- Research inside this ticket (map Fog): how the axes map onto backend
  support — is there a sort/filter parameter on the feed op at all, or is
  ranking client-side? Options: (a) feed op takes sort params; (b)
  client-side re-ranking over the fetched page; (c) axes influence
  fetch parameters (tags, WoT scope) rather than ordering. The honest
  fallback if no backend support: client-side ranking of already-fetched
  items, with a note that backend support is future work.
- Do not couple to the rating system in any way — the dials never write
  ratings, they only read/rank.

## Done when

A feed item can be filtered/ranked by the four axes, presets save and
reload, no rating state is touched, tokens from 01.
