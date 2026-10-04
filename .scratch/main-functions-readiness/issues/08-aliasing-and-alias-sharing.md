# 08: Aliasing and alias sharing — one identity, many names

Type: grilling
Status: open

## Question

The user's live-test note (2026-09-30, on the ticket-02/01 run): "we
will need to think more on aliasing and alias sharing as that will be
used throughout the whole app on lot of places."

Aliases are already load-bearing in more than one place, each with its
own ad-hoc shape — the pattern needs one design, not more one-offs:

- Profile names: a node's kind-0 name is one string, but the same person
  appears under different names across peers' nodes tables and search
  results (the ticket-01 search shows whatever name the local store
  holds, which may be stale or absent).
- Nostr's `a`/`d`-tag identity: wiki articles are (author, d-tag)
  pairs — an author retitling or re-publishing under a new d-tag is an
  alias question the wiki revision chain half-answers.
- Tag vocabulary: `off-topic/<tag>` (ticket 02) and future value-based
  sets assume users mean the same thing by the same tag string; near
  synonyms (`golang` vs `go-lang`) are silent splits in every tag feed
  and every trust-per-tag tally.

Decide the way forward:

- **The unit of aliasing**: what is aliased — pubkeys (same person,
  new key), names (same person, new handle), d-tags (same article,
  new slug), tag strings (same topic, different spelling)? Probably
  several, each with its own mechanism; the design should say which
  are in scope for the app's core loop.
- **Sharing aliases**: an alias is only useful if it travels — is it
  a signed event (a kind in the coordination or label family), a
  wantlist-transported structure, or resolved locally per node (each
  peer merges its own view and never asserts it to others)? Note the
  no-admin boundary: an alias mechanism must not become a naming
  authority.
- **Where the app uses it**: search (matching across aliases), follow
  lists (following one alias follows the person), tag feeds (merged
  vocabularies), trust vectors (per-tag trust keyed on which string?),
  moderation labels (flag on one alias, detach on all?).

Not ship-blocking by the test-user bar today — nothing in the core
loop hard-fails on a missing alias — but it is design debt that
compounds with every new use of names, and the user flagged it
before the compounding gets worse.

## Comments
