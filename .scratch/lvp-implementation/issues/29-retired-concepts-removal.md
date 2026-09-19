# 29: Retired concepts removed — topic tree, tag registry, engine-side config

**What to build:** Four `core.*`/`topic.*` operations are relics of a model the
domain doc already retired. `CONTEXT.md` defines **Tag** as "flat and global…
Not hierarchical — relatedness between tags comes from co-occurrence, never a
declared parent," which is exactly what `get_topic_tree` (a topic *tree*) and
`tag.create` (a server-side tag registry) were built for in the old engine.
Building a v3 module to restore them would re-import a concept the glossary
killed — the tracker-fidelity equivalent of the silent-gap bug this whole batch
sprang from. The fourth op, `config.get_prefix`/`config.set`, is old-engine
settings plumbing whose only live consumer is pinned feed tabs. Replacing it with
device-local storage is a decision point, not a fact (see below).

**Blocked by:** 22 (removal is trivially safe once nothing swallows errors — so a
lost call site shows up instead of vanishing)

**Status:** open

- [ ] **Decision, recorded before implementing:** pinned tags become device-local
      (SharedPreferences/`shared_preferences`, the mechanism onboarding already
      uses). Pinned tags are a personal-view preference, not network state —
      nothing in the v3 design says they should sync between devices. If syncing
      is later wanted, it is a kind of its own (a signed preference event), not
      `core.config`.
- [ ] `pinned_tags_provider.dart` rewritten onto local storage; pin/unpin survive
      restart (today: optimistic, lost on every relaunch).
- [ ] `topic_provider.dart` and `topic_autocomplete_overlay.dart`: topic-tree fetch
      and `tag.create` deleted. Compose tag input becomes free-text with
      local suggestions harvested from recently-used tags (device-local; no
      server registry). Autocomplete degrades to suggestions, not validation —
      flat tags need no gatekeeper.
- [ ] `core.get_topic_tree`, `core.tag.create`, `core.config.get_prefix`,
      `core.config.set` gone from `backend_endpoints.dart` and from every call
      site; `tag_repair_sheet.dart`'s dependency on the topic tree removed.
- [ ] Feed screen still shows the All / Friends tabs plus locally-pinned tag
      tabs, which reload correctly after an app restart.
- [ ] `flutter analyze` clean; no provider references the deleted constants
      (ticket 33's generated manifest makes this mechanically checked later —
      here a grep is enough).

## Comments
