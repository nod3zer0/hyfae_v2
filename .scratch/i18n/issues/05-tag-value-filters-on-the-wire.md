# 05: `#e` / `#l` filters — making editions findable over the network

Type: task
Status: open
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
