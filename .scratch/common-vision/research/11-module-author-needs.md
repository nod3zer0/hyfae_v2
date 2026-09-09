# What a module author needs

Research for `.scratch/common-vision/issues/11-module-author-research.md`.
Date: 2026-09-09.

Half 1 is an audit of the **live tree** at HEAD (`0ff5f2b`) — every count below was produced by
mechanical measurement of `backend/pkg/{friendship,twitter,comment,wiki}` and is reproducible.
Half 2 is prior art, read from the systems' own source and reference docs.

---

## TL;DR

**43% of the executable lines in the four audited modules are substrate plumbing** — 1,497 of
3,454 non-blank, non-comment, non-import lines. Ranked by lines removed, the substrate must
provide, in order: (1) typed operation dispatch, (2) a domain-typed storage port,
(3) an event codec, (4) a publish pipeline, (5) an observability/error policy, (6) a context.

The contract should be **Caddy-shaped**: a one-method mandatory interface, a strictly typed
host-supplied `Context` (embedding `context.Context`, containing no `any`), capability opt-in
via **optional interfaces the host type-asserts** (`database/sql`'s driver pattern),
operations and subscriptions **returned as data** (Terraform's `[]func() resource.Resource`),
and registration by **`init()` into a pure catalogue plus a blank-import manifest** — so adding
a module never edits engine logic. Declared background subscriptions are the one piece with no
adequate prior art and must be designed, not copied.

Two live bugs fall directly out of the current contract's shape, and are cited as evidence:
`wiki.RegisterSync` gains four duplicate subscriptions on every identity restore (no
`MarkRegistered` guard), and `rendezvous` is unroutable for an unbounded window after `New()`
returns (registered inside a background goroutine).

---

# Half 1 — audit of the live modules

## 1.0 Measurement basis

The LOC figures in the ticket (friendship 928, twitter 2,194, comment 410, wiki 2,681) include
tests. The audit measures **non-test** files, and separates raw lines from executable lines:

| Module | Files (non-test) | Total LOC | blank | comment | pkg+import | **Code LOC** | Test LOC |
|---|---|---|---|---|---|---|---|
| friendship | service, protocol, sharing, sync | 510 | 92 | 3 | 50 | **365** | 418 |
| twitter | twitter, sync | 1,930 | 198 | 139 | 37 | **1,556** | 264 |
| comment | comment, service, sync | 321 | 42 | 39 | 27 | **213** | 89 |
| wiki | wiki, events, sync, synthesis | 1,736 | 192 | 184 | 40 | **1,320** | 945 |
| **total** | | **4,497** | 524 | 365 | 154 | **3,454** | 1,716 |

## 1.1 Headline: boilerplate vs. domain logic

Lines were attributed to a plumbing category by brace-balanced block matching. Categories are
mutually exclusive (a line is counted once, first match wins).

| Plumbing category | friendship | twitter | comment | wiki | **total** | % of code LOC |
|---|---|---|---|---|---|---|
| JSON response construction | 28 | 109 | 15 | 92 | **244** | 7.1% |
| `dbgen.*Params{…}` struct literals | 18 | 195 | 15 | 90 | **318** | 9.2% |
| `var req struct {…}` declarations | 12 | 67 | 10 | 73 | **162** | 4.7% |
| `json.Unmarshal(payload,…)` + err | 9 | 48 | 6 | 51 | **114** | 3.3% |
| `Handle` operation switch | 15 | 37 | 9 | 43 | **104** | 3.0% |
| Nostr tag parse loops | 0 | 113 | 19 | 92 | **224** | 6.5% |
| `log.Print*` | 15 | 37 | 5 | 16 | **73** | 2.1% |
| `if err != nil { log; }` swallow | 9 | 24 | 3 | 18 | **54** | 1.6% |
| `GetUser` preamble | 4 | 32 | 4 | 32 | **72** | 2.1% |
| `evt.Sign` + err | 0 | 15 | 3 | 12 | **30** | 0.9% |
| `ctx := context.Background()` | 5 | 17 | 2 | 13 | **37** | 1.1% |
| `SetManager` + `manager()` | 10 | 10 | 10 | 10 | **40** | 1.2% |
| `sql.Null*` marshalling | 0 | 10 | 0 | 3 | **13** | 0.4% |
| publish call | 2 | 5 | 1 | 4 | **12** | 0.3% |
| **TOTAL plumbing** | **127** | **719** | **102** | **549** | **1,497** | **43.3%** |
| **as % of that module's code LOC** | **35%** | **46%** | **48%** | **42%** | | |

Note the shape of that last row: **the smallest module is the most boilerplate-dense** (comment,
48%). Fixed per-module and per-operation overhead dominates small modules — which is exactly the
tax that makes a new module expensive to start. `comment` has 213 code lines and only ~111 of
them say anything about comments.

## 1.2 Pattern-by-pattern

### A. Nostr event construction, signing and publishing

Raw counts (non-test):

| | friendship | twitter | comment | wiki |
|---|---|---|---|---|
| `nostr.Event{…}` literals | 4 | 6 | 1 | 6 |
| `nostr.Tags{…}` literals | 4 | 6 | 1 | 4 |
| `.Sign(` calls | 0¹ | 5 | 1 | 4 |
| `Q.GetUser(ctx)` calls | 1 | 8 | 1 | 8 |
| publish calls | 4 | 5 | 1 | 4 |

¹ friendship signs indirectly through `pkg/messaging.PublishEncrypted`.

Every write operation in the codebase repeats the **same six-step ritual** verbatim:

```go
ctx := context.Background()                            // 1. invent a context
me, err := s.db.Q.GetUser(ctx)                         // 2. look up "me"
if err != nil { return nil, fmt.Errorf("no active user") }
evt := BuildX(...)                                     // 3. domain-specific — the only real line
evt.PubKey = me.NostrPub                               // 4. assign pubkey
if err := evt.Sign(me.EncryptedNostrPriv); err != nil { // 5. sign with a raw private key
    return nil, fmt.Errorf("sign failed: %w", err) }
storeX(ctx, s.db, &evt, nil)                           // 6. mirror locally
relay.PublishToRelays(ctx, s.manager(), &evt)          // 7. publish
```

Instances: `wiki.publishArticle` (wiki.go:165), `wikiEndorse` (600), `wikiProposeMerge` (646),
`wikiRespondMerge` (762), `comment.commentAdd` (service.go:57), `twitter.postCreate` (425),
`postReply` (584), `postRepost` (672), `postLike` (788), `postTagRepair` (1382). **Ten sites,
four modules, one ritual.** The only line that differs is step 3.

Two further points:

- **The private key is handled raw at 10 sites.** `me.EncryptedNostrPriv` — despite the name,
  the plaintext hex key — is read out of the DB and passed to `evt.Sign()` inside feature module
  code. `pkg/identity.Signer` (37 LOC) already exists and wraps exactly this, but only
  `friendship` uses it; `twitter`, `wiki` and `comment` bypass it. There is no signer in `pkg/v3`
  at all.
- **The "publish locally then remotely" ordering is a per-site convention**, expressed by
  passing `nil` as the `onUiEvent` argument to the module's own sync handler — with a
  four-line comment explaining why, copy-pasted into `wiki.go:178`, `wiki.go:678`,
  `comment/service.go:91`. That is a substrate policy ("don't push an event to the UI for a
  write the caller is already awaiting") being re-explained in prose in three files.

### B. Relay selection

**There is none.** Every publish in all four modules is:

```go
relay.PublishToRelays(ctx, s.manager(), &evt)   // == mgr.PublishToAll
```

14 call sites across the four modules; 0 use `PublishToRole`, `PublishToOutbox` or
`PublishToURLs`. Only `pkg/rendezvous` (7 sites) does role- or URL-targeted publishing, and it is
the module the migration map records as "never converged".

Where relay selection *is* needed, it is hand-rolled:

- `twitter.go:718` picks a NIP-19 relay hint as `relays[0].Url` — the first row of
  `GetRelays`, arbitrarily.
- `twitter/sync.go:437` `loadRelayUrls` reimplements "load all relay URLs" as a private helper.
  `Q.GetRelays(ctx)` is called from **7 distinct sites** across chat, network, twitter.

A module author today gets no answer to "where should this event go?" — the substrate's only
offering is "everywhere".

### C. Tag handling

224 code lines (6.5% of the total) are tag encode/decode. The shape is always the same
`for _, tag := range ev.Tags { if len(tag) >= N && tag[0] == "x" { … } }` scan:

- `twitter/sync.go` alone has **9 separate scans over `ev.Tags`** in three functions —
  intent (117), `t` hashtags (157), `imeta` (176, with a nested prefix-string parser 178–202),
  NIP-10 `e` markers (226), `q` quote (266), repost `e` (316), reaction last-`e` (354),
  namespace `L` (386), target `e` (398), suggested `l` (410).
- `wiki/events.go` has 4 (`ParseWikiArticle`, `ParseWikiEndorsement`, `ParseWikiMergeRequest`,
  `ParseWikiMergeResponse`), all the same `switch tag[0]` skeleton with a `len(tag) < 2` guard.
- `comment/comment.go:85` has 1, again the same skeleton.

There is no marker-aware NIP-10 accessor and no `imeta` codec. More pointedly: **go-nostr
v0.52.3 already ships `Tags.GetFirst`, `GetAll`, `GetD`, `Find`, `FindAll`, `FindWithValue`,
`FindLast`, `FindLastWithValue`, `ContainsAny` and `All` (an `iter.Seq2`)** — and a grep for
any of them across all of `pkg/` returns **zero hits**. All 224 lines are hand-rolled
re-implementations of accessors that already exist one import away. That is the clearest
possible evidence that the problem is not a missing library but a missing *habit*: nothing in
the module contract points an author at the primitive, so each one reinvents it.

The NIP-92 `imeta` sub-field parser at `twitter/sync.go:178-202` (25 lines of
`strings.HasPrefix(part, "url ")`) exists in exactly one place and is re-emitted, differently,
at `twitter/twitter.go:471-492` (build side) and `twitter/twitter.go:962-978` (debug view). The
same wire format, hand-written three times, in one file.

**Kind collisions are unmanaged.** Kind `1985` is claimed by `twitter` (tag repairs, namespace
`hyfae/tag-repair`) *and* `wiki` (endorsements, namespace `hyfae/wiki-endorsement`). Kind `7` is
claimed by `twitter` (post likes) *and* `wiki` (merge-request accept/reject). Both modules
subscribe to those kinds and each must defensively re-filter on the read side — `wiki/events.go:253`
rejects foreign namespaces, `wiki/sync.go:240` does a DB lookup to check whether a kind-7 is
"really" a merge response. The comment at `wiki/events.go:377-382` documents the ambiguity as
unresolvable "from the event's shape alone". A substrate that owned kind+namespace routing would
make this a registration-time conflict rather than a runtime guess.

### D. Subscription setup and the `RegisterSync` contract

Ten free `RegisterSync`-family functions exist across `pkg/`, in **three incompatible
signatures**:

```go
func RegisterSync(ctx, db, registry)                                    // network, rendezvous/nip65, rendezvous/fulfillment
func RegisterSync(ctx, db, registry, onUiEvent func(...))               // wiki, comment, swarm, friendship
func RegisterSync(ctx, db, registry, pool *nostr.SimplePool, onUiEvent) // chat, twitter
```

plus `RegisterWantlistSync`. `engine.go:177-186` hardcodes a call to each, and must know which
signature each takes. Consequences measured in the tree:

1. **Not part of any interface.** `router.Module` is `Handle(op, payload)` and nothing else, so
   the compiler cannot tell you a module forgot to register its subscriptions, nor that its
   signature drifted. It is a naming convention enforced by `engine.go`.
2. **Idempotency is the module's problem, and 8 of 10 get it wrong.** Only `network` and
   `friendship` call `registry.MarkRegistered`. `engine.go:188-206` re-invokes
   `friendship`, `network`, `rendezvous`×3, `swarm` and `wiki` on `identitySvc.OnRestore`.
   `wiki.RegisterSync` has no guard — so **every identity restore adds 4 more duplicate wiki
   subscriptions** to the registry, and `AddLateSubscriptions` pushes them all to the manager.
   This is a live bug produced directly by the contract's shape.
3. **Ordering is load-bearing and undocumented in the type system.** The doc comment on
   `twitter.RegisterSync` reads *"Must be called before relay.StartupSync. pool must already be
   created (via relay.InitPool)"*. `engine.go:118-121` carries a five-line comment explaining
   why the pool and registry must be constructed before module registration. None of this is
   enforceable.
4. **Background work is smuggled inside registration.** `twitter/sync.go:75-105` starts a
   goroutine (24-hour historical backfill) from inside `RegisterSync`. It has no shutdown
   handshake beyond `ctx.Done()` polling inside the range loop, and no way to report failure.

The `Subscription` value itself (`relay/pool.go:14`) is already the right shape — `{Name,
Filters, Handler}` — it is only the *registration mechanism* that leaks.

### E. `sql.Null*` and `dbgen` coupling

**All four modules import `pkg/store/dbgen` directly.** `dbgen.*Params{…}` literals account for
318 code lines — the single largest mechanical category (9.2%). Counts: twitter 195, wiki 90,
friendship 18, comment 15.

`sql.Null*` appears 32 times in raw grep, 13 lines after block attribution. The tell is that
`twitter` had to define its **own** converters because the generated layer offers none:

```go
func sqlNullInt(v int) sql.NullInt64                 // twitter.go:157
func intentToSQL(x, y *float64) intentSQL            // twitter.go:164
type intentSQL struct{ x, y sql.NullFloat64 }        // twitter.go:153
```

and `wiki` open-codes the same idea three times (`wiki.go:129`, `575`, `938`). `wiki.go:938`
is the worst case — sqlc's positional naming forces the author to write:

```go
s.db.Q.ListWikilinkBacklinks(ctx, dbgen.ListWikilinkBacklinksParams{
    DTag: req.DTag,
    Column2: sql.NullString{String: req.DTag, Valid: true},
    Column3: sql.NullString{String: title, Valid: title != ""},
})
```

`Column2`/`Column3` — the module's domain logic is written against sqlc's column ordering.

Four raw `db.SQL().QueryContext` escapes exist in `twitter` (lines 1041, 1165, 1227, 1267),
each with a hand-rolled `rows.Scan` into `sql.NullString` locals and a hand-rolled
`if x.Valid && x.String != ""` unwrap — 5 such unwraps in `postGetReposts` alone. The comment
at `twitter.go:1025-1028` explains this is because sqlc's SQLite parser can't handle a
`WITH RECURSIVE` CTE. So a module author must know both sqlc *and* raw `database/sql`.

`pkg/v3/repository` already fixes this shape (domain-typed interfaces + `WithTx`), but covers
only 4 tables / 17 methods against the live schema's 47 tables.

### F. JSON request/response shaping in `Handle`

The single largest bucket: **624 code lines, 18% of everything**, split as request structs (162),
unmarshal (114), response construction (244), dispatch switch (104).

Per-operation, the skeleton is invariant:

```go
func (s *Service) fooBar(payload json.RawMessage) (json.RawMessage, error) {
    var req struct{ … `json:"…"` }
    if err := json.Unmarshal(payload, &req); err != nil {
        return nil, fmt.Errorf("wiki: invalid foo.bar payload: %w", err)
    }
    if req.X == "" { return nil, fmt.Errorf("wiki: x is required") }
    ctx := context.Background()
    …
    return json.Marshal(map[string]interface{}{"items": items})
}
```

- 38 anonymous `var req struct` declarations (twitter 16, wiki 17, comment 2, friendship 3),
  one per operation, none reusable, none reflected anywhere the frontend can see.
- 38 hand-written unmarshal-and-wrap blocks.
- **77 `map[string]interface{}{` literals** (twitter 32, wiki 34, comment 4, friendship 7) —
  the response type is a bag of strings, so there is no compile-time contract with Flutter at
  all. `twitter/sync.go:50-66` even hand-builds a 15-key `item` map inside the *subscription
  handler* so the push payload matches `buildFeedItem`'s shape — a hand-maintained duplicate
  of `twitter.go:283-296`, already visibly drifted (the push version hardcodes
  `"wotScore": 0.0`, `"nickname": ""`).
- 43 `case "…":` dispatch arms in four hand-written string switches, each with its own
  `return nil, fmt.Errorf("unknown %s operation: %s", …)` default. There are 17 such switches
  in the whole tree.

**What those 42 operations actually do**, classified by hand from the four `Handle` switches:

| Shape | twitter | wiki | comment | friendship | total |
|---|---|---|---|---|---|
| Read-only: query → hydrate → project to JSON | 10 | 9 | 1 | 2 | **22 (52%)** |
| Write: build → sign → store → publish | 5 | 6 | 1 | 2 | **14 (33%)** |
| Local-only write (no Nostr event at all) | 1 | 4 | 0 | 1 | **6 (14%)** |

Over half of every module's public surface is a *projection*: run one query, join a nickname,
format a timestamp, emit a map. None of it is domain logic. This is the largest single
generator/helper opportunity in the codebase.

Timestamps are formatted by hand 13 times (`time.Unix(x,0).Format(time.RFC3339)` in twitter,
`.UTC().Format(time.RFC3339)` in wiki/comment — **already inconsistent about UTC**).

Author hydration ("turn a pubkey into nickname + avatar") is open-coded at **8 sites**:
twitter.go:232, 857, 1076, 1464; wiki.go:319, 365, 411; comment/service.go:121 — with two
different fallback policies (twitter leaves the field absent, wiki/comment fall back to the
raw pubkey).

### G. Error handling and mapping

- **142 `fmt.Errorf` calls** across the four modules (wiki 77, twitter 38, friendship 17,
  comment 10).
- **Zero** uses of `errors.New`, `errors.Is` or `errors.As`. No sentinel errors, no error types,
  no codes.
- Prefix convention is inconsistent: friendship prefixes 16/17, wiki 62/77, comment 7/10,
  **twitter 0/38**.
- `"no active user"` is written **25 times** across `pkg/`, in three spellings
  (`"no active user"`, `"wiki: no active user"`, `"no active user: %w"`).
- The FFI (`cmd/hyfae_ffi/engine.go:131`) flattens everything to
  `{"message": err.Error()}` with `Type: "error"`. The Flutter side can only string-match.
  A "no active user" (recoverable — prompt for login) and a "db insert failed" (fatal) are
  indistinguishable on the wire.
- 54 lines are `if err != nil { log.Printf(…) }` with the error then **swallowed** — a
  partial-write that the caller is told nothing about. `comment/sync.go:40-42`,
  `twitter/twitter.go:507-509`, `wiki/sync.go:77-79` are the same three lines about
  `InsertNode` failing. `Q.InsertNode` is called at **28 sites** tree-wide, essentially all
  with this swallow.

### H. UI event emission

- The emit signature `func(typ, mod, op string, payload []byte)` is **hand-typed in 20 files**.
- `type EmitFunc` is declared **twice** — `friendship/service.go:17` and `swarm/sync.go:19` —
  as two unrelated named types for the same signature. Other modules use the raw literal.
- **The module name is an argument.** `onUiEvent("event", "comment", "comment.new", payload)`.
  Nothing stops a module emitting as another module, and the string is re-typed at every call
  site (9 sites across the four modules).
- The `typ` field is used inconsistently: wiki/comment/twitter emit `"event"`;
  friendship emits `"push"` (`protocol.go:144`, `:167`). Nothing defines the vocabulary.
- Payload construction is a `json.Marshal(map[string]interface{}{…})` with the error discarded
  (`payload, _ := json.Marshal(...)`) at every one of the 9 sites.
- Emission is coupled to the *store* function, not to the operation: `storeWikiArticle(ctx, db,
  ev, onUiEvent)` takes the emit func as a parameter and callers pass `nil` to suppress it. The
  emit sink is therefore threaded through four layers of function arguments.

### I. Cross-module coupling

Modules reach into each other's packages directly rather than through the host:

| Module | Imports |
|---|---|
| friendship | identity, messaging, relay, store, store/dbgen, **wot** |
| twitter | identity, relay, store, store/dbgen, **swarm**, **wot** |
| comment | relay, store, store/dbgen |
| wiki | identity, relay, store, store/dbgen, **wot** |

`pkg/twitter` calls `swarm.ResolveBlock`, `swarm.CacheAndAnnounce`, `swarm.PublishNIP94`,
`swarm.UpsertPeerAddrFromPost` — a feature module hard-linked to another feature module. There
is no way to ship `twitter` without `swarm`, and no seam at which to substitute a fake in tests.

## 1.3 The contract as it exists: `pkg/router` and `pkg/engine`

`router.Module` (router.go:13) is the entire declared contract:

```go
type Module interface {
    Handle(operation string, payload json.RawMessage) (json.RawMessage, error)
}
```

51 lines, and honest about its intent — the doc comment says *"This allows third-party developers
to write their own Modules and register them without modifying the core EngineRouter."* That is
true of the router and false of the engine. Everything a real module actually needs is outside
this interface:

**Leak 1 — `managerAware` type assertion** (engine.go:68-70, 213-218).

```go
type managerAware interface{ SetManager(*relay.Manager) }
…
for _, m := range e.modules {
    if ma, ok := m.(managerAware); ok { ma.SetManager(mgr) }
}
```

Six modules implement the identical 10-line `SetManager` + `manager()` + `sync.RWMutex` block
(network, twitter, wiki, friendship, swarm, comment) — 60 duplicated lines. It is *invisible*
wiring: rename the method and the module silently never publishes, with no compile error and no
runtime warning. `chat` needs a *different* one (`SetPool(*nostr.SimplePool)`, chat.go:33),
which the engine calls explicitly at engine.go:174 rather than by assertion — so the pattern
isn't even applied consistently.

**Leak 2 — hardcoded `RegisterSync`** (engine.go:176-186, and again at 188-206).
Adding a module means editing `engine.go` in **3–5 places**: the import block, the `register(…)`
call, the `RegisterSync(…)` call, optionally the `OnRestore` re-registration list, and
optionally something inside the post-startup goroutine.

**Leak 3 — late registration inside a goroutine** (engine.go:209-236). `rendezvous` is
constructed *and registered* inside the background startup goroutine, after
`relay.StartupSync` returns. Until then, `Handle("rendezvous", …)` returns
`unknown module: rendezvous`. `New()` returns before this happens, so the race is exposed to
callers. It also means module registration is not a single phase.

**Leak 4 — lifecycle has no phases.** `swarm` is auto-started by the engine calling
`swarmSvc.Handle("start", nil)` (engine.go:230) — the engine invoking a *string operation* on a
module to start it. There is no `Start`, no `Stop`, and `Shutdown()` (engine.go:295) only
cancels the context and closes the DB; no module gets a chance to drain.

**Leak 5 — the emit closure is passed at construction for some modules and at
`RegisterSync` for others.** `chat` and `friendship` take it in `NewService`; `wiki`, `comment`,
`twitter`, `swarm` take it in `RegisterSync`; `market`, `bazaar`, `reddit`, `stories` never get
it. Four different wirings for one dependency.

---

# Half 2 — prior art

Every claim below was read from the system's own source tree or its own reference documentation
(fetched from `raw.githubusercontent.com` at `master`/`main`, plus the Go issue tracker and
caddyserver.com). No secondary write-ups. Each system is answered against the same five
questions: **A** what the contract demands, **B** what the host provides, **C** lifecycle,
**D** background work, **E** how registration avoids editing a central file.

## 2.0 Summary

| System | Mandatory surface | Host handoff | Lifecycle | Background work | Registration |
|---|---|---|---|---|---|
| `net/http` | 1 method (`ServeHTTP`) | `ResponseWriter` + `*Request` | none | not expressed | `init()` → `http.Handle` into a global `DefaultServeMux` — **now regretted** |
| `database/sql` | 1 method (`Open`) | nothing (driver is a leaf) | close methods on Conn/Stmt/Tx | none | `init()` → `sql.Register` + blank import |
| Caddy v2 | 1 method (`CaddyModule() ModuleInfo`) | `caddy.Context` — embeds `context.Context`, plus `LoadModule`/`App`/`Logger`/`Storage`/`OnCancel` | `Provision` → `Validate` → `Start`/`Stop` → `Cleanup`, all **optional** one-method interfaces | author's goroutine + `ctx.Done()`; host owns nothing | `init()` → `RegisterModule` into a **pure catalogue**; import-only manifest; generated `main.go` |
| Terraform framework | 6 methods on `Resource` | `ConfigureRequest.ProviderData any` | process lifecycle owned by go-plugin | none in-process | `[]func() resource.Resource` returned from the provider — a slice, not a central map |
| khatru | **zero** | `*khatru.Relay` struct | `Start`/`Shutdown` on the relay only | per-subscription `context.CancelCauseFunc` | none — `relay.RejectEvent = append(...)` in `main` |
| relayer | 4 methods (`Name`/`Init`/`AcceptEvent`/`Storage`) | its own struct | `Init` + optional `ShutdownAware` | **`Injector{ InjectEvents() chan nostr.Event }`** — declared | central `relayer.Start(relay)` |

## 2.1 `net/http` — the ergonomics floor, and the registration cautionary tale

**A.** One method: `ServeHTTP(ResponseWriter, *Request)`. The load-bearing ergonomic move is the
adapter type `HandlerFunc`, which removes the need to declare a type at all for the trivial case.
Note also that the panic policy lives **in the interface's own doc comment** — "If ServeHTTP
panics, the server (the caller of ServeHTTP) assumes that the effect of the panic was isolated to
the active request. It recovers the panic, logs a stack trace…". Recovery is a contract term the
*host* owns, not an implementation detail left to authors.
(`src/net/http/server.go`)

**B.** Two values only. Everything else is closed over. Extra host capabilities are exposed as
**optional interfaces on `ResponseWriter`** — but Go had to add a whole type in 1.20,
`ResponseController`, because hand-rolled assertions broke under middleware wrapping. The probe
loop walks an unwrap chain:

```go
func (c *ResponseController) Flush() error {
	rw := c.rw
	for {
		switch t := rw.(type) {
		case interface{ FlushError() error }: return t.FlushError()
		case Flusher:                          t.Flush(); return nil
		case rwUnwrapper:                      rw = t.Unwrap()
		default:                               return errNotSupported()
		}
	}
}
```
(`src/net/http/responsecontroller.go`)

*Lesson:* if capability discovery is by type assertion and anything ever decorates a module,
the unwrap rule must be designed up front, not retrofitted.

**C/D.** None, and none. `net/http/pprof`'s own package comment models background work as
"start a goroutine in `main`".

**E.** `init()` writing into a package-level global. `expvar` and `net/http/pprof` both do it as
an import side effect (`import _ "net/http/pprof"`). **The Go project now considers this a
mistake.** Proposal [golang/go#74544](https://github.com/golang/go/issues/74544) ("new
net/http/pprof/v2 package") states that registering with the default mux "poses a security risk
by making it easy to accidentally install potentially insecure endpoints (leaking data through
execution traces, profiles, etc.)", and rejects fixing the existing package because it has
"31,000+ public importers". See also [#42834](https://github.com/golang/go/issues/42834) and
[#71213](https://github.com/golang/go/issues/71213); [#50056](https://github.com/golang/go/issues/50056)
proposed `ServeMux.Unregister` and was not adopted.

**Read the criticism precisely — it is not of `init()`.** It is of three separable properties:
(1) a single global mutable registry with no scoping and no unregister; (2) registration
entangled with the thing registered, so importing for one purpose installs live endpoints;
(3) no opt-out. Caddy keeps `init()` and avoids all three.

## 2.2 `database/sql` — optional interfaces done properly

**A.** The floor is one method: `Driver.Open(name string) (Conn, error)`.

**E.** `init()` + `sql.Register(name, driver)` + blank import. The registry panics on duplicate
name, and the lookup error names the pattern's one confusing failure mode:

```go
return nil, fmt.Errorf("sql: unknown driver %q (forgotten import?)", driverName)
```
(`src/database/sql/sql.go`) — worth stealing verbatim.

**The transferable idea: graded optional interfaces.** Every optional interface in `driver.go`
carries a doc comment with the same three parts — *"is an optional interface that may be
implemented by X"*, *what the host does if you don't implement it*, and *what contract you take
on if you do*:

```go
// QueryerContext is an optional interface that may be implemented by a [Conn].
//
// If a [Conn] does not implement QueryerContext, the [database/sql.DB.Query]
// will fall back to [Queryer]; if the [Conn] does not implement [Queryer] either,
// [database/sql.DB.Query] will first prepare a query, execute the statement, and then
// close the statement.
//
// QueryContext may return [ErrSkip].
// QueryContext must honor the context timeout and return when the context is canceled.
type QueryerContext interface {
	QueryContext(ctx context.Context, query string, args []NamedValue) (Rows, error)
}
```
(`src/database/sql/driver/driver.go`; the host side is a plain type-switch in `DB.queryDC`)

Three properties make it *cheap* rather than merely flexible:

1. **A working slow path always exists.** Never "implement this or it breaks" — always
   "implement this or the host does it less efficiently". That is what keeps the floor at one
   method.
2. **`driver.ErrSkip` gives per-call opt-out** — a runtime escape hatch layered on a
   compile-time capability check.
3. **Versioned by addition**: `Queryer` → `QueryerContext`, `Conn.Begin` → `ConnBeginTx`. Old
   implementations keep compiling; deprecation lives in a doc comment.

**Its cost:** invisible to the compiler and to `go vet`. A typo in a method name silently means
"capability absent" and the module degrades with no diagnostic. The ecosystem's mitigation is the
**interface guard** — `var _ driver.QueryerContext = (*conn)(nil)` at package scope — which turns
the mistake into a compile error. Any contract built on optional interfaces must ship guards in
its template.

## 2.3 Caddy v2 — the closest analogue, and the best skeleton

**A.** One method, whose doc comment is effectively the whole model:

```go
type Module interface {
	// This method indicates that the type is a Caddy module. The returned
	// ModuleInfo must have both a name and a constructor function. This
	// method must not have any side-effects.
	CaddyModule() ModuleInfo
}

type ModuleInfo struct {
	ID  ModuleID       // "full name"; must be unique and properly namespaced
	New func() Module  // new, empty instance; no side-effects, no initialization
}
```
(`caddy/modules.go`)

The doc comment enumerates the entire lifecycle in six numbered steps, and states the key idea:
*"most modules will implement some interface expected by their host module in order to be useful.
To learn which interface(s) to implement, see the documentation for the host module."*

The **dotted ID namespace is a contract selector**: everything under `http.handlers.` is required
to satisfy `caddyhttp.MiddlewareHandler`, everything under `caddy.logging.encoders.` a zapcore
encoder. The registry stores no interface information; the host that loads a namespace knows what
to assert to. `GetModules(scope)` enumerates a namespace — which is how `caddy list-modules` and
the docs site work, with no list anywhere.

Caddy also fixed `http.Handler`'s single biggest wart by adding an error return
(`caddyhttp.Handler.ServeHTTP(...) error`) so the **host renders errors**, not every author.

**B — `caddy.Context`, the most transferable artifact in this whole document:**

```go
type Context struct {
	context.Context
	moduleInstances map[string][]Module
	cfg             *Config
	ancestry        []Module
	cleanupFuncs    []func()
	exitFuncs       []func(context.Context)
	metricsRegistry *prometheus.Registry
}
```
(`caddy/context.go`)

- It **embeds `context.Context`**, so cancellation *is* the module's death, carried in the same
  parameter as the toolbox.
- All fields are unexported; the API is methods, so wiring can change without breaking modules.
- `ctx.Logger()` takes **no arguments** and derives the module's name from `ctx.ancestry`. The
  argument-taking form is explicitly deprecated: *"PARTIALLY DEPRECATED: The Logger(module) form
  is deprecated… Do not pass in any arguments."* No module ever constructs or names a logger.
- `ctx.OnCancel(f func())`, `ctx.Storage()`, `ctx.App(name) (any, error)`, and
  `ctx.LoadModule(structPointer, fieldName)` — sub-module loading driven by a struct tag on a
  `json.RawMessage` field, so config parsing and dependency injection are the same act.

A real `Provision` is mostly *pulling* from the context (reverse proxy):

```go
func (h *Handler) Provision(ctx caddy.Context) error {
	eventAppIface, err := ctx.App("events")
	...
	h.ctx = ctx
	h.logger = ctx.Logger()
	mod, err := ctx.LoadModule(h, "TransportRaw")
	h.Transport = mod.(http.RoundTripper)
```

**C.** Four optional single-method interfaces, host-run:

```go
type Provisioner  interface{ Provision(Context) error }
type Validator    interface{ Validate() error }
type CleanerUpper interface{ Cleanup() error }
type App          interface{ Start() error; Stop() error }
```

with one discipline worth copying verbatim: **a failed `Provision` or `Validate` triggers
`Cleanup`** — partial construction is the host's problem, not the author's.

```go
if prov, ok := val.(Provisioner); ok {
	if err = prov.Provision(ctx); err != nil {
		// incomplete provisioning could have left state
		// dangling, so make sure it gets cleaned up
		if cleanerUpper, ok := val.(CleanerUpper); ok { ... }
		return nil, fmt.Errorf("provision %s: %v", modInfo, err)
	}
}
```
(`caddy/context.go`, `LoadModuleByID`)

Caddy also documents the exact ordering hazard Half 1 found in `engine.go`: `App`'s doc says
*"This must not be called during the Provision/Validate phase to reference a module's own host
app (since the parent app module is still in the process of being provisioned, it is not yet
ready)."* Two phases, and which one may touch what is written down.

**D — the one place Caddy is a bad model.** Background work is not a declared capability. The
author writes `go h.activeHealthChecker()` in `Provision`, and the goroutine body carries a
hand-written `defer func(){ if err := recover(); … }()` plus a `select` on `h.ctx.Done()`. That
recovery block is copy-pasted into every Caddy module that spawns a goroutine. **Do not copy
this.** (Caddy's own event app is closer to right — `Subscribe` is provision-phase only and
returns `"events already started; new subscriptions closed"` afterwards.)

**E — the three-tier registration mechanism, exactly.**

1. `func init() { caddy.RegisterModule(Handler{}) }` in the module's own package.
   `RegisterModule` **stores a `ModuleInfo` in a map and nothing else** — it panics on a missing
   ID, a reserved ID, a nil `New`, or a duplicate. Registering does **not** activate anything;
   instantiation and wiring happen only when a config names the ID. *This is the whole difference
   from `DefaultServeMux`: an accidental import costs one map entry, not a live endpoint.*
2. `modules/standard/imports.go` is a file containing `package standard` and **nothing but blank
   import lines**. Adding a first-party module is one line, with no logic to merge-conflict with.
3. Third-party plugins never edit anything: `xcaddy` **generates** `main.go` from a template that
   blank-imports `modules/standard` plus each named plugin. Caddy's docs describe it as *"simply
   making a new Go module that requires both Caddy and your plugin … then adds an import to
   ensure it is compiled in"*.

## 2.4 Terraform provider framework — "return a slice, name yourself"

**A.** `provider.Provider` is 5 methods (`Metadata`, `Schema`, `Configure`, `Resources`,
`DataSources`); `resource.Resource` is 6 (`Metadata`, `Schema`, `Create`, `Read`, `Update`,
`Delete`). Every one has the uniform shape `(ctx, Request, *Response)` and **returns nothing** —
errors go into `resp.Diagnostics`. That discipline is what makes the ABI evolvable: fields can be
added to `Request` for years without breaking a provider.

**B — the part not to copy.** The provider hands its configured clients to resources through a
single untyped bag: `ConfigureResponse.ResourceData any` →
`resource.ConfigureRequest.ProviderData any`. Every resource in every provider therefore opens
with the same unchecked type assertion, *and* must handle `ProviderData == nil` because the field
"is only set after the ConfigureProvider RPC has been called". **This is Half 1's `SetManager`
problem with a nicer name.** Also provided: `context.Context` on every call, and
`diag.Diagnostics` as a structured error channel the host renders — the author never formats a
user-facing error string.

**C.** No provision/start/stop; go-plugin's process boundary supplies the lifecycle. Worth noting
that the host **instruments the boundary**: `fwserver` brackets every provider-defined call with
`logging.FrameworkTrace(ctx, "Calling provider defined Resource Configure")` /
`"Called provider defined Resource Configure"`, so no author writes a log line to discover
whether their hook ran.

**D — optional interfaces**, each `Resource` plus exactly one method:
`ResourceWithConfigure`, `ResourceWithConfigValidators`, `ResourceWithValidateConfig`,
`ResourceWithImportState`, `ResourceWithModifyPlan`, `ResourceWithUpgradeState`,
`ResourceWithMoveState`. Same pattern as `database/sql`, applied to a plugin contract.

**E — the mechanism, and the failure it replaced.** Registration is a returned slice of
constructors:

```go
func (p *exampleProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{ NewOrderResource, NewCoffeeResource }
}
```

The host builds the name→constructor map by **asking each resource its own name** via `Metadata`,
and reports duplicates as a diagnostic. Contrast SDKv2, which the framework replaced:

```go
type Provider struct {
	Schema         map[string]*Schema
	ResourcesMap   map[string]*Resource   // <- a central map literal in one file
	DataSourcesMap map[string]*Resource
	...
}
```

`ResourcesMap` is precisely our `engine.go` problem — one keyed map literal every new resource
must edit, with the *name* living apart from the *implementation*. The framework's two-part fix:
move the name into the resource's own `Metadata`, and make the registration point a **slice**
literal, so the merge surface is one line with no key to collide on.

## 2.5 Nostr: go-nostr, khatru, relayer, strfry

**go-nostr is a library, not a framework** — `nostr.Event`, `Signer`/`Keyer`, `SimplePool`,
`nip*` subpackages. No module concept. Two things matter for us: (a) it already exposes a
`Signer` abstraction, so remote/hardware signers work without touching call sites; (b) it already
exposes the tag accessors Half 1 found hand-rolled 224 times.

**khatru — the hook-slice pattern.** The contract demands *nothing*: the extension points are 19
exported slice-of-func fields on the `Relay` struct.

```go
type Relay struct {
	RejectEvent    []func(ctx context.Context, event *nostr.Event) (reject bool, msg string)
	StoreEvent     []func(ctx context.Context, event *nostr.Event) error
	ReplaceEvent   []func(ctx context.Context, event *nostr.Event) error
	DeleteEvent    []func(ctx context.Context, event *nostr.Event) error
	OnEventSaved   []func(ctx context.Context, event *nostr.Event)
	RejectFilter   []func(ctx context.Context, filter nostr.Filter) (reject bool, msg string)
	OverwriteFilter []func(ctx context.Context, filter *nostr.Filter)
	QueryEvents    []func(ctx context.Context, filter nostr.Filter) (chan *nostr.Event, error)
	CountEvents    []func(ctx context.Context, filter nostr.Filter) (int64, error)
	RejectConnection []func(r *http.Request) bool
	OnConnect, OnDisconnect []func(ctx context.Context)
	... // 19 total
}
```
(`khatru/relay.go`)

Authoring is `append`. Two genuinely good ideas here:

- **Multiplicity.** N participants per extension point — the thing a plain interface cannot give
  you, because a type implements an interface only once.
- **Reusable behaviour ships as hook *constructors*.** `khatru/policies` exports
  `PreventTooManyIndexableTags(max, ignoreKinds, onlyKinds)`,
  `RestrictToSpecifiedKinds(allowEphemeral, kinds...)`, etc. — functions that *return* hooks —
  plus an `ApplySaneDefaults(relay)` bundle that appends a curated set in one line. That is the
  cheapest authoring experience in this whole survey, and the part most worth lifting.

Its one real defect: **the fold semantics differ per slice and are discoverable only by reading
the host's source** — `RejectEvent` is first-true-wins, `QueryEvents` fans out and merges,
`StoreEvent` is all-run-first-error. Nothing on the field says so.

**relayer — the same author's earlier answer, with optional interfaces.** Mandatory:
`Name()`, `Init()`, `AcceptEvent(ctx, *Event) (bool, string)`, `Storage(ctx) eventstore.Store`.
Optional, host-type-asserted: `ReqAccepter`, `Auther`, `Informationer`,
`CustomWebSocketHandler`, `ShutdownAware`, `AdvancedSaver`, `AdvancedDeleter`, and:

```go
type Injector interface {
	InjectEvents() chan nostr.Event
}
```
(`relayer/interface.go`)

**`Injector` is the single most relevant signature in this survey for our subscription problem.**
A module declares "I produce a stream of events" by returning a channel; the host owns the
goroutine that drains it. The author writes a producer, not a lifecycle.

The relayer/khatru pair is a natural experiment — the same author solved the same problem twice
and moved *toward* hook slices. The axis on which they differ is multiplicity: relayer's
`AdvancedSaver` permits exactly one before/after hook per relay. That is the axis that matters
when rate limiting, WoT filtering and logging all want the same extension point.

**strfry** takes the out-of-process route without gRPC — a subprocess speaking JSONL on
stdin/stdout — and pays for it by giving up concurrency and long-lived work. Confirms that
process isolation is not free.

## 2.6 What Half 2 concludes

The one requirement with **no adequate prior art is declared background subscriptions**. Every
system surveyed either has none (Terraform, `database/sql`), leaves it to the author with
copy-pasted `defer recover()` (Caddy), or does it ad hoc (khatru). relayer's four-word `Injector`
is the only seed. That piece must be designed, not copied — and it is the piece `map.md`
specifically calls out ("lifecycle and subscription registration stop leaking into `engine.go`").

---

# Deliverable

## D1. Ranked list of primitives to hand a module author

Ranked by measured duplication removed from the four audited modules. Percentages are of the
3,454 non-blank/non-comment/non-import lines those modules contain today.

### 1. Typed operation dispatch — removes 624 LOC (18.1%)

Replace `Handle(operation string, payload json.RawMessage)` with declared, generically-wrapped
operations. Kills all 38 anonymous `var req struct` blocks, all 38 unmarshal-and-wrap blocks,
all 77 `map[string]interface{}` response literals, and all 4 dispatch switches (104 lines).
Also the single prerequisite for a generated frontend contract (ticket 13) — today the
request/response shape exists nowhere a code generator can see it.

### 2. Domain-typed storage port — removes 331 LOC (9.6%)

`repository.Store` returning domain structs, with `sql.Null*` and sqlc's `Column2`/`Column3`
positional names confined behind the port. All four modules currently import
`pkg/store/dbgen`; `dbgen.*Params{…}` literals alone are 318 lines. `pkg/v3/repository`
already has the right shape and needs to grow. Must also cover the four raw
`db.SQL().QueryContext` escapes in `twitter`, or authors will keep dropping to
`database/sql` when sqlc can't express a query.

### 3. Event codec + tag accessors — removes 224 LOC (6.5%), plus the collision guards

Two parts. (a) Adopt the `nostr.Tags` accessors that already exist and are used **zero** times
(`GetFirst`, `GetAll`, `FindAll`, `FindWithValue`, `GetD`). (b) A `Build`/`Parse` pair per
kind, registered with the host alongside a NIP-32 namespace, so the host — not the module —
demuxes kind 1985 between `hyfae/tag-repair` and `hyfae/wiki-endorsement`, and kind 7 between
post likes and merge responses. Today each module hand-writes a defensive re-filter and one
(`wiki/sync.go:240`) resorts to a DB lookup to guess intent.

### 4. Publish pipeline: signer + publisher + audience — removes 154 LOC (4.5%), deletes `managerAware`

One call replaces the 7-step ritual repeated at 10 sites: `GetUser` → assign `PubKey` → `Sign`
with a raw private key → store locally → `PublishToRelays`. Additionally deletes the 10-line
`SetManager`/`manager()`/`RWMutex` block from **six** modules (60 lines) and the `managerAware`
type assertion from the engine, because the publisher is handed in at provision time — after
the relay stack exists, by construction rather than by callback.

### 5. Projection helpers — 8 + 13 sites, highest inconsistency rate

Author hydration (pubkey → nickname/avatar) is open-coded at 8 sites with **two different**
fallback policies. Timestamp formatting is open-coded 13 times with **two different** UTC
policies. Small in LOC, large in observable inconsistency — this is where the frontend sees
the substrate's absence directly.

### 6. Error taxonomy — 142 `fmt.Errorf`, 0 typed errors

Sentinels (`ErrNoIdentity`, `ErrNotFound`, `ErrInvalidRequest`, `ErrConflict`) plus a stable
`code` field on the FFI error envelope. Today the FFI flattens everything to a message string;
"no active user" (prompt for login) and "db insert failed" (fatal) are indistinguishable. Also
gives the substrate somewhere to put the 54 lines of currently-swallowed partial-write errors.

### 7. Emitter bound to the module's own ID — 20 files, 2 duplicate types, 9 discarded errors

`Emit(op string, payload any)` handed in pre-bound, instead of a bare
`func(typ, mod, op string, payload []byte)` re-typed in 20 files, declared as two unrelated
named `EmitFunc` types, taking the module's own name as a runtime string argument, and passed
down through four layers of function parameters so a caller can suppress it with `nil`.

### 8. Logger and cancellable context — 73 + 37 sites

A `*slog.Logger` pre-tagged with the module ID (removing 73 hand-typed `[wiki]` prefixes) and a
context that is actually cancelled at shutdown (removing 37 `context.Background()` calls made
inside request handlers, none of which can be cancelled today).

### 9. Relay selection — 0 LOC removed, but the load-bearing gap

Nothing to deduplicate because **nobody does it**: 14 of 14 publishes in the four modules go to
`PublishToAll`. The primitive is missing rather than duplicated, and its absence is why relay
hints are picked as `relays[0].Url`. Ranked last by duplication, but it belongs in the first
tranche by importance.

**Primitives 1–4 together account for 1,333 lines — 39% of everything the four modules
contain.**

## D2. Recommended shape for the module contract

Target package `pkg/v3/module`. In one sentence: **Caddy's skeleton (§2.3) — one-method
`Module` interface, `init()` into a *pure catalogue*, an import-only manifest, and optional
one-method lifecycle interfaces with host-run rollback — plus a strictly typed host `Context`
that embeds `context.Context` and contains no `any`; `database/sql`'s graded optional interfaces
(§2.2) for capabilities; Terraform's "name yourself, be returned as a slice" for operations
(§2.4); relayer's `Injector` generalised into declared subscriptions the host runs (§2.5); and
khatru's hook slices reserved for genuinely multi-participant decisions, with fold semantics
documented — which khatru does not do.**

### The mandatory surface is one method

```go
// Module is the entire required contract. Everything else is opt-in.
type Module interface {
    HyfaeModule() ModuleInfo
}

type ModuleInfo struct {
    ID  string        // "wiki" — routing key, log prefix, emit namespace, subscription owner
    New func() Module // fresh, zero-configured instance per host
}
```

The `ID` is also a **contract selector** if it is dotted (Caddy's `ModuleID`, §2.3):
`social.twitter`, `social.comment`, `wiki`, `bazaar`. `Modules("social")` then enumerates the
feature surface for the UI with no list anywhere — which is what a `caddy list-modules`
equivalent would need.

### Capabilities are optional interfaces the host type-asserts

This is `database/sql`'s driver pattern (§2.2) and Caddy's lifecycle set (§2.3) — **not**
`managerAware`. Three differences make it safe where `managerAware` is not: these are exported,
documented interfaces; each doc comment states *what the host does if you don't implement it*;
and the host **logs which optional interfaces each module satisfied** at boot (Terraform's
`FrameworkTrace(ctx, "Resource implements ResourceWithConfigure")`, §2.4), so a renamed method is
visible rather than silent.

```go
type Provisioner  interface{ Provision(Context) error }        // setup; gets everything
type Validator    interface{ Validate() error }                // pre-flight; abort before side effects
type Handler      interface{ Operations() []Operation }        // request/response surface
type Subscriber   interface{ Subscriptions() []Subscription }  // long-lived relay reads, declared
type Worker       interface{ Run(ctx context.Context) error }  // supervised bespoke background work
type CleanerUpper interface{ Cleanup() error }                 // release after Run returns
```

A read-only module implements `Handler` only. A pure indexer implements `Subscriber` only.
Neither pays for what it doesn't use — the property `router.Module` + `RegisterSync` +
`SetManager` fails to provide today.

**Ship interface guards in the module template.** Optional interfaces are invisible to the
compiler and to `go vet`; a typo silently means "capability absent" (§2.2). The ecosystem's
mitigation is one line per capability at package scope:

```go
var (
    _ module.Provisioner = (*Wiki)(nil)
    _ module.Handler     = (*Wiki)(nil)
    _ module.Subscriber  = (*Wiki)(nil)
)
```

### Operations are typed, and the envelope is the host's problem

```go
type Operation struct {
    Name   string
    Invoke func(context.Context, json.RawMessage) (json.RawMessage, error)
}

// Op adapts a typed handler. Authors never construct an Operation by hand.
func Op[Req, Resp any](name string, fn func(context.Context, Req) (Resp, error)) Operation
```

An author writes:

```go
func (w *Wiki) Operations() []module.Operation {
    return []module.Operation{
        module.Op("article.edit", w.articleEdit),
        module.Op("article.get",  w.articleGet),
    }
}

type ArticleEditReq  struct{ ArticleID, Title, Markdown string }
type ArticleEditResp struct{ EventID, DTag string }

func (w *Wiki) articleEdit(ctx context.Context, req ArticleEditReq) (ArticleEditResp, error)
```

`Op` owns unmarshal (returning `ErrInvalidRequest` with the field name), marshal, panic
recovery, tracing and the "unknown operation" default. `Req`/`Resp` being real named types is
what makes the Flutter-side contract generatable. Operations are **returned, and named by the
operation itself** — Terraform's fix for SDKv2's central `ResourcesMap` (§2.4). Host-owned panic
recovery is stated in the interface's doc comment, as `http.Handler` does (§2.1).

*Named tradeoff.* Terraform uses `(ctx, Request, *Response)` with **no error return** precisely
so the ABI can evolve across a process boundary without breaking compiled providers (§2.4). We
have no process boundary — ADR 0018 fixes FFI-only, in-process — so we can spend that budget on
generics and get compile-time request/response types instead. If a third-party out-of-tree
module story ever appears, revisit: generics over a plugin boundary do not work.

### `Context` is what the host hands over — the whole substrate, in one value

Modelled on `caddy.Context`. It embeds `context.Context`, so a module never writes
`context.Background()` again.

```go
type Context struct {
    context.Context

    Identity  Signer            // Pubkey(); Sign(*nostr.Event); SealTo(peer, rumor)
    Publish   Publisher         // sign + mirror + route, one call
    Repo      repository.Store  // domain types; no dbgen, no sql.Null*
    Trust     wot.Scorer
    Emit      Emitter           // pre-bound to this module's ID
    Log       *slog.Logger      // pre-tagged with this module's ID
    Now       func() time.Time
}

// Module resolves a sibling module by ID. Explicit, and refusable — replaces
// pkg/twitter's direct import of pkg/swarm. THE ONLY SANCTIONED `any` IN THE CONTRACT.
func (c Context) Module(id string) (any, error)
```

**Every field is typed. No `any`.** This is the one place both Caddy and Terraform are worth
*diverging* from. Caddy returns `any` from `ctx.App(name)` and Terraform hands over
`ProviderData any` — because in both, the dependency is third-party and unknown at compile time.
Ours is not: the signer, publisher, repository, WoT scorer and emitter are first-party and fixed.
Every `any` shipped is an unchecked type assertion in every module forever — which is exactly the
tax `managerAware` already charges (§1.3, Leak 1) and exactly what Terraform's own resources pay
(§2.4). Only `ctx.Module(id)` may return `any`, because sibling modules genuinely are open-ended.

`ctx.Log` follows Caddy's `ctx.Logger()`: **no arguments**, name derived from the module the
context was derived for (§2.3). No module ever constructs or names a logger, which is what
erases the 73 hand-prefixed `log.Print*` lines.

Two further consequences worth stating plainly:

- `Emit` pre-bound collapses `onUiEvent("event", "comment", "comment.new", payload)` to
  `ctx.Emit.Push("comment.new", CommentNew{…})`. A module can no longer emit as another
  module, the `"event"`/`"push"` vocabulary split disappears, and the host marshals (removing
  9 sites that discard the marshal error).
- `Publish` collapses the 7-step ritual:

```go
type Audience int
const (
    Everywhere Audience = iota // today's only behaviour
    ToFollowers                // NIP-65 outbox of my followers
    ToAuthor                   // the referenced event's author's inbox
)

type Publisher interface {
    // Publish signs draft with the local identity, mirrors it locally through the
    // owning module's own ingest handler, and routes it per aud. Returns the event id.
    Publish(ctx context.Context, draft nostr.Event, aud Audience) (string, error)
    // Sealed wraps draft per NIP-59 and delivers to recipient's inbox.
    Sealed(ctx context.Context, draft nostr.Event, recipient string) (string, error)
}
```

`Sealed` generalises what `pkg/messaging.PublishEncrypted` already does for friendship, so the
substrate has one gift-wrap path rather than friendship and chat each owning one.

### Subscriptions are returned as data, not registered by side effect

This is the direct replacement for the ten free `RegisterSync` functions.

```go
type Subscription struct {
    Name      string   // unique within the module; host key is moduleID+"/"+Name
    Kinds     []int
    Namespace string   // optional NIP-32 "L" value; the host enforces the scope
    // Filter is a closure, not a value, so it can depend on the current identity.
    // The host re-evaluates it whenever identity changes and diffs the live set.
    Filter    func(Context) nostr.Filter
    Handle    func(context.Context, *nostr.Event) error
}
```

Four things this fixes that `RegisterSync` cannot:

1. **It is part of the interface.** The compiler enforces the signature; there is no third
   variant that takes a `*nostr.SimplePool`.
2. **Idempotency is the host's.** Keyed by `moduleID/Name`, so re-evaluation on identity
   restore *diffs* rather than appends. This is the `wiki` duplicate-subscription bug (§1.2 D2)
   fixed structurally, not by asking each author to remember `MarkRegistered`.
3. **Late/deferred filters are first class.** `wiki/sync.go:57` currently skips registering its
   merge-response subscription entirely if no user exists at boot, and relies on `OnRestore` to
   retry. A `Filter` closure makes that the host's re-evaluation, not the module's `if`.
4. **The host owns namespace demux.** Two modules declaring kind 1985 with the same `Namespace`
   is a boot-time conflict; with different namespaces, each handler only sees its own.

**This is the one part with no adequate prior art (§2.6) and must be designed rather than
copied.** The nearest seed is relayer's `Injector{ InjectEvents() chan nostr.Event }` (§2.5):
the module returns a *description* of the work, the host runs it. Caddy's model — the author
writes `go f()` with a hand-copied `defer recover()` in every module (§2.3 D) — is exactly what
Half 1 already found in `twitter/sync.go:75`, and must not be reproduced. Because subscriptions
are declared, the **host** owns, once, for every module: goroutine spawn, panic recovery, backoff
and restart, per-subscription cancellation with a reason, EOSE handling, dedup across overlapping
filters (twitter's `{1,6,7,1985}` versus wiki's `{1985 L=…}`), and shutdown ordering.

**Two tiers, and modules never call `go` themselves.** Declared `Subscriptions` covers the
90% case. Genuinely bespoke background work — historical backfill, rendezvous evaluators — opts
into `Worker{ Run(ctx) error }`, which the host runs in a *supervised* goroutine with the same
recovery and restart policy and a context that is actually cancelled at shutdown. Historical
backfill, today a bare goroutine inside `twitter.RegisterSync`, becomes a `Worker`.

### Lifecycle is phased and explicit

| Phase | Who | What |
|---|---|---|
| 1. register | `init()` in the module package | `module.Register(Wiki{})`; panics on duplicate ID |
| 2. construct | host | `info.New()` per registered ID |
| 3. `Provision(Context)` | host → module | everything is handed over; relay stack already exists |
| 4. `Validate()` | host → module | any error aborts boot **before** side effects |
| 5. collect | host | reads `Operations()` and `Subscriptions()` — pure, no side effects |
| 6. connect | host | opens relays, installs the collected subscription set |
| 7. `Run(ctx)` | host, supervised goroutine per Worker | background work; must return on `ctx.Done()` |
| 8. shutdown | host | cancel ctx → wait for all `Run` → `Cleanup()` in reverse order |

**A failed `Provision` or `Validate` triggers that module's `Cleanup` immediately** — Caddy's
discipline verbatim (§2.3 C). Partial construction is the host's problem, not the author's;
today nothing unwinds a half-registered module at all.

`SetManager` disappears because phase 3 happens after the relay stack exists. Late
registration inside a goroutine (today's `rendezvous`) disappears because phases 5–6 are a
barrier: every module is routable the moment `New()` returns. The *ordering constraint* that
`engine.go:118-121` currently explains in a five-line comment ("create the pool and registry
BEFORE module registration…") becomes a data structure rather than a convention — which is the
whole point of declaring subscriptions instead of registering them.

Write the phase order into the `Module` interface's own doc comment, as Caddy does, including
the hazards ("`ctx.Module(id)` must not be called during Provision").

### Registration never edits engine logic

`init()`-based self-registration plus a blank-import manifest — Caddy's `modules/standard`
(§2.3 E) and `database/sql`'s `_ "github.com/lib/pq"` (§2.2 E), verbatim.

**The registry must be a pure catalogue.** `Register` writes a `ModuleInfo` into a map, panics on
duplicate ID or nil `New`, and does nothing else — no instantiation, no wiring, no subscription.
This is the entire difference between Caddy's model and `DefaultServeMux`, which the Go project
now treats as a mistake precisely because importing a package installs live behaviour
([golang/go#74544](https://github.com/golang/go/issues/74544), §2.1). An accidental import must
cost one map entry, not a live relay subscription.

```go
// pkg/v3/modules/wiki/wiki.go
func init() { module.Register(Wiki{}) }
func (Wiki) HyfaeModule() module.ModuleInfo {
    return module.ModuleInfo{ID: "wiki", New: func() module.Module { return new(Wiki) }}
}
```

```go
// pkg/v3/modules/standard/standard.go — the only file that ever changes
package standard

import (
    _ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/bazaar"
    _ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
    _ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/friendship"
    _ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/twitter"
    _ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
)
```

Adding a module = **one alphabetically-sorted line in a file that contains nothing but
imports**, versus today's 3–5 edits to `engine.go`'s import block, `register(…)` list,
`RegisterSync(…)` list, `OnRestore` list and startup goroutine. It also makes the "ship
without bazaar" and "ship a test binary with three fake modules" cases a build-list change
rather than a code change — which is exactly what makes `bazaar`'s role as the modularity
showcase (map.md) testable.

Copy the stdlib's error string for the one confusing failure mode this pattern has (§2.2 E):
`unknown module %q (forgotten import?)`. And assert at boot that every module named in config
resolved, since a blank import is invisible to `goimports` and trivially deleted.

Three named tradeoffs, stated honestly:

- **`init()` ordering across packages is unspecified.** Harmless only because the registry does
  no work — enforce Caddy's rule verbatim: *"This method must not have any side-effects."*
- **Import direction.** A module importing the contract package means the contract cannot import
  the module. Keep `pkg/v3/module` a dependency-light leaf (contract types only) and separate
  from `pkg/v3/engine` (the host), exactly as Caddy separates `caddy` from `caddyhttp`.
- **No crash isolation.** We give up the process boundary that Terraform and strfry buy
  (§2.4 G, §2.5). Accepted — it isn't available under FFI on mobile, and strfry shows it costs
  concurrency and long-lived work. Isolation must instead come from host-owned panic recovery
  around *every* module-defined call, which the `Op` wrapper and the supervised `Worker` already
  provide.

### Hook slices — but only where several modules must participate in one decision

Module registration should not be khatru-shaped (§2.5): zero-interface `append` gives no
identity, and the FFI envelope needs a module name. But khatru's pattern is right wherever
**N modules contribute to one outcome**, which an interface cannot express because a type
implements an interface once. Candidates here: inbound-event gating, WoT ranking contributions,
outbound-event filtering, UI-event decoration.

Where used, fix khatru's one real defect — undocumented fold semantics — by giving every hook
point a **named type whose doc comment states the fold**:

```go
// EventRejectors are consulted in registration order; the FIRST to return
// reject=true wins and no further hooks run.
type EventRejector func(context.Context, *nostr.Event) (reject bool, reason string)

// TrustContributors ALL run; their scores are averaged. An error is logged and
// the contributor is skipped for that call.
type TrustContributor func(context.Context, string, string) (float64, error)
```

And copy khatru's `policies` package idea: ship **hook constructors**
(`RequireWoTScore(min float64) EventRejector`) plus an `ApplySaneDefaults` bundle. That is the
cheapest authoring experience in the whole survey.

**Explicitly not recommended:** a process-boundary plugin model (Terraform's `go-plugin` RPC,
Go's `plugin` package, or strfry's JSONL subprocess). ADR 0018 fixes FFI-only in-process
integration and the target is a mobile binary; an RPC boundary buys third-party distribution
Hyfae does not need, at the cost of serialization on every call, a versioned wire protocol, and
(per strfry) the loss of concurrency and long-lived work. Take Terraform's *interface* shape,
not its transport.

## D3. Anti-patterns to avoid, drawn from the audit

1. **Optional wiring by unexported type assertion.** `managerAware` (engine.go:68) is invisible:
   rename `SetManager` and the module silently never publishes — no compile error, no runtime
   warning. It also produced 6 identical 10-line copies, and wasn't even applied consistently
   (`chat.SetPool` is called explicitly instead). If a capability is optional, make it an
   exported, documented interface the host *reports on* at boot.
2. **Registration by free function.** `RegisterSync` is not on any interface, so it drifted into
   three signatures, and the engine must know which each module takes. Anything a module must
   do at startup belongs on the interface.
3. **Registration by side effect instead of returned data.** Because `RegisterSync` *appends*,
   idempotency became each author's problem and 8 of 10 got it wrong. Return the set; let the
   host diff it.
4. **Registering a module after the constructor returns.** `rendezvous` is registered inside a
   background goroutine (engine.go:220), so `Handle("rendezvous", …)` races against boot. Make
   routability a barrier, not a hope.
5. **Starting a module by invoking a string operation on it.** `swarmSvc.Handle("start", nil)`
   at engine.go:230 — the engine reaching through the request surface to do lifecycle.
6. **The module's own identity as a runtime argument.** `emit(typ, mod, op, payload)` lets any
   module emit as any other, and re-types the module name at 9 call sites.
7. **`map[string]interface{}` as the response type.** 77 literals, no compile-time contract,
   and an already-drifted hand-maintained duplicate between `twitter/sync.go:50` and
   `twitter.go:283`.
8. **Untyped errors as the only failure channel.** 142 `fmt.Errorf`, 0 sentinels, three
   spellings of "no active user", inconsistent prefixing (twitter prefixes 0 of 38), and an FFI
   that flattens all of it to one string.
9. **`if err != nil { log.Printf(…) }` as an error policy.** 54 lines of silently-swallowed
   partial writes. The substrate should decide once whether a failed side-write is fatal.
10. **Feature modules importing feature modules.** `twitter` → `swarm` means neither ships nor
    tests independently. Sibling access must go through the host and be refusable.
11. **`context.Background()` inside a request handler.** 37 sites, none cancellable at shutdown.
12. **Two modules claiming a kind with no host-level arbitration.** Kinds 1985 and 7 are each
    double-claimed, and the disambiguation is a runtime guess (one of them a DB lookup). Make
    kind + namespace ownership a registration-time conflict.
13. **Re-implementing what the dependency already provides.** 224 lines of tag scanning against
    a library whose tag accessors are used zero times. A contract that doesn't point authors at
    the primitives will get hand-rolled ones.

Five more, drawn from Half 2 — mistakes other systems already made and paid for:

14. **A global registry that *activates* on registration.** `DefaultServeMux` (§2.1): importing a
    package installs live endpoints, and the Go project can no longer fix it because of "31,000+
    public importers". Register a constructor into a catalogue; instantiate only when named.
15. **An `any` bag as the dependency handoff.** Terraform's `ProviderData any` (§2.4) puts the
    same unchecked type assertion at the top of every resource, forever. This is `managerAware`
    with better documentation. Type the `Context`.
16. **Optional interfaces without a stated fallback, and without guards.** `database/sql` (§2.2)
    documents on every optional interface *what the host does if you don't implement it*, so the
    floor stays at one method and a working slow path always exists. And because a typo silently
    means "capability absent", ship `var _ Provisioner = (*Wiki)(nil)` in the template.
17. **Letting modules spawn their own goroutines.** Caddy (§2.3 D) does, and every module that
    does re-writes the same `defer recover()` block, uninstrumented. Half 1 already has this
    (`twitter/sync.go:75`). Declare the work; let the host run it.
18. **Multi-participant hooks with undocumented fold semantics.** khatru (§2.5) has 19 hook
    slices whose iteration semantics — first-true-wins, all-run-first-error, fan-out-and-merge —
    are discoverable only by reading the host's source. If a hook point takes N participants,
    the fold belongs in the doc comment of a named type.

## D4. Coverage check

| Half 1 need (ranked) | LOC removed | Addressed by | Prior art |
|---|---|---|---|
| 1. Typed operation dispatch | 624 | `Op[Req,Resp]` + host-owned envelope | Terraform slice-of-constructors + self-naming `Metadata`; `http.HandlerFunc` adapter |
| 2. Domain-typed storage port | 331 | `ctx.Repo` (`repository.Store`) | relayer `Storage(ctx) eventstore.Store` |
| 3. Event codec + tag accessors | 224 | registered Build/Parse + namespace ownership | go-nostr `Tags` accessors; Caddy's namespace-as-contract-selector |
| 4. Publish pipeline | 154 (+60) | `ctx.Identity` / `ctx.Publish` at Provision | go-nostr `Signer`; Caddy `Provision` ordering |
| 5. Projection helpers | 21 sites | substrate helpers on `Context` | — |
| 6. Error taxonomy | 142 sites | sentinels + code on the FFI envelope | Terraform `diag.Diagnostics`; `caddyhttp.Handler`'s `error` return |
| 7. Bound emitter | 20 files | `ctx.Emit` | Caddy `ctx.Logger()` (no args) |
| 8. Logger + context | 110 sites | `ctx.Log`, embedded `context.Context` | `caddy.Context` |
| 9. Relay selection | — | `Audience` on `Publish` | *no prior art; design* |
| — Declared subscriptions | 10 free funcs, 3 signatures | `Subscriber` + `Worker` | relayer `Injector` — **the only seed; must be designed** |

---

# Sources

**Half 1** — `backend/pkg/{friendship,twitter,comment,wiki,router,engine,relay,identity,messaging,store}`
at HEAD `0ff5f2b`, plus `backend/cmd/hyfae_ffi/engine.go`. `github.com/nbd-wtf/go-nostr v0.52.3`
(`tags.go`) from the module cache. All counts reproducible by grep / brace-balanced block
matching over non-test files.

**Half 2** — all fetched 2026-09-09, from each project's own source or reference docs:

- Go stdlib: `src/net/http/server.go`, `responsecontroller.go`, `pprof/pprof.go`,
  `src/expvar/expvar.go`, `src/database/sql/sql.go`, `src/database/sql/driver/driver.go`
  (github.com/golang/go, master).
- Go proposals: [#74544](https://github.com/golang/go/issues/74544),
  [#42834](https://github.com/golang/go/issues/42834),
  [#71213](https://github.com/golang/go/issues/71213),
  [#50056](https://github.com/golang/go/issues/50056).
- Caddy: `modules.go`, `context.go`, `caddy.go`, `modules/caddyhttp/caddyhttp.go`,
  `modules/caddyhttp/reverseproxy/{reverseproxy,healthchecks}.go`,
  `modules/caddyevents/app.go`, `modules/standard/imports.go`
  (github.com/caddyserver/caddy, master); `builder.go` (github.com/caddyserver/xcaddy);
  https://caddyserver.com/docs/extending-caddy.
- Terraform: `provider/{provider,configure}.go`, `resource/{resource,configure}.go`,
  `internal/fwserver/{server,server_createresource}.go`
  (github.com/hashicorp/terraform-plugin-framework, main);
  `helper/schema/provider.go` (github.com/hashicorp/terraform-plugin-sdk, main).
- Nostr: `relay.go`, `policies/{events,sane_defaults}.go`, `README.md`
  (github.com/fiatjaf/khatru, master); `interface.go` (github.com/fiatjaf/relayer, master);
  github.com/nbd-wtf/go-nostr; strfry plugin docs.
