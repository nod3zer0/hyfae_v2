# UI localization (EN+CS) and multilanguage posts

Spec source: conversation with the user (2026-10-10). Research done
against primary sources (the NIP corpus, the Flutter docs, CLDR) and
against the live tree; every file:line below was re-checked by hand
because two survey passes produced confident, wrong paths.

## Problem

Two distinct problems are being conflated, and the design has to keep
them apart:

1. **The app's own chrome** has no locale concept at all. Verified:
   `frontend/pubspec.yaml` contains zero hits for `intl` or
   `flutter_localizations`, `generate:` is absent, there is no
   `l10n.yaml`, and `MaterialApp` (`frontend/lib/app.dart:43-47`)
   sets only `title`, `theme`, `darkTheme`, `themeMode` — no `locale`,
   no `localizationsDelegates`, no `supportedLocales`. Every string
   is an inline literal: **230 `Text('...')` literals across 43
   files** (my own grep, not a survey number).
2. **Users' posts are in a language**, and nothing on the wire says
   which. A Czech-following reader sees a Czech post only by luck of
   the graph, and an author who writes in both languages has no way
   to say "here is the other version of this".

The user wants both, EN+CS for now, with a per-post control to switch
between available language editions.

## Research: what Nostr actually offers

**Language tagging is standardized, but the namespace is in flux.**
NIP-32 (merged) defines `L`/`l` label tags and explicitly allows
self-reporting on any kind:

> `l` and `L` tags MAY be added to other event kinds to support
> self-reporting. For events with a kind other than 1985, labels refer
> to the event itself.

The merged text's own example uses the `ISO-639-1` namespace:
`["L","ISO-639-1"], ["l","en","ISO-639-1"]`.

**PR nostr-protocol/nips#2451** (open, unmerged, and where the ecosystem
is heading) adds a `lang` namespace and migrates NIP-66/68/71 onto it.
Its exact wording matters, so quoting the patch:

> An `l` tag with mark `lang` MUST have a value that is a valid BCP-47
> language tag, such as `ja`, `en`, `en-US`, `zh-Hant`, or `es-AR`. The
> special code `und` indicates an undetermined language. Events whose
> content is in multiple languages MAY include one `l` tag per language.

> A `lang` label is an author-asserted hint and is NOT authoritative.
> [...] An absent `lang` label means the language is unspecified.

**Why the label rather than a custom multi-letter tag:** NIP-01 (line
84 of the raw file) says *"all single-letter (only english alphabet
letters: a-z, A-Z) key tags are expected to be indexed by relays"*, and
the filter grammar (line 130) is `"#<single-letter (a-zA-Z)"`. So
`{"#l": ["cs"]}` is expressible on an unmodified relay. A `["lang","cs"]`
tag would be unfilterable by design. *"Only the first value in any given
tag is indexed"* is why the language goes in slot 1 and the namespace in
slot 2.

**Translations have no standard at all.** NIP-10 line 37 is exhaustive:
`<marker>` *"is optional and if present is one of `"reply"`, `"root"`"*.
No `cause`, no `content`, no `translation`. (NIP-12 "Generic Tag
Queries" is superseded into NIP-01; a dedicated NIP-37 "Language Tag"
was closed in favour of NIP-32; the one NIP that proposed covering i18n
wholesale, PR#1127, is still open and specifies nothing but the sentence
"Language is important !".) So the linking mechanism is genuinely
ours to choose - sanctioned by ADR 0011's own carve-out, and it needs to
be recorded, not slipped in.

**What our stack already gives us.** The wire library is
`go-nostr v0.52.3`, whose `Filter.Tags` is a general `TagMap`
(`map[string][]string`) — arbitrary `#l`/`#e` filters are already
representable *on the wire*. The bottleneck is one layer up, in our own
abstraction, see Decision 5.

## Research: what Flutter offers

The SDK-blessed path is `flutter_localizations` + `intl` + an `l10n.yaml`
+ one ARB file per locale, compiled by `gen_l10n` into an
`AppLocalizations` class with a delegate, wired through
`localizationsDelegates`/`supportedLocales`. Plurals are ICU
`{count, plural, ...}` and placeholders get typed metadata
(`{"placeholders": {...}}`).

**Czech is the reason not to hand-roll this.** CLDR gives Czech four
cardinal categories where English has two:

| lang | categories |
|---|---|
| en | `one` (i=1 and v=0), `other` |
| cs | `one` (i=1 and v=0), `few` (i=2..4 and v=0), `many` (v!=0), `other` |

So `1 odpoved` / `2 odpovedi` / `5 odgovoru` is not a two-branch choice,
and `gen_l10n` compiles the right selection from the same ARB. The app
has **~22 distinct `${x} <noun>` interpolation sites** (grep, deduped) —
`'Currently cached: ${cfg.storedPosts} posts'`
(`lib/modules/settings/storage_settings_screen.dart:105`),
`${axis.peers} peers`, `${member.attesters} attesters`,
`${pendingVersions.length} contributors`, `${coverage.totalFollows} follows`,
`${difference.inHours} hr` and others. A naive `n == 1 ? ... : ...`
ships today and breaks on every Czech count.

Two facts in our favour: **zero golden/screenshot tests** (a locale
switch cannot churn goldens), and `shared_preferences ^2.5.4` is
already a dependency with an established read/write pattern
(`lib/shared/providers/topic_provider.dart:30-42`).

One thing the ARB pass does **not** cover: `timeago ^3.7.1` renders
relative timestamps at `lib/shared/widgets/comment_thread_widget.dart:204`
with no locale registered, so it stays English regardless of app locale.
It has its own `cs` locale that must be registered explicitly.

**Correction to a claim I initially had from a survey:** there is no
backend settings module and no `theme.get`/`theme.set` op pair. The
`config.get`/`config.set` ops in `BACKEND_API.json` belong to the
**swarm** module (`pkg/v3/modules/swarm/swarm.go:57`), and
`themeMode` is a hardcoded `ThemeMode.dark` at `app.dart:47`. So there
is no existing per-user preference round-trip to piggyback on; the
frontend `SharedPreferences` path is the precedent that actually exists.

## Decisions (from the conversation, three answered questions)

1. **Editions link by `kind:1` + an e-tag marker**, not by an
   addressable kind. A translation is an ordinary `kind:1` note
   carrying `["e", "<original-id>", "", "i18n"]` plus its own
   `l`/`lang` label. Rationale, in order of weight:
   - **ADR 0016 is decisive.** It moved wiki revisions *off* the
     NIP-33 replaceable space precisely because *"a relay deletes the
     previous revision the instant a newer one is published for the same
     (kind, pubkey, d-tag)"*. Language editions have exactly that shape
     — one author, several siblings under one address — so an
     addressable design re-imports the bug that ADR already documents
     as resolved. The user's own preview of that option surfaced the
     same warning.
   - Stock clients keep rendering an edition as a normal post. A custom
     kind means other clients hide or drop the content entirely, which
     is the opposite of what a translation is for.
   - ADR 0023 does not have to grow a row, and ADR 0011's
     reuse-by-default stays intact for everything except the marker
     string itself.
   - **Accepted cost:** the marker is unstandardized, and it needs
     Decision 5's filter work to be discoverable over the network.
2. **Full string extraction sweep**, all files at once, so no screen
   ships half-localized. Accepted costs: one large diff, every string
   needs its Czech before either locale reads correctly, and a wider
   surface for collisions with parallel jj sessions (see the memory
   note on the stack being rewritten under us — land this as its own
   change, do not interleave it with other frontend work).
3. **The post language is a manual choice with a remembered default.**
   The composer shows a language chip defaulting to the current UI
   language, overridable per post, persisted per author. No detection,
   automatic or otherwise. Reasons: NIP-32's own wording makes an
   author-asserted label the honest thing to emit; the honesty rule
   forbids inventing a signal we are not sure of; and the tempting
   embedding-based detector depends on ticket 02's artifact, which
   nothing can produce yet, with unmeasured 64-dim detection quality.

## Decisions (mine, recorded for challenge)

4. **Read both `lang` and `ISO-639-1`, write only `lang`.** The merged
   spec still shows `ISO-639-1` and PR#2451 has not landed. Accepting
   both costs one extra string comparison per tag on ingest and buys
   interop with pre-PR data. Normalizing on read means the frontend
   never sees two spellings of the same fact.
5. **Extend `network.Filter` with an explicit tag-value field, don't
   overload `Tags`.** `Filter.Tags` (`pkg/v3/network/query.go:26`) means
   topic hashtags and lands on the `note_tags` SQL path; it is *not*
   `#t`-on-the-wire, it is our own tag store. Cramming `#e`/`#l` through
   it would corrupt both meanings. The fix is small and additive because
   `toNostrFilter` (`pkg/v3/network/dialer_wss.go:150`) is the single
   Filter-to-wire conversion in the tree, and the target type already
   holds a general `TagMap`. One new field, one line in that mapper, and
   both transports that go through it inherit the capability.
6. **Store the edition edge, mirroring the shelf-mention precedent.**
   The codebase already solves "an e-tag with a custom marker that must
   not read as a reply": `handleCreate` emits `["e", id, "mention"]`
   (`post.go:583`) and ingest recognizes it at `post.go:1707`, honoring
   the marker at index 2 *or* 3 because a relay hint can land between id
   and marker. Same shape, same dual-index care, same
   "edge stays absent if we never hold the target" rule, and a
   `post_editions` table modelled on `post_mentions` (schema.sql:116-123
   explains why `mentioning_id` deliberately has no cascade FK).
7. **Language is first-class on the read path, but only via a new column
   in a later ticket, not by inventing `RawTags`.** A survey claimed
   `network.Note` carries `RawTags` preserving unknown tags verbatim.
   **It does not.** The struct (`pkg/v3/network/note.go:10-63`) has
   `Tags []string` (t-tags only), `DTag`, and `Raw []byte` — the full
   signed wire JSON, persisted as `notes.raw_event` (schema.sql:32).
   `Anchor` and `Media` are the precedent: parsed from the event at
   ingest, *re-derived from Raw* on repository reads. A language column
   added through `ensureColumns` (`store.go:223`, already used for
   `notes` at `store.go:124`) is the cheap, precedented promotion — but
   v1 can read the label off `raw_event` and avoid a schema change in
   the ticket that introduces the tag at all.
8. **UI locale persists in `SharedPreferences`, not the backend.** Per
   the correction above there is no backend preference op to reuse, and
   a UI language is a device-local display preference, exactly like the
   pinned-tags list. Three states: System, English, Czech.
9. **Feed grouping lives in the frontend reducer, not the backend query.**
   `TwitterFeedState` (`lib/modules/twitter/twitter_feed_provider.dart:14-17`)
   holds a flat `List<Post>`. Editions arrive as ordinary posts and must
   not appear as two cards; the reducer groups by edition root and picks
   the display edition: viewer's UI language, else the author's default,
   else the original. The backend stays a dumb note store; the notion of
   "the version you should see" is display policy and belongs where the
   viewer's language lives.

## Shape on the wire

Authoring a Czech edition of an English original:

```
kind: 1
content: "Pojdte na pivo."
tags: [
  ["L", "lang"],
  ["l", "cs", "lang"],
  ["e", "<original-event-id>", "", "i18n"]
]
```

An original with no siblings carries only the first two tags; a note
with no declared language carries neither, and per PR#2451 that means
*unspecified*, never "English".

## Out of scope

- Automatic language detection of any kind (Decision 3).
- Machine translation, and any translation-service DVM.
- Machine-readable `und`/`mul` handling beyond passing the code through.
- A language-filtered feed axis or a per-follow language preference.
  Recorded below as an open question, not a ticket.
- Localizing anything but the app's own chrome (community names, wiki
  titles, and tag names are user content and stay as written).
- RTL and non-Latin script layout; `cs` and `en` share a pipeline.

## Open questions

- **Should the feed be filterable by post language?** DECIDED (product
  owner, post ticket 06): yes — as a reader-side understood-languages
  preference (ticket 07), not a follow-time or backend axis. A group
  with no edition in an understood language shows no card; multiple
  understood languages still collapse to the one card with the
  switcher. Server-side `{"#l": ["cs"]}` fan-out recorded in ticket 07
  as a deliberate non-goal.
- **One code path for Query.** `ConnectionManager.Query` and
  `Subscriber.Subscribe` share `toNostrFilter` but are otherwise two
  code paths (dial handling, result merging); a tag-value filter added
  to one and not the other would silently diverge. Deliberately
  deferred (product owner: "leave it for now"), recorded here for
  future reference — the fix belongs in the network layer, not the
  i18n feature.
- **What does the switcher do when an edition exists but this node has
  never seen it?** On-demand fetch over `#e` (needs Decision 5 and a
  relay plan) versus showing only the editions already held. Ticket 06
  takes the held-only floor; whether to add the fetch is worth revisiting
  once the switcher is real.
- **Marker spelling.** `i18n` is proposed; it collides with nothing in
  the corpus but is not registered anywhere. Cheap to change before
  tickets 04-05 ship, expensive after.
- **Does `und` deserve UI?** The code is defined by PR#2451 and is
  strictly about "author does not know". v1 treats it as "no tag".
