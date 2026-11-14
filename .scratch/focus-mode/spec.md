# Focus mode — disable fact checks and wiki

Status: open
Filed: 2026-11-14.

Owner note, verbatim:

> Add ability to disable fact checks and wiki as I am thinking of
> removing it and focus on the twitter instead.

## What this is and is not

- **Is**: a config-gated kill-switch that omits the wiki and
  fact-check (community) modules from the engine entirely — their
  ops, subscriptions, and events never stand; the frontend hides
  their surfaces.
- **Is not (yet)**: removal. The owner is *thinking of* removing
  them; disable-first is the honest middle step — it proves the
  microblog flow stands alone, keeps the module code shippable for the
  thesis's "modularity" claim (a module that can be switched off is
  the module-contract story made visible), and defers the delete
  decision until the focus experiment has data.

## Mechanism

- Modules self-register via `module.Register` in package init
  (`wiki.go:39`, `community.go:36`), collected by the standard
  manifest's blank imports (`standard.go:10,27`). The gate therefore
  belongs at the **composition root**: `engineConfigSpec` gains a
  `disabledModules` list (default empty); InitEngine filters the
  manifest's module map before `engine.New`.
- Frontend: the routes/tabs that call wiki/community ops get the same
  config (the engine already reports its module registry — the
  conformance test machinery can tell Dart what stands, or the config
  passes through); a hidden module's screen routes render the honest
  "not available" state rather than dead buttons.
- Wiki **articles referenced by posts** (imeta attachments) must not
  break rendering when the module is off: the attachment rendering
  path already tolerates unresolvable targets — verify, don't assume.

## Risks to check

- `post.getContext`'s attached-context path (ADR 0034/0035) calls into
  the community module — the seam must degrade to "no context
  available", not error.
- Demoseed/hyfsim compositions that stand these modules unconditionally.
- The i18n/archdoc gates that enumerate expected modules.

## Acceptance

1. `"disabledModules": ["wiki", "community"]` boots a fully working
   microblog: post/comment/feed/tags/trust/notifications all green.
2. Wiki/community ops answer "unknown module" (the standard error),
   and the frontend hides their entry points.
3. Without the key, byte-for-byte current behavior.

## Settled (2026-11-14)

How the frontend learns: **registry introspection** — one source of
truth. The engine exposes its live module registry (a modules.list op
or the manifest in an init response) and every disabled module's UI
entry point consults it once at boot; config passthrough would be a
second copy of the same fact that can drift.
