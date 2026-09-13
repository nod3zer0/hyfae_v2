# Wiki revisions move off the NIP-33 replaceable kind

Wiki articles currently use kind `30818`, in Nostr's parameterized-replaceable range — confirmed against real relay behavior that a relay deletes the previous revision the instant a newer one is published for the same `(kind, pubkey, d-tag)`. A fork pointing at a superseded base revision therefore points at bytes no relay retains, by protocol guarantee, not a retention-tuning accident. The only surviving copy is on a peer who was online while it was current — making backfill (ADR 0015) the sole possible recovery path for wiki history under the current design.

Wiki revisions move to a non-replaceable kind: a fresh, immutable event per revision, with the article's coordinate carried as an ordinary reference rather than the NIP-33 identity. "Current head" becomes a query over retained revisions rather than something the protocol enforces by deleting the rest. This does not eliminate the need for backfill — a relay can still prune for other reasons — but removes the guaranteed, immediate deletion NIP-33 forces today.

The fulfiller side must also gain the ability to serve a specific historical wiki revision by event id — today it only serves current heads or `post`-table rows, never `wiki_article`.
