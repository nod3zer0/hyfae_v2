## Version control

This repo is backed by git but the user works exclusively through **jj (Jujutsu)**. Use `jj` subcommands (`jj status`, `jj diff`, `jj log`, `jj describe`, `jj new`, etc.) instead of `git` for all VCS operations here — never `git status`/`git commit`/`git branch`/etc.

The working copy auto-commits under jj, so a detached-looking `HEAD` in raw git output is normal, not a sign of being about to lose work — don't propose branch/checkout fixes for it. If a jj equivalent for a specific git operation isn't obvious, ask rather than falling back to git silently.

## Agent skills

### Issue tracker

Issues and specs live as markdown files under `.scratch/<feature-slug>/`. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: `CONTEXT.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.
