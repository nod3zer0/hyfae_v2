# 05: `#e` / `#l` filters — making editions findable over the network

Type: task
Status: done
Blocked by: 04

## Question

Tickets 03 and 04 put a language label and an edition link on the wire,
but this node can only see links on notes it already holds. Find an
author's Czech edition of a post we hold the English of, from a relay,
which today is **not expressible** in this codebase. This ticket is the
missing capability — generic tag-value queries — and it is deliberately
its own ticket because the capability is reusable (moderation labels by
namespace, wiki revision lookups by `d`, NIP-32 label queries) and
because it is the one piece that touches the network layer's contract.

## The gap, measured

- Our transport-agnostic filter, `network.Filter`
  (`pkg/v3/network/query.go:22`), exposes `IDs`, `Authors`, `Kinds`,
  `Tags`, `Since`, `Until`, `Limit`. Its `Tags []string` (`query.go:26`)
  means **topic hashtags** — it lands on the `note_tags` SQL path, it is
  not "the `t` tag on the wire". So there is no way to ask for `#e`,
  `#d` or `#l`.
- One layer down, the wire type is already general: `go-nostr v0.52.3`'s
  `nostr.Filter.Tags` is a `TagMap` = `map[string][]string`, and its
  JSON encoding emits `#e`/`#l` keys natively. The gap is entirely ours.
- `toNostrFilter` (`pkg/v3/network/dialer_wss.go:150`) is **the single
  Filter-to-wire conversion in the tree** — used by both `Query`
  (`dialer_wss.go:91`) and `Subscribe` (`dialer_wss.go:107`). So the
  change is one field plus one mapping line, and both call paths inherit
  it.
- NIP-01 makes it worthwhile rather than merely possible: single-letter
  tags are *"expected to be indexed by relays"*, and PR#2451's own
  closing line is that `lang` labels let relays serve
  `{"#l": ["pt"]}` *without any further changes*.

## Scope

1. **Add an explicit tag-value field, do not overload `Tags` (spec
   decision 5).** Shape roughly `TagValues map[string][]string` keyed by
   single letter (`"e"`, `"l"`, `"d"`), mapped to `nostr.Filter.Tags["e"]`
   etc. Overloading `Tags` would corrupt both meanings at once: one is a
   SQL join over `note_tags`, the other is a wire tag query, and a
   caller passing `"e"` into the topic path would silently match
   nothing.
2. **Local query parity.** `Notes().Query` must honour the same field,
   or a caller cannot write one code path for "what I hold" and "what
   the network has". For `#e` the `post_editions` / `post_mentions`
   edge tables are the index; for `#l` it is the `Lang` field from
   ticket 03. Where the local store genuinely cannot answer a tag query,
   say so in the field's doc comment rather than silently returning
   empty — a caller that thinks it filtered locally and got nothing is
   the worst outcome.
3. **Relay planning.** A tag query needs a relay plan, and the existing
   plans are author/tag shaped. An edition lookup should prefer where the
   *original* was seen (`Note.SeenOn`, already seeded into
   `NewReply`'s `RelayHints` at `note.go:127-142`) — the sibling
   edition is most likely on the relay that carried the original. Reuse
   `RelayHints` rather than inventing a second mechanism. Consider
   `FallbackToBootstrap` deliberately and record the choice: the cost of
   a bootstrap query for a miss versus the cost of never finding a
   stranger's translation.
4. **On-demand edition fetch.** `post.editions` (ticket 04) currently
   answers from held notes. Add a network pass, bounded: one `#e` query
   for the group root, fan out over the planned relays, with a timeout
   and a result cap, and **the held-only answer returned on any failure**
   — a slow relay must not make the switcher show nothing. The honesty
   rule applies to the UI: if a group is incomplete, the switcher shows
   the languages it actually has, not a promised third button.
5. **Watermark/wantlist interaction.** Editions are ordinary `kind:1`
   notes, so they should flow through normal ingestion and count in the
   30006 watermarks. Verify the *follower* side too: a gap-fill that
   never learns about edition notes will report phantom gaps. Check
   rather than assume, as in ticket 04 scope 6.
6. **A second consumer, to prove the abstraction.** Wire one genuinely
   different query through the new field — the natural candidate is a
   `#l`/`lang` feed-axis query, or a `#d` lookup for a wiki revision by
   coordinate. A capability added for one caller and never exercised by
   a second is usually the wrong shape. If no second consumer fits,
   record why in this file rather than inventing one.

## Seams (pre-agreed, TDD order)

1. **`toNostrFilter` mapping.** Pure function, direct test: a Filter
   with `TagValues{"e": {"abc"}}` yields a `nostr.Filter` whose `Tags`
   has `e → ["abc"]` and whose JSON is `{"#e":["abc"]}`. Same for `l`
   and `d`. This is the whole capability in one function — test it
   first, at the seam where it is cheapest.
2. **Local store parity**, at the sqlstore seam (`:memory:`): a tag
   query returns exactly the notes whose edges/`Lang` match, and
   composes correctly with the existing `Authors`/`Kinds`/`Since`
   constraints and the discovery-row exclusion that every other read
   applies.
3. **A fake-relay round trip.** The existing wss/network test doubles
   stand in for a relay; assert the REQ the client actually sends
   contains the tag query, and that events returned through it land in
   the store with their edges intact. This is the seam that would catch
   a marker-position bug of the kind ticket 04 seam 2 guards locally.
4. **Bounded-failure behaviour.** With a relay that never answers,
   `post.editions` still returns the held group within a test-shrinkable
   timeout — exported cadence/timeout vars per the
   `RedeliveryCooldown`/`EmbedBackfillCadence` convention so the test
   does not sleep for real seconds.

## Acceptance

- An `#e` REQ from a clean node finds and stores a sibling edition that
  was never in its store, and `post.editions` then reports it. End to
  end, over the fake relay, not unit-only.
- `{"#l": ["cs"]}` reaches the wire correctly and filters locally the
  same way.
- Existing queries are byte-identical: `toNostrFilter` output for every
  pre-existing call site is unchanged (a golden-style test over the
  current call shapes is cheap and rules out a regression in the pump's
  global subscription — the risk that a generalisation of the filter
  type silently alters the ingestion REQ).
- Unreachable relay → held-only group returned, no error surfaced,
  nothing hung.
- Full backend suite green; `GOOS=js GOARCH=wasm -tags nop2p` still
  builds (the yggdrasil/P2P transport tier must not gain a hole where
  the wss tier's new field is silently ignored — if the P2P path cannot
  carry a tag query, make it return an explicit "unsupported" rather
  than an empty result).

## Notes

- If the P2P transport cannot express this query, the honest behaviour
  is a loud "not supported on this transport", not an empty list — the
  two look identical to the caller and one of them is a bug farm.

## Completion record

- **The field (scope 1).** `network.Filter.TagValues
  map[string][]string`, with a doc comment stating the
  topic-tags-vs-tag-values distinction and the per-letter local
  parity contract. `toNostrFilter` merges each letter into
  `nostr.TagMap` under its own key (go-nostr marshals TagMap keys
  as `#<letter>` natively — verified against its easyjson encoder,
  filter_easyjson.go:268); the topic path (`Tags` → `"t"`) and the
  value path share the map without collision. One field, one
  mapping block, and both Query and Subscribe inherit it
  (`toNostrFilter` remains the single conversion point).
- **Local parity (scope 2).**
  `NoteRepository.QueryByTagValues(ctx, tagValues, filter)`:
  "l" matches the declared Lang (re-derived from Raw, so the
  match runs post-read in Go); "e" walks post_editions OR
  post_mentions single-hop (the literal value match a relay's #e
  index performs, NOT EditionGroup's transitive walk — pinned by
  test); "d" matches DTagFromNoteRaw (new helper in network/lang.go
  pattern, because noteFromRow deliberately does not populate DTag
  and no derivation helper existed). Every other constraint of the
  accompanying filter (Kinds, Authors, Since/Until) and the
  discovery-row exclusion apply. An unknown letter is an explicit
  error (`notes: tag letter %q is not locally queryable`), never a
  silent empty list — the ticket's own bug-farm warning. The #e
  query runs raw SQL with json_each (sqlc's analyzer cannot
  resolve bind params inside json_each — the documented
  DeleteByKindOutsideAuthors precedent; query text lives in
  queries/editions.sql for documentation).
- **Relay planning (scope 3), with a recorded deviation — SUPERSEDED
  by ticket 08.** The ticket's "prefer where the original was seen
  (Note.SeenOn)" could not be implemented at the module layer at the
  time: relay provenance did not survive the event pump. The pump
  (startEventPump in cmd/hyfae_ffi) unmarshals Raw and calls
  DeliverEvent with the bare event — SeenOn was dropped before any
  module saw the note. The plan shipped then:
  QueryHistorical mode (thread-home hints when a caller has them)
  + FallbackToBootstrap, with the cost-of-a-miss reasoning the
  ticket asks recorded in the code comment: a bootstrap query for
  a miss is one bounded REQ; never finding a stranger's translation
  is the failure the ticket exists to fix. Ticket 08 (the product
  owner's follow-up) made the refinement real WITHOUT changing
  DeliverEvent's contract: the pump writes n.SeenOn into a
  note_origins table through the store (a second sink role beside
  the discovery ring), and fetchEditionSiblings seeds its
  RelayHints from OriginsFor — hints-first planning, the
  bootstrap fallback still standing behind it.
- **On-demand edition fetch (scope 4).** post.editions now runs a
  bounded network pass after the held-group read: one #e query per
  held member (historical mode, bootstrap fallback, cap
  maxEditionFetch=50), ingesting through the module's own
  noteFromEvent so a fetched sibling is bit-identical to a
  subscribed one, edges persisted under the same held-target rule
  as the subscription path, then one re-read of the group. THE
  BUDGET: ConnectionManager.Query takes no context, so a
  never-answering relay cannot be cancelled mid-flight — only
  outrun. The pass runs in a goroutine and the op answers on
  whichever finishes first: the fetch (answers the merged group)
  or EditionFetchTimeout (exported var, the
  RedeliveryCooldown/EmbedBackfillCadence convention; 5s default,
  shrunk to 50ms in the test). The orphaned goroutine's stores are
  idempotent upserts, so a late-landing sibling shows up on the
  next read — the honest degrade, never a hang, and never a
  promised button the group cannot render.
- **Watermark/wantlist (scope 5), verified not assumed.** The
  count side was ticket 04's verification (countKindsSince counts
  all author notes per kind; an edition is an ordinary kind:1).
  The follower side: gap detection is count-based per author
  (DetectGaps), so an edition ingested through any path counts
  like any post; an edition NEVER received is invisible to gap
  detection by construction (gaps are about counts, not kinds).
  No phantom-gap shape exists for editions specifically. The
  wantlist's RefEvents field remains peer-served only — extending
  it to relays via #e is possible now but changes the two-phase
  fetch negotiation's shape; deliberately not done (recorded
  here rather than half-wired).
- **Second consumer (scope 6).** wiki.listRevisions on a thin
  article (an article this node has heard of — a merge target, a
  post's wiki-context — but holds no revisions of) now asks the
  network by #d + author and ingests through revisionFromEvent —
  genuinely different query shape (d-letter, author conjunct,
  revision normalization), proving the abstraction is not
  edition-shaped. Wiki's own widen-thin conventions hold:
  best-effort, re-read after fetch.
- **Tests, by seam.** (1) tagfilter_test.go: pure mapping for e/l/d
  incl. the wire JSON form; topic+value composition; golden over
  every pre-existing call shape (the only #-key a legacy shape may
  emit is #t, and only when it carries topic tags). (2)
  notes_test.go: #l matches declared lang (with kind conjunct),
  #e walks edges single-hop (sk-edition pointing at cs-edition
  must NOT match #e=original), unknown letter errors explicitly.
  (3) tagfilter_dialer_test.go: real localrelay round trips — #e
  with the marker at index 3 finds the never-held sibling with its
  L/l pair intact; #l matches exactly the cs note.
  editions_network_test.go: module-level round trip — the recorded
  REQ carries #e=[original-id] and the fetched sibling (by a
  different author) lands in the store and answers in
  post.editions. (4) the silent-relay test: every relay Query
  hangs 10s, the op answers the held pair in <5s (timeout shrunk
  to 50ms). Second consumer: TestWiki_ListRevisionsWidensThinByDTag.
- **Acceptance.** Full backend suite green; wasm cross-compile
  (GOOS=js GOARCH=wasm -tags nop2p) green. The P2P-transport
  clause: the P2P tier has no Dialer registered anywhere (the
  engine registers exactly one WSS dialer, peerDialer), so
  TagValues cannot be silently dropped by a transport that cannot
  carry it — no unsupported-shape hole exists to close.

## Post-review note (the /code-review pass over tickets 03-06)

The review confirmed the recorded relay-plan deviation holds (the
pump's Raw unmarshal really does strip relay provenance), and flagged
that ticket scope 2's "one code path" goal is not fully met: local
parity lives in QueryByTagValues as a separate method, so callers
branch between conn.Query and the repo call. Recorded here, not
half-wired: unifying them means either growing a local Query onto
NoteRepository or folding the repo into the network layer's
ConnectionManager — both architecture changes beyond this ticket's
boundary. Also cleaned in the same pass: the filter cascade in
notes.go now uses slices.Contains, and two dead test vars are gone.
