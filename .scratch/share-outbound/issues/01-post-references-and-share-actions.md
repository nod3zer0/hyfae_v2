# 01: Post references and outbound share actions

Status: resolved

## Change

- Encode/decode NIP-19 `nevent` pointers in Dart with author and relay hints.
- Add structured `refs` to the DM signed rumor, stored row, and frontend model.
  A share creates text such as `Shared a post` plus one event reference.
- Render a reference as a resolvable embedded post preview in the DM thread.
  Missing/unavailable references remain identifiable and can be retried.
- Add post-card actions for DM recipient selection, copy event link, copy npub,
  platform share where available, and media save where supported.

## Acceptance

Both DM directions preserve references after restart and gift-wrap round trip.
Invalid reference payloads are rejected without accepting arbitrary destinations.
A recipient may resolve a missing event only through public fetch behavior.
The options sheet reports external share limits honestly and uses localized copy.
