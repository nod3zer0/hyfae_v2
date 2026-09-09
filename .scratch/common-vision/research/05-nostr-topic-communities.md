# Prior art: topic communities and topic-scoped relay discovery on Nostr

Research for `.scratch/common-vision/issues/05-prior-art-topic-communities.md`.
Date: 2026-09-09. All NIP citations are from `github.com/nostr-protocol/nips` at `master`
(cloned and read locally; commit hashes given where history matters). Client claims are from
the clients' own source trees, not from write-ups about them.

---

## TL;DR verdict

| Hyfae wants | Nostr already has | Status |
| --- | --- | --- |
| A tag is a queryable global scope | `t` tag + NIP-01 single-letter tag index | **REUSE verbatim** |
| A tag is a *place* you can post *into* / thread under | NIP-73 `#<topic>` external id + NIP-22 `I`/`i` root scope (`kind:1111`) | **REUSE — this is the near-fit that should be adopted instead of inventing a "tag community" kind** |
| Third parties assert "this post belongs to tag X" | NIP-32 `kind:1985` labels with `L: "#t"` | **REUSE verbatim — shipped in Amethyst today** |
| Moderation by many signers rather than one admin set | NIP-72 approval semantics (`kind:4550`, "anyone may issue") + NIP-56 friends-of-friends reports | **REUSE the event shapes; discard NIP-72's community-definition ownership model** |
| Per-user tag subscription / tag muting | NIP-51 `kind:10015` interests, `kind:30015` interest sets, `kind:10000` mute list `t` entries | **REUSE verbatim** |
| Offloaded WoT scores, including *per-topic* scores | NIP-85 `kind:30382` (pubkey) / `kind:30385` (NIP-73 id, incl. hashtags) + `kind:10040` trusted-provider declaration | **REUSE — near-fit, adopt rather than invent a score event** |
| A tag has an *identity* (owner, description, rules, canonical relays) | **Nothing.** No NIP defines a topic-definition event. | **INVENT** (or deliberately refuse to) |
| "Which relays carry tag X?" | **Nothing authoritative.** Only NIP-66 `kind:30166` `t` tags (monitor-asserted, advisory) and per-reference relay hints. NIP-11's relay `tags`/`posting_policy`/`language_tags` were *deleted* from the spec in Feb 2026. | **INVENT — and this is the single genuinely unprecedented piece** |
| Per-tag WoT gating of who may post | Only an unstandardised client extension (Amethyst `kind:34551`, `wot` tag) — no NIP | **INVENT, but there is a concrete design to copy** |

The headline: **almost every *data shape* Hyfae needs already exists. The missing piece is
topic→relay routing.** Nostr's entire discovery model (NIP-65 outbox) is person-scoped, and the
two leading clients both resolve a topic query by falling back to person-scoped relay sets. That
is the gap, and it is a real gap, not an oversight Hyfae can paper over by reading a spec harder.

---

## 1. NIP-72 — Moderated Communities (Reddit style)

Source: `72.md`.

**Status first:** NIP-72 is marked `unrecommended` with a banner reading
`try NIP-29 instead`, and is struck through in the README index. That banner was added in commit
`5491bd5` (2026-05-31, "add unrecommended tag and warning to NIP bodies"), the same commit that
deprecated NIP-28. It is officially a dead end.

**What it models.** A community is an *addressable event* `kind:34550`, i.e. addressed as
`34550:<author-pubkey>:<d-identifier>`. The community's identity is therefore
**owned by one pubkey** — the `d` tag alone is not the address. Metadata tags: `name`,
`description`, `image`, `rules`, plus:

```
["p", "<pubkey>", "<relay hint>", "moderator"]      // moderator roster
["relay", "<url>", "author"|"requests"|"approvals"] // community-preferred relays
```

Posts are NIP-22 `kind:1111` comments whose *root scope* is the community address:
`["A", "34550:<pk>:<d>"]` + `["K", "34550"]`, with lowercase `a`/`e`/`k` pointing at the parent.
(Older clients used `kind:1` with an `a` tag; the spec says query for those but don't write them.)

**Moderation authority — the important bit.** NIP-72 is *less* admin-bound than its reputation:

> "Anyone may issue an approval event to express their opinion that a post is appropriate for a
> community. Clients MAY choose which approval events to honor, but SHOULD at least use ones
> published by the group's defined moderators." (`72.md`)

So the wire format is already "any pubkey signs a `kind:4550` vouching for a post"; the
admin-centric part is purely a *client default*. The approval carries the community `a` tag, an
`e`/`a` pointer to the post, the post author's `p` tag, a `k` tag for the post's kind, and
**the full JSON of the approved event in `.content`** (required for `e`-tagged replaceables, so
the approved version survives relay replacement).

The spec even admits the model's fragility: moderator rotation invalidates history, so it
recommends multiple moderators approve everything and that the owner periodically re-signs
moderators' approvals. That is a symptom of the ownership model being wrong, not of approvals
being wrong.

**Relay-side support:** none. Everything is ordinary events with indexable tags.

**Stock-client readability:** yes for the *content* — `kind:1111` with an `A` tag is a plain
NIP-22 comment, so any NIP-22 client renders it (just without community framing). Approvals are
invisible to a client that doesn't look for `kind:4550`, which means **an unapproved post is
still fully readable** by anyone querying the community address. NIP-72 moderation is advisory
filtering, never suppression.

**Real-world adoption:** mixed and declining.
- Amethyst still ships full NIP-72 support (~44 Kotlin files under
  `quartz/.../nip72ModCommunities/` and `commons/.../nip72Communities/`), including discovery of
  communities *by hashtag* (`FilterCommunitiesByHashtag.kt` queries `kinds:[34550,4550]` with
  `#t` tags).
- Coracle has **zero** occurrences of `34550` anywhere in `src/` — it dropped communities entirely.
- noStrudel has `34550` in exactly one place: a kind-number→display-name lookup table
  (`src/helpers/nostr/kinds.ts:73`). No feature.

**Relevance to Hyfae:** the `kind:4550` approval event is the closest existing thing to a
per-tag WoT moderation signal, and its "anyone may issue" clause means Hyfae can adopt it
*as-is* and simply change the client-side aggregation rule from "moderators listed in the
`34550`" to "pubkeys within my WoT". What Hyfae must *reject* is the `34550` community
definition: a pubkey-owned addressable event is exactly the admin-ownership Hyfae is trying to
avoid, and it is also the thing that makes NIP-72 communities un-forkable and moderator-rotation
fragile.

---

## 2. NIP-29 — Relay-based Groups

Source: `29.md`.

**What it models.** A group is an arbitrary **random string id**, plus *a relay that agrees to
enforce rules about that id*:

> "There is no way to create a group, what happens is just that relays (most likely when asked by
> users) will create rules around some specific ids so these ids can serve as an actual group."

User events carry `["h", "<group-id>"]`. Group state events are **signed by the relay's own
keypair** (the NIP-11 `self` pubkey) and are addressable with the group id as `d`:

| kind | meaning | signer |
| --- | --- | --- |
| 9021 / 9022 | join / leave request | user |
| 9000–9020 | moderation actions (`put-user`, `remove-user`, `edit-metadata`, `delete-event`, `create-group`, `delete-group`, `create-invite`, `update-pin-list`) | admin |
| 39000 | group metadata (`name`, `private`, `closed`, `restricted`, `hidden`, `livekit`, `supported_kinds`, `parent`/`child`) | **relay** |
| 39001 | admin list with roles | **relay** |
| 39002 | member list | **relay** |
| 39003 | roles this relay supports | **relay** |
| 39004 / 39005 | LiveKit participants / pinned events | **relay** |

**Moderation authority:** maximally centralised, and honestly so. Roles are "arbitrarily defined
by the relays"; what a role can do "is a relay policy that can vary"; relays must reject
moderation events from unauthorised pubkeys. The spec's own framing: "the group is only as
durable as that relay's willingness and ability to keep hosting it." Its answer to capture is
**forking** — a dissident faction copies history to a relay that will honour a different admin
roster under the same id. "Forks are not bugs."

**Relay-side support:** heavy, and unavoidable. The relay must sign 39000-series events, enforce
membership on reads (`private`) and writes (`restricted`), validate `previous` timeline
references against its own DB (rejecting events whose 4-byte prefixes it hasn't seen), reject
late publication, enforce subgroup acyclicity and parent-admin authorisation, and advertise
`{"nip29": {"subgroups": true}}` in NIP-11. It also runs an HTTP endpoint
(`/.well-known/nip29/livekit/<group-id>`) for AV. Implementations exist
(`fiatjaf/relay29`, `verse-pbc/groups_relay`) but this is a bespoke relay, not a stock one.

**What the relay sees:** everything. Group content is plaintext events stored on the relay; the
relay is the membership oracle, the moderation oracle, and the archive. Privacy from the relay
operator is zero.

**Stock-client readability:** partially. Content kinds are normal (`9`, `11`, `1111`, whatever)
plus an `h` tag, and `h` is single-letter so it's indexable — a stock client can `REQ`
`{"#h": ["<id>"]}` against the right relay and read a public group. But it cannot discover the
group (ids are random strings with no global registry), cannot tell members from non-members,
and cannot find the group again if the relay dies without walking admins' `kind:10009` lists.

**Relevance to Hyfae:** NIP-29 is the *anti-pattern* for Hyfae's thesis. It buys strong
enforcement by making one relay the sovereign, and it explicitly refuses to give a group any
identity independent of a relay. Two things are still worth stealing:
1. **The fork-as-first-class-citizen framing.** Hyfae's "same tag, different WoT ⇒ different
   community view" is structurally identical to NIP-29's "same id, different relay ⇒ different
   governance", except Hyfae's fork axis is the *reader's trust graph* rather than the relay.
   NIP-29 got there first and named it; reuse the vocabulary.
2. **`kind:10009` as a migration-detection channel** (clients check admins'/friends' 10009 to
   discover that a group moved). The pattern "resolve a community's current location by reading
   *trusted people's* pointers to it" is exactly what Hyfae needs for topic→relay discovery
   (see §9).

---

## 3. NIP-51 — Lists and Sets

Source: `51.md`.

**What it models.** Two families:
- **Standard lists** — plain replaceable kinds, **one per pubkey**. Relevant ones:
  `10000` mute list (accepts `p`, **`t` hashtags**, `word`, `e`), `10002` relay list (NIP-65),
  `10004` NIP-72 communities, `10007` search relays, `10009` NIP-29 groups, `10012` relay feeds,
  `10015` **Interests** (`t` hashtags + `a` pointers to 30015), `10011` favourite follow sets,
  `10101`/`10102` NIP-54 good wiki authors/relays.
- **Sets** — addressable kinds with a `d` identifier, so a user can have many. Relevant ones:
  `30000` follow sets, `30002` **relay sets**, `30004` curation sets, `30015` **interest sets**
  (a bundle of `t` hashtags), `39089` starter packs.

Items may be public (in `tags`) or private (NIP-44-encrypted JSON tag array in `.content`).

**Can a set express a *topic community*?** No — and the reason is structural, not cosmetic.
Every list and set is addressed `kind:pubkey:d`. **A set is always owned by exactly one pubkey.**
Two people publishing `30015` with `d: "bitcoin"` produce two unrelated addresses, not one shared
object. NIP-51 can express "*my* view of topic X" (my interests, my curated relays for X, my
curated posts about X) and nothing more.

That limitation is also the opportunity: **a WoT-moderated tag community is precisely the
aggregation of many pubkeys' NIP-51 sets that share a `d`/`t` value.** No new kind is needed to
express any individual contribution; what's needed is a merge rule, which lives in the client.
The `10011` "favourite follow sets" and `10012` "relay feeds" kinds already establish the
"endorse someone else's set" pattern that such a merge would consume.

**Moderation authority:** none — purely personal. Note though that `10000` mute list accepting
`t` entries means **per-user topic muting is already standard and stock clients honour it**.

**Relay-side support:** none. Ordinary replaceable/addressable events.

**Stock-client readability:** yes, and this is NIP-51's strongest property. Anything Hyfae
expresses as a `30015`/`30002`/`30004` set is readable and often *editable* in noStrudel,
Amethyst, Coracle etc. today.

**Open PR worth knowing about:** nostr-protocol/nips#2056 (opened 2025-09-09, still open) adds
`kind:34554` "Community sets — a set of communities categorized by a common topic", holding `a`
tags to `34550` definitions. That is the ecosystem reaching for "topic groups communities"
rather than "topic *is* a community" — the opposite of Hyfae's move.

---

## 4. NIP-12 / the `t` tag — what a hashtag actually *is*

**NIP-12 no longer exists as content.** `12.md` in full:

> NIP-12 / Generic Tag Queries / `final` `mandatory` / Moved to NIP-01.

The substance is `01.md`:

> "all single-letter (only english alphabet letters: a-z, A-Z) key tags are expected to be indexed
> by relays … **Only the first value in any given tag is indexed.**"

Filters use `"#<single-letter>": [values]`, multiple values within one filter are OR, multiple
filter fields are AND, multiple filters in a `REQ` are OR.

**The entire normative definition of the hashtag** lives in `24.md` line 43:

> `t`: a hashtag. The value MUST be a lowercase string.

That is it. **A hashtag has no identity beyond a lowercase string.** There is no owner, no
description event, no moderator set, no canonical relay list, no creation event, no namespace, no
disambiguation. There is no kind in the whole README kind-table that defines a topic. Two
different communities using `#dao` are indistinguishable at the protocol level.

Even the "MUST be lowercase" is not respected in the wild. Amethyst queries four case variants
for every hashtag (`quartz/.../nip01Core/tags/hashtags/MipMapHashTags.kt`):

```kotlin
fun hashtagAlts(tag: String): Set<String> =
    setOf(tag, tag.lowercase(), tag.uppercase(), tag.replaceFirstChar { ...titlecase... })
```

**What real clients actually do with `t` today** (primary sources):

*Coracle / welshman.* Topics are derived, ephemeral, and local:
`welshman/packages/app/src/plugins/topics.ts` walks the in-memory repository's tag index for keys
starting `t:` and maintains `{name, count}` records purely for autocomplete. A topic feed is
`[FeedType.Tag, "#t", ...topics]` (`coracle/src/app/shared/FeedFormSectionTopics.svelte`) — a raw
tag filter. A topic is a string with a local frequency count and nothing else.

*Amethyst.* Much richer, and directly relevant. Its hashtag screen issues **three** classes of
subscription (`FilterPostsByHashtags.kt`):
1. `{"#t": hashtagAlts(tag), "kinds": [1, 42, 30023, poll, 30311-chat, 30402, 9802, 30818, 1111]}`
   — the conventional hashtag feed across ~9 content kinds.
2. `{"#I": ["#" + tag.lowercase()], "kinds": CommentKinds}` — **NIP-73/NIP-22: the hashtag as a
   thread root** (see §5).
3. Kind `1985` NIP-32 labels (see §6).

Following a hashtag writes to **NIP-51 `kind:10015`** (`quartz/.../nip51Lists/hashtagList/
HashtagListEvent.kt`: `const val KIND = 10015`), with encrypted-private entries supported.
Muting a hashtag writes to `kind:10000`.

**Verdict for Hyfae:** the `t` tag gives you a free, universally indexed, universally readable
global partition of all content. It gives you *nothing else*. Every notion of a tag-as-place
must be layered on top — and §5/§6 show that two of those layers already exist.

---

## 5. NIP-73 + NIP-22 — the hashtag as a first-class root scope (**the near-fit**)

Sources: `73.md`, `22.md`.

NIP-73 assigns hashtags a slot in its external-content-id table:

| Type | `i` tag | `k` tag |
| --- | --- | --- |
| Hashtags | `#<topic, lowercase>` | `#` |

NIP-22 then makes any such id a **thread root**:

> "A comment is a threading note always scoped to a root event or an `I`-tag."
> "`I` and `i` tags create scopes for hashtags, geohashes, URLs, and other external identifiers."

So this is legal, standard, and renderable today:

```jsonc
{
  "kind": 1111,
  "content": "top-level post into the #permaculture topic",
  "tags": [
    ["I", "#permaculture"], ["K", "#"],
    ["i", "#permaculture"], ["k", "#"]
  ]
}
```

The `I`/`i` tag's second element is a "relay or web page hint", so a *reference* to a topic can
carry a relay hint — Amethyst models this as `HashtagId(topic, hint)`
(`quartz/.../nip73ExternalIds/topics/HashtagId.kt`). This is the only relay-hinting for topics
anywhere in Nostr, and it is per-reference and non-authoritative.

**Moderation authority:** none whatsoever. There is no owner of `#permaculture` — which is
exactly what Hyfae wants. It is structurally the same primitive as NIP-72 (`kind:1111` with an
uppercase root-scope tag), minus the owner pubkey.

**Relay-side support:** none. `I` and `i` are single-letter and therefore indexed by every
NIP-01-compliant relay.

**Stock-client readability:** yes. Any NIP-22-capable client renders these as comments; Amethyst
specifically renders the hashtag scope (`ui/note/nip22Comments/DisplayHashtagExternalId.kt`) and
already *queries* for them.

**This is the single most important finding in this document.** "Every tag is a global
topic-community you can post into and thread under" is not an invention Hyfae needs to make —
it is `["I", "#tag"], ["K", "#"]` on a `kind:1111`, already specified, already indexed, already
queried by a top-3 client. Hyfae should adopt this verbatim rather than mint a
`kind:3xxxx topic definition` + bespoke posting kind. Adopting it also means Hyfae posts show up
in Amethyst's hashtag view for free, and Amethyst's show up in Hyfae's.

---

## 6. NIP-32 — Labeling (the distributed-moderation primitive)

Source: `32.md`. First paragraph names the use case explicitly:

> "This supports several use cases, including **distributed moderation**, collection management,
> license assignment, and content classification."

Two indexable tags — `L` (namespace) and `l` (label) — and `kind:1985` to attach labels to
things. Targets may be `e`, `p`, `a`, `r`, or **`t`** tags, i.e. events, people, addressables,
relays, or *topics*. Crucially:

> "`L` tags starting with `#` indicate that the label target should be associated with the
> label's value."

So `["L", "#t"], ["l", "permies", "#t"], ["e", <id>]` means "**I assert that this event belongs
to the topic `permies`**" — a third-party, signed, revocable (via NIP-09) claim of topic
membership by someone who is neither the author nor an admin. Labels may also be self-applied by
putting `l`/`L` on a non-1985 event.

**Moderation authority:** fully distributed by construction. Anyone can label anything; the
consumer decides whose labels count.

**Relay-side support:** none. `L` and `l` are single-letter, hence indexed.

**Stock-client readability:** the labels themselves are readable anywhere; whether a client
*acts* on them varies.

**Real implementation — this is shipped, not theoretical.** Amethyst's hashtag feed pulls
NIP-32 labels and merges them into the topic timeline, and the routing is the interesting part
(`FilterHashtagLabels.kt`, doc comment quoted verbatim):

> "A subscription for kind 1985 label events that tag posts with this hashtag (the `l` tag under
> the `#t` namespace), **routed through the NIP-65 outbox model: each follow's labels are
> requested from THAT follow's outbox relays**, with the relay's filter restricted to the follows
> that actually write there. This is what guarantees we pick up a follow's labels even if they
> never reach the hashtag's own relays."

Concretely: `{"kinds":[1985], "authors": <follows writing to this relay>, "#l": hashtagAlts(tag)}`
per relay, followed by a second pass fetching the *labelled* events that aren't in cache yet. And
`ui/note/elements/AddHashtagLabelDialog.kt` is the user-facing side:

> "NIP-32: lets the user tag any post with a hashtag by publishing a kind 1985 label event (under
> the `#t` tag-association namespace). The label is public so that the author's and the labeler's
> followers can discover the post in the hashtag feed."

**This is a per-tag, social-graph-scoped, distributed curation mechanism running in production
today.** It is "moderated by my follows, not by admins" for hashtags — Hyfae's thesis at depth 1.
Hyfae's contribution over it is (a) transitive WoT rather than direct follows, (b) negative
signals as well as positive, (c) not being limited to one client's private convention. The wire
format needs no change at all.

---

## 7. Adjacent mechanisms worth naming

### NIP-56 — Reporting (`kind:1984`)
`p` (+ optional `e`, `x`) with a report-type string (`nudity`, `malware`, `profanity`, `illegal`,
`spam`, `impersonation`, `other`), optionally qualified with NIP-32 `L`/`l`. The client-behaviour
section is the WoT precedent:

> "Clients can use reports **from friends** to make moderation decisions if they choose to. For
> instance, **if 3+ of your friends report a profile for `nudity`**, clients can have an option to
> automatically blur photos from said account."

And the relay-behaviour section is a warning Hyfae should heed:

> "It is not recommended that relays perform automatic moderation using reports, as they can be
> easily gamed."

Reports are **person/event-scoped, never topic-scoped**. There is no way to say "spam *in
#nostrdev*, fine elsewhere". Topic-scoped reputation is a genuine gap — see NIP-85 for the
nearest thing.

### NIP-85 — Trusted Assertions (the offloaded-WoT primitive)
Addressable assertion events published by declared providers, `d` = the subject:

| subject | kind |
| --- | --- |
| pubkey | 30382 |
| event | 30383 |
| addressable event | 30384 |
| **NIP-73 identifier (incl. hashtags)** | **30385** |

`kind:30382` carries `rank` (0–100), follower/post/zap/report counts, and notably a **`t`
"Common Topics"** result type. `kind:30385` carries `rank`, `comment_cnt`, `reaction_cnt` for a
hashtag. `kind:10040` is the user's declaration of *which provider they trust for which result
type*, e.g. `["30382:rank", "<service pubkey>", "wss://nip85.nostr.band"]`, optionally
NIP-44-encrypted.

Rationale from the spec: "Certain Web of Trust calculations require access to a large volume of
events and/or computing power, making it virtually impossible to perform them directly on
clients." And: "Service providers MUST use different service keys for distinct algorithms,
including a key per user when the algorithm is personalized."

**This is the near-fit for Hyfae's scoring layer.** If Hyfae computes per-tag WoT scores, it
should publish them as `30385` (subject = `#tag`) and `30382` (subject = pubkey) with a
`kind:10040` opt-in, rather than minting a private score kind. It also gives Hyfae a graceful
degradation story: a thin client can consume Hyfae's scores without running Hyfae. What NIP-85
does *not* have is a "rank of pubkey P **within topic T**" shape — `30382` is global per pubkey,
`30385` is global per topic. A `(pubkey, topic)` scoring subject would be a small, well-motivated
extension, and the natural way to express it is an additional `t`-qualified result tag on `30382`
rather than a new kind.

### NIP-28 — Public Chat (`kinds 40–44`)
Also `unrecommended` since `5491bd5`. Worth one line because its moderation model is the
purest existing statement of Hyfae's philosophy:

> "**Client-centric moderation** gives client developers discretion over what types of content
> they want included in their apps, **while imposing no additional requirements on relays**."

`kind:43` hide-message and `kind:44` mute-user are *per-user* moderation events, with an explicit
aggregation hint: "if three users 'hide' an event giving a reason that includes the word
'pornography', a client … may choose to hide that message for all iOS clients." Channels can also
carry `t` category tags on their `kind:41` metadata. Deprecated, but the reasoning holds up
better than NIP-29's.

### NIP-50 — Search
`{"search": "<string>"}` filter field, relay-implemented, with `domain:`, `language:`,
`sentiment:`, `nsfw:`, `include:spam` extensions. Requires relay-side support (NIP-11
`supported_nips`); NIP-51 `kind:10007` holds the user's chosen search relays. Relevant only as
the fallback both major clients reach for when a query isn't author-scoped.

---

## 8. NIP-65 — inbox/outbox, and why it does not answer topic queries

Source: `65.md`. `kind:10002` with `["r", "<url>", "read"|"write"|<omitted>]`. Rules:

- download events **from** a user → that user's **write** relays;
- download events **about** a user (mentions) → that user's **read** relays;
- publish → author's write relays + every tagged user's read relays;
- keep it to 2–4 relays per category; spread `10002` to well-known public indexers.

**Every routing rule is keyed on a pubkey.** There is no `t`-keyed analogue, no "topic outbox",
nothing in `65.md` about content that isn't attributable to a person you already know about.
Hashtags are not `p` tags, so the "read relays of each tagged user" rule doesn't fire for them
either.

The consequence is that NIP-65 makes topic discovery *strictly worse* than a naive global relay
soup: it pushes each user's content to 2–4 relays chosen for personal reasons, so a tag's content
is maximally scattered by construction, and the only index of that scattering is keyed by author.
To find posts about X you must already know who X's authors are — which is the thing you were
trying to discover.

**How real clients cope (primary sources):**

*welshman/Coracle.* The router's complete set of route types
(`welshman/packages/app/src/plugins/router.ts`) is:

```
userInbox | userOutbox | userMessaging | pubkeyInbox | pubkeyOutbox | pubkeyMessaging
| eventInbox | eventOutbox | seen | index | search | relay
```

Nine of twelve are pubkey-derived; the rest are static config, an event-sighting cache, or a
literal URL. **There is no topic route.** And the feed layer's routing rules
(`welshman/packages/feeds/src/router.ts`) are, in full: search filters → configured search
relays; gift wraps → messaging relays; **filters with `authors` → each author's outbox**; then

```js
// Everything also gets a low-weight pass over the user's own inbox.
filter => [{filter, selections: [userInbox(0.2)]}],
```

A `{"#t": ["permaculture"]}` filter has no `authors`, so it matches only that last rule. **In
Coracle, a topic feed is served by "whatever relays I happen to read", at weight 0.2, plus
configured defaults.** That is the state of the art in the client that invented the outbox model.

*Amethyst.* Slightly better, and revealingly so. The relay set for a hashtag screen is
(`ui/screen/loggedIn/hashtag/HashtagScreen.kt`):

```kotlin
HashtagFeedViewModel.Factory(
    tag.hashtag,
    accountViewModel.account.followOutboxesOrProxy.flow.value,   // <-- the relay set
    accountViewModel.account,
)
```

i.e. **the union of the outbox relays of everyone you follow** (or configured proxies). Amethyst
answers "which relays carry tag X" with "the relays my social graph writes to". This is a
deliberate, sane choice — and it means a tag's content is bounded by your follow graph's relay
footprint. A post tagged `#permaculture` on a relay none of your follows write to is invisible,
no matter how many people are in that topic community.

**Is there *any* established mechanism for "which relays carry tag X"?** Three partial answers,
all weak:

1. **NIP-66 `kind:30166` relay-discovery events** (`66.md`) — the only one that even
   nominally answers the question. Published by third-party *monitors*, `d` = normalised relay
   URL, with `n` (network), `T` (relay type), `N` (supported NIPs), `R` (requirements), `k`
   (accepted/rejected kinds), `g` (geohash), and — the relevant one — **`t`: "A topic associated
   with this relay"** (example: `["t","nsfw"]`). But the spec deliberately declaws it:
   > "Clients MUST NOT require `30166` events to function. Absence of monitoring data MUST NOT
   > prevent relay connections." … "A monitor may publish erroneous `30166` events, either by
   > misconfiguration or malicious intent. Clients SHOULD NOT trust a single source. Defenses
   > include: **web-of-trust filtering**, querying multiple monitors…"

   So: advisory, third-party-asserted, coarse (one word per relay, not "this relay has 40k
   `#permaculture` posts"), and the spec's own mitigation for monitor dishonesty is WoT. Note
   also PR #2241 (open, 2026-02-26) is restructuring these tags — the schema is unstable.

2. **Per-reference relay hints.** NIP-22/73 `I`/`i` tags take a relay hint; NIP-72 `34550` has
   `["relay", url, "requests"|"approvals"]`; NIP-29 groups are referenced as `naddr` with a relay
   hint. All are hints attached to a *reference*, not an index you can query by topic.

3. **NIP-51 `kind:30002` relay sets** — a user-curated, named, addressable bundle of relay URLs
   with a `title`. Nothing stops the title/`d` being a topic. Combined with `kind:10012` "relay
   feeds" (favourite browsable relays and relay sets), this is the assembled-from-parts answer:
   *"the relays for topic X are the union of the `30002` sets titled X published by pubkeys in my
   WoT."* No new kind required. See §10.

**And the ecosystem actively deleted the obvious alternative.** NIP-11 used to let a relay
self-declare its topical scope. Commit `b914aef` (2026-02-14, fiatjaf, *"partially remove bloat
that no one cares about from nip11"*, PR #1946) removed, among others:

```
-  "language_tags": ["en", "en-419"],
-  "tags": ["sfw-only", "bitcoin-only", "anime"],   // "a list of limitations on the topics to be discussed"
-  "posting_policy": "https://example.com/posting-policy.html",
-  "relay_countries": [ "CA", "US" ],
```

Relay-declared topical scope existed, was standard, and was deleted for lack of adoption. Any
Hyfae design that depends on relays self-describing their topics is re-treading ground the
ecosystem has already abandoned. Third-party assertion (NIP-66) survived; self-assertion did not.
That asymmetry is itself a design lesson.

---

## 9. One more precedent: Amethyst's unstandardised WoT-gated communities

Worth flagging because it is the closest anyone has come to Hyfae's gating idea, and because it
shows both the appetite and the failure mode.

Amethyst ships `quartz/.../nip72ModCommunities/rules/CommunityRulesEvent.kt`, described in its own
doc comment as:

> "**NIP-9B Verifiable Community Rules.** Addressable replaceable event (`kind:34551`) carrying a
> machine-readable, signed rules document for a community defined by NIP-72 (`kind:34550`).
> Clients fetch the latest rules event before publishing into a community and reject drafts
> locally if they would violate any rule, surfacing the violation to the user before send."

Rule tags: `k` (kind whitelist, with per-kind max bytes and per-author-per-day quota), `p`
(allow/deny, deny wins), `max_event_size`, `min_rules_created_at` (a staleness ratchet), and:

```
["wot", "<root-pubkey>", "<depth>"]
```

> "Posts are allowed only if the author is reachable from `<root-pubkey>` through follow lists
> within `<depth>` hops. Multiple `wot` tags act as OR… The lookup mechanism is unspecified:
> clients MAY use NIP-02 follow lists, NIP-85 trusted assertions, or any other source."
> (`nip72ModCommunities/rules/tags/WotTag.kt`)

`CommunityRulesValidator` is pure client-side logic with a `WotResolver` interface injected, and
enforcement is purely at compose time — it "rejects drafts locally", nothing stops the event
existing.

**Caveat, stated plainly: there is no NIP-9B.** `9A.md`/`9B.md` do not exist in
`nostr-protocol/nips` (checked at `master`), there is no open PR proposing them, and no such file
exists in vitorpamplona's fork either. This is a client-local extension whose doc comment
references a spec that has not been published. Treat it as a design sketch by a serious
implementer, not as prior art with consensus.

Two lessons for Hyfae: (1) the parameterisation `(root-pubkey, depth)` with OR-composition and an
explicitly pluggable resolver is a good, small design — copy it; (2) rules attached to an
owner-addressed community (`34550:<owner>:<d>`) inherit the owner problem. Rules keyed to a *tag*
have no signer with standing to publish them, which is precisely the hard problem Hyfae has to
answer.

---

## 10. Verdict: reuse vs. invent

### Reuse verbatim — do not invent alternatives

1. **`t` tags for topic membership**, NIP-24-lowercase, relay-indexed via NIP-01. Query case
   variants in practice (Amethyst's `hashtagAlts`), because the MUST is not obeyed.
2. **NIP-73 `#<topic>` + NIP-22 `I`/`i` root scope on `kind:1111` for posting *into* a tag.**
   This is the near-fit that answers "a tag is a place, not just a filter", it is standard, it is
   ownerless by construction, it is relay-indexed, and Amethyst already queries it. Minting a
   Hyfae-specific "topic post" kind or "topic definition" kind would be reinventing this badly.
3. **NIP-32 `kind:1985` with `L: "#t"` for third-party topic assignment.** Signed, revocable,
   indexable, ownerless, and already used exactly this way in production. This is Hyfae's
   distributed-moderation wire format; it needs no changes.
4. **NIP-51 for personal topic state**: `10015`/`30015` interests, `10000` `t`-entries for topic
   muting, `30002` relay sets, `30004` curation sets. Every one of these is readable and
   editable by stock clients, which is worth a lot.
5. **NIP-85 `kind:30382`/`30385` + `kind:10040`** for publishing WoT scores over pubkeys and over
   hashtags, with per-user trusted-provider selection.
6. **NIP-56 `kind:1984`** for negative signals, aggregated over your graph per its own
   client-behaviour section. Do *not* hand reports to relays — the spec says so and it is right.

### Adapt — the shape exists, the authority model must be swapped

7. **NIP-72 `kind:4550` approvals.** Adopt the event shape (community/scope `a`-or-`I` pointer,
   `e`/`a` to the post, author `p`, post `k`, full JSON in `.content`) and exploit the spec's own
   "**anyone may issue an approval event**" clause. Change one thing: the aggregation rule becomes
   "approvals from pubkeys within my WoT, weighted" instead of "approvals from the `34550`'s
   moderator list". Do **not** adopt `kind:34550` itself — a pubkey-owned addressable event is the
   admin ownership Hyfae exists to eliminate, and it drags in the moderator-rotation-invalidates-
   history problem the spec itself apologises for. If Hyfae needs to point at a scope, point at
   `["I", "#tag"]`, not at `34550:<owner>:<d>`.
8. **NIP-29's fork vocabulary**, not its mechanism. "Same id, divergent governance, both valid"
   is already blessed protocol language; Hyfae's fork axis is the reader's trust graph instead of
   the hosting relay. Reuse the framing to explain the design; reuse none of the relay machinery.
9. **The `(root-pubkey, depth)` WoT-gate parameterisation** from Amethyst's `kind:34551`, with
   OR-composition and a pluggable resolver — but understand it is unstandardised and enforcement
   is compose-time-only.

### Invent — genuinely unprecedented

10. **Topic→relay routing.** This is the real gap, and it is not a matter of having missed a NIP.
    NIP-65 is person-keyed by design; welshman has no topic route at all and serves topic feeds
    from `userInbox` at weight 0.2; Amethyst serves them from the union of follows' outboxes;
    NIP-11's relay self-declared topics were deleted from the spec in Feb 2026 for lack of
    adoption; NIP-66 `t` tags are monitor-asserted, coarse, advisory, schema-unstable, and the
    spec forbids clients from depending on them. **Nothing in Nostr answers "which relays carry
    tag X" and nothing is trying to.**

    Concrete recommendation: build the answer from `kind:30002` relay sets keyed by topic,
    aggregated over WoT — "the relays for #X are the union of `30002` sets whose `d`/`title` is X,
    published by pubkeys in my WoT, weighted by trust and by observed yield." This is
    *structurally the same move* as NIP-29's `kind:10009` migration detection (resolve a
    community's location by reading trusted people's pointers to it), it requires **zero new
    kinds**, it is readable and writable by stock clients today, and it degrades gracefully to
    "my own relays" when the WoT is empty. Publish observed per-relay yield as NIP-66-style or
    NIP-85-style assertions if you want the network effect. Do **not** ask relays to self-declare
    topics; that experiment already failed.

11. **Topic-scoped reputation, i.e. `rank(pubkey, topic)`.** NIP-56 reports and NIP-85 `30382`
    ranks are both global-per-person; `30385` is global-per-topic. "Trusted in #cryptography,
    untrusted in #politics" — the thing that makes per-tag WoT moderation meaningfully different
    from global WoT moderation — has no expression anywhere. Express it as a `t`-qualified result
    tag on `30382` (smallest possible extension, stays inside NIP-85's provider/`10040` opt-in
    machinery) rather than a new kind.

12. **A tag having any identity at all** — description, pinned posts, conventions, aliasing
    (`#js` vs `#javascript`), disambiguation (`#dao` the org vs `#dao` the philosophy). Nothing
    exists. The honest options are (a) refuse: a tag is a string, all structure is per-reader
    WoT-derived — cleanest, most consistent with the thesis, and costs nothing; or (b) express
    tag *descriptions* as NIP-54 wiki articles (`kind:30818`, already WoT-curated via
    `kind:10101` "good wiki authors" / `kind:10102` "good wiki relays") and let the same trust
    machinery pick which description you see. Option (b) reuses machinery Hyfae already has and
    should be strongly preferred over minting a `topic definition` kind, which would recreate
    NIP-72's ownership problem with extra steps.

### Two traps to avoid explicitly

- **Do not mint a "topic community definition" event.** Any addressable event is
  `kind:pubkey:d` — it has an owner. The moment a tag community has a definition event, it has an
  admin, and the thesis is dead. NIP-72 is the cautionary tale, and it is deprecated.
- **Do not require relay-side support.** NIP-29 bought enforcement by making one relay sovereign
  and is unreadable/undiscoverable without it; NIP-28's deprecated-but-correct framing —
  client-centric moderation "imposing no additional requirements on relays" — is the one Hyfae
  should inherit. Every mechanism in the reuse list above works on stock relays because it rides
  single-letter indexed tags.

---

## Sources

**NIP specs** (`github.com/nostr-protocol/nips`, `master`, read from a local clone on 2026-09-09):
`01.md`, `11.md`, `12.md`, `22.md`, `24.md`, `28.md`, `29.md`, `32.md`, `50.md`, `51.md`, `56.md`,
`65.md`, `66.md`, `72.md`, `73.md`, `85.md`, `README.md`.

**NIPs repo history:**
- `5491bd5` (2026-05-31) "add unrecommended tag and warning to NIP bodies" — deprecates NIP-72 and
  NIP-28 in favour of NIP-29.
- `b914aef` (2026-02-14, PR #1946) "partially remove bloat that no one cares about from nip11" —
  removes `tags`, `language_tags`, `posting_policy`, `relay_countries` from NIP-11.
- Open PRs: #2056 (NIP-51 Community sets, `kind:34554`), #2241 (NIP-66 tag restructure),
  #2018 (relay discovery via DHT), #1873 (guidelines tag on NIP-29 metadata).

**Client source** (all read from each project's default branch on 2026-09-09):
- `coracle-social/welshman`: `packages/app/src/plugins/router.ts`,
  `packages/feeds/src/router.ts`, `packages/app/src/plugins/topics.ts`,
  `packages/util/src/RelaySelection.ts`.
- `coracle-social/coracle`: `src/app/shared/FeedFormSectionTopics.svelte`; absence of `34550`
  anywhere in `src/`.
- `hzrd149/nostrudel`: `src/helpers/nostr/kinds.ts` (34550 present only as a display name).
- `vitorpamplona/amethyst`:
  `amethyst/.../ui/screen/loggedIn/hashtag/HashtagScreen.kt`,
  `.../hashtag/datasource/FilterPostsByHashtags.kt`,
  `.../hashtag/datasource/FilterHashtagLabels.kt`,
  `.../hashtag/datasource/HashtagFilterAssembler.kt`,
  `.../ui/note/elements/AddHashtagLabelDialog.kt`,
  `.../model/nip51Lists/hashtagLists/HashtagListState.kt`,
  `commons/.../relayClient/discover/nip72Communities/FilterCommunitiesByHashtag.kt`,
  `quartz/.../nip51Lists/hashtagList/HashtagListEvent.kt`,
  `quartz/.../nip73ExternalIds/topics/HashtagId.kt`,
  `quartz/.../nip01Core/tags/hashtags/MipMapHashTags.kt`,
  `quartz/.../nip72ModCommunities/rules/{CommunityRulesEvent,CommunityRulesValidator}.kt`,
  `quartz/.../nip72ModCommunities/rules/tags/WotTag.kt`.
- NIP-29 relay implementations located but not read in depth: `fiatjaf/relay29`,
  `verse-pbc/groups_relay`.
