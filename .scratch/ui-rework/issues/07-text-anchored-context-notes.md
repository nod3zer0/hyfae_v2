# 07: Text-anchored context notes — the anchor model decision

Type: research
Blocked by: 01, 02

Design-decision ticket for the anchor model behind the sketched
"select text → attach context" flow (Penpot comment 3). Not a UI ticket —
the UI (text selection → `+ attach context` sheet) is tickets 09/10's
problem. This ticket decides the model the UI will encode.

## Questions to answer

- What do `wiki.getContext` / `wiki.attachContext` payloads carry today?
  If they already support a text span, the model is decided — document it
  and this ticket resolves fast. (Inspection of `frontend/BACKEND_API.md`
  entry, the backend handler, and the wiki module's storage.)
- If not: quote-based anchors (selected text + surrounding context
  prefix/suffix, re-anchoring by search — the W3C Web Annotation
  approach) vs character offsets (simple, break on every edit). Expected
  answer: quote-based, given articles are forked/revised and offset
  stability cannot be assumed.
- Drift rules: when a revision changes the anchored text, does the note
  (a) follow to the best-matching span, (b) park as "stale, unanchored",
  (c) render on the whole article? Cost of each given the wiki module's
  revision model.
- Wire shape: is the anchor stored on the context note event (a tag, e.g.
  quote/prefix/suffix) so any client can re-anchor, or derived in the
  local read model?

## Done when

The anchor representation, drift rule, and storage location are decided,
recorded as an `## Answer` in this file and as a context pointer in the
map's Decisions-so-far. Tickets 09 and 10 build against the answer
without re-opening it.
