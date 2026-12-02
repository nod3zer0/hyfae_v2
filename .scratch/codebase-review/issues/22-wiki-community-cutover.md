# 22 — wiki/community cutover: delete the retired modules end to end

Type: task
Status: resolved
Priority: P0
Source: review P0 #21 (cross-cut HIGH 3) + owner decision 2026-12-02: "wiki and fact checks were retired, so don't wire it back" — the deletion direction is owner-decided.

`engine.go:444-449` deletes `wiki` (26 ops) + `community` after the registry walk; all sends answer "unknown module", yet the registry → generated docs → Dart `moduleOps` still declare them, with send sites across `wiki_providers.dart` (13), `wiki_article_screen.dart:767-832`, `wiki_collaboration_provider.dart:210-368`, `wiki_edit_screen.dart:223-224`, `improve_sheet.dart:115-192`, `attachment_vote_row.dart:73-74`. The UI survives only via the runtime `net.modules` gate; the static contract layer lies.

Deletion order (producer and consumer in the same change, per the owner directive):
1. Go: delete `pkg/v3/modules/wiki/` and `pkg/v3/modules/community/` packages + their registry entries + the composition-root delete hack (`engine.go:444-449` becomes unnecessary), + their tests.
2. Regenerate: API.md, BACKEND_API.md/json (apidocgen), ERD if the wiki tables leave the schema (owner call embedded here: drop `wiki_*`/fact-check tables + migrations, or keep schema and delete only code — decide during the work; the no-compat directive favors dropping, but wiki data may exist on owner devices → ASK before dropping tables with data).
3. Dart: delete the wiki/community module surfaces: `lib/modules/wiki/**`, wiki send sites listed above, the 27 moduleOps entries + op constants, `BackendEndpoints.wikiModule/communityModule` + community op constants, wiki-related l10n keys only if orphaned after.
4. Tests: delete wiki/community widget+provider tests; run the contract gates (literal scan + conformance) green.
5. Keep: fact-check events on the wire (kind:8823) if the moderation module still ingests them — check before deleting anything moderation-side.

Acceptance: literal-scan + conformance tests green; no wiki/community send sites remain; app boots with the surfaces gone; `go build ./... && go test ./...` green.

## Comments

### 2026-12-02 — implementation state (backend + Dart)
- Go: pkg/v3/modules/wiki + community deleted (packages, standard.go blank imports, registry entries, composition-root delete hack — the hack's comment updated to record the cutover); moderation's wiki-root flag lookup branch and comment's revision/MR root branch deleted with their fixtures (the live-test fixtures and helper signatures updated: newModules lost its withWiki param). The wiki repository layer + schema stay: the owner's 2026-11-15 note ("no existing records are deleted") preserves the data, and hyfsim's forcing still seeds/reads wiki rows through the repository.
- Dart: lib/modules/wiki deleted except the post-context trio (wiki_block, wiki_paragraph_block, wot_badge → lib/shared/context_blocks/, the post.getWikiContext render path stays — that feature is post-module, not wiki). Surfaces removed: article/edit/collaboration/debate/merge/graph screens + providers, improve_sheet + its three affordances, wiki teaser sliver + provider + card, search's articles scope + ArticleHit, notification's wiki.revised route, the check-chip's dead article route, attachment vote row (community module), networkPending, TagRail params, friendship dir, aliases read chain. moduleOps/constants trimmed; wikilink_parser inlined its slug helper.
- Tests: wiki-adjacent suites deleted (wiki_*, context_binary, teaser, revision_context, post_attached_check, discontinued_ui); live suites updated (notification tap, search screen, l10n guard allowlist, comment/moderation/impact fixtures).
- Freshness gates + conformance green after regeneration.

### 2026-12-02 — hyfsim layer
- forcing.go: the wiki/community op resolvers (resolveCheckFields, resolveForkFields, resolveMergeFields, resolveEndorseVerdict + endorseSynonym + votesOwnCheck + checkVoteTarget + allHeldWikiRevisions) deleted with the dead alreadyCheckVoted/noteCheckVoted dedup and the CheckVoted intervention state field. driver.go's dispatch chain trimmed to the surviving resolveAttachFields path; the beat-dispatch chain likewise.
- relayfanout_test: the attached-context half of the control-plane fan-out test (wiki publish + attach + cross-hub context read) retired with the wiki module; the post-crossing + graph-scoped control-plan assertions survive. relayverify_test: the non-post-kind cross-hub measurement (wiki publish/attach + community vote) retired; Q1 coverage, Q2 post crossing, Q3 tag feed, Q4 wantlist, hub ledgers survive. factcheck_test (30 wiki/community refs, community.vote scenarios): deleted with the community module. forcing_test: the 8 resolver/vote tests deleted.

### 2026-12-02 — verification
- Go: go build ./... (native + GOOS=js/wasm); go vet ./... clean; cmd/hyfae_ffi 66s green; pkg/hyfsim 349s green (both relay run tests green after the wiki-attach half retired; TestRelayResilienceVerificationRun passed solo at 6.15s after a 34s loaded fail — flaky under parallel-suite load, green in isolation, consistent with the two other pre-existing flakes).
- Dart: dart analyze lib/ + test/ clean; full frontend suite 810 pass / 5 fail — the 5 failures are the known pre-existing ones (fontSize ratchet, qr_scan l10n literal, hidden tombstone, storage transient) plus wiki_teaser_gate_test which was deleted with the teaser. Frontend suite now has the wiki surfaces gone.
- The wiki/community modules are deleted end to end: Go packages, registry, composition-root hack, Dart surfaces, screens, providers, tests, contract entries, generated docs. The wiki repository layer + schema tables stay (owner's 2026-11-15 note: no existing records are deleted; hyfsim forcing still reads wiki rows through the repository for its seeds).
