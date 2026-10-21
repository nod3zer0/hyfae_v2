# 04: wiki.revised notifications to stakeholders

Type: task
Status: done

On ingesting a revision (the subscription path that already saves
foreign revisions), the wiki module notifies the local user when they
hold a stake in the article (ADR 0034): saved to library
(`wiki_library`), authored a revision or merge request on it, proposed
a merge into it, commented on it (notes with root in the article's
revision ids), or attached it to a post (`post_wiki_context`).
Endorsement deliberately does not subscribe — an upvote is not a
relationship.

One notification per revision: `module.Notification{Module: "wiki",
Type: "wiki.revised", For: self, Payload: {author, dTag, revisionID,
title}}` through `ctx.Notify` — the merge notifications' own emission
pattern (ingest-side, never local-write-side). Persisted rows arrive
free via the store notifiers (FFI sinkNotifier, hyfsim storeNotifier).

Stake lookup is one grouped query per ingested revision, not per-role
loops (the traction-query precedent).

Tests: a commenter on revision R gets wiki.revised when R2 lands; a
saver gets it; an endorser-only does not; a stranger does not; the
author's own publish does not notify themselves (the For/self check
already handles this at the notifier, keep the emission honest too).
