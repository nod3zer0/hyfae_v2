# Focus Mode (module switch)

Status: shipped (2026-11-15).

Owner direction (2026-11-14): "I am wondering if I could replace wiki and
search with something else... I want just twitter like app with my fact
checks. Just few content flows and modules, and I can choose which
features are part of my app." Confirmed 2026-11-15: "Yeah this is cool.
Module switch would make sense to have too — settings checkbox
'minimalist mode'."

## What shipped

1. **Engine gate.** `Config.DisabledModules []string`; InitEngine skips
   registering any listed module before the engine collects operations
   and subscriptions — nothing else has to answer for an absent module.
   Compose-time filtering of this node's own filter union (the "author
   without wiki" leak) is a non-issue because disabled modules' own ops
   and subscriptions never exist.

2. **Registry introspection.** `Engine.ModuleIDs()` lists every standing
   module; the `net` host grew a `modules` op answering the live
   registry. One source of truth: a disabled module is absent from the
   engine, so it is absent from this answer by construction. The
   frontend consults it once at boot (`activeModulesProvider`), never a
   config passthrough that could drift.

3. **Nav filter.** Each tab names its backing module (`_tabModules`:
   post/wiki/bazaar/dm/profile); `_NavigationShell` filters the disabled
   ones and derives screens, telemetry names, and destinations from one
   `keep` list so they can never disagree. The registry-unreadable case
   fails OPEN (every tab shows): focus mode is a strictness feature, it
   must not blind the app when the registry is unavailable.

## Verification

- Real-engine test (`module_registry_test.dart`): boots the .so with
  wiki+community disabled; the registry omits them while the microblog
  flow (post, moderation, profile) stands. GREEN.
- Visibility-rule test (`focus_mode_nav_test.dart`): a module absent
  from the registry is hidden; the sentinel (unreadable registry) fails
  open; a full registry keeps every tab. GREEN.

## Deliberately not done

- No Settings checkbox surface yet — the config gate is a boot-level
  switch; exposing it as a live Settings toggle needs a restart
  (module registration is init-time), which is a separate UX decision.
- Module switch beyond the nav tab hide: deep internal entry points
  (reports linked to wiki articles, new-note debates) hide per-surface
  by the same registry answer when a flow needs it.
