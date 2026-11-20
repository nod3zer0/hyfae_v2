# Prior-art survey: subscriptions-axis redesign

**Ticket:** subscriptions-ui · research step before grilling · research-only, no design committed
**Surveyed:** 2026-11-20. Web sources are "current as checked", with rollout/date caveats noted where they exist.
**Method note:** "not verified" (NV) means the reviewed official/public sources do not document a behavior; it is a research finding, not a claim that no client or build has it. App variants (region, premium tier, version) matter and are flagged inline.

The survey uses three distinctions deliberately:

- **subscription** = a standing relationship with a topic/interest that produces future access ("subscribe", "follow", "pin a feed").
- **custody** = saved objects, private or otherwise, that do not imply a future topic feed (Reddit Saved, X Bookmarks).
- **activity vs unread vs new comments** = how much is happening (a count), what you have not seen (read state), and whether discussion moved on. Hyfae's own docs already force this distinction: ADR 0031 (`docs/adr/0031-read-state-is-viewer-local-and-impression-reported.md`) says feed delivery never writes read state, and ADR 0032 (`docs/adr/0032-traction-orders-the-default-feed-and-resurfaces-read-posts.md`) separates unread rotation from resurfacing threads with new comments. The survey keeps the same vocabulary so the grilling cannot blur them.

---

## 1. Per-UI breakdown

### Reddit (official mobile app + web)

**Subscription presentation and list placement.** The canonical inventory is the left **community drawer**: Reddit's help says users "access and manage the communities you've joined from the community drawer" (swipe right or top-left menu) ([access/manage communities](https://support.reddithelp.com/hc/en-us/articles/5590560923156-How-do-I-access-and-manage-my-communities-on-the-Reddit-app)). Historical UI reporting on the drawer describes a *Create* entry and a *Recently visited* section of the last three communities ([Adweek](https://www.adweek.com/media/reddit-updates-its-community-drawer)), and Reddit's own r/reddit changelog documented "see all" for recently visited communities ([changelog](https://www.reddit.com/r/reddit/comments/u1b4f9/community_drawer_feature_improvements_thanks_for)). Treat drawer-section details as versioned UI, not a permanent contract.

**Aggregate feeds and their semantics.** The home/feed surface changed materially in late 2026: Reddit introduced a global **For You / Following** split, where **Following** "only shows posts from communities you joined" and **For You** mixes joined communities with recommendations; the last-selected feed becomes the default on return ([Reddit announcement](https://redditinc.com/news/explore-more-communities-with-reddits-new-feed-updates); [help changelog](https://support.reddithelp.com/hc/en-us/articles/55472297340308-Changelog-November-10-2026)). This is a better current reference than the older Home description, but the older distinction still matters for scope: `r/all` is a discovery/broad view rather than a joined-only feed ([home vs r/all vs popular](https://support.reddithelp.com/hc/en-us/articles/360043043552-What-s-the-difference-between-r-all-r-popular-news-and-my-home-feed)).

**Join states.** The *canonical* Join/Joined decision lives on the community page and in community/search surfaces ([join or leave](https://support.reddithelp.com/hc/en-us/articles/28621027395220-How-to-join-or-leave-a-community)). The 2026 changelog even removes some per-post context ("community status" no longer appears in feeds/post pages) ([changelog](https://support.reddithelp.com/hc/en-us/articles/55472297340308-Changelog-November-10-2026)). So the common design assumption "Reddit surfaces join state on every community mention" is **not verified**: feed rows attribute and link communities; the reviewed sources do not document a universal inline Join/Joined control on every appearance.

**Activity / unread / new since last visit.** The reviewed official sources document **activity**, not per-community unread: Reddit replaced member counts on the community page with *Visitors* (distinct users in the past 7 days) and *Contributions* (non-removed posts+comments in the past 7 days), explicitly to measure active participation rather than passive membership ([Reddit activity update](https://redditinc.com/news/new-ways-to-see-community-activity-on-reddit)). Unread counts are documented for mod mail ([mod mail read states](https://support.reddithelp.com/hc/en-us/articles/15484158210452-Reading-mod-mail-messages)) and chat, but **not** as a per-community badge over the joined drawer. "Unread badges per community" should therefore be treated as an owner-presumed pattern to test, not a Reddit-documented pattern.

**New-content affordances.** No reviewed source documents a durable "new since your last visit" ledger per joined community. Current `For You/Following` is the catch-up mechanism. Communities can also send **trending notifications** for popular posts in recently visited communities, but that is notification delivery, not a subscription home ledger ([trending notifications](https://support.reddithelp.com/hc/en-us/articles/360043033972-How-do-I-turn-off-trending-notifications)).

**People + content composition.** Community surfaces are post/comment-centric. Reddit's discovery direction is "follow an interest into community, and from there, into conversation" ([Reddit recommendations approach](https://support.reddithelp.com/hc/en-us/articles/23511859482388-Reddit-s-Approach-to-Content-Recommendations)), but the community list itself is not people-first.

### Twitter / X

**Topic subscription model.** X *Topics* are a standing topic relationship: a follow shape ("Follow" in Topics menu, Home timeline suggestion cards, search results), and unfollow is available from the topic-affiliated post's top icon in the Home timeline ([official Topics help](https://help.x.com/en/using-x/follow-and-unfollow-topics)). Following topics shapes content, events and ads ([official help wording, also indexed in a current walkthrough](https://xautopilot.app/blog/follow-topics-on-x)). The followed-topic list is public on normal accounts and shown via *View Topics* on the profile ([official help; walkthrough](https://xautopilot.app/blog/follow-topics-on-x)). The *For You* timeline mixes posts from accounts and topics you follow plus recommendations ([official timeline help](https://help.x.com/en/using-x/x-timeline)).

**Dedicated topic timelines, current state.** The long-standing Topics model is "inject into one timeline", not a dedicated topic timeline. X shipped **Custom Timelines** in April 2026: Premium-only at launch, iOS first, over 75 Grok-curated topics pinable next to For You/Following, max 10 pinned topic feeds or Lists ([TechCrunch](https://techcrunch.com/2026/04/22/hands-on-with-xs-new-ai-powered-custom-feeds/); [Social Media Today](https://www.socialmediatoday.com/news/x-introduces-topic-based-custom-timelines/818273/)). X also deprecated X Communities, so X is moving *away* from member communities toward topic feeds ([TechCrunch](https://techcrunch.com/2026/04/22/hands-on-with-xs-new-ai-powered-custom-feeds/)). Any hyfae use of "Twitter topics" as prior art must specify which model: free topic injection, paid pinned topic timelines, or the retired Communities.

**Lists.** Lists are curated account timelines, private or public, used to organize/prioritize what you see ([official Lists help](https://help.x.com/en/using-x/x-lists)). They can be pinned into the same swipe row (documented in current TechCrunch coverage as "personal lists you may have pinned" [TechCrunch](https://techcrunch.com/2026/04/22/hands-on-with-xs-new-ai-powered-custom-feeds/)). Lists are people-aggregates, not tag communities.

**Bookmarks as custody.** Bookmarks are object-level private saves, not a topic feed: the official FAQ covers private visibility and explicitly distinguishes Bookmarks from Lists ([About Bookmarks](https://help.x.com/en/using-x/bookmarks)). This is the negative reference for hyfae's Saved: saved posts should not silently become a "subscription".

**Activity / unread / new since last visit.** No per-topic or per-List unread ledger is documented in the reviewed official help. Lists and pinned topic timelines are catch-up surfaces you open; the reviewed sources do not document per-subscription counts. Topic "new" behavior is a timeline-refresh concern, not a persisted per-topic read state.

**People + content.** Topic/Live experiences are content-first and include event surfaces, but there is no people row per topic. People discovery is account search, profile-based topic lists (*View Topics*), and suggested follow states.

### Boo

The owner named Boo for "profile-chip-first browsing / who is in this interest space". The public web evidence supports a more specific reading, which is useful because it avoids over-copying.

**Interest communities ("Universes").** Boo's Universe is a social feed filtered by interest/topic: the official FAQ says users tap *Universe*, then select/deselect topics in filters; **For You** is tailored to those filter preferences, **Explore** contains posts from the entire community ([Boo FAQ](https://boo.world/faq)). Public universe pages show a topic feed with author identity embedded in every post: name, avatar, personality label (e.g. INTJ), sign, post reactions, and "souls"/post volume on the community header ([example universe](https://boo.world/u/photography); [example universe](https://boo.world/u/app)).

**"Joining".** The public universe header has a **JOIN NOW** action and counts "souls" ([universe example](https://boo.world/u/app)). In the app, the official FAQ documents topic filters as the way to find interested content ([Boo FAQ](https://boo.world/faq)); it does **not** document a canonical "my joined universes" list. Secondary onboarding coverage says profile interests "automatically add universes based on those topics to your feed" ([wikiHow guide](https://www.wikihow.com/Boo-Dating-App)). Treat that as an observed secondary description, not an official contract.

**Profile-chip-first / card stack.** The actual card stack is Boo's separate **Match** surface: one rich profile card at a time, with Love/Pass actions, personality compatibility and interest bubbles; the official FAQ documents this as the match flow ([Boo FAQ](https://boo.world/faq); [observed public match surface](https://boo.world/match)). The Universe is not an avatar-only card stack; it is a feed whose rows are identity-rich profile cards. The transferable insight is **profile richness inside an interest feed**, not literally dating-style swiping inside tag feeds.

**Activity / unread / new.** The reviewed sources document global scale markers ("souls", post volume, sort windows like Best/New/Today/Week/Month/Year on public pages) ([universe example](https://boo.world/u/photography)), but no per-universe unread ledger or "new since last visit" affordance. This is another negative finding: Boo's strength here is people-composition and trust cues, not per-subscription read state.

**People + content composition.** This is Boo's unique value for hyfae: every content row already carries a mini identity card (personality, interests), and interests shown on match/profile pages explicitly highlight mutual/shared interests in blue bubbles ([Boo FAQ](https://boo.world/faq)). Hyfae's people-in-tag row can borrow the "who is here and why they are relevant" language without adopting dating metaphors.

### Fediverse: Mastodon baseline + Tusky

**Tag subscription semantics.** Mastodon's follow-hashtag model is: search/open a hashtag, press **Follow**, and posts carrying that tag enter the **Home timeline even from people you do not follow** ([Fedi.Tips guide](https://fedi.tips/how-do-i-follow-hashtags-on-mastodon-and-the-fediverse)). This exactly mirrors hyfae's Home = follows ∪ subscribed tags. The followed-tags inventory is explicit in web UI ("# Followed hashtags" on the right rail, or mobile menu) ([Fedi.Tips](https://fedi.tips/how-do-i-follow-hashtags-on-mastodon-and-the-fediverse)) and exposed by API (`/api/v1/followed_tags`) ([Mastodon docs](https://docs.joinmastodon.org/methods/followed_tags)).

**Local-data honesty, highly relevant.** Mastodon's docs are explicit that there is no global view of all posts: "There is no global shared state between all servers"; Live Feeds show public posts your server knows about, mostly because other users follow them ([Mastodon network docs](https://docs.joinmastodon.org/user/network/)). Hashtag following is technically a filter over what your server notices ([Fedi.Tips](https://fedi.tips/how-do-i-follow-hashtags-on-mastodon-and-the-fediverse)). This is the same constraint as hyfae's no-global-firehose and viewer-local tags, and it is useful precedent that a platform can be honest about local coverage.

**Lists vs tags.** List timelines are people subsets, not tag communities: "Lists are subsets of your home timeline… contain only posts by members" ([Mastodon network docs](https://docs.joinmastodon.org/user/network/)).

**Tusky.** Tusky's interface review documents **custom tabs** including Lists and hashtag columns; a hashtag tab can contain multiple hashtags and multiple hashtag tabs are supported ([Fedi.Tips Tusky review, v22 screenshots](https://fedi.tips/tusky-for-android)). Settings include Followed Hashtags ([screenshot caption/source](https://fedi.tips/tusky-for-android)). Versioned caveat: the cited walkthrough is v22; treat "five custom tabs" as historical implementation detail, and re-verify current limits if hyfae borrows tab capacity.

**Activity / unread.** No per-hashtag unread ledger is documented for Mastodon/Tusky in reviewed sources. "New" is typically refreshing the timeline; Mastodon's marker API saves/restores timeline position ([markers API](https://docs.joinmastodon.org/methods/markers/)), which is *position memory*, not per-subscription unread counts.

### Fediverse client: Ice Cubes (iOS/Mastodon)

**Access pattern.** Ice Cubes' timeline title menu exposes Home, local, federated, trending, **lists, followed tags, and tag groups**; tag groups are multiple tags composed into one custom timeline ([developer retrospective](https://dimillian.medium.com/a-year-of-ice-cubes-a199ee296cff)). Current source confirms the same access shape: pinned timeline filters, lists menu, followed-tags menu, and tag-group filters ([TimelineTab.swift](https://github.com/Dimillian/IceCubesApp/blob/main/IceCubesApp/App/Tabs/Timeline/TimelineTab.swift)).

**New-post affordance.** The retrospective documents a genuinely interesting pattern: cached home timeline + saved position, and when new posts are fetched they display "with an **unread counter**" ([developer retrospective](https://dimillian.medium.com/a-year-of-ice-cubes-a199ee296cff)). This is per-timeline new-since-last-visit, not a global badge list. The feature had known accuracy bugs ([issue #1108](https://github.com/Dimillian/IceCubesApp/issues/1108)), which is worth remembering when considering exact counts.

**Join states.** Ice Cubes surfaces Follow/Unfollow in hashtag contexts (standard Mastodon API semantics), and pin/unpin in the timeline menu ([current source](https://github.com/Dimillian/IceCubesApp/blob/main/IceCubesApp/App/Tabs/Timeline/TimelineTab.swift)). Not every tag occurrence is a join control.

**People + content.** Explore includes trending users/tags/posts and links, but the tag timeline itself is content-first ([developer retrospective](https://dimillian.medium.com/a-year-of-ice-cubes-a199ee296cff)).

### Fediverse: Sharkey / Misskey

**Antennas as curated subscriptions.** Misskey/Sharkey do not treat tags as the central community unit the way hyfae does. The Misskey Hub documents **antennas** as user-defined conditions that collect matching notes into a timeline in real time ([Misskey antenna doc](https://misskey-hub.net/en/docs/for-users/features/antenna/)); Sharkey's independent review describes antennas as "advanced hashtags or topics", e.g. an OR/keyword-AND/NOT rule set producing a dedicated discussion stream ([Elena Rossini's Sharkey review](https://blog.elenarossini.com/sharkey-a-fediverse-project-that-is-beautiful-inside-out)). That is an aggregate/feed-definition model, closer to hyfae's multi-tag subscription tabs than to single-tag subscription.

**Hashtag handling.** The Misskey hashtag doc frames hashtags primarily as searchable labels that help discovery in the Fediverse, not as a primary subscription object ([Misskey hashtag doc](https://misskey-hub.net/en/docs/for-users/features/hashtag/)). Avoid treating "Misskey follows hashtags" as a verified baseline.

**Activity / unread / people.** No per-antenna unread ledger is documented in reviewed sources. People discovery is not bundled into antenna/timeline surfaces in the reviewed sources.

### Bluesky

**Feeds as subscriptions.** Bluesky's custom feeds are explicitly framed as "super-powered hashtags or lists" and are user-subscribable algorithmic feeds ([announcement](https://bsky.social/about/blog/7-27-2023-custom-feeds)). Users discover in a Feeds surface, save to My Feeds, and **Pin to Home**, which makes the feed a top-of-home tab ([The Verge walkthrough](https://www.theverge.com/24295933/bluesky-social-network-custom-how-to)). This is the strongest modern reference for "subscription becomes a named, visible destination".

**People composition.** Starter Packs bundle recommended follows plus up to 3 custom feeds and are shared as an invite-shaped pack ([Bluesky announcement](https://bsky.social/about/blog/06-26-2024-starter-packs)). This is the closest mass-market analog to hyfae composing people + tag subscription in one object.

**Activity / unread.** No per-feed unread badge is documented in reviewed official sources; the app shows new posts through refresh/load affordances rather than a durable per-subscription count. The "unread count" result above is a third-party feed-creator tool's moderation backlog, not Bluesky's user feed UX ([Bluesky Feed Creator docs](https://blueskyfeedcreator.com/help/guides/moderation/unread-count)).

### Instagram (negative reference, included per spec)

**Feed subscription modes.** Instagram's official model is *Favorites* and *Following* views, launched 2022 as chronological catch-up controls in the main feed: Favorites pulls from a user-chosen list (up to 50 accounts) and also boosts those accounts in Home; Following shows chronological posts from people you follow ([official announcement](https://about.instagram.com/blog/announcements/favorites-and-following)). There is no tag/community subscription home.

**Hashtag follow was removed.** Instagram removed the option to follow hashtags; Meta's statement said hashtags remain usable/searchable but followed hashtags no longer deliver posts and the subscription flow was removed ([Social Media Today report with Meta statement](https://www.socialmediatoday.com/news/instagrams-removing-option-follow-hashtags/733155/)). This is a cautionary precedent for treating hashtags as a subscription object only if the platform genuinely owns the subscription.

**Activity / unread.** No per-topic or per-account unread badge model is documented in reviewed sources; the feed is ranked with catch-up modes. Saved collections are object custody, not subscription ([help index results for saved/collections](https://help.instagram.com/1240131202713621)).

### Discord (optional reference)

Discord's left server rail is the closest mainstream analog to "subscription rail is the first thing you see", but it maps to **live-chat membership**, not topic feeds. Unread state is rich and real: server-list notification badges, per-server notification modes (All Messages / Only @mentions / Nothing), channel/category overrides, muted servers, and per-folder notification badges with "mark server folder as read" ([mobile notification settings](https://support.discord.com/hc/en-us/articles/218892547--Mobile-Notifications-Settings-101); [server folders](https://support.discord.com/hc/en-us/articles/360030853132-Server-Folders-101); [inbox FAQ](https://support.discord.com/hc/en-us/articles/360045027712-Inbox-FAQ)). It does **not** map well because Discord's unread is message-notification state, not "content you have not read in a topic feed", and its server is a space with channels, not a viewer-local tag. The one borrowable idea is the *layered* unread model: per-community indicator + per-notification rules + explicit mark-as-read.

---

## 2. Pattern matrix

Legend: **NV** = not verified in reviewed public sources; **n/a** = the UI does not really have that object. Bold = strong/verified implementation.

| Pattern | Reddit | X | Boo | Mastodon / Tusky | Ice Cubes | Sharkey/Misskey | Bluesky | Instagram | Discord |
|---|---|---|---|---|---|---|---|---|---|
| Subscribed list placement | **Community drawer** + joined list surfaces | **Topics menu** (public profile list) + pinned Lists/Custom Timelines | Topic filters in Universe; joined list **NV** | **Followed hashtags** in web rail/app settings; custom hashtag tabs | **Followed-tags menu** in timeline nav | Antenna list, not tags | **My Feeds + Pin to Home** | Favorites list (people) | **Left server rail** |
| Per-community unread | **NV** (mod mail/chat only) | **NV** | **NV** | **NV** | Per-timeline new-post counter, not per-tag badge | **NV** | **NV** | **NV** | **Yes** (server/channel badge) |
| Join-state surfacing | Community page/search; **not** verified on every mention | Topic follow in menu/timeline/search; custom timelines pinned | Universe header JOIN NOW; filters are subscription set | **Hashtag page Follow**; Home inclusion is the consequence | Follow/tag access in timeline menus | Antenna create/edit, not tag join | **Save/Pin to Home** feed CTA | Follow/unfollow accounts only | Server join; notification subscription separate |
| New-content affordance | For You/Following catch-up; **no per-community ledger verified** | Refresh / pinned timelines; **no per-topic ledger verified** | Sort windows; **no unread verified** | Home inclusion + tag timeline; position markers | **Cached timeline + unread counter** | Real-time antenna timeline | Feed refresh; **no per-feed badge verified** | Chronological Favorites/Following | Rich unread + mark-as-read |
| People + content per community | Post/comment-centric | Account/topic-centric; no per-topic people row | **Identity-rich feed rows**; separate Match card stack | Content-first; people via authors/trends | Content-first + Explore people | Antenna content-first | Feeds + Starter Packs (people bundle) | Account-centric | Members/channels separate |
| Aggregate vs single subscription | Joined communities can be individually followed; Following is one aggregate | Lists (people) and pinned topic feeds (up to 10, premium) | Topic filter set; no explicit named aggregates verified | Multiple hashtag tabs / lists; single tag = hashtag timeline | **Tag groups** = named multi-tag timeline | Antenna = named rule aggregate | Each feed = named aggregate | Favorites = one people aggregate | Server = space, not topic aggregate |
| Activity signal | **Visitors + contributions, 7d** on community page | View counts / trends, not per-sub ledger | Global souls/posts counts | Trending tags, not per-followed ledger | Trending tags/posts | Antenna timeline activity | Feed likes/popularity, not per-sub ledger | Engagement ranking | Activity/presence |

---

## 3. What hyfae already has, mapped against the patterns

| Existing asset | What it already covers | Gap / semantic caveat |
|---|---|---|
| Left drawer: identity header, Saved, Tags census | A canonical inventory surface, closest to Reddit's drawer / Mastodon's followed-tags list. Saved already exists as a custody surface, correctly separate from subscriptions. | The brief's problem statement is precisely that the census is not the visible "subscription home": no per-tag activity/unread summary, no "new since last look". |
| Feed tag-chips rail | A pinned-shortcut rail, closest to Bluesky's Pin-to-Home tabs and Ice Cubes' followed-tags menu. | It is currently the least-visible center of the product and mixes shortcut, subscription state, and discovery. Its fate is the design question, not a solved pattern. |
| Home slice = follows ∪ subscribed tags | Same semantic as Mastodon hashtag follows (tag posts enter Home) and Reddit Following. | An aggregate catch-up view does not answer "what is new in each subscription". No per-subscription ledger is implied. |
| Aggregate tabs: one feed tab per multi-tag subscription | Matches X pinned Lists, Ice Cubes tag groups, Sharkey antennas, Bluesky named feeds. | This treats *named aggregates* as subscriptions. The open issue is whether single-tag subscriptions need the same durable destination and status, not only tabs. |
| People-in-tag row (ticket 01) | The Boo/Starter Packs composition: interest + people in one place, ranked locally by observation + WoT. | This is hyfae's differentiator. It is already constrained to viewer-local evidence, so it must not be recast as a global "who is in tag X" roster. |
| Tag activity counts / trending census + tagCounts/trending ops | Activity signal, and the substrate for computing visible-state summaries. | "Trending/census" must stay labeled as what the node has observed, not a global trending authority. A count of activity is not an unread count. |
| ADR 0031 read state + ADR 0032 traction | The exact primitives for honest unread: viewer-local explicit impressions, read-once drop with fallback, resurfacing threads, `newComments` on cards. | Both ADRs record frontend rendering/impression-reporting as follow-ups. So "unread state exists" should not be read as "accurate per-tag badges exist"; the viewer-visible impression seam is still a prerequisite for numeric claims. |
| Backend pinned/tags store, relay-plan per tag, tagCounts/trending | Persistent subscriptions and locally scoped fetch plans. | These support the UI but do not themselves define subscription visibility, activity rollups, or read-state rollups. |

**Gap summary for the grilling.** Hyfae has the *storage and feed semantics* of subscriptions. It lacks the *visible layer* other apps treat as ordinary: a subscription inventory that shows state, and a defensible definition of per-subscription activity/unread/new-since-last-visit. The strongest prior art is not "copy Reddit badges" (those are not verified) but "make subscription state visible in a way that never lies about local coverage" (Mastodon/Tusky/Ice Cubes lineage).

---

## 4. Open design questions for the grilling

Numbered with a recommendation each; the grilling decides.

1. **Where is the subscription home: the drawer's Tags screen, a first-class subscription destination, or Home?**  
   *Recommendation:* Make the existing Tags census the single durable inventory and give it subscription-state+activity summaries; keep Home as the aggregate reading view. Do not make Home pretend to be an inventory. Reddit's drawer and Bluesky's My Feeds both support this separation.

2. **What exactly does "subscribe" do, beyond pinning?**  
   *Recommendation:* Define it as three separable effects that the UI must label separately: appears in the subscription inventory; contributes to Home; gets a relay/fetch plan. Do not let "pin the rail" and "subscribe" remain a single opaque action, because the app must not lie about which effect occurred.

3. **What is per-tag unread, and what clears it?**  
   *Recommendation:* Derive it from ADR 0031 read state (actually rendered posts), not from "tag opened" or "feed served". Opening a tag's feed without reporting viewport impressions must not clear unread. Numeric badges should be built only after the frontend impression wiring lands; until then use qualitative state or honest bounded labels. This is a prerequisite, not a UI detail.

4. **How do multi-tag subscriptions and single tags share one semantic?**  
   *Recommendation:* Treat named multi-tag subscriptions as durable aggregate objects (X Lists / Ice Cubes tag groups), and single tags as atomic subscriptions that also have inventory state. Avoid inventing a separate "subscribed tag" concept only in the rail.

5. **Where must join/subscribe state appear?**  
   *Recommendation:* At every canonical tag surface: tag header/feed slice, tag census, people-in-tag row, and tag-attributed posts. Reddit's evidence warns against assuming a universal inline join control on every feed mention; a consistent compact state on tag surfaces is more defensible than sprinkling buttons on every occurrence.

6. **How should the tag-chips rail and Tags screen divide labor?**  
   *Recommendation:* Rail = shortcuts/pinned access; Tags screen = the full subscription home with state and activity. Do not remove the old surface before a replacement destination actually exists; otherwise subscribing regresses to "hidden".

7. **How do Boo-style people composition and tag feeds combine?**  
   *Recommendation:* Reuse the people-in-tag row as the "who is in this interest space" layer inside the tag surface, ranked by existing observation + WoT distance. Do not import Boo's Match card stack as a tag interaction model; Boo's public Universe evidence shows identity-rich feed rows, not swiping inside interest communities.

8. **What activity numbers may the UI show?**  
   *Recommendation:* Distinguish and label: local observed activity in a bounded window (like Reddit's visitors/contributions framing), current unread based on ADR 0031, and "N new comments" from ADR 0032. Never render a generic "trending" score without a viewer-local provenance label.

9. **What does "new since last visit" mean when local coverage is incomplete?**  
   *Recommendation:* Show what is new in the *locally known* pool, plus an explicit data-window/coverage note where needed, rather than claiming global completeness. Mastodon's explicit "server shows what it knows about" wording is the precedent to copy.

10. **Does Saved remain object custody, or is it being confused with subscription?**  
   *Recommendation:* Keep Saved as private/object custody (X Bookmarks pattern). The subscriptions redesign may reference saved items contextually but must not silently convert them into topic subscriptions.

---

## Source notes

Primary/official where possible: Reddit help/product; X help + current launch coverage; Boo official FAQ/public universe pages; Mastodon docs/API; Tusky/Ice Cubes docs or current source; Misskey/Sharkey docs/review; Bluesky official announcements; Instagram official announcement + removal report; Discord support docs. Internal constraints from `docs/ui-ux-principles.md`, ADR 0031, ADR 0032, and the `.scratch/subscriptions-ui/spec.md` brief.
