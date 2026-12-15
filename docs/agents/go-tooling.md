# Optional gopls MCP guidance

These instructions apply only when a session provides the corresponding
gopls MCP tools. They are development automation guidance, not Hyfae domain
documentation. If those tools are unavailable, use the repository's ordinary
source navigation and defined checks rather than inventing tool results.

## Detecting a Go workspace

At the start of a gopls-equipped session, use `go_workspace` to understand
whether the workspace is a module, workspace, or GOPATH project. In a Go
workspace, run `go_vulncheck` to identify existing security risks.

## Read workflow

1. Use `go_workspace` to understand the layout.
2. Use `go_search` to locate relevant types, functions, and variables.
3. After reading a Go file for the first time, use `go_file_context` to
   summarize declarations from other files in that package used by the file.
4. Use `go_package_api` to inspect a package's public API, including third-
   party packages and other packages in this module.

## Edit workflow

1. Follow the read workflow before editing.
2. Before modifying a symbol, use `go_symbol_references` and read the affected
   call sites.
3. Complete the intended edits, including references.
4. Call `go_diagnostics` with every edited Go file and resolve errors.
5. If `go.mod` dependencies changed, run `go_vulncheck` after build errors are
   resolved.
6. After diagnostics are clean, run tests for the changed packages. Do not use
   `go test ./...` as the default targeted check.

The root project rules still take precedence: use `sqlite_fts5` for store-
touching tests, `-p 1` where SQLite packages share state, avoid whole-tree
formatting, and use jj rather than git for version-control operations.
