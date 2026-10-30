# 06: Unattach of my own context - the delete-semantics decision

Type: grilling
Status: open
Blocked by: 03
ADR: 0035 (kind 30007 is parameterized-replaceable; what does "this
post has no context from me" look like on the wire?)

## Question

01's yours-section deliberately omitted unattach: replacing is covered
by the 30007 replace rule, but REMOVING my attachment outright has no
op today, and the honest options differ in what strangers' nodes will
show:

1. **NIP-09 deletion request** (kind 5 naming my attach event): relays
   drop the row everywhere; local nodes that missed the request keep
   the row until resync. The "delete is a hint" nostr story, exactly
   as the post module's other deletes do or do not honor it (check
   what the post module's own delete does before choosing its shape).
2. **An empty-marker replacement** (a 30007 with the same d and no
   context tag): latest-wins everywhere relays already enforce, and
   ingest treats it as the row's tombstone. Deterministic, at the
   price of a tombstone event shape nothing else in the kind uses -
   and ingest (attachContextFromEvent) currently REJECTS triple-less
   events as malformed, which would need to learn the tombstone.
3. **No unattach at all** (replace-only forever): the YAGNI branch;
   removing is what mute does for MY view, and my attachment stays for
   others. Needs an explicit owner call because the replace sentence
   otherwise quietly promises a way out that does not exist.

➡️ Recommendation: (1), one `post.detachContext` op that signs a
deletion request and drops the local row with a staleness rule the
same as the notes' delete precedence, IF the post module's existing
deletes already follow NIP-09; (2) if they do not. Decide with the
delete-precedence answer in hand, not before.

## Comments
