# 08 — Compose frontend: extract URLs

`Type: task` `Status: resolved`

Compose screen: extract absolute http(s) URLs from the draft with the same
normalization as the backend (single source: keep the Go normalization and
a Dart mirror consistent — add a shared test fixture file both sides read).

Wait — backend stamps from body; decide: composer sends only `tags`,
backend does extraction+normalization (one implementation, no Dart
mirror). Composer change is only passing through if payload shape needs
it. Verify and shrink this ticket accordingly.

## Answer

Shrunk to nothing, as the ticket anticipated: extraction lives in the
backend's handleCreate (one implementation, no Dart mirror), and the
composer already sends plain content. The frontend consumes `urls` off
the feed payloads instead.
