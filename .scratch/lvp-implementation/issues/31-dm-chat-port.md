# 31: DM/chat — honest placeholder now, v3 port when its shape is decided

**What to build:** Direct messaging in two phases, because the honest state of DM
is: the nav tab is primary, every `chat.*` call hits an unknown module, and the
v3 port is real design work (NIP-59 gift-wrap, message state, and — per ticket
32 — it's the surface that most wants push delivery). A cut that's recorded and
reflected in the UI is honest; a silently-failing chat tab is what this batch
exists to eliminate. Phase 1 ships in this batch: the tab stays, and the screen
says "not ported to v3 yet" instead of pretending. Phase 2 is the actual module,
whose open questions are part of its scope, not someone else's.

Per the batch-scope decision, DM is **not** part of ticket 17's criterion-2
workflow (friend, post, comment, react, wiki) and must not block that ticket.

**Blocked by:** Phase 2 only: 32 (push transport — a chat whose new messages
arrive only on a 5 s poll is the wrong product shape; 32 decides that)

**Status:** phase 1 done (2026-09-20); phase 2 open, blocked by 32

## Phase 1 — honest placeholder

- [x] DM home and chat screens render a clear "Direct messages are not yet
      available on the new engine" state behind the existing nav tab (kept,
      not removed — decision of this batch).
- [x] `dm_provider.dart`/`dm_chat_screen.dart`'s `chat.list`/`get_messages`/
      `send` calls parked or deleted with the screen; the fire-and-clear local
      echo that makes an unsent message appear (a false-success path 22 flags)
      goes with it. (The screen's dead `chat_update` push handler is removed by
      22 with the rest of the handler sweep — this phase retires the screen
      itself.)

Implementation notes: `dm_chat_screen.dart` and `dm_provider.dart` deleted
(the `chat.list`/`get_messages`/`send` calls, the DmConversation/DmMessage
models, and the send path went with them — nothing else referenced them).
`dm_home_screen.dart` is now a stateless honest placeholder rendering
EmptyStatePlaceholder ("Direct messages are not yet available on the new
engine") behind the unchanged nav tab in `app.dart`. The screen's follow-list
peer browser moved out with it — that data belongs to Phase 2's real module.
No new tests: the placeholder is a static widget with no logic to exercise;
the full suite (82/82) and analyzer (11 pre-existing infos) stay green.

## Phase 2 — the port (scope questions to settle first)

- [ ] **Transport of the wrap**: gift-wrap (NIP-59) over relays (inbox-relay
      routing per the glossary's `Mentions`/`Recipients` mechanism), over direct
      P2P (Yggdrasil/libp2p, ticket 15/16 substrate), or both tiers — decide, it's
      the ticket's central question.
- [ ] **Message state**: append-only events only, or read receipts/deletion — the
      glossary has no term for either yet; whatever is chosen gets one.
- [ ] **Conversation state**: client-derived from events, or a server-side thread
      store like `chat` was; v3's grain (repository + modules, no legacy chat
      store) argues for derived.
- [ ] Module `chat` (or better name — the glossary hasn't named DM; if Phase 2
      settles the model, add the term to `CONTEXT.md` first).
- [ ] Dart cutover back from the placeholder; live round trip between two
      testbench identities: send → recipient receives without polling longer
      than 32's chosen mechanism allows.

## Comments
