# 03: Tag block/mute — the missing exit

Type: grilling
Status: open

## Question

A test user who hits an unwanted tag in their feed has no exit except
unsubscribing from everything: there is no tag block/mute op anywhere
(topic, post, relay modules), and the frontend's moderation sheet
self-documents as report-only by decision ("block/mute has no op").

Decide the way forward:

- **Backend**: a blocked-tags store (local-only verdict, like
  relay.set_enabled's disabled flag) with an op shape — where does it
  live (post module? topic module? a follow-module sibling?), and what
  does it affect: feed assembly (the pump's subscription plan and the
  client-side feed merge), the discovery ring, tagCounts' chip rail,
  retention scope?
- **Frontend**: where does a user block a tag — long-press on the tag
  chip, the moderation sheet gaining its documented missing half, the
  feed filter sheet? Where do they see and undo their blocked list?
- **Relation to moderation labels**: a blocked tag is a *personal*
  verdict; a flag is a *social* one. Keep them strictly separate (no
  signal event, no tally contribution) or wire the block into the
  moderation signal fabric?

Ship-blocking by the settled triage: no test user should be trapped in
a feed they cannot shape.

## Comments
