# ERD: the v3 engine's database (hyfae_v3.db)

Schema: pkg/v3/repository/sql/schema.sql, opened by pkg/v3/repository/sql.
Each account slot has one engine database. The `p2p_*` names are historical:
the pre-v3 swarm tables moved into this schema before the native
Yggdrasil/libp2p/Bitswap transport was retired on 2026-11-16 (ADR 0051).
`p2p_block` still backs the active local content-addressed chunk store;
identity and peer/routing records belong to the retired transport. The
`MigrateLegacyP2P` reader remains only to carry the owner's existing records
forward; its presence does not mean a native swarm runs.

What the lines mean. A solid edge is a REFERENCES clause SQLite enforces,
labelled with the column carrying it; the schema deliberately enforces few
of these. A dashed edge is a reference the schema declines to enforce,
listed by hand in this file: rows can point at nodes, notes or revisions
this node has never seen, which is what makes the store work on a
peer-to-peer network where events arrive in any order. So a table with no
line to `notes` does not mean nothing references notes; it means this file
does not claim one. Read the entity's prose, which is the schema's own
comment copied through verbatim, for the reason a reference stays soft.
The soft references are not an exhaustive map of repository joins: trust,
rating, label and follow relationships may be absent from the drawing even
when queries use them, and derived projections or local settings need not
belong to the central content graph.

@group Identity and the social graph
@table nodes
@note nodes The local node and every other node this node has ingested a profile for: one row per pubkey (repository.NodeRepository). A pubkey-shaped column elsewhere in this schema names a row here without an enforced foreign key, so the reference survives a profile that has not arrived yet. description stores kind-0 about; website stores the author's declared site.
@table follow_edges
@table follow_lists
@note follow_lists The version anchor for one follower's follow list. kind-3 is replaceable, so an edition carries the whole list and follow_edges is rewritten wholesale; this row remembers the highest updated_at ever seen so a stale replay cannot resurrect an edge the newest edition dropped (repository.FollowRepository).

@group Notes
@table notes
@note notes Every note this node holds, one row per event id: posts, comments and other signed events, told apart by kind. network.Note is the Go shape; the signed original rides along in raw_event so the row stays servable to a peer that asks for it verbatim.
@table note_embeddings
@table note_origins
@table post_reads

@group Tags
@table note_tags
@table tag_disputes
@table tag_aliases
@note tag_aliases A signed declaration that two tags name the same community, not a hierarchy: ADR 0010 keeps tags flat, so relatedness comes from co-occurrence (note_tags) or from a declaration like this one, never from a parent column.
@table tag_alias_declarations
@note tag_alias_declarations Immutable event-addressed kind-8804 history with lexical pair normalization, withdrawal projection and own/foreign publication provenance.
@table tag_alias_withdrawals
@note tag_alias_withdrawals Immutable kind-8805 history, including out-of-order withdrawals; application to a declaration additionally requires the same signer and repeated pair.
@table tag_alias_local_states
@note tag_alias_local_states Viewer-local accepted, dismissed and removed choices kept separate from signed history so relay redelivery cannot reverse a local action.
@table tag_alias_displays
@note tag_alias_displays Explicit local display spelling keyed by exact accepted membership, never lexical leadership or foreign preferred spelling.
@table note_urls
@note note_urls The link-object junction (objects feature): one row per normalized URL a held note declares via its r tags. Same membership evidence as note_tags, written at save, read by census and object feed slices; the URL lives in raw_event first.
@table blocked_objects
@note blocked_objects Device-local object verdicts (objects feature): strike one link or media hash from census and feed slice. No purge, no gate: reference verdict, not topic verdict, posts stay governed by their own verdicts.
@table url_labels
@note url_labels NIP-32 r-target labels on link objects (objects feature), media_labels shape with normalized URL where the hash stands. Orphan-tolerant same reason: label may arrive before the post carrying the link.
@table url_previews
@note url_previews Cached OpenGraph read per normalized link (objects feature): fetched by own preview module at render time, plain GET no cookies, failed row is negative cache, table LRU-capped at insert.

@group Trust and ratings
@table wot_self
@table wot_peers
@table wot_epoch
@note wot_peers The peer matrix: testimony received from the network rather than from this node, one cell per (tag, sender, target). Stored as evidence counts for the same reason wot_self is, and kept separate because whose testimony a cell is changes what it can be weighed against (repository.WoTRepository).
@table ratings
@table co_ratings
@table contribution_ledger
@table impact_digest_snapshots

@group Interactions with a note
@table post_mentions
@table post_editions
@table post_reposts
@table feed_pool_posts
@note feed_pool_posts The materialized feed projection (materialized-pools spec, cutover 2026-12-09): one row per kind-1 note inside the 90-day window, carrying the viewer-specific consequences (quality, lean, own-rating, trust, pool inputs) so a feed read never rehydrates WoT or recomputes them. Derived availability aid: rebuilt by a background drain (writes mark dirty, reads serve last-built rows), the composed layer merges provisional rows for notes the drain has not caught up with. Cascades off notes like every per-note projection.
@table feed_asks
@note feed_asks Serveable pool items, not notes: person-flag and alias work offered to the viewer, resolved by answering and removed at once. No foreign key is intentional: an ask names a subject or labeler by pubkey and outlives the row it points at by design.
@table check_votes
@note check_votes Legacy fact-check attachment votes retained for existing owner data. The fact-check/community module and its UI are retired; this table is not evidence of a current fact-check feature.
@table pinned_notes
@note pinned_notes pins-and-saves ticket 01: the user's bookmarks and the person-flag fan-out items. "save" is custody (owner self, value empty); "evidence" records which flag owns the pin (the retraction lookup's key). status tracks the deletion-ask lifecycle: active, kept (the author's deletion attempt the user declined), deleted (the tombstone stamp when the user honored it).
@table pinned_deletion_asks
@note pinned_deletion_asks pins-and-saves ticket 01: the pending deletion asks the notification centre renders, one row per (note, deletion event) the pin protection held.

@group Moderation and blocks
@table post_labels
@table flag_votes
@table person_labels
@table person_flag_votes
@table moderation_artifacts
@note moderation_artifacts Public signed connected-moderation history (ADR 0060): curated-list revisions, custom-label definitions, proposals/responses and curator decisions. Every revision remains held; the current list is only a derived projection over these events.
@table moderation_list_current
@note moderation_list_current Latest-revision projection for one curator/list coordinate. Replaceable-event timestamps and event-id tie breaks decide which signed artifact projects; history remains in moderation_artifacts.
@table moderation_list_entries
@note moderation_list_entries Current report citations for one curated list, replaced atomically with each accepted revision. report_event_id is a soft reference to the canonical person report in person_labels; evidence is never copied into a second thread.
@table media_labels
@note media_labels NIP-32 x-target labels address an attachment by its SHA-256, not its wrapping note. No foreign key is intentional: labels may arrive before the media or post, so ingest retains them for the later per-hash read.
@table blocked_tags
@table blocked_people
@table flagger_exclusions
@note flagger_exclusions moderation-ux ticket 05: local-only per-scope switch zeroing one labeler's moderation influence. tag empty is the everywhere scope; any other value is one topical domain. Never published, no version anchor.
@table note_tombstones
@table label_suppressions
@note label_suppressions moderation ticket 12's show-anyway flow's disagree consequence: one local (post, value) row whose acting effects this viewer gates off. Protected local state, never published; re-enabling is deleting the row. The tally itself is untouched - a suppressed row still renders.
@table retracted_labels
@note retracted_labels moderation-ux ticket 13: the kind:5 deletions naming held label events. The registry outlives the row it retracts - a re-delivered original must not resurrect - while history stays in the raw event store.
@table blocked_authors
@note blocked_authors block-and-report ticket 03: the store tier for a person. The ingest gate refuses every arrival by this pubkey (own content excepted) and the blockAuthor op purges what is already held, tombstoning each deleted note; a mute only hides, this verdict removes.
@table muted_tags
@note muted_tags block-and-report ticket 03: the reading tier for a topic. Arrivals are refused without a tombstone, held rows stay stored and the read paths exclude them, nothing is purged, and an unmute is not lossy.
@table author_tag_verdicts
@note author_tag_verdicts block-and-report ticket 03: the narrow cross of the two verdict tiers, one row per (author, tag, verdict). verdict 'block' gates ingest and purges that author's held notes carrying the tag; 'mute' read-excludes the held join. Distinct rows per verdict because the tiers can coexist.
@table note_verdict_tombstones
@note note_verdict_tombstones block-and-report ticket 03: the rescue dialog's fact for content removed by an author or author-tag verdict. A note is tombstoned in exactly one of the two tombstone tables - the gate's first firing verdict wins.

@group Network, relays and media
@table relays
@table node_relay_lists
@table node_relay_list_versions
@table media_blobs
@table media_attachments
@note media_attachments Durable author/attachment/exact-tag evidence for cache accounting after a wrapping note is purged. Retained references never prove authorship of media bytes or pin state.
@table media_chunk_references
@note media_chunk_references Root-manifest membership for shared chunk files, kept outside note cascades so valid remaining manifests prevent physical chunk deletion.
@table retention_active_interests
@note retention_active_interests Backend-owned active-interest signals used by eviction priority and previews, extended by the notification-forwarding ticket with the notice scope kinds (person-notice, exact-tag-notice, thread) that project to relay wants; they never replace moderation state.
@table retention_subscription_wants
@note retention_subscription_wants The handle each subscribed notice scope's want was last published under, persisted so the Backfill sweep re-publishes only what was never recorded and unsubscribe-after-restart still retracts the right edition.
@table retention_diagnostics
@note retention_diagnostics Sanitized bounded cache-limit and retain-skip outcomes reported with current policy decisions, never fabricated as successful deletions or claim refetch is guaranteed.
@table request_history
@note request_history The completed half of the standing-requests screen (relays-as-trackers ticket 23): the network layer records only successful satisfaction, and the repository trims the ledger to its documented count bound after every write.
@table request_response_leases
@note request_response_leases Witness that a concrete relay accepted a request. The handle payload is not proof of fulfillment; it lets a restarted node reattach response listeners.
@table first_seen_nodes
@note first_seen_nodes First-seen record (moderation-standing ticket 01, ADR 0055 section 1): one row per observed pubkey, the local structural facts the structure axis derives from. Monotonic merge on every accepted ingest: first_seen keeps the earliest observation, last_seen advances, the kind set unions. Opinion paths never write here and note deletions never touch it (keyed by pubkey) - the row is recomputable fact, never opinion.
@table vouch_lists
@note vouch_lists Vouch lists (moderation-standing tickets 04/05): the author's own replaceable vouch set, one row per author whose new edition replaces the old one wholesale. The SELF row is this viewer's vouch policy; foreign rows are stored but gate nothing for this viewer. Content is a JSON array of hex pubkeys.
@table media_outbox
@note media_outbox The upload outbox (wasm-e2e ticket 02's store->respond reorder): every put's mirror fan-out is a row here, not a block on the put. The identity (cid/sha256) is the composer's immediately; the mirror URL arrives when the background upload lands, or the state says failed/canceled for the outbox UI to retry or drop. One row per put; the cid is the key.
@table participation_daily
@note participation_daily The participation ledger (relays-as-trackers ticket 05): per-day aggregate buckets per peer, direction and plane, upsert-added per verified serving or coordination event. Aggregate rows only - no note ids, no bodies, no paths - bounded by the 30-day retention and the peer cap the write path applies, and read as the 24h/7d/30d windows the ratios and classifications fold.
@table tag_activity
@note tag_activity The durable topic-activity atlas (network-resilience ticket 02): which relays - and, for the people-discovery follow-up, which peers - each tag is observed on, with raw observation counts and a last-seen stamp. The view flushes deltas in on the healer's minute and seeds its map back at boot, so a restart does not forget where a topic lives.

@group Content-addressed chunks and legacy peer records
@table p2p_identity
@note p2p_identity Legacy singleton containing the retired libp2p/Yggdrasil private keys. MigrateLegacyP2P adopts it only into an empty slot and never overwrites it so an owner-device migration cannot silently discard custody; no current native swarm transport reads it.
@table p2p_block
@note p2p_block Per-block by design where media_blobs is per-file: PutFileChunked's DAG leaves are each a row here, and unifying the two granularities is its own ticket.
@table p2p_peer
@table p2p_peer_addr
@table p2p_route
@table p2p_seeder
@table p2p_reputation

@group Messaging and local settings
@table documents
@note documents Private module-owned JSON documents with optimistic revisions. This is local protected state, not the public signed moderation-artifact plane.
@table dm_messages
@note dm_messages refs is a JSON array of validated NIP-19 event pointers copied from the signed DM rumor's hyfae-ref tags. References are resolved through ordinary public event fetch, never treated as access grants.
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
@softref check_votes.post_id notes votes the check onto
@softref co_ratings.post_id notes co-rated
@softref post_labels.post_id notes labelled
@softref person_labels.subject_pubkey nodes labelled
@softref p2p_peer.nostr_pub nodes announced libp2p peer
@softref p2p_peer_addr.nostr_pub nodes announced reachability
@softref p2p_route.peer_pub nodes serves these blocks
@softref p2p_reputation.subject_pub nodes attested as server
@softref p2p_reputation.attester_pub nodes attests
