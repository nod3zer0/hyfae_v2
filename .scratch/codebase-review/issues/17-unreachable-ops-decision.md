# 17 — unreachable ops: wire or delete (owner decision)

Type: task
Status: open
Priority: P2
Source: review cross-cut MEDIUM 7

- `rating.resolveDispute` (`rating.go:997`): disputes can be created/listed but never resolved — ADR-0039 disputer-penalty mechanic can never fire. Wire a UI path or delete the op.
- `wiki.unmute` (`wiki.go:797-808`): zero frontend callers; the mute sheet's all-false `wiki.mute` upsert (`wiki_providers.dart:1562-1568`, no filter in `wiki.sql:276-278`) accumulates a dead row per touched article forever. Wire `wikiUnmute` or make all-false upserts delete and drop the op.
- `topic.autoSignals` (`topic.go:213`): opt-in with no toggle anywhere.
- `relay.set_profile`/`set_serve_capacity` (`relay.go:403-404`): write path for wired failover/serve services with no settings UI.

Needs owner decision per op: wire, or delete. Default if unanswered: leave ops in place, record decision here.

## Comments
