# 01: User search — finding people without knowing their key

Type: grilling
Status: open

## Question

A test user who follows no one and knows no npubs is stranded: the app's
core loop starts with finding people, and the only "find a user" path
today is pasting an exact hex/npub into the follow dialog on the profile
screen. The backend has no user-search op at all (`profile` has only
get/set/fetch-by-pubkey; the `nodes` table holds name/avatar_url but has
no substring search exposed as an op), and the frontend's search icon
opens wiki article search only.

Decide the way forward:

- **Backend op shape**: a `profile.search` (or similar) over the `nodes`
  table — substring on name/display_name, and/or npub-prefix matching.
  What indexes does the local SQLite table need, and what happens on a
  cold store (no kind-0s ingested yet — does search fall back to a
  network query over relay directory services, a wantlist-shaped ask, or
  stay local-only)?
- **Frontend surface**: does the feed app bar's search icon become a
  unified search (users + wiki articles + tags), or does user search get
  its own entry point? Where do results surface (a people list with
  follow buttons, inline preview)?
- **Reachability of strangers**: search over locally-ingested nodes only
  finds people whose kind-0 the node has already seen (follows ring +
  discovery ring). Is that enough for the test-user bar, or does the
  design need a "not found — fetch by npub" escape hatch?

Ship-blocking by the settled triage: this is the core loop's front door.

## Comments
