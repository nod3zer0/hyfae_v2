# ERD: the v3 engine's database (hyfae_v3.db)

Schema: pkg/v3/repository/sql/schema.sql, opened by pkg/v3/repository/sql.
This was one of TWO databases until v2-retirement ticket 03 moved the
libp2p swarm plane in: the eight p2p_* tables below now live here, and the
legacy swarm store (hyfae.db, pkg/store/sql/schema.sql, still diagrammed
in ERD-swarm.mmd) is read exactly once more — MigrateLegacyP2P carries its
rows across on first boot — before ticket 04 deletes it. They remain
separate SQLite files with no cross-database foreign keys, so one diagram
over both would draw edges between tables that can never see each other.

What the lines mean. A solid edge is a REFERENCES clause SQLite enforces,
labelled with the column carrying it; the schema deliberately enforces few
of these. A dashed edge is a reference the schema declines to enforce,
listed by hand in this file: rows can point at nodes, notes or revisions
this node has never seen, which is what makes the store work on a
peer-to-peer network where events arrive in any order. So a table with no
line to `notes` does not mean nothing references notes; it means this file
does not claim one. Read the entity's prose, which is the schema's own
comment copied through verbatim, for the reason a reference stays soft.

@group Identity and the social graph
@table nodes
@note nodes The local node and every other node this node has ingested a profile for: one row per pubkey (repository.NodeRepository). A pubkey-shaped column elsewhere in this schema names a row here without an enforced foreign key, so the reference survives a profile that has not arrived yet.
@table follow_edges
@table follow_lists
@note follow_lists The version anchor for one follower's follow list. kind-3 is replaceable, so an edition carries the whole list and follow_edges is rewritten wholesale; this row remembers the highest updated_at ever seen so a stale replay cannot resurrect an edge the newest edition dropped (repository.FollowRepository).

@group Notes
@table notes
@note notes Every note this node holds, one row per event id: posts, comments and wiki-shaped notes alike, told apart by kind. network.Note is the Go shape; the signed original rides along in raw_event so the row stays servable to a peer that asks for it verbatim.
@table note_embeddings
@table note_origins
@table post_reads

@group Tags
@table note_tags
@table tag_disputes
@table tag_aliases
@note tag_aliases A signed declaration that two tags name the same community, not a hierarchy: ADR 0010 keeps tags flat, so relatedness comes from co-occurrence (note_tags) or from a declaration like this one, never from a parent column.

@group Trust and friendship
@table wot_self
@table wot_peers
@note wot_peers The peer matrix: testimony received from the network rather than from this node, one cell per (tag, sender, target). Stored as evidence counts for the same reason wot_self is, and kept separate because whose testimony a cell is changes what it can be weighed against (repository.WoTRepository).
@table ratings
@table co_ratings
@table contribution_ledger
@table friendships
@note friendships Friend-request state from this node's own point of view, one row per peer, not one row per party: there is no shared table and no attempt to keep a global relationship record (repository.FriendshipRepository).

@group Interactions with a note
@table post_mentions
@table post_editions
@table post_reposts
@table community_notes
@table check_votes

@group Wiki
@table wiki_revisions
@table wiki_revision_tags
@note wiki_revision_tags The tag junction for one article revision, the note_tags shape applied where tags belong to the revision rather than to a post: a wiki revision is immutable, so its tags are fixed with it.
@table wiki_merge_requests
@table wiki_merge_responses
@table wiki_endorsements
@table wiki_resolutions
@table wiki_reads
@table wiki_mutes
@table wiki_library
@table post_wiki_context

@group Moderation and blocks
@table post_labels
@table person_labels
@table blocked_tags
@table blocked_people
@table mute_list_versions
@table note_tombstones

@group Network, relays and media
@table relays
@table node_relay_lists
@table node_relay_list_versions
@table media_blobs

@group P2P swarm
@table p2p_identity
@note p2p_identity The row the whole migration exists for (repository.P2PRepository): the libp2p and Yggdrasil private keys, one singleton row. Rotating them on upgrade would re-address the node out of the swarm, so MigrateLegacyP2P adopts the legacy row only into an empty slot and never overwrites it.
@table p2p_block
@note p2p_block Per-block by design where media_blobs is per-file: PutFileChunked's DAG leaves are each a row here, and unifying the two granularities is its own ticket.
@table p2p_peer
@table p2p_peer_addr
@table p2p_route
@table p2p_seeder
@table p2p_reputation
@table p2p_ledger
@note p2p_ledger A read-only zombie kept so old databases open cleanly: Bitswap accounting was never wired into the exchange in v2 either (ticket 03's census found no writer), MigrateLegacyP2P carries no rows across, and build-accounting-or-delete is ticket 05's ADR call.

@group Messaging and local settings
@table dm_messages
@table notifications
@table settings

@softref notes.root_id notes thread root
@softref notes.parent_id notes immediate reply target
@softref note_origins.note_id notes observed on a relay
@softref note_tombstones.note_id notes rejected at the gate
@softref post_reads.note_id notes read by the viewer
@softref post_mentions.mentioning_id notes names the mentioned post
@softref post_editions.edition_id notes translates the original
@softref post_reposts.post_id notes reposted
@softref community_notes.post_id notes annotated by this note
@softref check_votes.post_id notes votes the check onto
@softref co_ratings.post_id notes co-rated
@softref post_labels.post_id notes labelled
@softref person_labels.subject_pubkey nodes labelled
@softref wiki_endorsements.revision_id wiki_revisions verdict on
@softref wiki_resolutions.revision_id wiki_revisions currently honored
@softref wiki_reads.revision_id wiki_revisions last read
@softref post_wiki_context.revision_id wiki_revisions attached as context
@softref wiki_merge_responses.merge_request_id wiki_merge_requests answered
@softref p2p_peer.nostr_pub nodes announced libp2p peer
@softref p2p_peer_addr.nostr_pub nodes announced reachability
@softref p2p_route.peer_pub nodes serves these blocks
@softref p2p_reputation.subject_pub nodes attested as server
@softref p2p_reputation.attester_pub nodes attests
