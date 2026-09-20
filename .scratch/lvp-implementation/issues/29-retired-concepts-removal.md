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

**Status:** done

- [x] **Decision, recorded before implementing:** pinned tags become device-local
      (SharedPreferences/`shared_preferences`, the mechanism onboarding already
      uses). Pinned tags are a personal-view preference, not network state —
      nothing in the v3 design says they should sync between devices. If syncing
      is later wanted, it is a kind of its own (a signed preference event), not
      `core.config`.
- [x] `pinned_tags_provider.dart` rewritten onto local storage; pin/unpin survive
      restart (today: optimistic, lost on every relaunch).
- [x] `topic_provider.dart` and `topic_autocomplete_overlay.dart`: topic-tree fetch
      and `tag.create` deleted. Compose tag input becomes free-text with
      local suggestions harvested from recently-used tags (device-local; no
      server registry). Autocomplete degrades to suggestions, not validation —
      flat tags need no gatekeeper.
- [x] `core.get_topic_tree`, `core.tag.create`, `core.config.get_prefix`,
      `core.config.set` gone from `backend_endpoints.dart` and from every call
      site; `tag_repair_sheet.dart`'s dependency on the topic tree removed.
- [x] Feed screen still shows the All / Friends tabs plus locally-pinned tag
      tabs, which reload correctly after an app restart.
- [x] `flutter analyze` clean; no provider references the deleted constants
      (ticket 33's generated manifest makes this mechanically checked later —
      here a grep is enough).

## Comments

Done. Implementation notes:

- `topic_provider.dart` is now `tagSuggestionsProvider` (kept in the same
  file to keep the diff small): a device-local most-recent-first list of
  tags the user actually used — composed posts and tag-repair suggestions
  both feed it. `createTag` is gone; nothing is registered anywhere.
- `topic_autocomplete_overlay.dart` deleted — it had no consumers left and
  only existed to surface the topic tree.
- The compose screen's "Create #x" row is now "Add #x" and just adds the
  free-text tag to the post; the tag browser (feed screen) gained a
  "Pin #<typed-query>" row so arbitrary tags are pinnable without a
  registry to list them.
- `pinned_tags_provider.dart` drops its engine event subscription and
  `core.config.*` calls; SharedPreferences under the key
  `pinned_feed_tags`. The feed tabs read it exactly as before, so tab
  layout logic is untouched.
- The FFI test that used `core.get_topic_tree` as its unknown-op probe now
  sends `retired_op` — the property being pinned ("unknown operation →
  error event") doesn't depend on which op name is retired.
- New test file `test/pinned_tags_provider_test.dart`: pin/unpin survive
  a simulated relaunch (fresh container, no engine at all), and the
  suggestion list keeps most-recent-first order, dedupes, normalizes, and
  persists. Suite: 81/81 green, analyzer 0 errors.
- Two-fork review (spec + standards) findings fixed before commit: the
  recent-tags `_maxKept` truncation was dead code (a duplicated `state`
  assignment overwrote it — now one line); the unused `search()` helper
  deleted (both consumers filter inline); `unawaited(_load())` + try/catch
  in both providers, matching the wiki providers' house pattern; pin/unpin
  revert their optimistic state on a failed persist; the misleading
  "Create" comment reworded; `_TagBrowserSheet.topics` renamed
  `recentTags`. The spec fork verified all retired ops are gone (only the
  explanatory comment in backend_endpoints.dart remains) and the
  recorded device-local decision matches the code.
