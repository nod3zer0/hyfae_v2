# 01: Community-note improve flow on posts (select text, anchored context, one per person)

Status: claimed
Type: task

## Body

From the user (against the sketch): "There should be ability to select
original text and add context to it. So then when people hover over it
they can see the context. Or when they click detail on the community
note. The community note should also be only one per person which is
updated if the author updates it."

Concretely, on a post card in the feed:

1. **Select original text -> add context**: selecting a span of the
   post's prose and choosing "add context" attaches a note anchored to
   that text (the ui-rework 07/09 substrate, applied to posts instead
   of wiki revisions).
2. **Hover reveals context**: hovering the anchored span shows the
   attached note (desktop; long-press or tap on touch).
3. **Community-note detail**: clicking the note indicator opens the
   note's detail (full text, author, anchored quote).
4. **One note per person, replaceable**: each author has at most one
   community note per post; updating it replaces the previous (NIP-33
   parameterized replaceable kind, `d` tag = post id).

## Design notes

- Backend: new parameterized replaceable kind per ADR 0023's registry
  (the kind:30002 pattern), e.g. 30005 "community note on a post".
  Handlers: create-or-replace keyed (author, d-tag=post-id); anchored
  span recorded as a triple like wiki's comment anchor
  (prefix/quote/suffix or the buildAnchor shape ui-rework 09 uses).
- The comment module's anchored comment.create (ui-rework 07) is a
  different thing: threaded discussion. A community note is a
  first-class per-person replaceable annotation shown inline on the
  post card.
- Frontend: post card prose needs SelectionArea (wiki's
  `_SelectableProse` pattern), findSelectionRange/buildAnchor against
  plain post text (no markdown), hover affordance over anchored spans,
  a note composer sheet, and the note card rendering on the post.

## Answer

(in progress)
