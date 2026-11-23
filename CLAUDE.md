## No backward compatibility

**Owner directive (2026-11-22): do not build or keep backward compatibility. There are no Hyfae users — nothing exists to be compatible with.** Wire and storage formats may change freely between builds; when a format changes, update every producer and consumer in the same change and delete the old shape. Never add "old peers ignore this field", fallbacks for pre-feature senders, dual-field encodings, or migration shims for prior wire/storage versions. If old code exists only to serve compatibility, delete it in the change that obsoletes it. (User-data migrations for the owner's own devices' live accounts are the one exception — ask before deleting a migration the owner's installed devices still need.)

## Version control

This repo is backed by git but the user works exclusively through **jj (Jujutsu)**. Use `jj` subcommands (`jj status`, `jj diff`, `jj log`, `jj describe`, `jj new`, etc.) instead of `git` for all VCS operations here — never `git status`/`git commit`/`git branch`/etc.

The working copy auto-commits under jj, so a detached-looking `HEAD` in raw git output is normal, not a sign of being about to lose work — don't propose branch/checkout fixes for it. If a jj equivalent for a specific git operation isn't obvious, ask rather than falling back to git silently.

When finishing a ticket (or any other discrete unit of work), run `jj describe -m "<brief message>"` to name the current change, then `jj new` to start a fresh change for whatever comes next. Do this per ticket, not per file edit.

## Formatting

**Never run `dart format` across `lib/`, `test/` or `integration_test/`.** The tree is not formatter-clean (~190 files get rewritten), so a whole-tree format buries the review diff of a real change under whitespace noise — and the real change is what a reviewer is there to read. Format only the files you edited, and if a file you did not touch is badly formatted, leave it. (This happened once: one `dart format lib test integration_test` produced a 192-file diff whose real content was 14 files.)

## Agent skills

### Issue tracker

Issues and specs live as markdown files under `.scratch/<feature-slug>/`. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: `CONTEXT.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Design doctrine

Before any Flutter UI work, read `docs/agents/design-doctrine.md` — the ux-ui kit's rules translated from web/CSS to Flutter tokens, and the verdict on why Playwright gates don't apply (canvas rendering). Enforced by `frontend/test/design_doctrine_guard_test.dart` (raw colors, emoji, one-sided borders, fontSize ratchet) and `frontend/test/theme_contrast_test.dart` (WCAG ratios over the real token values); both run in the normal `flutter test` suite.
