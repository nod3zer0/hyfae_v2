# ERD: the legacy swarm database (hyfae.db)

Schema: pkg/store/sql/schema.sql, opened only through
pkg/v3/modules/swarm/swarm.go, which imports pkg/store. Everything else in
the v3 engine uses the other file, hyfae_v3.db, diagrammed in ERD.mmd; the
two are separate SQLite databases with no cross-database foreign keys.
Nothing in this file is deprecated by this diagram: pkg/store is live code
behind the swarm module, and this diagram is as current as schema.sql.

What the lines mean. A solid edge is a REFERENCES clause SQLite enforces,
labelled with the column carrying it. A dashed edge is a reference the
schema declines to enforce, listed by hand in this file: rows can point at
posts, nodes or revisions this node has never received, which is what lets
the store work when events arrive in any order. So a table with no line to
Post does not mean nothing references posts; it means this file does not
claim one. Read the entity's prose, which is the schema's own comment
copied through verbatim, for the reason a reference stays soft.

Three columns arrive by ALTER TABLE in pkg/store/db.go (post.raw_event,
trust_evaluation.agreement, post_reply.root_event_id) for databases created
before they existed. All three are already in schema.sql, which is what a
fresh database gets, so this diagram needs no second input to be complete.

Two design questions the schema still carries rather than answers:
context_note vs a quote-post (a Post plus a PostRepost whose id is prefixed
"quote_"), and whether relationship should hold only User-originated edges
when it already stores arbitrary node-to-node edges from ingested kind-3
contact lists.

@group Identity and the graph
@table user
@table node
@table relationship
@note relationship One edge from one node to another with a kind (follow, friend, blocked, know). Not restricted to edges the local user created: an ingested kind-3 contact list between two remote nodes lands here too, which is why the table is named for the edge rather than for a friendship.

@group Relays
@table relay
@table user_relay

@group Posts and tags
@table post
@table post_media
@table post_reply
@table post_repost
@note post_repost A row whose id starts with "quote_" is a quote-post rather than a plain repost: the two share this table and are told apart by that prefix, which is also why original_event_id is a soft reference (a quote-post's target is the quoted post, which may be someone else's and may never arrive).
@table post_like
@table post_rating
@note post_rating The local user's own two-axis opinion of one post, unpublished and private. Not the same as post.intent_x/intent_y, which is the AUTHOR's published tag on their own event, local or remote.
@table context_note
@table tag
@note tag Tags carry a declared parent column here. ADR 0010 dropped that idea in the v3 store, where relatedness comes from co-occurrence instead; the legacy table keeps the column because the swarm store still reads databases written with it.
@table post_tag
@table tag_repair

@group Trust and friendship
@table trust_evaluation
@note trust_evaluation This node's own tag-scoped opinion of a node, one row per (subject, tag), written two ways: directly (wot.Upsert), or as a recompute-and-cache aggregate over post_rating (wot.RecordPostRating) on every rating save. No SQL triggers exist anywhere in this schema; the aggregate is Go code, which is what keeps every trust read an indexed lookup.
@table friend_trust
@note friend_trust A FRIEND's shared opinion, ingested over gift-wrapped DM (pkg/friendship, pkg/wot): same shape as trust_evaluation, different owner, separate table because whose testimony a cell is changes what it can be weighed against.
@table friend_request

@group Wiki and comments
@table wiki_article
@table wiki_article_head
@table wiki_endorsement
@table wiki_endorsement_head
@table wiki_merge_request
@table wiki_merge_request_response
@table wiki_saved_article
@table post_wiki_context
@table comment
@note comment A NIP-22 "discuss any event" primitive, so root_event_id names an event of any kind (a post, a merge request) rather than a Post row: an edge to Post here would claim a target kind the table does not have.

@group P2P swarm
@table p2p_block
@table p2p_identity
@table p2p_peer
@table p2p_seeder
@table p2p_peer_addr
@table wantlist_cache
@table p2p_ledger
@table p2p_reputation
@table p2p_route
@table p2p_upload
@note p2p_peer Peer identity here is a libp2p peer_id, only loosely correlated to a Nostr pubkey, which is why the swarm tables key on their own identifiers instead of referencing node.

@group Messaging and settings
@table direct_message
@table config
@note config A standalone key-value store with no relationships.

@softref post_reply.parent_event_id post immediate parent (may be absent locally)
@softref post_reply.root_event_id post thread root (memoized at insert)
@softref post_repost.original_event_id post reposted (may arrive later)
@softref post_like.target_event_id post reacted to (may arrive later)
@softref friend_request.counterpart_pub node counterpart
@softref friend_trust.friend_pub node shared by
@softref friend_trust.subject_pub node about
@softref wiki_endorsement.target_event_id wiki_article revision labelled
@softref user_relay.relay_url relay advertised in a list
