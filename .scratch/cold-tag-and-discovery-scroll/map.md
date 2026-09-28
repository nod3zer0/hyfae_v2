# Map: cold-tag-and-discovery-scroll

## Notes

Two follow-up runtime issues from the user's 2026-09-28 live test of
the trust-surfacing + implicit-endorsement stack: a freshly pinned
tag stays empty until the user or a friend posts under it, and the
Discovery feed's scroll shows no new posts. The fix pair is a
day-zero bootstrap fallback for cold tag reads (Publish's empty-plan
rule, applied to reads that opt in) and offset paging for the
discovery ring end to end (backend cursor, controller loadMore,
scroll trigger in the feed screen).

## Tickets

- [01-bootstrap-fallback-and-ring-paging](issues/01-bootstrap-fallback-and-ring-paging.md)
  — done 2026-09-28: Filter.FallbackToBootstrap + ConnectionManager.Query
  fallback + widenThinTagFeed opts in and reports the seeds;
  DiscoveryFeedRequest.Offset + controller loadMore/append-with-dedupe
  + the Discovery slice's scroll trigger. Ticket 20's cold-tag-dials-
  nothing rule overruled per the user's "benefit of the doubt" call,
  reasoning recorded in the ticket and in each updated test.
- [02-wantlist-timeout-tag-fetch-limit-filter-sheet](issues/02-wantlist-timeout-tag-fetch-limit-filter-sheet.md)
  — done 2026-09-28: wantlist.broadcast enqueues off the request path
  (unreachable relays were blowing the 4s UI timeout from inside the
  scroll handler), widenThinTagFeed's fetch bounded to maxFeedLimit
  (was ingesting the relay's whole tag history), and the filter sheet
  live-applies its dials (scrollable, no commit step, FAB shows the
  active state).
- [03-kind0-profiles-usernames-avatars](issues/03-kind0-profiles-usernames-avatars.md)
  — done 2026-09-29: every user showed as a truncated pubkey hex stub
  — three compounding gaps: no kind-0 ingestion anywhere in the
  backend, the frontend serializer fabricating an 8-hex nickname for
  every author, and no profile editor. The nodes table gains
  name/avatar_url/updated_at (ensureColumns migration, timestamp-
  guarded upsert); a new profile module owns the whole kind-0 surface
  (subscription ingest riding the pump's global sub, profile.get/set/
  fetch — set commits locally then publishes asynchronously, fetch
  opts into the bootstrap fallback); attachEngagement enriches every
  PostWithEngagement author shape from the nodes table; the frontend
  serializer reads Name/AvatarURL with a dependency-free bech32 npub
  fallback (verified against go-nostr's own encoding of the same
  key); the feed provider fires one best-effort profile.fetch for
  unnamed authors; the settings screen's "coming soon" snackbar became
  a real editor; the FFI root backfills followed authors' kind-0s at
  boot (the live tail only sees publishes after startup). 144
  frontend tests green, full backend suite green, analyze clean,
  API docs regenerated, libhyfae.so rebuilt.
- [04-fallback-relay-visibility](issues/04-fallback-relay-visibility.md)
  — done 2026-09-29: "the settings page does not show the relays that
  are used as fallback and no option to turn them off." One root
  cause, both halves: relay.handleList listed only connected relays,
  and on a host where the bootstrap seeds are unreachable they never
  connect — used (Publish/cold-tag/profile.fetch fallbacks) but
  unmanageable. The off-switch already existed and already worked
  (set_enabled's verdict is honored by rankEndpoints even when
  ranking the seeds, the pump's fallback union, and Convergence);
  it was simply unreachable. handleList now always appends the
  three DefaultBootstrapRelays seeds (source: fallback, disabled
  flag carried), so the existing UI badges and Enable/Disable menu
  become the management surface with zero frontend change. Tests
  renamed/added with the reasoning recorded
  (TestListShowsBootstrapSeedsWhenNothingConnected,
  TestBootstrapSeedsAlwaysListAndToggle - disabled seed listed but
  flagged, fallback Query dials only the enabled seeds). Full
  backend suite green, 144 frontend tests green, libhyfae.so rebuilt.
- [05-follow-timeout-profile-button-wire-shape](issues/05-follow-timeout-profile-button-wire-shape.md)
  — done 2026-09-29: "follow by npub just timeouts", "there should be
  button directly at user profile", plus three mid-ticket reports
  ("it follows me / long string as my follows", "view raw event is
  broken", "comment view does not load name/picture/original text").
  Five root causes: 1) fireFollowsChanged ran its listeners (pump
  replan = serial relay dials, retention pass, discovery flip) on the
  request goroutine — tens of seconds vs the 4s frontend timeout; now
  fired on its own goroutine (enqueue-not-send applied to the listener
  fan-out), and relay.handleAdd's firePinsChanged made async the same
  way (set_enabled's precedent; remove stays synchronous for its
  SubCount ordering). 2) The profile screen's pubkey card rendered the
  LOCAL identity's npub on other users' profiles — the user copied
  their own key off someone else's profile and followed themselves;
  the card now renders the viewed author's npub, the follows list rows
  render stored names/avatars instead of raw hex, and handleAdd
  refuses self as a backend backstop. 3) post.get wraps the note as
  payload['post']['note'] but PostDebugScreen and the serializer both
  read ['note'] — every raw-event view said "nothing stored" and the
  comment screen's root post deserialized empty; both now unwrap every
  wire spelling (post.note / note / bare). 4) comment.list returned
  bare notes with no kind-0 fill — handleList enriches author
  Name/AvatarURL per the post module's memo idiom. 5) _FollowAuthorButton
  added to the profile screen (Follow/Unfollow from current follows,
  wired to follow.add/remove), and the post screen backfills thread
  authors' kind-0s. Tests: TestFollow_AddRefusesSelf,
  TestFollow_AddReturnsBeforeSlowListener (pre-made module instance so
  the test can block the listener),
  TestComment_ListCarriesAuthorNameAndAvatar, serializer post.get
  shape + bare comment note, profile_follow_button_test.dart (pumps
  the real screen over a MockHyfaeEngine). Full backend suite green,
  148 frontend tests green, analyze clean, libhyfae.so rebuilt.
- [06-optimistic-follows-notification-center](issues/06-optimistic-follows-notification-center.md)
  — done 2026-09-29: the follow freeze was replanNetPump holding
  lifecycleMu across startEventPump's serial dials — every FFI request
  (EnqueueRequest) queues behind it, so the post-ack follows refresh
  timed out. The replan is split by what each half costs: synchronous
  teardown (fast, and a hard handleRemove contract — its SubCount
  disconnect decision reads post-teardown state; deferring it left
  removed relays lingering as connected, TestRelayModuleFfiRoundTrip
  caught the regression) and an async lock-free start with a pumpGen
  generation guard. Follows are optimistic (apply, send, reconcile;
  rollback + a notification.raise row + rethrow on failure), the
  follow dialog normalizes hex/npub (bech32 checksum verified) and
  refuses self. The bell is mounted in the feed app bar (it existed,
  reachable only via the menu), and the center gained fetching (in-
  flight wantlist queries, markStarted registers locally-launched
  ones under the future push emitter's key), network (relay connected
  state, new wire field), and action.failed sections. Two pre-existing
  cross-cycle package-var races fixed (profile backfill goroutine,
  clearDiscoveryFor listener). Tests: TestFollowDoesNotFreezeRequest-
  Channel (armed-hanging dialer; ack + follow.list answer in 2s),
  notification.raise module tests, FFI suite race-clean under
  -count=3 across 8 runs. Full backend suite green, 148 frontend
  tests green, analyze clean, API docs regenerated (notification.raise
  + relay connected are new on the wire), libhyfae.so rebuilt.
