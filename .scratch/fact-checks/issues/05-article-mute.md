# 05: article mute — two independent switches

Type: task
Status: todo
Blocked by: 04

Per-article, node-local mute with two independent options (owner's
Q11): `muteRevisions` (suppress this article's `wiki.revised`
notifications) and `hideAttachments` (stop rendering this article's
teaser in post context lists this node sees). Personal surface
hygiene, never federated, never a social signal.

Storage: `wiki_mutes(author, dTag, mute_revisions, hide_attachments)`
— ops `wiki.mute` / `wiki.unmute` / `wiki.mutes`, mirroring the
moderation module's own mute op names and node-local shape.

Consumers: ticket 04's emission checks muteRevisions before notifying;
`post.getContext` filters attachments whose article is
hide-attachments-muted (ordering/`WotScore` logic untouched — the
filter runs before the rescale).

Tests: muted-revisions article emits no wiki.revised for a
stakeholder; hide-attachments removes the teaser from getContext while
a non-muted article's stays; unhide restores it; the two switches are
independent.
