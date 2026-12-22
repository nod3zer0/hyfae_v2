// The render-and-look half of the design doctrine (docs/agents/
// design-doctrine.md): the kit's browser gates screenshot a real page
// and judge the pixels; Flutter's honest equivalent is the desktop
// embed, which renders with REAL fonts and the REAL rasterizer — where
// widget tests draw the fake test font (solid boxes, nothing to judge
// typographically). Not the Playwright gates: there is still no DOM to
// walk, so computed-style checks stay with the exact token math in
// test/theme_contrast_test.dart. This is the layer only pixels can
// prove: hierarchy, rhythm, the slop tells, what the theme actually
// looks like composed.
//
// Run from frontend/:
//
//   flutter test integration_test -d linux
//
// PNGs land in .screenshots/ (gitignored): they are review artifacts,
// not regression goldens — the judgment pass (agent or human) reads
// them. Pinning approved shots as pixel-diff goldens is deliberate
// future work, recorded in the doctrine doc's gate table.
import 'dart:convert' show jsonEncode;
import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/intl.dart' as intl;
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/network/network_view_screen.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/modules/events/events_screen.dart';
import 'package:frontend/modules/events/event_create_screen.dart';
import 'package:frontend/modules/devices/devices_screen.dart';
import 'package:frontend/modules/circles/circles_screen.dart';
import 'package:frontend/modules/circles/circles_home_view.dart';
import 'package:frontend/modules/circles/circle_create_screen.dart';
import 'package:frontend/modules/circles/circle_detail_screen.dart';
import 'package:frontend/modules/circles/local_group_detail_screen.dart';
import 'package:frontend/modules/profile/network_map_screen.dart';
import 'package:frontend/modules/profile/profile_editor_screen.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/modules/profile/profile_activity_tab.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;
import 'package:frontend/modules/settings/diagnostics_screen.dart';
import 'package:frontend/modules/settings/cached_media_screen.dart';
import 'package:frontend/modules/settings/flagger_detail_screen.dart';
import 'package:frontend/modules/settings/flagger_roster_screen.dart';
import 'package:frontend/modules/feed/widgets/quoted_post_block.dart';
import 'package:frontend/modules/settings/network_diagnostics_screen.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/modules/settings/sharing_screen.dart';
import 'package:frontend/modules/settings/moderation_screen.dart';
import 'package:frontend/modules/moderation/network_context_screen.dart';
import 'package:frontend/modules/moderation/curated_list_detail_screen.dart';
import 'package:frontend/modules/moderation/connected_providers.dart';
import 'package:frontend/modules/moderation/label_definition_editor_sheet.dart';
import 'package:frontend/modules/moderation/connected_models.dart';
import 'package:frontend/modules/settings/storage_scope_screen.dart';
import 'package:frontend/modules/settings/storage_settings_screen.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/modules/feed/widgets/interest_picker_sheet.dart';
import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/modules/feed/widgets/feed_filter_sheet.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/providers/backfill_status_provider.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/shared/theme/hyfae_tokens.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/modules/feed/widgets/tag_subscriptions_sheet.dart';
import 'package:frontend/shared/widgets/menu_sheet.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/account_screen.dart';
import 'package:frontend/src/app/account_slots_provider.dart';
import 'package:frontend/src/app/app_control.dart';
import 'package:frontend/src/app/first_run_tour.dart';
import 'package:frontend/src/app/hyfae_error_widget.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/account_store_seam.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:integration_test/integration_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../test/localized_app_harness.dart';
import '../test/storage_test_fixtures.dart';
import '../test/sharing_test_fixtures.dart';

/// Wraps the pumped app so the capture boundary sees routes pushed on
/// top of home (the tag browser's modal sheet) in the same image.
const Key _shotRootKey = Key('screenshot-root');

class _DeleteAccountControl implements AppControl {
  final List<String> deleted = <String>[];

  @override
  Future<void> logOut() {
    throw UnsupportedError('log out is not part of the deletion screenshot');
  }

  @override
  Future<void> deleteAccount(String pubkey) async {
    deleted.add(pubkey);
  }
}

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

/// Self's key, in the same 64-hex form as a peer's.
///
/// Not decoration: `npub.encodeNpub` returns null for anything that is not
/// exactly 64 hex characters, and the profile screen hides the identity
/// chip when that happens (`profile_screen.dart:417`) while every name
/// fallback degrades to a raw hex head/tail. An own-profile shot taken
/// under the old short `'localkey'` would therefore have photographed a
/// MISSING affordance and reported it as the design.
const String _selfPubkey =
    '11c8b3a6f42e5d0a9b7c3e1f5d8a204c6e9b7a3f1d5c8e0b2a4f6d8c0e1a3b57';

/// `identity.whoami`'s display npub. The profile header shortens it with
/// `substring(0, 10)` / `substring(len - 6)`, so anything under 16 chars
/// throws a RangeError and the screen goes red.
const String _selfNpub =
    'npub1x8z0pfx0f9uagwh8cn0rd7r9qgs0qal7h29u7rx9qg4x9y0s';

/// A third identity for the network-map fixture (network-map-v2 ticket
/// 05): someone this node holds a trust value about but never followed,
/// so the boot profile backfill never fetched their kind-0 and the map
/// renders them by the 8-hex fallback. The artifact must show the
/// nameless state honestly until the backfill leg lands.
const String _namelessPubkey =
    'f0e1d2c3b4a5968700fff0e1d2c3b4a5968700fff0e1d2c3b4a5968700fff0e1d200';

/// The kind-0 name the ingested author actually has.
///
/// The cards used to render `npub15sc...44pm` in every artifact because no
/// profile metadata was ever canned — which also left the author tap, i.e.
/// the only route from the feed to another person's profile, pointing at
/// truncated hex. A name makes that route a real one to photograph.
const String _authorName = 'Marta Vosahlova';

Map<String, Object?> _connectedReportLabel() => <String, Object?>{
  'subjectPubkey': _authorPubkey,
  'labelerPubkey': _selfPubkey,
  'namespace': 'ugc',
  'value': 'careful',
  'reason': 'Coordinated reposting with the same deceptive wording',
  'createdAt': 1700000000,
  'eventId': 'report-careful',
};

Map<String, Object?> _connectedListEntry() => <String, Object?>{
  'author': _selfPubkey,
  'listId': 'connected-list',
  'reportEventId': 'report-careful',
  'subjectPubkey': _authorPubkey,
  'value': 'careful',
  'proposalEventId': 'proposal-careful',
  'note': 'Evidence independently reviewed',
  'addedAt': 1700000000,
  'reviewAt': 0,
};

Map<String, Object?> _connectedList() => <String, Object?>{
  'author': _selfPubkey,
  'listId': 'connected-list',
  'name': 'Reviewed manipulation',
  'scope':
      'Documented deceptive coordination, never nationality or disagreement',
  'policy': 'Require concrete examples and a public review decision',
  'forkedFrom': '',
  'revisionEventId': 'revision-two',
  'updatedAt': 1700000100,
  'entries': <Object?>[_connectedListEntry()],
  'subscription': 'collapse',
};

Map<String, Map<String, Object?>> _connectedResponses() =>
    <String, Map<String, Object?>>{
      'follow.person': <String, Object?>{
        'following': <Object?>[_selfPubkey, _namelessPubkey],
        'followers': <Object?>[_namelessPubkey, _authorPubkey],
      },
      'post.personContent': <String, Object?>{
        'posts': <Object?>[
          <String, Object?>{
            'ID': 'held-post',
            'Content': 'A held recent post',
            'Kind': 1,
          },
        ],
        'comments': <Object?>[
          <String, Object?>{
            'ID': 'held-reply',
            'Content': 'A held reply',
            'Kind': 1111,
          },
        ],
      },
      'moderation.networkContext': <String, Object?>{
        'pubkey': _authorPubkey,
        'firstSeen': 1700000000,
        'followers': <Object?>[
          <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
        ],
        'vouchers': <Object?>[
          <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
        ],
        'observedAttestationCount': 2,
        'trustedAttestationCount': 1,
        'trustedAttesters': <Object?>[
          <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
        ],
        'reports': <Object?>[
          <String, Object?>{
            'label': _connectedReportLabel(),
            'trusted': true,
            'agreeVoters': <Object?>[
              <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
            ],
            'disagreeVoters': <Object?>[
              <String, Object?>{'pubkey': _namelessPubkey, 'distance': 2},
            ],
          },
        ],
        'listCitations': <Object?>[
          <String, Object?>{
            'author': _selfPubkey,
            'listId': 'connected-list',
            'listName': 'Reviewed manipulation',
            'reportEventId': 'report-careful',
            'value': 'careful',
            'trustedCurator': true,
            'subscribed': true,
          },
        ],
        'listException': false,
      },
      'moderation.reportDetail': <String, Object?>{
        'label': _connectedReportLabel(),
        'agreeVoters': <Object?>[_selfPubkey],
        'disagreeVoters': <Object?>[_namelessPubkey],
        'evidence': <Object?>[
          <String, Object?>{
            'postId': 'p1',
            'labelerPubkey': _selfPubkey,
            'reason': _connectedReportLabel()['reason'],
          },
        ],
        'responses': <Object?>[
          <String, Object?>{
            'eventId': 'response-one',
            'author': _authorPubkey,
            'reportEventId': 'report-careful',
            'subjectPubkey': _authorPubkey,
            'action': 'response',
            'reason': 'My public response to the evidence',
            'createdAt': 1700000200,
          },
        ],
        'proposals': <Object?>[],
        'citations': <Object?>[_connectedListEntry()],
      },
      'moderation.curatedList.index': <String, Object?>{
        'items': <Object?>[_connectedList()],
      },
      'moderation.curatedList.get': <String, Object?>{
        'list': _connectedList(),
        'revisions': <Object?>[
          <String, Object?>{
            'eventId': 'revision-one',
            'parentRevision': '',
            'createdAt': 1700000000,
            'entries': <Object?>[],
          },
          <String, Object?>{
            'eventId': 'revision-two',
            'parentRevision': 'revision-one',
            'createdAt': 1700000100,
            'entries': <Object?>[_connectedListEntry()],
          },
        ],
        'proposals': <Object?>[
          <String, Object?>{
            'proposal': <String, Object?>{
              'eventId': 'proposal-new',
              'author': _namelessPubkey,
              'listAuthor': _selfPubkey,
              'listId': 'connected-list',
              'reportEventId': 'report-new',
              'subjectPubkey': _namelessPubkey,
              'action': 'add',
              'reason': 'Additional account for review',
              'createdAt': 1700000300,
            },
          },
        ],
      },
      'moderation.labelDefinition.list': <String, Object?>{
        'items': <Object?>[
          <String, Object?>{
            'author': _selfPubkey,
            'value': 'vatnik',
            'displayName': 'Coordinated manipulation',
            'description':
                'Behavioral coordination or deception, not nationality',
            'targets': <Object?>['person'],
            'evidenceGuidance':
                'Show coordination, impersonation, or deceptive repetition',
            'effect': 'hide_author_tag',
            'tagScopes': <Object?>['politics'],
            'revisionEventId': 'definition-one',
            'updatedAt': 1700000000,
          },
        ],
      },
      'moderation.effectPrefs.get': <String, Object?>{
        'prefs': <String, Object?>{'vatnik': 'collapse'},
        'scopes': <String, Object?>{
          'vatnik': <Object?>['politics'],
        },
      },
      'moderation.getEffects': <String, Object?>{'enabled': true},
      'moderation.cwSettings.get': <String, Object?>{
        'default': 'show',
        'actions': <String, Object?>{'gore': 'blur'},
        'synonyms': <String, Object?>{'strobe': 'flashing'},
      },
      'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
    };

Map<String, Object?> _postRow(
  String id,
  String content,
  List<String> tags, {
  String author = _authorPubkey,
  String name = _authorName,
}) {
  return <String, Object?>{
    'note': <String, Object?>{
      'ID': id,
      'Content': content,
      'Tags': tags,
      'lang': 'en',
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': author, 'Name': name},
      },
      'Timestamp': '2026-01-01T00:00:00Z',
    },
    'repostCount': 0,
    'repostedBySelf': false,
    'numRaters': 3,
    'avgQuality': 0.72,
    'avgAgreement': 0.6,
  };
}

/// The canned network: a warm node with mycology traffic, so every
/// tailoring surface has something honest to render.
Map<String, Map<String, Object?>> _responses({
  List<Object>? posts,
  List<Object>? notifications,

  /// Who self follows. One entry is what makes the profile's follow list,
  /// the "following" state of the follow button, and the pending-request
  /// section worth photographing at all — all three render nothing when
  /// the list is empty, and an artifact of "nothing" has judged a screen
  /// before.
  List<String> follows = const <String>[],
  String profileName = _authorName,

  /// The author's shelf (`post.shelf`), which the profile renders as a
  /// SECOND list of the same author, below the first, under no heading of
  /// its own. Populated on purpose: whether a reader can tell the two
  /// apart is a question only a full frame answers.
  List<Object>? shelf,
}) {
  final List<Object> notes = notifications ?? _notificationItems();
  return <String, Map<String, Object?>>{
    ...storageResponses(),
    'retention.get': retentionGetJson(),
    'retention.preview': retentionPlanJson(),
    'storage.purgePreview': purgePreviewJson(),
    'storage.purgeExecute': purgeResultJson(),
    'storage.compact': compactResultJson(),
    'identity.whoami': <String, Object?>{
      'success': true,
      'pubkey': _selfPubkey,
      'npub': _selfNpub,
    },
    'follow.list': <String, Object?>{'success': true, 'pubkeys': follows},
    // Home's event rail is part of the real surface; an un-canned calendar
    // query fails the whole feed before the author card can render.
    'calendar.feed': <String, Object?>{'events': <Object?>[]},
    'calendar.agenda': <String, Object?>{'events': <Object?>[]},
    // ── The profile surface ────────────────────────────────────────────
    // The profile screen was never in the review set, and the ops below
    // are the reason it could not have been: `EngineHelper.sendQuery`
    // throws on the bare `ack` the mock hands an unknown op, so every
    // un-canned QUERY here rendered its section as an empty state — a
    // profile photographed as "no posts, no ratings, no reputation" while
    // the screen's real layout never appeared in a single artifact.
    'profile.get': <String, Object?>{'success': true, 'name': profileName},
    'post.shelf': <String, Object?>{'posts': shelf ?? <Object>[]},
    'friendship.list': <String, Object?>{'friendships': <Object>[]},
    'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
    // One trusted label, because `_PersonFlagsSection` renders NOTHING
    // when both sides are empty — the badge (and the tier it wears) is
    // otherwise invisible to every pass.
    // The peer profile's standing triad (identity_state_section) reads
    // the identity status once per pubkey; an unanswered op would hang
    // the section and the 'I know this person' verb with it.
    'moderation.identityStatus': <String, Object?>{
      'compromised': false,
      'continues': false,
      'succeededBy': '',
    },
    'moderation.personFlags': <String, Object?>{
      'trusted': <Object?>[
        <String, Object?>{
          'Namespace': 'appreciation',
          'Value': 'careful',
          'Reason': 'keys with photos and says out loud when unsure',
          'LabelerPubkey': _selfPubkey,
          'flaggerTrust': 1.0,
        },
      ],
      'untrusted': <Object>[],
    },
    'moderation.networkContext': <String, Object?>{
      'pubkey': _authorPubkey,
      'firstSeen': 1700000000,
      'followers': <Object?>[
        <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
      ],
      'vouchers': <Object?>[
        <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
      ],
      'observedAttestationCount': 2,
      'trustedAttestationCount': 1,
      'trustedAttesters': <Object?>[
        <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
      ],
      'reports': <Object?>[
        <String, Object?>{
          'label': _connectedReportLabel(),
          'trusted': true,
          'agreeVoters': <Object?>[
            <String, Object?>{'pubkey': _selfPubkey, 'distance': 1},
          ],
          'disagreeVoters': <Object?>[
            <String, Object?>{'pubkey': _namelessPubkey, 'distance': 2},
          ],
        },
      ],
      'listCitations': <Object?>[
        <String, Object?>{
          'author': _selfPubkey,
          'listId': 'connected-list',
          'listName': 'Reviewed manipulation',
          'reportEventId': 'report-careful',
          'value': 'careful',
          'trustedCurator': true,
          'subscribed': true,
        },
      ],
      'listException': false,
    },
    'rating.history': <String, Object?>{'ratings': _ratingRows()},
    'rating.trustForPerson': <String, Object?>{
      'trust': <String, Object?>{
        'cultivation': 0.72,
        'identification': 0.55,
        'mycology': 0.4,
      },
    },
    // The radar's own-profile axis reads followedTrustOf (the op was
    // renamed past the friendTrustOf fixture key; the widget test suite
    // pinned the op name when it moved).
    'rating.followedTrustOf': <String, Object?>{
      'tags': <Object?>[
        <String, Object?>{'tag': 'cultivation', 'score': 0.66, 'peers': 3},
        <String, Object?>{'tag': 'mycology', 'score': 0.41, 'peers': 2},
        <String, Object?>{'tag': 'identification', 'score': 0.58, 'peers': 4},
      ],
    },
    'post.feed': <String, Object?>{'posts': posts ?? <Object>[]},
    // The boosts read (feed-integrity ticket 06): the profile's Boosts
    // section photographs the read back of the repost acts. One row, so
    // the section header and a card both render; empty fixtures answer
    // with an empty page (the section renders nothing, by design).
    'post.boosts': <String, Object?>{
      'posts': posts == null || (posts as List<Object?>).isEmpty
          ? <Object>[]
          : <Object>[posts.first],
      'hasMore': false,
    },
    // The watched-thread row on the subscription home resolves its label
    // through post.get (notification-forwarding ticket 09). Canned with
    // the feed's first row so the fixture thread id matches what the
    // provider asks for; a response naming a different post counts as
    // not-held and renders the honest fallback line instead. Empty-feed
    // fixtures answer with the default row: nothing asks for it there,
    // and `.first` on an empty list would fail the fixture build itself.
    'post.get': <String, Object?>{
      'post': (posts == null || posts.isEmpty ? _feedPosts() : posts).first,
    },
    // The thread screen (reached here through the watched-thread row):
    // its three mount reads, canned for the same reason post.get is -
    // a bare ack throws in sendQuery and retries for 40s.
    'comment.list': <String, Object?>{'comments': <Object>[]},
    'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
    'post.trendingTags': <String, Object?>{
      'tags': <Object?>[
        <String, Object?>{'tag': 'foraging', 'count': 7},
        <String, Object?>{'tag': 'cultivation', 'count': 3},
      ],
    },
    'post.tagCounts': <String, Object?>{
      'tags': <Object?>[
        <String, Object?>{'tag': 'mycology', 'count': 30},
        <String, Object?>{'tag': 'fermentation', 'count': 12},
        <String, Object?>{'tag': 'foraging', 'count': 9},
        <String, Object?>{'tag': 'cultivation', 'count': 5},
        <String, Object?>{'tag': 'identification', 'count': 4},
      ],
    },
    // The per-card and per-chrome reads. This is NOT decoration: the
    // mock answers an op it has no entry for with an `ack` only, so an
    // un-canned QUERY hangs until the 4s timeout - and riverpod then
    // RETRIES, so a request can land after the test's engine shut down
    // and error with nobody listening. That leaked zone error surfaced
    // as a late failure blamed on an unrelated earlier test (this run
    // proved it). Canning every op also makes the shots honest: the
    // cards show their loaded states, which is what is under review.
    'moderation.postLabels': <String, Object?>{
      'trusted': <Object>[],
      'untrusted': <Object>[],
      'applied': <Object>[],
      'prompt': <Object>[],
    },
    'community.list': <String, Object?>{'notes': <Object>[]},
    'post.getContext': <String, Object?>{'contexts': <Object>[]},
    'profile.fetch': <String, Object?>{'success': true},
    // Real rows by default: the bell sheet and the notification center
    // both read this one op, and a shot of a list that was never fed
    // anything judges the empty state twice while the layout that holds
    // a title, a preview, a timestamp and an unread marker goes
    // unjudged. Pass `notifications: []` for the empty state on purpose.
    'notification.list': <String, Object?>{
      'items': notes,
      'unreadCount': notes
          .where((Object n) => (n as Map<String, Object?>)['read'] == false)
          .length,
    },
    'comment.activeThreads': <String, Object?>{'threads': <Object>[]},
    'post.discoveryFeed': <String, Object?>{'posts': <Object>[]},
    // The Archive Mode want a tag slice fires when it runs out of held
    // posts. It is a COMMAND, but `sendCommand` still awaits its event
    // with a 4s timeout, so leaving it un-canned would stall the
    // backfill bar the tag-slice shot exists to capture.
    'rendezvous.wantlist.broadcast': <String, Object?>{'success': true},
    // The network map (sixth pass): the screen had no frame at all
    // because the real read is a per-person graph and the mock's bare
    // `ack` would have rendered the empty state as the design. Every
    // node state is here on purpose: one named/trusted/followed friend,
    // one trust target with no kind-0 (ticket 05's nameless fallback —
    // the artifact is HONEST about the defect until the backfill leg
    // lands), one inbox and one outbox relay so both edge colors paint,
    // and one own relay ghosted by the user's own off-verdict.
    'rendezvous.graph': <String, Object?>{
      'self': _selfPubkey,
      'people': <Object?>[
        <String, Object?>{
          'pubkey': _authorPubkey,
          'name': _authorName,
          'followed': true,
          'follower': false,
          'friend': 'accepted',
          'trust': 0.72,
          'trustFound': true,
          'trustTags': <String, Object?>{'cultivation': 0.8},
          'agreement': 0.35,
          'agreementFound': true,
        },
        <String, Object?>{
          'pubkey': _namelessPubkey,
          'name': '',
          'followed': false,
          'follower': true,
          'friend': '',
          'trust': 0.4,
          'trustFound': true,
          'trustTags': <String, Object?>{'mycology': 0.4},
          'agreement': 0.0,
          'agreementFound': false,
        },
      ],
      'relays': <Object?>[
        <String, Object?>{
          'url': 'wss://hyfae-relay.example/',
          'kind': 'inbox',
          'users': <String>[_authorPubkey],
        },
        <String, Object?>{
          'url': 'wss://shared-relay.example',
          'kind': 'outbox',
          'users': <String>[_authorPubkey, _namelessPubkey],
        },
      ],
      'selfRelays': <Object?>[
        <String, Object?>{
          'url': 'wss://seed.hyfae.example',
          'kind': 'general',
          'disabled': true,
        },
      ],
    },
    // One held article, for the wiki-teaser row wherever it renders (the
    // All slice, the cold-start empty state - Home shows posts only).
    'wiki.trending': <String, Object?>{
      'articles': <Object?>[
        <String, Object?>{
          'authorPubkey': _authorPubkey,
          'dTag': 'substrate-pasteurization',
          'wotScore': 2.4,
          'revision': <String, Object?>{
            'id': 'rev-1',
            'dTag': 'substrate-pasteurization',
            'title': 'Substrate pasteurization',
            'content':
                'Pasteurized straw: hold at 60-80 C, never boil '
                'it - the sugars caramelize and invite contaminants.',
            'tags': <String>['cultivation'],
            'authorPubkey': _authorPubkey,
            'createdAt': 1770000000,
            'forkOf': '',
            'rawEvent': '',
          },
        },
      ],
    },
  };
}

List<Object> _feedPosts() => <Object>[
  _postRow(
    'p1',
    'First oyster pins on the coffee-ground block this '
        'morning. Four days from soak, right on schedule.',
    <String>['cultivation'],
  ),
  _postRow(
    'p2',
    'Reminder that spore prints beat guesswork: one foil, '
        'one cap, twelve hours, and the color is data.',
    <String>['identification'],
  ),
  _postRow(
    'p3',
    'The lactarius latex question again — does the slow '
        'yellowing track substrate or age? Field notes welcome.',
    <String>['mycology', 'identification'],
  ),
  _postRow(
    'p4',
    'Tried the modified pasteurized straw tek with lime '
        'instead of heat. Blocks colonized two days faster.',
    <String>['cultivation'],
  ),
  _postRow(
    'p5',
    'Found a chicken of the woods on a wounded oak. '
        'Photographed, left two-thirds, logged the tree for next year.',
    <String>['foraging'],
  ),
  _postRow(
    'p6',
    'Fermenting surplus king oysters in brine with smoked '
        'paprika. Week two report coming.',
    <String>['fermentation'],
  ),
  _postRow(
    'p7',
    'A caution: Galerina margins look friendly in photos. '
        'Do not key anything out from a screen.',
    <String>['identification'],
  ),
  _postRow(
    'p8',
    'My substrate moisture rule of thumb: a squeezed '
        'handful should drip two or three times, not stream.',
    <String>['cultivation', 'mycology'],
  ),
  _postRow(
    'p9',
    'The local myco club swapped cultures at the meet — '
        'eleven strains changed hands, all labeled, all legal.',
    <String>['mycology'],
  ),
  _postRow(
    'p10',
    'Dried the lion’s mane harvest. Sliced thin, low and '
        'slow, and the crisped edges are the best part.',
    <String>['foraging'],
  ),
];

/// One first-person rating row (`rating.history`).
///
/// `agreement` is the compass's x axis: negative means the viewer
/// disagreed, which is the ONLY thing that makes a row appear on the
/// Corrections tab (it filters `agreement < 0` in Dart). `quality` is the
/// y axis and the number the profile's expertise cloud averages per tag.
Map<String, Object?> _ratingRow({
  required String postId,
  required double agreement,
  required double quality,
  required List<String> tags,
  required String excerpt,
  required int hoursAgo,
  String authorPubkey = _authorPubkey,
  String source = 'compass',
}) => <String, Object?>{
  'postId': postId,
  'authorPubkey': authorPubkey,
  'agreement': agreement,
  'quality': quality,
  'createdAt': DateTime.now().millisecondsSinceEpoch ~/ 3600000 - hoursAgo,
  'excerpt': excerpt,
  'tags': tags,
  'source': source,
};

/// The viewer's own rating history, which is what BOTH deferred tabs read.
///
/// Mixed on purpose, and each spread matters: two disagreements (the
/// Corrections list needs rows, and one of them carries two tags so the
/// tag row wraps), three agreements of differing quality so the expertise
/// cloud has a ranking to render rather than five identical chips, and
/// ages across hours and days so the timestamps exercise more than one
/// bucket. The mock cannot filter by `person`, so every row is the viewed
/// author's — which keeps the person profile's cloud honest (the same rows
/// ARE that author's ratings there) and only over-reaches on the own
/// profile, where first-person history is legitimately anybody's.
List<Object> _ratingRows() => <Object>[
  _ratingRow(
    postId: 'p1',
    agreement: -0.45,
    quality: 0.3,
    tags: <String>['cultivation'],
    excerpt:
        'First oyster pins on the coffee-ground block this morning. '
        'Four days from soak, right on schedule.',
    hoursAgo: 5,
  ),
  _ratingRow(
    postId: 'p8',
    agreement: -0.15,
    quality: 0.55,
    tags: <String>['cultivation', 'mycology'],
    excerpt:
        'My substrate moisture rule of thumb: a squeezed handful should '
        'drip two or three times, not stream.',
    hoursAgo: 26,
  ),
  _ratingRow(
    postId: 'p2',
    agreement: 0.8,
    quality: 0.9,
    tags: <String>['identification'],
    excerpt:
        'Reminder that spore prints beat guesswork: one foil, one cap, '
        'twelve hours, and the color is data.',
    hoursAgo: 51,
  ),
  _ratingRow(
    postId: 'p5',
    agreement: 0.35,
    quality: 0.68,
    tags: <String>['foraging', 'identification'],
    excerpt:
        'Found a chicken of the woods on a wounded oak. Photographed, '
        'left two-thirds, logged the tree for next year.',
    hoursAgo: 74,
  ),
  _ratingRow(
    postId: 'p9',
    agreement: 0.1,
    quality: 0.78,
    tags: <String>['mycology'],
    excerpt:
        'The local myco club swapped cultures at the meet — eleven '
        'strains changed hands, all labeled, all legal.',
    hoursAgo: 122,
  ),
];

/// The same page, authored by someone else.
///
/// The mock answers `post.feed` with whatever page it was handed and
/// ignores the `authors` filter, so an own-profile shot fed the ordinary
/// feed photographs OTHER people's posts under "your posts" — and the one
/// thing a reviewer could conclude from that PNG is that the profile does
/// not scope to its author. The fixture IS the filter here (same rule as
/// [_taggedPage] for the tag slice).
List<Object> _authorPage(String author) => <Object>[
  for (final Object row in _feedPosts()) _withAuthor(row, author),
];

Object _withAuthor(Object row, String pubkey) {
  final Map<String, Object?> copy = Map<String, Object?>.of(
    row as Map<String, Object?>,
  );
  final Map<String, Object?> note = Map<String, Object?>.of(
    copy['note']! as Map<String, Object?>,
  );
  final Map<String, Object?> author = Map<String, Object?>.of(
    note['Author']! as Map<String, Object?>,
  );
  final Map<String, Object?> node = Map<String, Object?>.of(
    author['Node']! as Map<String, Object?>,
  );
  node['Pubkey'] = pubkey;
  // Self has never set a kind-0 in this fixture, so the self page keeps
  // the hex-head display form the screen falls back to — that fallback is
  // itself part of what the own-profile shot judges.
  if (pubkey != _selfPubkey) node['Name'] = _authorName;
  author['Node'] = node;
  note['Author'] = author;
  copy['note'] = note;
  return copy;
}

/// Notification rows for the bell sheet and the center.
///
/// Four kinds, not four copies: three that carry a preview line (a
/// comment, a rating, a mention) and one that does not (a friend
/// request), one already read so the read styling and the unread
/// marker are BOTH in the frame, and ages spread across minutes, hours
/// and days so the timestamp formatting is exercised rather than the
/// one bucket the fixture happened to pick.
List<Object> _notificationItems() => <Object>[
  _notificationRow(
    id: 'n1',
    type: 'post.commented',
    secondsAgo: 40 * 60,
    payload: <String, Object?>{
      'rootId': 'p1',
      'excerpt':
          'Two days longer than I would have guessed. Do you mist twice a day?',
    },
  ),
  _notificationRow(
    id: 'n2',
    type: 'post.rated',
    secondsAgo: 3 * 60 * 60,
    // The API clamps quality to [0,1]; the fixture once carried 4.2,
    // which photographed the raw fraction out of its domain as "quality
    // 4.2" and hid the real formatting behavior.
    payload: <String, Object?>{'postId': 'p4', 'quality': 0.42},
  ),
  _notificationRow(
    id: 'n3',
    type: 'post.mentioned',
    secondsAgo: 2 * 24 * 60 * 60,
    payload: <String, Object?>{
      'postId': 'p8',
      'onPostId': 'p1',
      'by': _authorPubkey,
      'excerpt': 'the moisture rule here matches my blocks exactly',
    },
  ),
  _notificationRow(
    // ADR 0050 retired friendships; the harness kept seeding the retired
    // type, and the center's honest default case printed the raw
    // `friendship.friendship.request.received` wire name back — an event
    // the network can no longer produce, photographed as app copy. The
    // retired row's slot now carries a type the network still emits.
    id: 'n4',
    type: 'post.commented',
    secondsAgo: 6 * 24 * 60 * 60,
    payload: <String, Object?>{
      'rootId': 'p2',
      'excerpt': 'Checked the block after the cold snap — pins are fine.',
    },
    read: true,
  ),
];

Map<String, Object?> _notificationRow({
  required String id,
  required String type,
  required Map<String, Object?> payload,
  required int secondsAgo,
  bool read = false,
}) => <String, Object?>{
  'id': id,
  'module': type.split('.').first,
  'type': type,
  'payload': payload,
  'createdAt': DateTime.now().millisecondsSinceEpoch ~/ 1000 - secondsAgo,
  'read': read,
};

/// Renders the boundary to a PNG on disk. pixelRatio 2 keeps the shots
/// legible when reviewed zoomed to real size.
Future<void> _capture(WidgetTester tester, String name) async {
  // Every shot pays this: a PNG of an overflowing layout is a photo of
  // a bug, and the review pass would have to notice it in the stripes.
  // Overflow and uncaught provider errors arrive as pending exceptions
  // on the tester, so they are asserted here, once, for every surface.
  final Object? pending = tester.takeException();
  expect(pending, isNull, reason: 'layout/framework error before $name');
  await tester.pump();
  final RenderRepaintBoundary boundary = tester
      .renderObject<RenderRepaintBoundary>(find.byKey(_shotRootKey));
  assert(!boundary.debugNeedsPaint, 'capture before paint settled: $name');
  final ui.Image image = await boundary.toImage(pixelRatio: 2);
  final ByteData? bytes = await image.toByteData(
    format: ui.ImageByteFormat.png,
  );
  final Directory dir = Directory('.screenshots');
  if (!dir.existsSync()) {
    dir.createSync(recursive: true);
  }
  File(
    '${dir.path}/$name.png',
  ).writeAsBytesSync(bytes!.buffer.asUint8List(), flush: true);
  // The absolute path so a run from any cwd reports where the shots
  // landed — the reviewer should not have to guess.
  // ignore: avoid_print
  print('screenshot: ${dir.absolute.path}/$name.png');
}

/// Bounded settling, deliberately NOT pumpAndSettle: on the desktop
/// embed the live window can keep scheduling frames, and pumpAndSettle
/// then burns its ten-minute timeout and fails the run. A few timed
/// pumps let the engine's async responses land and the entrance
/// animations finish — that is all a screenshot needs.
Future<void> _settle(WidgetTester tester) async {
  await tester.pump(const Duration(milliseconds: 400));
  await tester.pump(const Duration(seconds: 1));
  await tester.pump(const Duration(seconds: 1));
}

/// The bottom edge of whatever chrome is painted OVER the scrolling content:
/// an app bar and a tab strip, whichever of them reaches lower.
///
/// The frame is not the reader. `profile_person_flags.png` passed the old
/// viewport check and still arrived with its subject — the "careful" verdict
/// badge, the whole point of that frame — flush against the tab strip's
/// hairline and merging into it, because the strip is pinned over a scroll
/// view that scrolls to y=0 and `ensureVisible` aims its target at that
/// viewport's top edge. "Inside the viewport" was true and "readable" was
/// false: the lying artifact again, one layer up.
double _stickyBottom(WidgetTester tester) {
  double bottom = 0;
  for (final Finder chrome in <Finder>[
    find.byType(AppBar),
    find.byType(TabBar),
  ]) {
    for (int i = 0; i < chrome.evaluate().length; i++) {
      final Rect r = tester.getRect(chrome.at(i));
      if (r.bottom > bottom) {
        bottom = r.bottom;
      }
    }
  }
  return bottom;
}

/// Scrolls [target] into the built tree and then into the viewport, and FAILS
/// if it did not land where a reader can see it in the frame about to be
/// captured.
///
/// Three separate problems, and the harness conflated them one at a time:
///
/// * A lazy list never BUILDS what is below the fold, so `find.text` finds
///   nothing at all — `ensureVisible` then throws `Bad state: No element`
///   rather than scrolling (this is what the profile-editor shot hit: the
///   settings row exists in the product, three list items below the fold).
///   `scrollUntilVisible` is what actually reaches it.
/// * Once built, a finder still only proves a widget EXISTS. The first
///   version of the action-stack shot dragged a fixed distance, landed past
///   the buttons, and wrote `profile_person_actions.png` over a picture of
///   post cards — every assertion green, because the buttons were there,
///   offstage. So visibility is measured as a RECT inside the viewport.
/// * A rect inside the viewport is still not "seen", because pinned chrome
///   paints OVER the scroll view — see [_stickyBottom]. Two tiers follow:
///   clear of the chrome is ASSERTED, a margin is asked for and printed when
///   the list has no scroll left to give (demanding the margin fails a test
///   whose artifact is fine, which is a worse instrument than one that says
///   what it could not get).
///
/// Each of the three looked finished when it was written. A passing find is
/// not a legible artifact; neither is a passing rect. Every shot of something
/// below the fold goes through this.
Future<void> _showAndExpectOnScreen(WidgetTester tester, Finder target) async {
  if (target.evaluate().isEmpty) {
    await tester.scrollUntilVisible(
      target,
      200,
      scrollable: find.byType(Scrollable).first, // the outermost list on screen
    );
  }
  await tester.ensureVisible(target);
  await _settle(tester);

  // `ensureVisible` puts the target at the TOP of the scroll viewport, which
  // on these screens is exactly where the pinned chrome ends — so the subject
  // arrives FLUSH against the tab strip's hairline and merges with it in the
  // raster (measured: `subject careful: y=104..120, chrome ends y=104`), and
  // one row further down the same page arrived 4px UNDER it. Legally inside
  // the frame, unreadably cropped-looking either way.
  //
  // Two tiers, because they are not the same claim:
  // * HARD — nothing of the subject may sit under the chrome. That is a real
  //   unreadable artifact, in the raster and in the product.
  // * BEST EFFORT — a margin so the subject reads as a thing and not as part
  //   of the bar. When the list has no more scroll to give, the margin is
  //   unobtainable, and an assertion that demands it fails a test whose
  //   artifact is fine. So it is printed, not asserted.
  //
  // The nudge moves the TARGET'S OWN scroll position, not
  // `find.byType(Scrollable).first`: a profile page is a TabBarView, so there
  // are several scrollables and `.first` is whichever the tree happens to
  // reach first. The first version of this dragged that one, the subject did
  // not move 4px, and the failure looked like a product bug rather than a
  // wrong-widget bug.
  const double margin = 12;
  double chrome = _stickyBottom(tester);
  Rect box = tester.getRect(target);
  if (box.top < chrome + margin) {
    final double delta = chrome + margin - box.top;
    final ScrollableState subjectScroll = tester.state(
      find.ancestor(of: target, matching: find.byType(Scrollable)).first,
    );
    final double before = subjectScroll.position.pixels;
    // BACK toward the top, i.e. pixels DECREASE. The first version added the
    // delta and the subject moved from y=104 to y=92 — further under the bar —
    // because scrolling forward moves content up, which is the opposite of
    // making room above it. A sign error in a harness reads as a product bug:
    // the assertion below correctly reported "the subject is under the chrome"
    // about damage this very line had just done.
    subjectScroll.position.jumpTo(math.max(0, before - delta));
    await _settle(tester);
    chrome = _stickyBottom(tester);
    box = tester.getRect(target);
    // ignore: avoid_print
    print(
      '  gave the subject ${delta.toStringAsFixed(0)}px of air '
      '(scroll ${before.toStringAsFixed(0)} -> '
      '${subjectScroll.position.pixels.toStringAsFixed(0)} of '
      '${subjectScroll.position.maxScrollExtent.toStringAsFixed(0)})',
    );
  }

  final double height =
      tester.view.physicalSize.height / tester.view.devicePixelRatio;
  // ignore: avoid_print
  print(
    '  subject ${_describe(target)}: y=${box.top.toStringAsFixed(0)}..'
    '${box.bottom.toStringAsFixed(0)}, chrome ends y=${chrome.toStringAsFixed(0)}'
    '${box.top < chrome + margin ? ' [no air: at the end of the list]' : ''}, '
    'frame ends y=${height.toStringAsFixed(0)}',
  );
  expect(
    box.top >= chrome && box.bottom < height,
    isTrue,
    reason:
        '$target must be inside the captured viewport AND not under the '
        'pinned app bar / tab strip (chrome ends at y=${chrome.toStringAsFixed(0)}, '
        'the subject starts at y=${box.top.toStringAsFixed(0)}), or this PNG '
        'is another artifact of the thing beside it',
  );
}

/// A short human name for a finder, for the placement line above. Finder's
/// `toString` is a multi-line dump ("Found 1 widget with text \"careful\": [
/// ... ]"), so the label is the quoted text if there is one, else the first
/// line — and always one line, because a wrapped placement line is a
/// placement line a grep misses, which is how this one got read as absent.
String _describe(Finder target) {
  final String s = target.toString();
  final RegExpMatch? m = RegExp(
    r'text ["\x27]([^"\x27]+)["\x27]',
  ).firstMatch(s);
  final String label = m?.group(1) ?? s.split('\n').first;
  return label.length > 40 ? '${label.substring(0, 40)}…' : label;
}

/// Closes whatever sheet or pushed screen is on top. NOT `pageBack`:
/// that helper looks for a back BUTTON (Cupertino chrome) and a modal
/// bottom sheet has none, so it fails the test instead of popping.
Future<void> _popTop(WidgetTester tester) async {
  tester.state<NavigatorState>(find.byType(Navigator).first).pop();
  await _settle(tester);
}

/// The page a tag slice would actually receive: every post carries [tag],
/// and the posts stay distinct.
///
/// The mock answers `post.feed` with whatever page it was handed and
/// ignores the tags in the request, so a slice shot fed the whole feed
/// photographs untagged posts and reads as "the slice does not filter"
/// - a claim this PNG can neither support nor refute (whether the tag
/// rides the request is a wire question, pinned by
/// tag_feed_rank_wire_test.dart). What the PNG CAN show is what a
/// filtered page looks like, so the fixture IS one: the tag added to
/// every row, each row keeping its own body and its own other tags (a
/// slice's posts may carry several tags; that is normal).
///
/// Whole page rather than the three posts that happen to carry the tag:
/// a feed that fits on one screen cannot scroll, and the slice's backfill
/// want fires from the SCROLL listener - the first run of that test
/// measured `maxScrollExtent == 0`, so no want, no bar, no artifact.
/// Duplicating the short page instead would have overflowed the list
/// while photographing the same post three times, which judges nothing.
List<Object> _taggedPage(String tag) => <Object>[
  for (final Object row in _feedPosts()) _withTag(row, tag),
];

Object _withTag(Object row, String tag) {
  final Map<String, Object?> copy = Map<String, Object?>.of(
    row as Map<String, Object?>,
  );
  final Map<String, Object?> note = Map<String, Object?>.of(
    copy['note']! as Map<String, Object?>,
  );
  final List<Object?> tags = List<Object?>.of(note['Tags']! as List<Object?>);
  if (!tags.contains(tag)) tags.add(tag);
  note['Tags'] = tags;
  copy['note'] = note;
  return copy;
}

/// The trust-breakdown sheet's fixture ("Why this score"): the exact
/// fan-in split behind the card's 0.67 on #mycology.
///
/// Every state of the map is chosen, not defaulted: the viewer's own
/// direct ratings (so the direct you-author edge draws), one FRIEND
/// with a loud supportive voice (the thick green support edge) and one
/// thin-trust reporter whose negative report arrives nearly muted (the
/// red edge at floor width) - the three edge stories the legend has to
/// explain, in one frame. An unexplained fixture would photograph the
/// sentence states instead of the map, the same lie as an empty-state
/// profile shot.
Map<String, Object?> _trustBreakdownFixture() {
  return <String, Object?>{
    'tags': <String, Object?>{
      'mycology': <String, Object?>{
        'explained': true,
        'ownR': 0.6,
        'ownW': 0.2,
        'peers': <Object?>[
          <String, Object?>{
            'pubkey':
                '22c8b3a6f42e5d0a9b7c3e1f5d8a204c6e9b7a3f1d5c8e0b2a4f6d8c0e1a3b57',
            'friend': true,
            'trustP': 0.8,
            'trustU': 0.12,
            'reportedR': 3.0,
            'reportedW': 0.4,
            'discountedR': 2.2,
            'discountedW': 0.3,
          },
          <String, Object?>{
            'pubkey': _namelessPubkey,
            'friend': false,
            'trustP': 0.3,
            'trustU': 0.5,
            'reportedR': 1.0,
            'reportedW': 2.0,
            'discountedR': 0.05,
            'discountedW': 0.4,
          },
        ],
        // own + the two discounted rows - the map's total must be the
        // sum it claims to decompose (the fused-for-person number the
        // card shows cannot disagree with the fan-in one layer down).
        'fusedR': 2.85,
        'fusedW': 0.9,
        'fusedP': 0.67,
        'fusedU': 0.35,
      },
    },
  };
}

/// A post row with the card-side trust overlay attached: `authorTrust`
/// rides the flat engagement siblings on the feed row, the trust axis
/// that wakes the card's "Why this score" entry (post_serializer.dart).
Map<String, Object?> _withAuthorTrust(Object row, Map<String, Object?> trust) {
  final Map<String, Object?> copy = Map<String, Object?>.of(
    row as Map<String, Object?>,
  );
  copy['authorTrust'] = trust;
  return copy;
}

/// Response overrides any trust-breakdown shot needs.
///
/// The two sides of the feature live on two wires: the card reads
/// `authorTrust` off the post row itself (so the first card carries
/// one), and the map reads the breakdown op. `profile.get` is ANSWERED
/// but nameless: one op answers every pubkey, so a canned name would
/// hang the same person twice on the fan - the 8-hex fallback is what
/// the network map already photographs as the honest unresolved state.
Map<String, Map<String, Object?>> _trustBreakdownResponses() {
  // The home feed the shot drives renders the mycology slice; the
  // author-trust map hangs off a post that slice actually shows (p9),
  // not the fixture list's head — a card the feed never renders cannot
  // carry the sheet entry.
  final List<Object> rows = _feedPosts();
  final int p9 = rows.indexWhere(
    (Object row) =>
        ((row as Map<String, Object?>)['note'] as Map<String, Object?>)['ID']
            .toString() ==
        'p9',
  );
  final Map<String, Object?> first = _withAuthorTrust(
    rows[p9],
    <String, Object?>{'mycology': 0.8},
  );
  return <String, Map<String, Object?>>{
    'profile.get': <String, Object?>{'success': true, 'name': ''},
    'rating.trustBreakdown': _trustBreakdownFixture(),
    'post.feed': <String, Object?>{
      'posts': <Object>[first, ...rows.skip(1)],
    },
    // The post SCREEN the shot opens through: three reads on mount
    // (twitter_post_screen.dart's fetch). Uncanned is not an option -
    // the mock's bare ack throws in sendQuery, the provider layer then
    // retries for 40s, and the leaked zone error lands on an unrelated
    // test (this harness's own preamble records that exact trap).
    'post.get': <String, Object?>{'post': first},
    'comment.list': <String, Object?>{'comments': <Object>[]},
    'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
  };
}

Future<void> _pumpFeed(
  WidgetTester tester, {
  Map<String, Object> prefs = const <String, Object>{},
  bool empty = false,
  List<Object>? notifications,
  List<String>? sentOps,
  List<Object>? posts,
  List<String> follows = const <String>[],
  String profileName = _authorName,
  List<Object>? shelf,
  Map<String, Map<String, Object?>>? responseOverrides,
  List<Map<String, Object?>> noticeSubscriptions =
      const <Map<String, Object?>>[],
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    // Deterministic shots: English copy regardless of the machine's
    // system locale (Czech shots override through [prefs]).
    'app_locale_preference': 'en',
    ...prefs,
  });
  await tester.binding.setSurfaceSize(const Size(390, 844));
  final Map<String, Map<String, Object?>> responses = _responses(
    posts: empty ? <Object>[] : (posts ?? _feedPosts()),
    notifications: notifications,
    follows: follows,
    profileName: profileName,
    shelf: shelf,
  );
  responseOverrides?.forEach((String op, Map<String, Object?> payload) {
    responses[op] = payload;
  });
  await pumpLocalizedApp(
    tester,
    const FeedScreen(),
    responses: responses,
    appTheme: true,
    onSend: (EngineRequest request) =>
        sentOps?.add('${request.module}.${request.operation}'),
    outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    noticeSubscriptions: noticeSubscriptions,
  );
  await _settle(tester);
}

Future<void> _pumpConnected(
  WidgetTester tester,
  Widget home, {
  Size size = const Size(780, 1688),
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    'app_locale_preference': 'en',
  });
  await tester.binding.setSurfaceSize(size);
  final responses = <String, Map<String, Object?>>{
    ..._responses(),
    ..._connectedResponses(),
  };
  await pumpLocalizedApp(
    tester,
    home,
    responses: responses,
    appTheme: true,
    outerWrap: (app) => RepaintBoundary(key: _shotRootKey, child: app),
  );
  await _settle(tester);
}

/// The rail's selected chip must be READABLE, not merely present.
///
/// `tag_slice_cs.png` showed the chip clipped at the screen's left edge:
/// "cultivation" with the `#` and half the border off-screen. Every
/// finder in this file passed — the widget is there and laid out, it is
/// just positioned partly outside the viewport, which is precisely the
/// class of thing a passing test cannot see.
void _expectTagChipReadable(WidgetTester tester, String label) {
  final Finder rail = find.byWidgetPredicate(
    (Widget w) => w.runtimeType.toString() == '_TagRail',
  );
  // The state first, because it is the cause: the rail is a scroll view
  // and its offset outlives a rebuild. Measured, not inferred from the
  // PNG - and measured here rather than by eye because the first version
  // of this check asserted `chip.left >= 0`, which PASSED on the shot
  // where the `#` was visibly cut: the label's box sat a couple of
  // pixels inside the edge while its first glyph did not.
  final double offset = tester
      .state<ScrollableState>(
        find.descendant(of: rail, matching: find.byType(Scrollable)).first,
      )
      .position
      .pixels;
  expect(
    offset,
    0.0,
    reason:
        'opening a slice inserts the chip that NAMES the tag at the '
        "rail's head, so the rail must start at its head; an inherited "
        'offset pushes the identity affordance off screen',
  );
  final Rect chip = tester.getRect(
    find.descendant(of: rail, matching: find.text(label)),
  );
  expect(
    chip.left,
    greaterThan(tester.getRect(rail).left),
    reason:
        '$label is the rail\'s identity chip; clipped at the left edge '
        'it stops naming the slice and reads as a partial word',
  );
}

/// Every tab label on screen must be drawn WHOLE, in the face the theme names.
///
/// This gate lives here, on the embed, and cannot live in `test/`: a widget
/// test cannot see text metrics at all. `flutter test` renders every glyph as
/// the 1em Ahem square — `TextStyle(fontFamily: 'Inter')` measures 60.0px for
/// "Posts" there, exactly what no family measures — and Flutter 3.35 ships no
/// `FontLoader`, so the Inter TTFs the app declares cannot be registered in
/// that tier at any price. The first draft of this check WAS
/// `test/tab_label_fit_test.dart`; it printed `"Corrections" needs 132px, the
/// tab offers 88px` — Ahem arithmetic, twice the truth (the real figure is
/// 67.3), and the fix it argued for was to cut real copy to fit a fake font.
/// "Widget tests draw the fake test font" was already written down as a reason
/// to look at PNGs instead; it turns out to apply to MEASUREMENT and not just
/// to appearance, which is the stronger claim: a width assertion in `test/` is
/// not weak coverage, it is no coverage.
///
/// Two assertions, because the second was being measured in the wrong face:
///  * the style the label draws with NAMES a family. A family-less style
///    resolves silently to the embedder's fallback, and the fallback here
///    measures 8-11% NARROWER than Inter ("Corrections" 62.0 vs 67.3), so
///    measuring one reports the other — and the family-less style is itself
///    the defect: five tab strips drawing in a sixth typeface.
///  * the label's INTRINSIC width fits what the tab OFFERS. Offered is read
///    from the live constraints, not from the laid-out box: Material hands a
///    Tab's Text `maxWidth = tab - labelPadding` and the Text shrinks to that
///    ceiling, so box-against-tab is a tautology — it is what the first draft
///    meant by "a 60px label in a 60px tab", green while the PNG read
///    "Correction".
void _expectTabLabelsReadable(WidgetTester tester, {required String where}) {
  final Finder strip = find.byType(TabBar).first;
  final ThemeData theme = Theme.of(tester.element(strip));
  // The SELECTED style: heavier of the two (w500 over w400 at the same 12px),
  // so a destination is measured at its widest legal state.
  final TextStyle? style = theme.tabBarTheme.labelStyle;
  expect(
    style?.fontFamily,
    isNotNull,
    reason:
        'the tab labels at $where are sized by ThemeData.tabBarTheme, which '
        'must name the family they draw in — without one they draw in the '
        'embedder fallback, a different face from every other line in the app '
        'and a different width from anything the token layer measured',
  );
  final Finder tabs = find.descendant(of: strip, matching: find.byType(Tab));
  final int count = tabs.evaluate().length;
  expect(count, greaterThan(0), reason: 'no tab strip on screen at $where');
  for (int i = 0; i < count; i++) {
    final Tab tab = tester.widget<Tab>(tabs.at(i));
    final String? label = tab.text;
    if (label == null) continue; // icon-only tab — nothing here to fit
    final Finder glyphs = find
        .descendant(of: tabs.at(i), matching: find.byType(Text))
        .first;
    final double offered = tester
        .renderObject<RenderBox>(glyphs)
        .constraints
        .maxWidth;
    final TextPainter tp = TextPainter(
      text: TextSpan(text: label, style: style),
      textDirection: TextDirection.ltr,
    )..layout();
    // ignore: avoid_print
    print(
      '  [$where] "$label" needs ${tp.width.toStringAsFixed(1)}px, the tab '
      'offers ${offered.toStringAsFixed(1)}px '
      '(${(offered - tp.width).toStringAsFixed(1)} spare)',
    );
    expect(
      tp.width,
      lessThanOrEqualTo(offered),
      reason:
          '"$label" is ${(tp.width - offered).toStringAsFixed(1)}px wider '
          'than its tab at $where, so the strip paints a clipped destination '
          'name — mid-word, with no ellipsis to admit it, under a selection '
          'indicator painted into the same clipped space',
    );
  }
}

/// The first-run tour (user-testing ticket 06), mounted the way `app.dart`
/// mounts it on a first run.
///
/// This is the one surface whose entire content is a display-size heading plus
/// one sentence, so it is where the longer locale is BOTH longest and largest —
/// and it is a claim `test/` cannot make: a widget test draws every glyph as the
/// 1em Ahem square, so a fit assertion there is arithmetic in a fake font
/// ([_expectTabLabelsReadable] records what that cost once, on copy that was then
/// trimmed to fit a face nobody ships).
Future<void> _pumpTour(
  WidgetTester tester, {
  required String locale,
  Size size = const Size(390, 844),
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    'app_locale_preference': locale,
  });
  await tester.binding.setSurfaceSize(size);
  await pumpLocalizedApp(
    tester,
    const FirstRunTour(),
    // The last page opens the standing interest picker, whose options come from
    // these two reads. Answered rather than empty: a shot of a blank
    // questionnaire reviews the fixture, not the page.
    responses: <String, Map<String, Object?>>{
      'post.trendingTags': <String, Object?>{
        'tags': <Object?>[
          <String, Object?>{'tag': 'mycology', 'count': 4},
        ],
      },
      'post.tagCounts': <String, Object?>{
        'tags': <Object?>[
          <String, Object?>{'tag': 'fermentation', 'count': 12},
          <String, Object?>{'tag': 'mycology', 'count': 30},
        ],
      },
    },
    appTheme: true,
    outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
  );
  await _settle(tester);
}

/// The page's primary action, inside the frame.
///
/// On every other surface in this file "nothing overflowed" would be the same
/// assertion, because a list row that does not fit throws and [_capture] fails on
/// the pending exception. The tour's body is a `SingleChildScrollView`: it
/// absorbs an over-tall column into a scrollable one, paints nothing ugly, and
/// leaves "Continue" below the fold on a phone that does not scroll by itself. So
/// the button's rect is measured, per page, rather than inferred from the absence
/// of an error.
void _expectActionOnScreen(
  WidgetTester tester,
  Size frame, {
  required String where,
}) {
  final Rect action = tester.getRect(find.byType(FilledButton));
  expect(
    action.bottom,
    lessThanOrEqualTo(frame.height),
    reason:
        'the tour\'s primary action is below the fold at $where — a tour whose '
        'Continue button needs a scroll nobody asked for is a tour that ends at '
        'page one for whoever does not scroll',
  );
  expect(
    action.right,
    lessThanOrEqualTo(frame.width),
    reason: 'the action is cut off at the right edge at $where',
  );
}

/// Captures the tour page by page and stops on the last one.
///
/// The `find` before every capture is the part that matters: a shot of the wrong
/// page is a PNG of something else with a filename claiming this one, which is
/// the failure this file has already been bitten by once (the action-stack shot
/// that photographed post cards).
Future<void> _captureTourPages(
  WidgetTester tester, {
  required AppLocalizations l10n,
  required Size frame,
  required String suffix,
}) async {
  const List<String> names = <String>['network', 'compass', 'tags'];
  final List<String> titles = <String>[
    l10n.firstRunTourNetworkTitle,
    l10n.firstRunTourCompassTitle,
    l10n.firstRunTourTagsTitle,
  ];
  for (int page = 0; page < titles.length; page++) {
    expect(
      find.text(titles[page]),
      findsOneWidget,
      reason:
          'tour page ${page + 1} must be the one on screen before it is '
          'captured',
    );
    _expectActionOnScreen(tester, frame, where: '$suffix page ${page + 1}');
    await _capture(tester, 'tour_${names[page]}$suffix');
    if (page == titles.length - 1) return;
    await tester.tap(find.text(l10n.firstRunTourNext));
    await _settle(tester);
  }
}

/// One session's worth of failures in the diagnostics buffer (ticket 07): a
/// sample across the kinds the screen can receive from the client side. Both
/// locale shots seed through this so each photographs the same six entries
/// (the store is a process-global singleton and every testWidgets here
/// reuses one process).
Future<void> _seedDiagnosticsBuffer() async {
  await DiagnosticsStore.instance.reset();
  DiagnosticsStore.instance
    ..recordBootError(
      stage: 'identity',
      message: 'no account key on this device',
    )
    ..recordOpTimeout(
      module: 'post',
      operation: 'getFeed',
      message: 'no response within 4s',
      latencyMs: 4005,
    )
    ..recordOpError(
      module: 'wiki',
      operation: 'getPage',
      message: 'page fetch failed: relay closed the connection',
      latencyMs: 2310,
    )
    ..recordOpNoData(
      module: 'profile',
      operation: 'getOwn',
      message: 'profile.getOwn answered with no data (type: ack)',
    )
    ..recordOpRefused(
      module: 'dm',
      operation: 'send',
      message: 'engine refused request (send status: 1)',
    )
    ..recordRenderError(
      message: 'FormatException: Unexpected character (at offset 12)',
      detail: 'FormatException',
    );
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('quote post: source preview', (tester) async {
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: Center(
          child: Padding(
            padding: EdgeInsets.all(HyfaeTokens.space4),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[QuotedPostBlock(quoteId: 'source')],
            ),
          ),
        ),
      ),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: <String, Map<String, Object?>>{
        'post.get': <String, Object?>{
          'post': <String, Object?>{
            'note': <String, Object?>{
              'ID': 'source',
              'Content':
                  'The original paragraph, embedded below the commentary.',
              'Timestamp': '2026-11-14T10:00:00Z',
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': 'a' * 64, 'Name': 'Alice'},
              },
            },
          },
        },
      },
      // The unavailable target has its widget regression in
      // test/quote_post_test.dart; this artifact shows the loaded source.
    );
    await _settle(tester);
    await _capture(tester, 'quote_source');
  });

  testWidgets('drawer: identity, saved, tags; then the saved screen', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      // One pinned tag so the subscription home has a subscribed row,
      // and notice subscriptions carrying both fetch-plan states plus a
      // watched thread (notification-forwarding ticket 09): the home
      // shows state, so the fixture must hold state.
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology'],
      },
      noticeSubscriptions: <Map<String, Object?>>[
        <String, Object?>{'kind': 'exact-tag-notice', 'value': 'mycology'},
        <String, Object?>{'kind': 'exact-tag-notice', 'value': 'fermentation'},
        <String, Object?>{'kind': 'thread-content', 'value': 'p1'},
      ],
      responseOverrides: <String, Map<String, Object?>>{
        // The drawer reads the tag census inline and the saved list.
        'post.tagCounts': <String, Object?>{
          'tags': <Object>[
            <String, Object?>{'tag': 'mycology', 'count': 12},
            <String, Object?>{'tag': 'fermentation', 'count': 7},
            <String, Object?>{'tag': 'kilning', 'count': 3},
          ],
        },
        'post.savedList': <String, Object?>{
          'notes': <Object>[
            <String, Object?>{
              'ID': 'saved1',
              'Content': 'a post the reader kept',
              'Kind': 1,
              'Timestamp': '2026-11-01T12:00:00Z',
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': _selfPubkey},
              },
            },
          ],
        },
        'post.pinState': <String, Object?>{'saved': false, 'evidence': false},
      },
    );

    // The drawer: the hamburger slides the panel from the left -
    // identity header, saved, tags, then the settings entries.
    await tester.tap(find.byIcon(Icons.menu));
    await _settle(tester);
    await _showAndExpectOnScreen(tester, find.text('Saved'));
    await _capture(tester, 'drawer_open');

    // The saved screen: the custody list, rendered with the standard
    // card. The tile is tapped through its bookmark icon.
    await tester.tap(find.byIcon(Icons.bookmark_border), warnIfMissed: false);
    await _settle(tester);
    await _showAndExpectOnScreen(tester, find.text('a post the reader kept'));
    await _capture(tester, 'saved_screen');
    await _popTop(tester);

    // The tags screen: the census, most-used first.
    await tester.tap(find.byIcon(Icons.menu));
    await _settle(tester);
    await _popTop(tester);
    // Back on the feed: reopen the drawer fresh - the saved screen
    // pushed over the first drawer left it buried.
    await tester.tap(find.byIcon(Icons.menu));
    await _settle(tester);
    // The tile is tapped through its icon: the label text sits under
    // the drawer's own hit-test layers in the desktop embed.
    await tester.tap(find.byIcon(Icons.tag), warnIfMissed: false);
    await _settle(tester);
    // The tags entry opens the subscriptions sheet (the merge: the
    // sheet IS the tag home). The sheet is a modal over the feed —
    // every finder below scopes INTO the sheet, or it also matches the
    // feed's tag chips rendered behind it.
    Finder sheetOf() => find.descendant(
      of: find.byType(TagSubscriptionsSheet),
      matching: find.text('#mycology'),
    );
    await _showAndExpectOnScreen(tester, sheetOf());
    await _capture(tester, 'tags_screen');

    // Narrow-viewport coverage for the subscription home's rows
    // (notification-forwarding ticket 09): subscribed tags and the
    // watched thread at the doctrine's narrowest width, where trailing
    // clusters are tightest. Same sheet-scoping as above: the feed
    // behind the modal carries tag chips too.
    Finder sheetText(String t) => find.descendant(
      of: find.byType(TagSubscriptionsSheet),
      matching: find.text(t),
    );
    await tester.binding.setSurfaceSize(const Size(280, 600));
    await _settle(tester);
    // One 'Subscribed' — the section header; the per-row state label
    // went with the merge (the header names the state for every row
    // under it). The rows themselves prove subscription: both tags sit
    // in the subscribed section.
    expect(
      sheetText('Subscribed'),
      findsOneWidget,
      reason: 'the subscribed section header renders once at 280',
    );
    expect(sheetText('#mycology'), findsOneWidget);
    expect(sheetText('#fermentation'), findsOneWidget);
    // The watched row's title is the thread root's first line
    // (ellipsis-clamped); 'Watching this thread' names the state on the
    // thread screen, not here.
    expect(
      find.descendant(
        of: find.byType(TagSubscriptionsSheet),
        matching: find.textContaining('First oyster pins'),
      ),
      findsOneWidget,
    );
    await _capture(tester, 'tags_screen_280');
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await _settle(tester);

    // The watched thread opens its own surface, where the one watch
    // state shows. The row's label is the root post's first line
    // (ellipsis-clamped), so the tap finds it by containment.
    await tester.tap(
      find.descendant(
        of: find.byType(TagSubscriptionsSheet),
        matching: find.textContaining('First oyster pins'),
      ),
    );
    await _settle(tester);
    await _showAndExpectOnScreen(tester, find.text('Watching this thread'));
    await _capture(tester, 'thread_watch_watching');

    // Unwatch from the row: the affordance returns to Watch, and the
    // release op names the thread subject.
    await tester.tap(find.text('Watching this thread'));
    await _settle(tester);
    await _showAndExpectOnScreen(tester, find.text('Watch this thread'));
    await _capture(tester, 'thread_watch');
    await _popTop(tester);
  });

  testWidgets('objects screen: the link and media census', (tester) async {
    await _pumpFeed(
      tester,
      responseOverrides: <String, Map<String, Object?>>{
        'post.trendingObjects': <String, Object?>{
          'objects': <Object>[
            <String, Object?>{
              'ref': <String, Object?>{
                'kind': 'url',
                'value': 'https://www.example.com/articles/fermentation',
              },
              'count': 5,
              'blocked': false,
            },
            <String, Object?>{
              'ref': <String, Object?>{
                'kind': 'sha256',
                'value':
                    'b6f1c4e9a2d3f4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9',
              },
              'count': 3,
              'blocked': false,
            },
          ],
        },
        'post.blockedObjects': <String, Object?>{'objects': <Object>[]},
        'retention.interest.get': <String, Object?>{'rows': <Object>[]},
      },
    );

    // The drawer's Objects section opens the census screen.
    await tester.tap(find.byIcon(Icons.menu));
    await _settle(tester);
    await tester.tap(find.byIcon(Icons.category_outlined), warnIfMissed: false);
    await _settle(tester);
    // A link row reads its host and path; a media row reads its hash
    // head; the held counts say HELD, never a global score.
    await _showAndExpectOnScreen(
      tester,
      find.text('www.example.com/articles/fermentation'),
    );
    await _showAndExpectOnScreen(tester, find.text('b6f1c4e9a2…'));
    await _capture(tester, 'objects_screen');
  });

  testWidgets('home feed: posts, activity card, tuning prompt', (tester) async {
    final List<String> sentOps = <String>[];
    await _pumpFeed(
      tester,
      sentOps: sentOps,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
        // A repeat visitor under an unpinned tag: the subscribe prompt
        // has a true story to tell ("you keep coming back").
        'feed_tuning_data': jsonEncode(<String, Object?>{
          'visits': <String, int>{'identification': 4},
          'lowRated': <String, int>{},
          'answered': <String>[],
        }),
        // Epoch-ancient, so the 24h cooldown does not silence the
        // prompt — the shot must show what a prompt looks like.
        'feed_tuning_last_shown': 1000,
      },
    );
    // Diagnostic: what the screen actually asked the engine for, and
    // what it drew. A shot of an empty feed is only trustworthy once
    // the request path is proven.
    final ProviderContainer probe = ProviderScope.containerOf(
      tester.element(find.byType(FeedScreen)),
    );
    // ignore: avoid_print
    print(
      'PROBE ops=${sentOps.join(",")} cards=${find.byType(PostCard).evaluate().length} pinned=${probe.read(pinnedTagsProvider).join("|")} '
      'prefs=${(await SharedPreferences.getInstance()).getKeys().join(",")}',
    );
    await _capture(tester, 'feed_home_tailored');

    // The same feed at the doctrine's narrowest checked width: the
    // responsive row of the gate table, as pixels.
    await tester.binding.setSurfaceSize(const Size(320, 640));
    await _settle(tester);
    await _capture(tester, 'feed_home_narrow');
  });

  testWidgets('cold start: empty Home offers the interest picker', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      empty: true,
      prefs: <String, Object>{
        // No pins, no prompt history: the true first-run state.
      },
    );
    await _capture(tester, 'feed_cold_start');

    // Open the picker the card offers, and capture the sheet.
    await tester.tap(find.text('Pick interests'));
    await _settle(tester);
    expect(find.byType(InterestPickerSheet), findsOneWidget);
    await _capture(tester, 'interest_picker_sheet');
  });

  testWidgets('scrolled feed: the activity card mid-feed', (tester) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // Scroll past the interleave: the activity card for a not-yet-
    // followed active tag sits among the posts (the wiki-teaser rail
    // opens the page at the top, so it is in the first shot instead).
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -1400));
    await _settle(tester);
    await _capture(tester, 'feed_scrolled');
  });

  testWidgets('flag prompt: the verdict row on a flagged post', (tester) async {
    // The cutover (2026-12-02) retired the Improve sheet and its own-
    // attachment affordances; the surviving in-feed moderation ask is the
    // flag prompt row: the WoT-weighted question with its two verdict
    // buttons, answered by a canned label from the engine.
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology'],
      },
      responseOverrides: <String, Map<String, Object?>>{
        // The feed's flag card reads the PERSON flag inbox, not the
        // post-label tally: one unanswered row is the whole card.
        'moderation.personFlagInbox': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'label': <String, Object?>{
                'subjectPubkey': _authorPubkey,
                'labelerPubkey': _namelessPubkey,
                'namespace': 'ugc',
                'value': 'spam',
                'reason': '',
                'createdAt': 1767000000,
                'eventId': 'evt-flag-1',
              },
              'flaggerTrust': 0.8,
              'flaggingTrust': 0.9,
              'agreeCount': 0,
              'disagreeCount': 0,
              'blocked': false,
              'excluded': false,
              'viewerVote': null,
            },
          ],
        },
      },
    );
    await _capture(tester, 'feed_flag_prompt');
    // The row's verbs: Agree and Disagree, both visible, both tap-armed.
    expect(find.text('Agree'), findsWidgets);
    expect(find.text('Disagree'), findsWidgets);
  });

  testWidgets('thread: commenter agreement, reply mean, required compass', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 844));
    final rows = _feedPosts();
    final rootRow = Map<String, Object?>.from(rows.first as Map);
    final reply = Map<String, Object?>.from(rootRow['note'] as Map)
      ..['ID'] = 'reply-agreement'
      ..['Kind'] = 1111
      ..['Content'] = 'The schedule matched my observations as well.'
      ..['ReplyTo'] = <String, Object?>{'ID': 'p1', 'Root': 'p1'};
    final responses = _responses(posts: rows)
      ..addAll(<String, Map<String, Object?>>{
        'post.get': <String, Object?>{'post': rootRow},
        'comment.list': <String, Object?>{
          'comments': <Object>[reply],
          'agreements': <String, Object?>{'reply-agreement': 0.6},
          'agreementMeans': <String, Object?>{'p1': 0.6},
          'hidden': 1,
        },
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      });
    responses['search.query'] = <String, Object?>{
      'people': <Object>[
        <String, Object?>{
          'pubkey': _authorPubkey,
          'name': _authorName,
          'avatarUrl': '',
        },
      ],
      'posts': <Object>[],
      'tags': <Object>[],
      'articles': <Object>[],
    };
    responses['follow.list'] = <String, Object?>{'pubkeys': <String>[]};
    await pumpLocalizedApp(
      tester,
      const PostScreen(postId: 'p1'),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: responses,
    );
    await _settle(tester);
    expect(find.byTooltip('Filter feed'), findsOneWidget);
    expect(
      find.text('1 reply is hidden by your moderation filters'),
      findsOneWidget,
    );
    expect(find.text('agrees with parent'), findsOneWidget);
    expect(find.text('mean reply agreement: 0.60'), findsOneWidget);
    // The compass renders only once the composer is active (focused or
    // non-empty) — the same gate the widget tests pin. Focus the reply
    // field the way a reader starts a reply, then judge the panel.
    await tester.enterText(find.byType(TextField).last, 'reply');
    await tester.pump(const Duration(milliseconds: 120));
    await _settle(tester);
    expect(find.byType(CompassGrid), findsOneWidget);
    await _capture(tester, 'thread_agreement_and_mean');

    // Prove the curation sentence itself, not only its presence in the tree:
    // it sits below the composer in the scroll surface. Scroll first so the
    // lazy list builds it; ensureVisible on an off-stage Text has no element.
    await tester.drag(find.byType(ListView), const Offset(0, -700));
    await _settle(tester);
    expect(
      find.text('1 reply is hidden by your moderation filters'),
      findsOneWidget,
    );
    await _capture(tester, 'thread_moderation_hidden_count');

    await tester.tap(find.byTooltip('Mention someone'));
    await _settle(tester);
    await tester.enterText(
      find.byKey(const ValueKey<String>('person-mention-search')),
      'Marta',
    );
    await tester.pump(const Duration(milliseconds: 350));
    await _settle(tester);
    expect(find.widgetWithText(ListTile, _authorName), findsOneWidget);
    await _capture(tester, 'person_mention_picker');
  });

  testWidgets('interaction state: the rating panel opens', (tester) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // The compass rating panel, opened the way a reader opens it.
    // The action label carries its rater count when the node has seen
    // raters: 'Rate (3 raters)'. Match by prefix, not the bare verb.
    await tester.tap(find.textContaining('Rate').first);
    await _settle(tester);
    // Assert the panel is OPEN, not just that nothing threw: a tap can
    // miss silently (see the tag-slice test), and a photo of a closed
    // panel labelled rating_panel.png is the lying artifact this tier
    // exists to catch. The drag hint is the panel's own visible copy.
    expect(
      find.textContaining('Drag the dot to where this post sits'),
      findsOneWidget,
      reason: 'the compass panel must be open in this PNG',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'opening the rating panel must not break layout',
    );
    await _capture(tester, 'rating_panel');
  });

  testWidgets('interaction state: a tag chip opens the tag slice', (
    WidgetTester tester,
  ) async {
    await _pumpFeed(
      tester,
      // The page the slice would get, not the raw feed (see
      // _taggedPage: the mock cannot filter, so the artifact must at
      // least not accidentally photograph the wrong page - and it has
      // to overflow the viewport to be able to scroll at all).
      posts: _taggedPage('cultivation'),
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // The slice with the most chrome: backfill status, filter dial,
    // the tag's own posts. The chip must be the one ON A POST CARD:
    // the wiki-teaser card above the posts carries the same tag text,
    // and its chip opens the article - this test's first run
    // photographed a wiki article and called it tag_slice.png, the
    // exact lying artifact this tier exists to catch.
    final Finder chip = find
        .descendant(
          of: find.byType(PostCard).first,
          matching: find.text('#cultivation'),
        )
        .first;
    // NO ensureVisible here, deliberately: its default alignment parks
    // the target at the viewport's leading edge, and this page's header
    // is a pinned SliverAppBar, so "into view" meant "under the app
    // bar" - the tap then landed on the header. `warnIfMissed` cannot
    // see that: under this binding `hitTestOnBinding` probes the
    // binding's implicit view, which is NOT the resized view the app
    // renders into, so it reports the view and nothing else for every
    // point on screen. Only an assertion on what the tap CHANGES can
    // tell a landed tap from a missed one - so that is what follows.
    await tester.tap(chip);
    await _settle(tester);

    // Proof the slice opened, read off the state the rail carries.
    // `find.byType(BackfillStatusBar)` was the first guess here and it
    // cannot work: with no backfill query in flight the bar renders
    // `SizedBox.shrink()`, a zero-size RenderBox reports
    // `visible == false`, and every finder skips offstage candidates -
    // so a widget that is CORRECTLY empty is invisible to a type finder
    // and its absence proves nothing either way.
    expect(
      find.byWidgetPredicate(
        (Widget w) =>
            w.runtimeType.toString() == '_TagRail' &&
            // ignore: avoid_dynamic_calls
            (w as dynamic).activeTag == 'cultivation',
      ),
      findsOneWidget,
      reason: 'the rail must report the cultivation slice as the active one',
    );
    expect(
      find.byType(PostCard),
      findsWidgets,
      reason: 'the slice must show the tag posts, not an empty page',
    );
    for (final PostCard card in tester.widgetList<PostCard>(
      find.byType(PostCard),
    )) {
      expect(
        card.post.tags,
        contains('cultivation'),
        reason:
            'a tag slice photographed over an untagged post is the '
            'wrong page, whatever the PNG seems to prove',
      );
    }
    // The identity the first pass found missing: a page of posts with
    // no chip selected and no tag named anywhere in the chrome. State
    // is not enough for an artifact - the tag must be READABLE, and its
    // exit drawn.
    final Finder rail = find.byWidgetPredicate(
      (Widget w) => w.runtimeType.toString() == '_TagRail',
    );
    expect(
      find.descendant(of: rail, matching: find.text('#cultivation')),
      findsOneWidget,
      reason: 'the open slice must name its tag in the rail',
    );
    expect(
      find.descendant(of: rail, matching: find.byIcon(Icons.close)),
      findsOneWidget,
      reason: 'the chip must carry its way out, not just its name',
    );
    // And it must be readable in the chrome that cannot scroll away, not
    // only in a chip among chips.
    expect(
      find.descendant(
        of: find.byType(SliverAppBar),
        matching: find.text('#cultivation'),
      ),
      findsOneWidget,
      reason: 'the pinned title must name the open tag',
    );
    expect(
      find.text('Reading tag'),
      findsOneWidget,
      reason: 'the title must say what kind of view this is',
    );
    _expectTagChipReadable(tester, '#cultivation');

    // The page must actually scroll before anything can be proved about
    // scrolling: a short page reports maxScrollExtent 0, no scroll
    // notification is ever emitted, and the backfill want silently never
    // fires. This assertion is the difference between "the bar is broken"
    // and "the fixture was too short to test it" - the first run of this
    // test had no such line and reported the wrong conclusion.
    //
    // The feed's own Scrollable: this Flutter's CustomScrollView is not a
    // StatefulWidget, so `state<ScrollableState>` on IT throws, and
    // pre-order puts the feed's scroll view before the rail's horizontal
    // one, so the descendant lookup's `.first` is the right one.
    final ScrollPosition position = tester
        .state<ScrollableState>(
          find
              .descendant(
                of: find.byType(CustomScrollView),
                matching: find.byType(Scrollable),
              )
              .first,
        )
        .position;
    expect(
      position.maxScrollExtent,
      greaterThan(0),
      reason:
          'the fixture must overflow the viewport or the slice\'s '
          'scroll-triggered behavior cannot be observed at all',
    );

    // The slice's own distinctive state, now on screen: running out of
    // the tag's held posts asks the network for its history (the
    // Archive Mode want), and the bar says so while it waits.
    //
    // The want fires from a scroll listener behind a 300 ms debounce,
    // and under this live binding that is a REAL timer - pumped
    // durations advance the frame clock, not the wall clock - so the
    // beat below is real time.
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -6000));
    await _settle(tester);
    await Future<void>.delayed(const Duration(milliseconds: 600));
    await tester.pump();
    final ProviderContainer probe = ProviderScope.containerOf(
      tester.element(find.byType(FeedScreen)),
    );
    expect(
      probe
          .read(backfillStatusProvider)
          .values
          .where((BackfillQueryStatus s) => s.state == BackfillState.started),
      isNotEmpty,
      reason:
          'a tag slice that ran out of held posts must ask the network '
          'for its history; with no query the bar has nothing to show',
    );
    // Back to the top so the bar is in frame for the artifact (it sits
    // under the rail, not at the end of the list), and the copy is
    // asserted as VISIBLE copy rather than a widget type, because the
    // bar renders SizedBox.shrink() when it has nothing to say.
    await tester.drag(find.byType(CustomScrollView), const Offset(0, 6000));
    await _settle(tester);
    expect(
      find.text('Querying network...'),
      findsOneWidget,
      reason:
          'the tag slice that ran out of held posts must show the '
          'backfill bar - without it this PNG is a feed, not a slice',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the tag slice must lay out clean',
    );
    await _capture(tester, 'tag_slice');
  });

  testWidgets('surfaces: menu, notifications, subscriptions, compose', (
    WidgetTester tester,
  ) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
      // The subscriptions sheet's rows carry their subscription label
      // (notification-forwarding ticket 09): the same "Subscribed" the
      // home shows.
      noticeSubscriptions: <Map<String, Object?>>[
        <String, Object?>{'kind': 'exact-tag-notice', 'value': 'mycology'},
        <String, Object?>{'kind': 'exact-tag-notice', 'value': 'fermentation'},
      ],
    );
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    // Compact launcher's six rows (auth-login 06): any overflow
    // or permanent subtitle regression must stop this screenshot.
    expect(
      tester.takeException(),
      isNull,
      reason: 'the compact menu must lay out all six rows',
    );
    await _capture(tester, 'menu_sheet');
    final AppLocalizations menuL10n = AppLocalizations.of(
      tester.element(find.byType(MenuSheet)),
    );
    await tester.tap(find.text(menuL10n.menuNetworkDiagnostics));
    await _settle(tester);
    expect(find.byType(NetworkDiagnosticsScreen), findsOneWidget);
    expect(find.byType(TabBar), findsNothing);
    await _capture(tester, 'network_diagnostics_nodes');
    await _popTop(tester);

    await tester.tap(find.byIcon(Icons.notifications_none));
    await _settle(tester);
    // A pushed screen, not a sheet - the artifact says so (an artifact
    // named for the wrong container is how a bad shot gets defended).
    // And it must be the LIST, not the empty state wearing the list's
    // name: this shot was fed nothing for a whole pass, so the harness
    // photographed "nothing yet" twice (bell sheet and center) while the
    // row layout - icon, title, preview, timestamp, unread marker -
    // never appeared in any artifact at all.
    expect(
      find.text('history'),
      findsOneWidget,
      reason: 'the center must show its history section, not its empty state',
    );
    // Two rows carry this title (the 40-minute comment and the 6-day
    // one the retired friendship row's slot now holds): a comment row
    // per age bucket is what the fixture exists to exercise.
    expect(
      find.text('comment on your post'),
      findsNWidgets(2),
      reason: 'a notification row must render its own title',
    );
    expect(
      find.textContaining('mist twice a day'),
      findsOneWidget,
      reason: 'a comment notification must show the comment it names',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'notification rows must lay out at phone width',
    );
    await _capture(tester, 'notifications_center');
    await _popTop(tester);

    // The rail scrolls horizontally; at phone width the subscriptions
    // chip sits past the edge, and a tap on an off-screen chip warns
    // and captures the wrong thing (this harness has been fooled once).
    final Finder subs = find.text('Subscriptions');
    await tester.ensureVisible(subs);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(subs);
    await _settle(tester);
    // The fixture holds two subscribed tags; the shot must show their
    // labels, or it photographs a sheet that no longer exists (the
    // lying-artifact rule).
    // The merge moved the per-row 'Subscribed' subtitles out (the
    // section header names the state for every row under it), so the
    // one header PLUS both tag rows are the asserted state now.
    expect(
      find.text('Subscribed'),
      findsOneWidget,
      reason: 'the subscribed section header names the state',
    );
    Finder sheetText(String text) => find.descendant(
      of: find.byType(TagSubscriptionsSheet),
      matching: find.text(text),
    );
    expect(
      sheetText('#mycology'),
      findsOneWidget,
      reason: 'both subscribed tags must render in the sheet',
    );
    expect(
      sheetText('#fermentation'),
      findsOneWidget,
      reason: 'both subscribed tags must render in the sheet',
    );
    await _capture(tester, 'subscriptions_surface');
    await _popTop(tester);

    await tester.tap(find.byIcon(Icons.add));
    await _settle(tester);
    expect(
      find.byType(ComposeScreen),
      findsOneWidget,
      reason: 'the compose shot must be the compose screen',
    );
    await _capture(tester, 'compose_screen');
  });

  testWidgets('local events discovery and creation', (tester) async {
    final previousMediaReader = MediaPlane.readMedia;
    MediaPlane.readMedia = (_) async {
      final recorder = ui.PictureRecorder();
      final canvas = Canvas(recorder);
      canvas.drawRect(
        const Rect.fromLTWH(0, 0, 96, 96),
        Paint()..color = HyfaeTokens.accent,
      );
      final image = await recorder.endRecording().toImage(96, 96);
      final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
      return bytes!.buffer.asUint8List();
    };
    addTearDown(() => MediaPlane.readMedia = previousMediaReader);
    Map<String, Object?> event(String id, String title, int attending) =>
        <String, Object?>{
          'id': id,
          'author': _authorPubkey,
          'd': id,
          'coordinate': '31923:$_authorPubkey:$id',
          'title': title,
          'summary': title,
          'description': 'A neighborhood gathering open to everyone.',
          'locations': <String>['Community hall'],
          'g': 'u2fkb',
          'start': 2000000000,
          'end': 2000007200,
          'tags': <String>['prague', 'music'],
          'placeTag': 'prague',
          'createdAt': 1999990000,
          'attending': attending,
          'tentative': 1,
          'ownStatus': 'accepted',
          'numRaters': 2,
          'repostCount': 3,
          if (id == 'board-night')
            'media': <Object>[
              <String, Object?>{
                'cid': 'bafy-event',
                'sha256': 'aa11',
                'mimeType': 'image/png',
              },
            ],
        };
    final responses = <String, Map<String, Object?>>{
      ..._responses(),
      'calendar.feed': <String, Object?>{
        'events': <Object>[
          event('board-night', 'Board game night', 8),
          event('band-night', 'Local band evening', 3),
        ],
      },
      'calendar.agenda': <String, Object?>{
        'events': <Object>[
          event('board-night', 'Board game night', 8),
          event('band-night', 'Local band evening', 3),
        ],
      },
      'calendar.get': <String, Object?>{
        'event': event('board-night', 'Board game night', 8),
      },
      'calendar.attendees': <String, Object?>{
        'attendees': <Object>[
          <String, Object?>{
            'pubkey': _authorPubkey,
            'status': 'accepted',
            'createdAt': 1,
          },
        ],
      },
      'comment.list': <String, Object?>{'comments': <Object>[]},
      'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      'media.get': <String, Object?>{'path': '/engine/event-image'},
    };
    await pumpLocalizedApp(
      tester,
      const EventsScreen(),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Board game night'), findsOneWidget);
    expect(find.text('8 attending · 1 tentative'), findsOneWidget);
    await _capture(tester, 'local_events_discovery');

    final now = DateTime.now();
    final calendarEvent = event('board-night', 'Board game night', 8)
      ..['start'] = now.millisecondsSinceEpoch ~/ 1000
      ..['end'] =
          now.add(const Duration(hours: 2)).millisecondsSinceEpoch ~/ 1000;
    responses['calendar.agenda'] = <String, Object?>{
      'events': <Object>[calendarEvent],
    };
    await tester.tap(find.text('Calendar'));
    await _settle(tester);
    expect(find.byType(GridView), findsOneWidget);
    expect(find.text('Today'), findsOneWidget);
    expect(find.text(intl.DateFormat.yMMMM('en').format(now)), findsOneWidget);
    await _capture(tester, 'local_events_calendar');

    await pumpLocalizedApp(
      tester,
      const EventCreateScreen(),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Create event'), findsOneWidget);
    expect(find.text('Choose on map'), findsOneWidget);
    await _capture(tester, 'local_event_create');

    await tester.tap(find.text('Choose on map'));
    await _settle(tester);
    expect(find.text('© OpenStreetMap contributors'), findsOneWidget);
    expect(find.textContaining('Geohash:'), findsOneWidget);
    await _capture(tester, 'event_location_picker');

    await tester.pageBack();
    await _settle(tester);
    await pumpLocalizedApp(
      tester,
      const EventsScreen(),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await tester.tap(find.text('Agenda'));
    await _settle(tester);
    expect(find.text('Joined'), findsWidgets);
    await _capture(tester, 'events_agenda');

    await tester.tap(find.text('Map'));
    await _settle(tester);
    expect(find.text('© OpenStreetMap contributors'), findsOneWidget);
    expect(find.byIcon(Icons.event), findsWidgets);
    await _capture(tester, 'events_map');

    await tester.tapAt(tester.getCenter(find.byType(FlutterMap)));
    await _settle(tester);
    expect(find.text('Thread'), findsOneWidget);
    expect(find.text('Attendees'), findsOneWidget);
    expect(find.text('Post your reply'), findsOneWidget);
    await tester.ensureVisible(find.text('Rate (2 raters)'));
    await _settle(tester);
    await _capture(tester, 'event_details_thread');
  });

  testWidgets('multidevice circles and public group lenses', (tester) async {
    final responses = <String, Map<String, Object?>>{
      ..._responses(),
      'sync.device': <String, Object?>{'deviceId': 'renderer-phone-01'},
      'sync.devices': <String, Object?>{
        'devices': <Object?>[
          <String, Object?>{
            'deviceId': 'renderer-phone-01',
            'current': true,
            'state': 'this-device',
            'lastSeenAt': 1766000000,
            'lastStream': 'settings',
            'lastRevision': 12,
            'conflicts': 0,
          },
          <String, Object?>{
            'deviceId': 'renderer-laptop-02',
            'current': false,
            'state': 'recent-sync',
            'lastSeenAt': 1766000000,
            'lastStream': 'outbox',
            'lastRevision': 18,
            'conflicts': 1,
          },
        ],
      },
      'sync.conflicts': <String, Object?>{
        'conflicts': <Object?>[
          <String, Object?>{
            'stream': 'settings',
            'recordId': 'theme',
            'conflicting': <String, Object?>{
              'stream': 'settings',
              'recordId': 'theme',
              'deviceId': 'renderer-laptop-02',
              'revision': 10,
              'createdAt': 1766000000,
              'payload': <String, Object?>{'value': 'light'},
            },
            'canonical': <String, Object?>{
              'stream': 'settings',
              'recordId': 'theme',
              'deviceId': 'renderer-phone-01',
              'revision': 11,
              'createdAt': 1766000001,
              'payload': <String, Object?>{'value': 'dark'},
            },
            'reviewed': false,
          },
        ],
      },
      'sync.conflict.review': <String, Object?>{},
      'sync.list': <String, Object?>{
        'records': <Object>[
          <String, Object?>{
            'stream': 'local-groups',
            'recordId': 'friends',
            'deviceId': 'renderer-desktop-01',
            'revision': 1,
            'deleted': false,
            'payload': <String, Object?>{
              'name': 'Close friends',
              'members': <String>[_authorPubkey],
              'trustTags': <String>['gardening', 'bees'],
              'minimumTrust': 0.6,
            },
            'createdAt': 1,
          },
        ],
        'conflicts': <Object>[],
      },
      'circle.list': <String, Object?>{
        'circles': <Object>[
          <String, Object?>{
            'circleId': 'circle-1',
            'name': 'Board friends',
            'visibility': 'private',
            'publicMailbox': true,
            'outboundSharing': 'public',
            'founder': _selfPubkey,
            'members': <Object>[
              <String, Object?>{
                'pubkey': _selfPubkey,
                'role': 'manager',
                'addedSeq': 1,
              },
              <String, Object?>{
                'pubkey': _authorPubkey,
                'role': 'writer',
                'addedSeq': 2,
              },
            ],
            'membershipEpoch': 2,
            'keyEpoch': 3,
          },
          <String, Object?>{
            'circleId': 'circle-2',
            'name': 'Close circle',
            'visibility': 'public',
            'publicMailbox': true,
            'outboundSharing': 'circles',
            'founder': _selfPubkey,
            'members': <Object>[
              <String, Object?>{
                'pubkey': _selfPubkey,
                'role': 'manager',
                'addedSeq': 1,
              },
            ],
            'membershipEpoch': 1,
            'keyEpoch': 1,
          },
          <String, Object?>{
            'circleId': 'circle-3',
            'name': 'Open gardening',
            'visibility': 'public',
            'publicMailbox': true,
            'outboundSharing': 'public',
            'founder': _authorPubkey,
            'members': <Object>[
              <String, Object?>{
                'pubkey': _authorPubkey,
                'role': 'manager',
                'addedSeq': 1,
              },
            ],
            'membershipEpoch': 1,
            'keyEpoch': 1,
          },
        ],
      },
      'circle.membershipState': <String, Object?>{
        'invitations': <Object>[
          <String, Object?>{
            'inviteId': 'invite-renderer-1',
            'circleId': 'circle-1',
            'circleName': 'Board friends',
            'visibility': 'private',
            'inviter': _authorPubkey,
            'invitee': _selfPubkey,
            'role': 'writer',
            'status': 'pending',
            'createdAt': 1,
            'updatedAt': 1,
          },
        ],
        'requests': <Object>[
          <String, Object?>{
            'requestId': 'request-renderer-1',
            'circleId': 'circle-1',
            'circleName': 'Board friends',
            'requester': _authorPubkey,
            'role': 'writer',
            'message': 'May I join the next game?',
            'status': 'pending',
            'createdAt': 1,
            'updatedAt': 1,
          },
        ],
      },
      'circle.respondInvitation': <String, Object?>{
        'inviteId': 'invite-renderer-1',
        'status': 'accepted',
      },
      'circle.reviewMembershipRequest': <String, Object?>{
        'requestId': 'request-renderer-1',
        'status': 'completed',
      },
      'circle.requestMembership': <String, Object?>{
        'requestId': 'request-renderer-2',
        'status': 'pending',
      },
      'circle.feed': <String, Object?>{
        'posts': <Object>[
          <String, Object?>{
            'id': 'shared-post-1',
            'groupId': 'circle-1',
            'author': _authorPubkey,
            'body': 'Weekend board games at the hall?',
            'tags': <String>['friends', 'games'],
            'media': <Object>[],
            'createdAt': 1999990000,
            'eventId': 'shared-event-1',
            'keyEpoch': 3,
          },
        ],
      },
      'rendezvous.people.activeInTag': <String, Object?>{'people': <Object>[]},
      'rating.trustForPerson': <String, Object?>{'trust': <String, Object?>{}},
    };
    await pumpLocalizedApp(
      tester,
      const DevicesScreen(),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('renderer-phone-01'), findsOneWidget);
    await _capture(tester, 'devices_sync');

    await tester.tap(find.text('Review sync conflicts'));
    await _settle(tester);
    await tester.tap(find.text('settings / theme'));
    await _settle(tester);
    expect(find.text('Current canonical record'), findsOneWidget);
    expect(find.textContaining('"value": "dark"'), findsOneWidget);
    await _capture(tester, 'sync_conflicts');
    await tester.pageBack();
    await _settle(tester);

    await pumpLocalizedApp(
      tester,
      const CirclesScreen(),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Close friends'), findsOneWidget);
    expect(find.text('Board friends'), findsWidgets);
    await _capture(tester, 'circles_overview');

    await tester.tap(find.text('Board friends').last);
    await _settle(tester);
    expect(find.text('Weekend board games at the hall?'), findsOneWidget);
    await _capture(tester, 'circle_shared_feed');

    await tester.ensureVisible(find.text('Share to circle'));
    await tester.drag(find.byType(ListView).first, const Offset(0, -120));
    await tester.pump();
    await tester.tap(find.text('Share to circle'));
    await _settle(tester);
    expect(find.text('Share to circle'), findsWidgets);
    expect(find.text('Close circle'), findsOneWidget);
    await _capture(tester, 'circle_share_sheet');
    await tester.tap(find.text('Close circle'));
    await _settle(tester);
    expect(find.text('Make this post public?'), findsOneWidget);
    await _capture(tester, 'circle_public_destination_confirm');
    await tester.tap(find.text('Cancel'));
    await _settle(tester);
    tester.state<NavigatorState>(find.byType(Navigator).last).pop();
    await _settle(tester);
    expect(find.text('Share to circle'), findsOneWidget);
    await tester.tap(find.text('Post to circle'));
    await _settle(tester);
    expect(find.text('Audience'), findsOneWidget);
    expect(find.text('Board friends'), findsOneWidget);
    await _capture(tester, 'circle_unified_composer');
    await tester.pageBack();
    await _settle(tester);
    await tester.pageBack();
    await _settle(tester);

    await pumpLocalizedApp(
      tester,
      const Scaffold(body: CirclesHomeView()),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'circles_activity_rail');
    expect(find.text('Board friends'), findsWidgets);
    expect(find.text('Close friends'), findsWidgets);
    await tester.tap(find.text('Board friends').last);
    await _settle(tester);
    expect(find.text('Weekend board games at the hall?'), findsOneWidget);
    await _capture(tester, 'circle_activity_focus');

    await pumpLocalizedApp(
      tester,
      const CircleCreateScreen(),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Who can read'), findsOneWidget);
    expect(find.text('Role after acceptance'), findsOneWidget);
    await _capture(tester, 'circle_create_access');

    await pumpLocalizedApp(
      tester,
      const CircleDetailScreen(circleId: 'circle-3'),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Request to participate'), findsOneWidget);
    expect(find.text('Post to circle'), findsNothing);
    await _capture(tester, 'circle_public_reader');

    await pumpLocalizedApp(
      tester,
      const LocalGroupDetailScreen(groupId: 'friends'),
      responses: responses,
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Close friends'), findsOneWidget);
    await _capture(tester, 'circle_local_lens');
  });

  testWidgets('locality reasons and the feed reach control', (tester) async {
    Post localityPost(RecommendationLocality locality, String id) => Post(
      id: id,
      author: const Profile(pubkey: _authorPubkey, nickname: _authorName),
      content: 'A locally composed recommendation with an explicit reason.',
      timestamp: DateTime.utc(2026, 12, 19),
      tags: const <String>['art'],
      locality: locality,
    );

    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            PostCard(post: localityPost(RecommendationLocality.near, 'near')),
            PostCard(post: localityPost(RecommendationLocality.wider, 'wider')),
            PostCard(
              post: localityPost(RecommendationLocality.explore, 'explore'),
            ),
          ],
        ),
      ),
      responses: _responses(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Near you'), findsOneWidget);
    expect(find.text('Wider network'), findsOneWidget);
    expect(find.text('New to you'), findsOneWidget);
    await _capture(tester, 'locality_reasons');

    await pumpLocalizedApp(
      tester,
      const Scaffold(body: FeedFilterSheet()),
      responses: _responses(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Feed reach'), findsOneWidget);
    expect(find.text('Balanced near and wider'), findsOneWidget);
    await _capture(tester, 'feed_reach_control');
  });

  testWidgets('active discussions and the artist media gallery', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        ..._responses(notifications: <Object>[]),
        'comment.activeThreads': <String, Object?>{
          'threads': <Object>[
            <String, Object?>{
              ..._postRow(
                'active-discussion',
                'The fermentation thread has a new technical answer.',
                <String>['fermentation'],
              ),
              'commentCount': 4,
            },
          ],
        },
      },
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Active discussions'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'notifications_active_discussions');

    final Map<String, Object?> mediaPost = _postRow(
      'artist-panel',
      'New inked panel.',
      <String>['art'],
    );
    (mediaPost['note'] as Map<String, Object?>)['Media'] = <Object>[
      <String, Object?>{
        'url': 'https://img.example/panel.jpg',
        'sha256':
            'abababababababababababababababababababababababababababababababab',
        'mimeType': 'image/jpeg',
      },
    ];
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(authorPubkey: _authorPubkey),
      responses: <String, Map<String, Object?>>{
        ..._responses(),
        'post.feed': <String, Object?>{
          'posts': <Object>[mediaPost],
          'hasMore': false,
        },
      },
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await tester.ensureVisible(find.text('Media'));
    await tester.tap(find.text('Media'));
    await _settle(tester);
    expect(find.byType(SliverGrid), findsOneWidget);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'profile_media_gallery');
  });

  testWidgets('interaction state: the composer WITH content in it', (
    WidgetTester tester,
  ) async {
    // Why this shot exists: every other compose artifact photographs the
    // EMPTY composer, so the submit chip's DISABLED state was the only one
    // ever looked at — and its ENABLED state was accent-on-accentDim at
    // 2.17:1, the screen's primary action being unreadable in exactly the
    // state a submission happens in. A tier that only appears when the user
    // has typed is a tier no empty-form screenshot can review.
    await _pumpFeed(tester);
    await tester.tap(find.byIcon(Icons.add));
    await _settle(tester);

    // enterText does not pump, and the chip's enabled state is decided at
    // build (the lesson twitter_create_failure_test learned the hard way).
    await tester.enterText(
      find.byType(TextField).first,
      'Pinned the rye at 4% by weight and moved it to the shelf.',
    );
    await _settle(tester);

    final Text submit = tester.widget<Text>(find.text('Sprout'));
    expect(
      submit.style?.color,
      HyfaeTokens.chipLabelSelected,
      reason:
          'the enabled primary action must not wear the accent label that '
          'measures 2.17:1 on the accentDim chip',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'a filled composer must lay out at phone width',
    );
    await _capture(tester, 'compose_filled');
  });

  testWidgets('notification center: the empty state, named as such', (
    tester,
  ) async {
    // The empty state is worth its own artifact - it is what most new
    // nodes see first, and "never a spinner forever" is a claim only a
    // picture can settle - but it gets a name that says so. Photograph-
    // ing it under the name `notifications_center` is how an empty mock
    // spent a whole pass pretending to review the list.
    await _pumpFeed(tester, notifications: <Object>[]);
    await tester.tap(find.byIcon(Icons.notifications_none));
    await _settle(tester);
    expect(
      find.textContaining('nothing yet'),
      findsOneWidget,
      reason: 'this artifact exists to judge the empty state',
    );
    // Legibility is part of what the shot judges, and the PNG cannot be
    // argued with on a ratio (theme_contrast_test.dart measures; this
    // pins that the state message wears the tier that passes). The same
    // _Message renders load ERRORS, so "dim" here would be an error the
    // user cannot read.
    final Text stateMessage = tester.widget<Text>(
      find.textContaining('nothing yet'),
    );
    expect(
      stateMessage.style?.color,
      HyfaeTokens.textSecondary,
      reason:
          'an empty state explains itself; the decoration tier is '
          'for timestamps, not for the sentence the screen exists to say',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the empty center must lay out clean',
    );
    await _capture(tester, 'notifications_center_empty');
    await _popTop(tester);
  });

  testWidgets('czech copy: the strings that fit in English must fit here', (
    WidgetTester tester,
  ) async {
    // The classic Flutter l10n failure is not a missing string, it is
    // a string that renders: Czech runs longer than English and
    // overflows chips, buttons and rows that were measured in English.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
      'pinned_feed_tags': <String>['mycologie', 'kvaseni'],
      'feed_tuning_data': jsonEncode(<String, Object?>{
        'visits': <String, int>{'identifikace': 4},
        'lowRated': <String, int>{},
        'answered': <String>[],
      }),
      'feed_tuning_last_shown': 1000,
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const FeedScreen(),
      responses: _responses(posts: _feedPosts()),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'feed_home_cs');

    // Tooltips are copy too: the Czech string is not the English one,
    // so the finder must speak Czech (an English finder here would
    // match nothing and the shot would be the feed again).
    final Finder addTag = find.byTooltip('Přidat štítek ke sledování');
    await tester.ensureVisible(addTag);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(addTag);
    await _settle(tester);
    expect(
      find.text('Procházet štítky'),
      findsOneWidget,
      reason: 'the Czech tag browser must be open before capturing',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'Czech copy must not overflow the sheet',
    );
    await _capture(tester, 'tag_browser_cs');
    await _popTop(tester);

    // The open tag slice, in Czech. Its title is new copy in a pinned
    // bar at title size, and the English shot cannot vouch for it:
    // Czech runs longer, and a title that fits in English and elides
    // here is exactly the failure this test exists to catch.
    // The chip lives on whichever card carries it (Marta's second post),
    // not on the first card — search the whole tree, not one card.
    await tester.tap(find.text('#cultivation').first, warnIfMissed: false);
    await _settle(tester);
    expect(
      find.text('Čtete štítek'),
      findsOneWidget,
      reason: 'the Czech title must name the slice the reader is in',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the Czech slice title must fit the pinned bar',
    );
    // The clipped chip was seen HERE, in the Czech artifact, and nowhere
    // else: longer rail labels push the scroll offset past the chip's
    // left edge, so the English shot cannot vouch for it.
    _expectTagChipReadable(tester, '#cultivation');
    await _capture(tester, 'tag_slice_cs');
  });

  testWidgets('czech cold start', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const FeedScreen(),
      responses: _responses(posts: <Object>[]),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'cold_start_cs');
  });

  testWidgets('280dp: the doctrine narrowest width, worst case', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    await tester.binding.setSurfaceSize(const Size(280, 600));
    await _settle(tester);
    await _capture(tester, 'feed_280');

    // The slice title at the narrowest checked width too. It is new copy
    // at TITLE size in a pinned bar with three actions beside it, which
    // is the exact arrangement that gets squeezed; the phone-width shot
    // cannot speak for it, and an overflow here would be an overflow in
    // the chrome that never scrolls away.
    // The chip lives on whichever card carries it (Marta's second
    // post), not the first card — same fix as the Czech pass.
    await tester.tap(find.text('#cultivation').first, warnIfMissed: false);
    await _settle(tester);
    expect(
      find.text('Reading tag'),
      findsOneWidget,
      reason: 'the slice must name itself at 280 as well',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the slice title must not overflow the pinned bar at 280',
    );
    _expectTagChipReadable(tester, '#cultivation');
    await _capture(tester, 'tag_slice_280');
  });

  testWidgets('tag browser: trending-first discovery', (tester) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // The add-tag button lives in the horizontal rail and sits off the
    // visible strip at phone width; a plain tap hits empty space and
    // the "sheet" shot silently captures the feed instead (it did —
    // the judgment pass caught the lying PNG). Scroll it into view,
    // then prove the sheet opened before spending a capture on it.
    final Finder addTag = find.byTooltip('Add a tag to follow');
    await tester.ensureVisible(addTag);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(addTag);
    await _settle(tester);
    expect(
      find.text('Active now'),
      findsOneWidget,
      reason:
          'the trending-first section must be on screen — a shot '
          'of the feed under the name tag_browser_sheet.png is a lie',
    );
    await _capture(tester, 'tag_browser_sheet');
  });

  // ═════════════════════════════════════════════════════════════════════
  // The profile surface — five passes late.
  //
  // `profile_screen.dart` is the largest screen in the app and had never
  // been photographed: four judgment passes produced no profile artifact,
  // so it never met the tier-by-fill rule, the palette decision, the
  // disabled-look rule, or any fix wave. Its own tabs 2 and 3 are built
  // lazily (a TabBarView's PageView has cacheExtent 0), so their ops do not
  // even fire until the tab is tapped — which is why the fixtures above
  // exist and these tests tap.
  // ═════════════════════════════════════════════════════════════════════

  testWidgets('profile: own node, corrections, reputation', (tester) async {
    await _pumpFeed(
      tester,
      // Self's own posts (`post.feed` ignores its authors filter, so the
      // fixture scopes the page — see [_authorPage]).
      posts: _authorPage(_selfPubkey),
      shelf: _authorPage(_selfPubkey).take(2).toList(),
      follows: <String>[_authorPubkey],
      // One op answers for every pubkey, so the fixture can carry one
      // kind-0 name: this test spends it on self (the header is the thing
      // under review) and the single follow row therefore shows the same
      // label. That is the mock's limit, not the screen's — read the row's
      // layout from this PNG, not its identity.
      profileName: 'Local node keeper',
    );
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    await tester.tap(find.text('profile'));
    await _settle(tester);
    // Navigation asserted before capture, and specifically that this is
    // SELF's profile: the screen renders the same chrome for either
    // person, so "a profile opened" proves nothing about which one.
    expect(find.byType(ProfileScreen), findsOneWidget);
    expect(
      tester.widget<ProfileScreen>(find.byType(ProfileScreen)).authorPubkey,
      isNull,
      reason: 'the menu row opens the local identity, not a peer',
    );
    expect(
      find.text('Local node keeper'),
      findsWidgets,
      reason:
          'the header must wear the kind-0 name — the hex head/tail '
          'fallback is a state, not the design',
    );
    expect(
      find.text('local node'),
      findsOneWidget,
      reason: 'the own profile says whose node this is',
    );
    expect(
      find.text('Follows'),
      findsOneWidget,
      reason: 'the follow list is the own profile\'s own section',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the own profile must lay out at phone width',
    );
    _expectTabLabelsReadable(tester, where: 'profile, 390dp');
    await _capture(tester, 'profile_own');

    // Tab 2: trust. The radar's own card is the assertion — it renders
    // `SizedBox.shrink()` on loading, on error AND on empty axes, so a
    // shot without it is a title over an empty page.
    await tester.tap(find.text('Reputation'));
    await _settle(tester);
    expect(
      find.text('Trust Reputation'),
      findsOneWidget,
      reason: 'the reputation tab must be the open one',
    );
    // The own profile's radar card is the FRIENDS-TRUST one (the
    // author-relative radar renders only when viewing another person).
    expect(
      find.text('How public peers trust you'),
      findsOneWidget,
      reason:
          'the radar card collapses to nothing on loading, error and '
          'empty alike, so this is the only way to tell the three apart',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the radar must lay out inside its card',
    );
    await _capture(tester, 'profile_reputation');
  });

  // The network map had no artifact at all in five passes: it is a pushed
  // route off the own profile over `rendezvous.graph`, and the mock's bare
  // ack would have photographed the EMPTY state as if it were the design.
  // Reached the same way a reader reaches it: menu → profile → the tile.
  Map<String, Object?> emptyWindowMap() => <String, Object?>{
    'out': <String, Object?>{
      'items': 0,
      'bytes': 0,
      'requests': 0,
      'answered': 0,
      'declined': 0,
    },
    'in': <String, Object?>{
      'items': 0,
      'bytes': 0,
      'requests': 0,
      'answered': 0,
      'declined': 0,
    },
    'servedRatio': -1.0,
    'exchangeRatio': 0.0,
  };

  Map<String, Object?> windowMap(int out, int inb) => <String, Object?>{
    'out': <String, Object?>{
      'items': out,
      'bytes': 0,
      'requests': 0,
      'answered': 0,
      'declined': 0,
    },
    'in': <String, Object?>{
      'items': inb,
      'bytes': 0,
      'requests': 0,
      'answered': 0,
      'declined': 0,
    },
    'servedRatio': out + inb > 0 ? out / (out + inb) : -1.0,
    'exchangeRatio': inb > 0 ? out / inb : 0.0,
  };

  testWidgets('network map: the populated graph', (tester) async {
    await _pumpFeed(
      tester,
      follows: <String>[_authorPubkey],
      responseOverrides: <String, Map<String, Object?>>{
        // The participation badge's fixture (fix-continuation Display):
        // one seed and one leech so the glyph row is exercised on the map.
        'rendezvous.participation': <String, Object?>{
          'self': <String, Object?>{
            'pubkey': _selfPubkey,
            'day': emptyWindowMap(),
            'week': emptyWindowMap(),
            'month': emptyWindowMap(),
            'classification': '',
            'relayHelpBonus': 0.0,
          },
          'peers': <Object?>[
            <String, Object?>{
              'pubkey': _authorPubkey,
              'day': windowMap(4, 2),
              'week': windowMap(40, 20),
              'month': windowMap(80, 40),
              'classification': 'seed',
              'relayHelpBonus': 0.0,
            },
            <String, Object?>{
              'pubkey': _namelessPubkey,
              'day': windowMap(1, 4),
              'week': windowMap(5, 30),
              'month': windowMap(12, 90),
              'classification': 'leech',
              'relayHelpBonus': 0.0,
            },
          ],
        },
      },
    );
    await tester.pump();
    await tester.pump();
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    await tester.tap(find.text('profile'));
    await _settle(tester);
    expect(
      tester.widget<ProfileScreen>(find.byType(ProfileScreen)).authorPubkey,
      isNull,
      reason: 'the map lives only on the own profile — the peer one hides it',
    );
    // The tile, not a route shortcut: which entry the map is found through
    // is part of what the artifact judges.
    await _showAndExpectOnScreen(tester, find.text('Network map'));
    await tester.tap(find.text('Network map'));
    await _settle(tester);
    expect(
      find.byType(NetworkMapScreen),
      findsOneWidget,
      reason: 'the tile must push the map, not re-render the profile',
    );
    // The canvas' builders run for every node (no lazy list), so a found
    // chip only proves the graph PARSED — visibility in the raster is the
    // thing the PNG is for, not an assertion (see the pass-6 doc section).
    expect(
      find.text(_authorName),
      findsWidgets,
      reason: 'a named, trusted, followed friend must be a node',
    );
    expect(
      find.text(_namelessPubkey.substring(0, 8)),
      findsOneWidget,
      reason:
          'the trust target with no kind-0 wears the 8-hex fallback — '
          'ticket 05\'s defect, photographed honestly until the backfill lands',
    );
    // Relay nodes are glyph-only; semantics carry the host name without a
    // hover overlay unmounting graph children.
    expect(
      find.bySemanticsLabel('hyfae-relay.example'),
      findsOneWidget,
      reason: 'a peer relay must be a node (kind 10002 lands on the map)',
    );
    expect(
      find.bySemanticsLabel('seed.hyfae.example'),
      findsOneWidget,
      reason:
          'a disabled own relay stays visible so the verdict stays undoable',
    );
    // The participation badges (fix-continuation Display): the map node
    // names the tier, not just the profile line.
    expect(find.text('seed'), findsWidgets);
    expect(find.text('leech'), findsOneWidget);
    expect(
      tester.takeException(),
      isNull,
      reason: 'the graph canvas must lay out at phone width',
    );
    void expectMapInView() {
      final Rect mapViewport = tester.getRect(find.byType(InteractiveViewer));
      final Finder selfNode = find.descendant(
        of: find.byType(InteractiveViewer),
        matching: find.text('You'),
      );
      final Offset selfCenter = tester.getCenter(selfNode);
      expect(
        selfCenter.dx,
        closeTo(mapViewport.center.dx, 1),
        reason: 'self must open at the visible viewport\'s horizontal center',
      );
      expect(
        selfCenter.dy,
        closeTo(mapViewport.center.dy, 1),
        reason: 'self must open at the visible viewport\'s vertical center',
      );
      final Rect alice = tester.getRect(
        find.descendant(
          of: find.byType(InteractiveViewer),
          matching: find.text(_authorName),
        ),
      );
      expect(
        mapViewport.contains(alice.topLeft) &&
            mapViewport.contains(alice.bottomRight),
        isTrue,
        reason: 'the followed person must open fully inside the visible map',
      );
    }

    expectMapInView();
    await _capture(tester, 'network_map');

    Future<void> reopenAt(Size size, String shot) async {
      await _popTop(tester);
      await tester.binding.setSurfaceSize(size);
      await _settle(tester);
      await _showAndExpectOnScreen(tester, find.text('Network map'));
      await tester.tap(find.text('Network map'));
      await _settle(tester);
      expect(find.byType(NetworkMapScreen), findsOneWidget);
      expectMapInView();
      await _capture(tester, shot);
    }

    await reopenAt(const Size(280, 700), 'network_map_narrow');
    await reopenAt(const Size(1000, 800), 'network_map_desktop');
  });

  // ── network coverage (network-view ticket 11) ────────────────────────
  //
  // The Network view's frames: the painted coverage map plus the four
  // evidence sections, fed the same canned network the map frame uses so
  // the two artifacts describe one node. The forwarding layer needs every
  // subject CARRIED BY TWO claimants or the fixture would contradict the
  // section's own intro (the gate's >=2 rule), so every entry below has a
  // pair - one named, one nameless - and the nameless claimant renders by
  // its short key, honestly, until a kind-0 lands.
  Map<String, Map<String, Object?>>
  networkCoverageResponses() => <String, Map<String, Object?>>{
    'rendezvous.graph': <String, Object?>{
      'self': _selfPubkey,
      'people': <Object?>[
        <String, Object?>{
          'pubkey': _authorPubkey,
          'name': _authorName,
          'followed': true,
          'follower': false,
          'friend': '',
          'trust': 0.72,
          'trustFound': true,
          'trustTags': <String, Object?>{'cultivation': 0.8},
          'agreement': 0.0,
          'agreementFound': false,
        },
        <String, Object?>{
          'pubkey': _namelessPubkey,
          'name': '',
          'followed': false,
          'follower': true,
          'friend': '',
          'trust': 0.4,
          'trustFound': true,
          'trustTags': <String, Object?>{'mycology': 0.4},
          'agreement': 0.0,
          'agreementFound': false,
        },
      ],
      'follows': <Object?>[],
      'relays': <Object?>[
        <String, Object?>{
          'url': 'wss://shared-relay.example',
          'kind': 'outbox',
          'users': <String>[_authorPubkey, _namelessPubkey],
        },
        <String, Object?>{
          'url': 'wss://hyfae-relay.example',
          'kind': 'inbox',
          'users': <String>[_authorPubkey],
        },
      ],
      'selfRelays': <Object?>[
        <String, Object?>{
          'url': 'wss://seed.hyfae.example',
          'kind': 'general',
          'disabled': true,
        },
      ],
    },
    'net.state': <String, Object?>{
      'reading': <String, Object?>{
        'relays': <Object?>[
          <String, Object?>{
            'relay': 'wss://shared-relay.example',
            'connected': true,
            'alive': true,
            'userDisabled': false,
            'subscriptions': 3,
            'latencyMs': 41,
            'congested': false,
            'wipedForMe': false,
            'usefulness': 2.5,
          },
          <String, Object?>{
            'relay': 'wss://sick-relay.example',
            'connected': true,
            'alive': false,
            'userDisabled': false,
            'degraded': true,
            'subscriptions': 1,
            'latencyMs': 900,
            'lastError': 'dial timeout',
          },
        ],
      },
      'providing': <String, Object?>{},
      'indexing': <String, Object?>{},
    },
    'rendezvous.coverage.get': <String, Object?>{
      'totalFollows': 1,
      'reachableFollows': 1,
      'coverageRatio': 1.0,
      'perRelay': <Object?>[
        <String, Object?>{
          'relayUrl': 'wss://shared-relay.example',
          'coveredCount': 1,
          'uniqueCount': 1,
        },
      ],
    },
    'rendezvous.noticeCoverage': <String, Object?>{
      'entries': <Object?>[
        <String, Object?>{
          'subjectType': 'tag',
          'subjectId': 'mycology',
          'claimants': <Object?>[
            <String, Object?>{
              'pubkey': _authorPubkey,
              'name': _authorName,
              'relayIds': <String>['wss://shared-relay.example'],
              'presenceAgeSeconds': 120,
            },
            <String, Object?>{
              'pubkey': _namelessPubkey,
              'relayIds': <String>['wss://shared-relay.example'],
              'presenceAgeSeconds': 90,
            },
          ],
        },
        <String, Object?>{
          'subjectType': 'author',
          'subjectId': _authorPubkey,
          'subjectName': _authorName,
          'claimants': <Object?>[
            <String, Object?>{
              'pubkey': _authorPubkey,
              'name': _authorName,
              'relayIds': <String>['wss://shared-relay.example'],
              'presenceAgeSeconds': 120,
            },
            <String, Object?>{
              'pubkey': _namelessPubkey,
              'relayIds': <String>['wss://shared-relay.example'],
              'presenceAgeSeconds': 90,
            },
          ],
        },
        <String, Object?>{
          'subjectType': 'thread',
          'subjectId':
              'abc123def4567890abc123def4567890abc123def4567890abc123def4567890',
          'claimants': <Object?>[
            <String, Object?>{
              'pubkey': _authorPubkey,
              'name': _authorName,
              'relayIds': <String>['wss://shared-relay.example'],
              'presenceAgeSeconds': 45,
            },
            <String, Object?>{
              'pubkey': _namelessPubkey,
              'relayIds': <String>['wss://shared-relay.example'],
              'presenceAgeSeconds': 90,
            },
          ],
        },
      ],
    },
    'relay.map': <String, Object?>{
      'self': <String, Object?>{'pubkey': _selfPubkey},
      'relays': <Object?>[],
      'tags': <Object?>[
        <String, Object?>{
          'tag': 'mycology',
          'sources': <Object?>[
            <String, Object?>{
              'relay': 'wss://shared-relay.example',
              'kind': 'observed',
            },
            <String, Object?>{
              'relay': 'wss://quiet-relay.example',
              'kind': 'adopted',
              'adoptedVia': _namelessPubkey,
            },
          ],
        },
      ],
    },
  };

  testWidgets('network coverage: the populated forwarding layer', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const NetworkViewScreen(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: networkCoverageResponses(),
    );
    await _settle(tester);
    final AppLocalizations l10n = AppLocalizations.of(
      tester.element(find.byType(NetworkViewScreen)),
    );
    // State before capture: the scope sentence and the map canvas are on
    // screen, the held relays carry their state words, and the forwarding
    // layer names its claimants - an empty section under a heading would
    // be the lying artifact again.
    expect(find.text(l10n.networkCoverageScope), findsOneWidget);
    expect(find.byKey(const Key('network-coverage-map')), findsOneWidget);
    expect(find.text('wss://shared-relay.example'), findsOneWidget);
    expect(find.textContaining('covers 1 of your follows'), findsOneWidget);
    expect(find.text(l10n.networkCoverageRelaysTitle), findsOneWidget);
    expect(
      tester.takeException(),
      isNull,
      reason: 'the coverage map must lay out at phone width',
    );
    await _capture(tester, 'network_coverage');

    // The forwarding layer's rows are below the fold at phone height; the
    // artifact that judges claimant names must actually contain them.
    await _showAndExpectOnScreen(
      tester,
      find.text(l10n.networkCoverageSubjectsTitle),
    );
    // Two rows legitimately spell the tag: the covered-subject row and
    // the tag-evidence row below it.
    expect(find.text('#mycology'), findsNWidgets(2));
    expect(
      find.textContaining('notices via shared-relay.example'),
      findsWidgets,
    );
    expect(find.textContaining(_authorName), findsWidgets);
    expect(find.textContaining('2 minutes ago'), findsWidgets);
    expect(find.textContaining('adopted via'), findsOneWidget);
    await _capture(tester, 'network_coverage_subjects');
  });

  testWidgets('network coverage: day zero, every section names itself', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const NetworkViewScreen(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: <String, Map<String, Object?>>{
        'rendezvous.graph': <String, Object?>{
          'self': _selfPubkey,
          'people': <Object?>[],
          'follows': <Object?>[],
          'relays': <Object?>[],
          'selfRelays': <Object?>[],
        },
        'net.state': <String, Object?>{
          'reading': <String, Object?>{'relays': <Object?>[]},
          'providing': <String, Object?>{},
          'indexing': <String, Object?>{},
        },
        'rendezvous.coverage.get': <String, Object?>{
          'totalFollows': 0,
          'reachableFollows': 0,
          'coverageRatio': 0.0,
          'perRelay': <Object?>[],
        },
        'rendezvous.noticeCoverage': <String, Object?>{'entries': <Object?>[]},
        'relay.map': <String, Object?>{
          'self': <String, Object?>{'pubkey': _selfPubkey},
          'relays': <Object?>[],
          'tags': <Object?>[],
        },
      },
    );
    await _settle(tester);
    final AppLocalizations l10n = AppLocalizations.of(
      tester.element(find.byType(NetworkViewScreen)),
    );
    // Empty is a real state on every section, and the canvas yields to
    // its empty sentence instead of drawing an empty graph.
    expect(find.text(l10n.networkCoverageMapEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageRelayEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageAuthorsEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageSubjectsEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageTagsEmpty), findsOneWidget);
    expect(find.byKey(const Key('network-coverage-map')), findsNothing);
    await _capture(tester, 'network_coverage_empty');
  });

  testWidgets('network coverage: czech copy, populated', (tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const NetworkViewScreen(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: networkCoverageResponses(),
    );
    await _settle(tester);
    // Czech finders: an English finder here would match nothing and the
    // shot would silently be the wrong screen's artifact.
    expect(find.text('Pokrytí sítě'), findsOneWidget);
    expect(find.text('Držené relaye'), findsOneWidget);
    // The claimant rows sit below the fold, exactly as the English pass:
    // scroll to the subjects section before asserting the wording.
    final AppLocalizations csL10n = AppLocalizations.of(
      tester.element(find.byType(NetworkViewScreen)),
    );
    await _showAndExpectOnScreen(
      tester,
      find.text(csL10n.networkCoverageSubjectsTitle),
    );
    expect(find.textContaining('notices via'), findsNothing);
    expect(find.textContaining('oznámení přes'), findsWidgets);
    expect(
      tester.takeException(),
      isNull,
      reason: 'Czech copy must not overflow the coverage sections',
    );
    await _capture(tester, 'network_coverage_cs');
  });

  testWidgets('network coverage: 280dp, the doctrine narrowest width', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(280, 844));
    await pumpLocalizedApp(
      tester,
      const NetworkViewScreen(),
      // appTheme pins the dark theme (the harness's own rule — its
      // absence once photographed this screen in the light system theme
      // with the debug banner, an artifact no reader could judge).
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: networkCoverageResponses(),
    );
    await _settle(tester);
    // The painted canvas derives its columns from the offered width, so
    // 280dp is where an overflow would show: labels ellipsize instead.
    expect(find.byKey(const Key('network-coverage-map')), findsOneWidget);
    expect(
      tester.takeException(),
      isNull,
      reason: 'the map and rows must lay out at 280 without overflow',
    );
    await _capture(tester, 'network_coverage_280');
  });

  testWidgets('profile: another person, from a tap on the author', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      follows: <String>[_authorPubkey],
      responseOverrides: <String, Map<String, Object?>>{
        // The participation badge's fixture (fix-continuation Display):
        // one seed and one leech so the glyph row is exercised on the map.
        'rendezvous.participation': <String, Object?>{
          'self': <String, Object?>{
            'pubkey': _selfPubkey,
            'day': emptyWindowMap(),
            'week': emptyWindowMap(),
            'month': emptyWindowMap(),
            'classification': '',
            'relayHelpBonus': 0.0,
          },
          'peers': <Object?>[
            <String, Object?>{
              'pubkey': _authorPubkey,
              'day': windowMap(4, 2),
              'week': windowMap(40, 20),
              'month': windowMap(80, 40),
              'classification': 'seed',
              'relayHelpBonus': 0.0,
            },
            <String, Object?>{
              'pubkey': _namelessPubkey,
              'day': windowMap(1, 4),
              'week': windowMap(5, 30),
              'month': windowMap(12, 90),
              'classification': 'leech',
              'relayHelpBonus': 0.0,
            },
          ],
        },
      },
    );
    await tester.pump();
    await tester.pump();
    // The reader's own route: the card's author line. Found through the
    // card's own model rather than a hardcoded string, so the finder cannot
    // drift from the fixture.
    expect(
      find.text(_authorName),
      findsWidgets,
      reason: 'the card must render the ingested kind-0 name',
    );
    await tester.tap(find.text(_authorName).first);
    await _settle(tester);
    expect(
      tester.widget<ProfileScreen>(find.byType(ProfileScreen)).authorPubkey,
      _authorPubkey,
      reason: 'the shot must be THIS author\'s profile, not the local one',
    );
    expect(
      find.text('external node'),
      findsOneWidget,
      reason: 'a peer profile says so in its subtitle',
    );
    // The peer profile's standing triad (ADR 0055): Vouch / Exclude /
    // Block in one row; its presence is the peer-specific action stack
    // (mute/report live in the ⋮ sheet).
    expect(
      find.text('Vouch'),
      findsOneWidget,
      reason:
          'the standing triad belongs to a peer profile; its absence '
          'means the wrong profile opened',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the peer header must lay out at phone width',
    );
    await _capture(tester, 'profile_person');

    // The consequential actions — mute (behind its confirm) and
    // report — live behind the AppBar kebab now: the body's first rows
    // are the connect verbs, the equivalent-consequence verbs wait in
    // the sheet (the user report that ordered this page). The SHEET
    // is the state-bearing surface under review (the "muted" state
    // switch and the confirm-gated red glyph meet on it), so the frame
    // opens it and photographs that.
    await tester.tap(find.byTooltip('Author actions'));
    await _settle(tester);
    expect(
      find.text('Mute'),
      findsOneWidget,
      reason: 'the kebab sheet must carry the mute action',
    );
    expect(
      find.text('Report'),
      findsOneWidget,
      reason: 'the kebab sheet must carry the report action',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the actions sheet must lay out',
    );
    await _capture(tester, 'profile_person_actions');
    await _popTop(tester);

    // Network context replaces the old bare-label strip: the compact card
    // carries the direct-report count, then the detail names the actual label
    // and keeps curator endorsements separate.
    await _showAndExpectOnScreen(tester, find.text('Network context'));
    expect(find.text('1 direct trusted report'), findsOneWidget);
    expect(
      tester.takeException(),
      isNull,
      reason: 'the account network-context card must lay out',
    );
    await _capture(tester, 'profile_person_context');
    await tester.tap(find.text('Network context'));
    await _settle(tester);
    expect(find.text('Direct reports'), findsOneWidget);
    expect(find.text('Curator endorsements'), findsOneWidget);
    expect(find.text('careful'), findsOneWidget);
    await _capture(tester, 'profile_person_flags');
    await _popTop(tester);

    // Their expertise cloud: how THIS viewer rated this author, per tag.
    await tester.tap(find.text('Reputation'));
    await _settle(tester);
    expect(
      find.text('Trust Reputation'),
      findsOneWidget,
      reason: 'the reputation tab must be the open one',
    );
    expect(
      find.text('#cultivation'),
      findsWidgets,
      reason:
          'the cloud is the tab\'s content; without chips this PNG is '
          'the "you have not rated this author" state wearing the tab\'s name',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the expertise cloud must lay out',
    );
    await _capture(tester, 'profile_person_reputation');
  });

  testWidgets('profile editor: the fields that exist', (tester) async {
    await _pumpFeed(tester);
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    // The editor's ONLY entry in the product is inside Settings — the
    // profile screen itself does not link to it. Photographed as reached,
    // because the route is part of what is under review.
    //
    // Disambiguated by SIZE, and the reason is a finding: the sheet's
    // group header and its single tile say the same word ("settings"), so
    // `find.text('settings')` is two widgets and the header — 11px at the
    // decoration tier — is the one a plain finder reaches for first.
    final Finder settingsRow = find.byWidgetPredicate(
      (Widget w) =>
          w is Text && w.data == 'settings' && (w.style?.fontSize ?? 0) > 12,
    );
    // And the row starts BELOW the sheet's fold: the redesign's
    // destinations list grew past the 80%-of-height sheet in this 800x600
    // viewport, so a bare tap here warned-and-missed (warnIfMissed) and
    // the route never opened. Shown first, then tapped — the sheet's own
    // scroll does the work, which is also how a reader reaches the row.
    await _showAndExpectOnScreen(tester, settingsRow);
    await tester.tap(settingsRow);
    await _settle(tester);
    expect(find.byType(SettingsScreen), findsOneWidget);
    // The row is "Profile Details" (settingsProfileDetailsTitle); the screen
    // it opens is titled "Edit Profile" (profileEditorTitle). Finding the row
    // by the SCREEN's name is the mistake this harness keeps making in
    // miniature — a finder written from what the destination looks like,
    // instead of from what the entry says. Recorded as a copy finding too: one
    // object, named twice across a tap.
    final Finder editorRow = find.text('Profile Details');
    await _showAndExpectOnScreen(tester, editorRow);
    await tester.tap(editorRow);
    await _settle(tester);
    expect(
      find.byType(ProfileEditorScreen),
      findsOneWidget,
      reason: 'an editor shot of the settings list is a lying artifact',
    );
    expect(
      find.text('Edit Profile'),
      findsOneWidget,
      reason: 'the editor arrived under its own title, not the row\'s',
    );
    expect(
      find.text('Save'),
      findsOneWidget,
      reason: 'the editor must show its primary action',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the editor must lay out at phone width',
    );
    await _capture(tester, 'profile_editor');
  });

  testWidgets('profile at 280dp', (tester) async {
    await _pumpFeed(
      tester,
      posts: _authorPage(_selfPubkey),
      // Self's kind-0 name, not the peer's: one op answers for every
      // pubkey, so leaving this at the default photographed MY profile
      // wearing the other person's name — a fixture leak a reviewer
      // would rightly read as the screen showing the wrong identity.
      profileName: 'Local node keeper',
    );
    await tester.binding.setSurfaceSize(const Size(280, 600));
    await _settle(tester);
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    await tester.tap(find.text('profile'));
    await _settle(tester);
    expect(find.byType(ProfileScreen), findsOneWidget);
    expect(
      tester.takeException(),
      isNull,
      reason:
          'the identity header, npub chip and follow button all have to '
          'fit the narrowest width the doctrine checks',
    );
    // `profile_280.png` is where the middle tab came out as "Correction":
    // three names over 280dp, the last letter cut with no ellipsis. A
    // passing layout does not catch it — nothing overflows, the Text simply
    // shrinks to the width it was offered and the glyphs spill inside it.
    _expectTabLabelsReadable(tester, where: 'profile, 280dp');
    await _capture(tester, 'profile_280');
  });

  testWidgets('profile in Czech', (tester) async {
    // Its own test, not a second half: this file pumps every locale from a
    // clean binding (the two existing Czech tests do the same), and the
    // first version of this one re-pumped after a route had been pushed in
    // the same body — after which the menu button was gone from the tree
    // and the tap failed on an empty finder. A locale shot that cannot
    // open its own chrome is worth nothing, so it gets its own mount.
    //
    // What it judges: three tab labels share one TabBar, and Czech runs
    // longer — "Příspěvky / Opravy / Reputace" in the space "Posts /
    // Corrections / Reputation" was measured in.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const FeedScreen(),
      responses: _responses(
        posts: _authorPage(_selfPubkey),
        // This screen is SELF's, opened from the menu — so the one kind-0
        // name the mock carries has to be spent on self. Left at its default
        // it is the peer's, and the shot read "Marta Vosahlová / lokální uzel":
        // another person's name wearing the "local node" caption, which a
        // reviewer would read as the screen showing the wrong identity. (The
        // 280dp test says the same thing about the same leak.) A Czech name,
        // because this is the Czech artifact and the header is the largest
        // text in it.
        profileName: 'Lokální správce',
      ),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    await tester.tap(find.text('profil'));
    await _settle(tester);
    expect(
      find.byType(ProfileScreen),
      findsOneWidget,
      reason:
          'the Czech menu row must open the profile (an English '
          'finder here matches nothing and photographs the menu)',
    );
    expect(find.text('Sledovaní'), findsOneWidget);
    expect(
      tester.takeException(),
      isNull,
      reason: 'Czech tab labels and section heads must fit without overflow',
    );
    _expectTabLabelsReadable(tester, where: 'profile cs, 390dp');
    await _capture(tester, 'profile_cs');

    // The worst case in the app is not either shot: it is the longer locale
    // AT the narrower width, and no artifact photographs that pair. Locale is
    // a user setting and width is the device's, so the two compose freely —
    // measure the product, not the two samples that happen to have PNGs.
    // Nothing is captured here; the numbers are the point.
    await tester.binding.setSurfaceSize(const Size(280, 600));
    await _settle(tester);
    _expectTabLabelsReadable(tester, where: 'profile cs, 280dp');
  });

  testWidgets('first-run tour: the three topics, and the picker on the last', (
    tester,
  ) async {
    // Three pages of the largest type in the app, and the only pages whose whole
    // job is one sentence. The widget test over this surface can say the copy is
    // right and the flag is written; only here can anything say the sentence
    // arrives in one piece.
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    const Size frame = Size(390, 844);
    await _pumpTour(tester, locale: 'en', size: frame);
    await _captureTourPages(tester, l10n: l10n, frame: frame, suffix: '');

    // The act the tour is required to end on, and the seam it opens. The sheet
    // itself already has an artifact (`interest_picker_sheet.png`); what is
    // photographed here is the tour's own last page under it, and what is
    // asserted is that the tour opens THE picker rather than a tour-sized copy of
    // one — the difference between a pin that reaches Home and a dead end.
    await tester.tap(find.text(l10n.firstRunTourTagsAction));
    await _settle(tester);
    expect(
      find.byType(InterestPickerSheet),
      findsOneWidget,
      reason: 'the last page must open the standing interest picker',
    );
    await _capture(tester, 'tour_tags_picker');
  });

  testWidgets('first-run tour in Czech, and the worst-case pair', (
    tester,
  ) async {
    // Its own mount, not a second half of the English test: the locale is a boot
    // preference and every locale shot here pumps from a clean binding (see
    // 'profile in Czech' for what re-pumping after a route costs).
    final AppLocalizations cs = await AppLocalizations.delegate.load(
      const Locale('cs'),
    );
    const Size frame = Size(390, 844);
    await _pumpTour(tester, locale: 'cs', size: frame);
    await _captureTourPages(tester, l10n: cs, frame: frame, suffix: '_cs');

    // The pair no other artifact photographs — the longer locale at the
    // doctrine's narrowest width — on the surface with the widest copy beside the
    // largest type, where "Skip" and "Continue" share one row. Numbers and one
    // artifact: [_capture] fails on the flex overflow this pairing is prone to.
    const Size narrow = Size(280, 600);
    await tester.binding.setSurfaceSize(narrow);
    await _settle(tester);
    _expectActionOnScreen(tester, narrow, where: 'tour cs, 280dp');
    await _capture(tester, 'tour_tags_cs_280');
  });

  testWidgets('diagnostics: the buffer as a readable page', (tester) async {
    // User-testing ticket 07. The screen is one intro paragraph (its
    // longest copy), two buttons, and one card per failure. A seeded
    // sample across the kinds (the engineLog kind arrives only through an
    // attached engine, which the widget suite covers), because a render
    // gate earns its keep on the populated shape: six cards of
    // caption-size metadata are exactly where an 11px floor violation
    // would hide.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await _seedDiagnosticsBuffer();
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'diagnostics_en');
    await DiagnosticsStore.instance.reset();
  });

  testWidgets('diagnostics in Czech, at the narrow width', (tester) async {
    // Its own mount, not a second half of the English shot: the locale is a
    // boot preference and every locale shot here pumps from a clean binding
    // (the tour's Czech test records what re-pumping after a route costs).
    // The narrow width carries the same argument as the tour's worst-case
    // pair - the longer locale at the doctrine's narrowest width - on the
    // one diagnostics surface whose copy (the intro, the kind labels) runs
    // long in Czech.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    await _seedDiagnosticsBuffer();
    await tester.binding.setSurfaceSize(const Size(320, 640));
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    // The Czech artifact must actually speak Czech: a re-pump that silently
    // kept the previous locale would otherwise photograph English and pass.
    expect(
      find.text('Diagnostika'),
      findsOneWidget,
      reason: 'the cs shot must not be English under a Czech file name',
    );
    await _capture(tester, 'diagnostics_cs_320');
    await DiagnosticsStore.instance.reset();
  });

  testWidgets('trust breakdown sheet: the fan-in behind a post', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      // Home's slice reads the pinned tags; without them the fixture
      // renders the cold-start empty state and the card finder below
      // finds nothing (the harness's own home_feed_family_key lesson).
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology'],
      },
      follows: <String>[_authorPubkey],
      responseOverrides: _trustBreakdownResponses(),
    );

    // The reader's own route in, three links deep: open the post itself
    // off the feed, then the author line on the detail screen's card,
    // then the entry inside the author-trust sheet. The FEED's author
    // name belongs to the profile route (twitter_feed_screen passes
    // onTapAuthor; this test's first run learned that by tapping it and
    // finding no sheet), so the card's own trust sheet - and thereby
    // this entry - lives on the post detail, the "click on post" of the
    // feature request.
    // Tap the post body itself: that is where a reader taps, and it is
    // the gesture that caught a real bug here (the prose's SelectionArea
    // used to claim it; post_card_open_tap_test.dart pins the fix).
    // The card carrying the prose: Home orders by traction, so the
    // fixture's first row is not necessarily the first card — find the
    // card by its text, not by list position.
    // The card's prose renders through the mention-span rich text: the
    // whole opening phrase does not live in one Text widget, so match the
    // shortest stable fragment of p3's own content.
    // The card's prose renders as RichText (the mention-span pipeline):
    // plain Text finders cannot see it. Match the span's plain text of
    // the trusted post (p9).
    final Finder proseCard = find.byWidgetPredicate(
      (Widget w) =>
          w is RichText && w.text.toPlainText().contains('myco club swapped'),
    );
    expect(proseCard, findsOneWidget);
    await tester.tap(proseCard, warnIfMissed: false);
    await _settle(tester);
    expect(
      find.byType(PostScreen),
      findsOneWidget,
      reason: 'the feed card must have opened its post screen',
    );
    // On the post screen the author line is not inside a feed card —
    // the sheet entry hangs off the detail's own author row, found by
    // the canned name alone.
    await tester.tap(find.text(_authorName).first);
    await _settle(tester);
    expect(
      find.text('Why this score'),
      findsOneWidget,
      reason: 'the card-side author sheet must offer the breakdown entry',
    );
    await tester.tap(find.text('Why this score'));
    await _settle(tester);

    // Assert the map arrived before spending a capture on it, down to
    // the SENTENCE: title + fused number + the both-voices sentence
    // separate "sheet open" from "sheet open but still loading" - the
    // spinner and the map both carry the title.
    expect(
      find.text('Why this trust score'),
      findsOneWidget,
      reason: 'the breakdown sheet must be open',
    );
    expect(
      // The sentence prints the /5 figure first (score5 = fusedP*5):
      // 0.67 → 3.4 / 5 with the raw cell bridging the scales.
      find.textContaining(
        'your own ratings and reported voices together give 3.4 / 5 '
        '(raw cell: 0.67)',
      ),
      findsOneWidget,
      reason: 'the map must be data, not the loading spinner',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the fan-in map must lay out at phone width',
    );
    await _capture(tester, 'trust_breakdown_sheet');

    // The narrowest checked width: the tag chips, the node column widths
    // and the sentence all earn review at 280, where no English word
    // wraps the way it did at 390.
    await tester.binding.setSurfaceSize(const Size(280, 600));
    await _settle(tester);
    expect(
      tester.takeException(),
      isNull,
      reason: 'the fan-in map must lay out at the narrowest width',
    );
    await _capture(tester, 'trust_breakdown_sheet_280');
  });

  testWidgets('trust breakdown sheet in Czech', (tester) async {
    // Own mount, same rule as every locale shot here (see 'profile in
    // Czech'): the borrowed identity above and the boot-locale re-pump do
    // not mix inside one binding.
    await _pumpFeed(
      tester,
      prefs: <String, Object>{'app_locale_preference': 'cs'},
      follows: <String>[_authorPubkey],
      responseOverrides: _trustBreakdownResponses(),
    );
    // Same honest body tap as the English route above — through the
    // rendered prose (RichText spans; the trusted card is p9 under the
    // mycology pin).
    final Finder proseCard = find.byWidgetPredicate(
      (Widget w) =>
          w is RichText && w.text.toPlainText().contains('myco club swapped'),
    );
    expect(proseCard, findsOneWidget);
    await tester.tap(proseCard, warnIfMissed: false);
    await _settle(tester);
    expect(find.byType(PostScreen), findsOneWidget);
    await tester.tap(
      find
          .descendant(
            of: find.byType(PostCard).first,
            matching: find.textContaining(_authorName),
          )
          .first,
    );
    await _settle(tester);
    await tester.tap(find.text('Proč tohle skóre'));
    await _settle(tester);
    expect(
      find.text('Proč tohle skóre důvěry'),
      findsOneWidget,
      reason:
          'the Czech sheet must be open - an English finder here would '
          'match nothing and photograph the author sheet instead',
    );
    // Same /5-first shape as the English sentence; toStringAsFixed keeps
    // the dot decimal even under Czech ('3.4'), the raw cell stays 0.67.
    expect(
      find.textContaining('dohromady 3.4 / 5 (surová buňka: 0.67)'),
      findsOneWidget,
      reason: 'the Czech map must be data, not the loading spinner',
    );
    expect(
      tester.takeException(),
      isNull,
      reason:
          'the Czech sentence and the Czech "nejisté" word must not '
          'overflow the map chrome at 390',
    );
    await _capture(tester, 'trust_breakdown_sheet_cs');
  });

  testWidgets('storage overview, local profile data, media and purge preview', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 844));
    Future<void> pumpStorage(Widget screen) => pumpLocalizedApp(
      tester,
      screen,
      responses: _responses(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );

    await pumpStorage(const StorageSettingsScreen());
    await _settle(tester);
    // A Czech locale shot earlier in this file writes its preference
    // asynchronously; the write can land after this test's own mock
    // reset, so the header may render in either language. The screen is
    // what this assert protects, not the spelling — both spellings ARE
    // the asserted state.
    expect(
      find.text('Active account only').evaluate().isNotEmpty ||
          find.text('Pouze aktivní účet').evaluate().isNotEmpty,
      isTrue,
      reason: 'the storage overview header must render in either locale',
    );
    expect(find.text('4 KiB'), findsOneWidget);
    await _capture(tester, 'storage_overview');

    await tester.binding.setSurfaceSize(const Size(320, 640));
    await _settle(tester);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'storage_overview_320');

    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpStorage(
      StorageScopeScreen.person(alice, showOwnProtection: true),
    );
    await _settle(tester);
    // Same late-locale-write race as the overview header above: a Czech
    // shot's stored preference can land after this test's own reset, so
    // the person scope's title renders in either language.
    expect(
      find.textContaining('Local data:').evaluate().isNotEmpty ||
          find.textContaining('Místní data:').evaluate().isNotEmpty,
      isTrue,
      reason: 'the person scope names whose local data it shows',
    );
    expect(
      find
              .textContaining('Your authored usage is visible')
              .evaluate()
              .isNotEmpty ||
          find
              .textContaining('Využití vašich vlastních objektů')
              .evaluate()
              .isNotEmpty,
      isTrue,
      reason: 'the own-protection sentence renders',
    );
    await _capture(tester, 'profile_local_data');

    await pumpStorage(const CachedMediaScreen());
    await _settle(tester);
    // Same late-locale-write tolerance: either language proves the
    // screen's copy rendered.
    expect(
      find.textContaining('A pin is a retention flag').evaluate().isNotEmpty ||
          find
              .textContaining('Připnutí je příznak uchování')
              .evaluate()
              .isNotEmpty,
      isTrue,
      reason: 'the pin provenance sentence renders',
    );
    expect(
      find
              .text('Pinned: protected from automatic eviction')
              .evaluate()
              .isNotEmpty ||
          find.textContaining('Připnuto: chráněno').evaluate().isNotEmpty,
      isTrue,
      reason: 'the pinned state label renders',
    );
    await _capture(tester, 'cached_media_storage');

    await pumpStorage(StorageScopeScreen.tag('music'));
    await _settle(tester);
    // Late-locale-write tolerance: the button spells either language.
    expect(
      find.text('Clean up database and media').evaluate().isNotEmpty ||
          find.text('Vyčistit obsah databáze').evaluate().isNotEmpty,
      isTrue,
      reason: 'the tag-scope purge action renders',
    );
    final Finder purgeButton =
        find.text('Clean up database and media').evaluate().isNotEmpty
        ? find.text('Clean up database and media')
        : find.text('Vyčistit obsah databáze');
    await tester.tap(purgeButton);
    await _settle(tester);
    // The section heading AND the dialog share the title; the dialog's
    // own copy (the reason row is an interpolated key, not translated
    // prose) proves the DIALOG is open.
    expect(find.textContaining('self-authored-record'), findsOneWidget);
    await _capture(tester, 'storage_tag_purge_preview');
  });

  testWidgets('render-error surface: the state a thrown widget leaves', (
    tester,
  ) async {
    // The ErrorWidget replacement (ticket 07): what is left on screen at
    // the spot a widget threw, photographed at a mid size because that is
    // the shape it has in a failed screen body. The chosen exception is
    // the known leak shape - its second line in production is unvetted
    // remote text, which the widget suite asserts never reaches the
    // buffer; here the artifact shows what the reader SEES of it.
    await DiagnosticsStore.instance.reset();
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 360));
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: hyfaeErrorWidget(
          FlutterErrorDetails(
            exception: FormatException(
              'Unexpected character (at offset 12)',
              'n{"note":"remote content would sit here"}',
              12,
            ),
            stack: StackTrace.fromString(
              '#0      _PostCard.build (package:frontend/modules/feed/'
              'widgets/post_card.dart:120:7)',
            ),
          ),
        ),
      ),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'error_surface');
    await DiagnosticsStore.instance.reset();
  });

  // The flagger management surfaces (moderation-ux tickets 05/06).
  // The roster feeds three flaggers with distinct profiles (onSend
  // rewrites profile.get per request pubkey, so the rows do not all
  // read as one person) and all three influence shapes: an active
  // flagger, a per-tag excluded one, and a fully switched-off one.
  testWidgets('flagger roster: impact rows, switches, tag scopes', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final String active = 'aa' * 32;
    final String scoped = 'bb' * 32;
    final String muted = 'cc' * 32;
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'moderation.flaggerRoster': <String, Object?>{
            'items': <Object?>[
              <String, Object?>{
                'labelerPubkey': active,
                'overallTrust': 0.86,
                'flagTrust': 0.71,
                'postFlags': <String, Object?>{'held': 5, 'trusted': 4},
                'personFlags': <String, Object?>{'held': 2, 'trusted': 1},
                'mediaFlags': <String, Object?>{'held': 1, 'trusted': 1},
                'actingPostFlags': 3,
                'excludedTags': <String>[],
              },
              <String, Object?>{
                'labelerPubkey': scoped,
                'overallTrust': 0.64,
                'flagTrust': 0.42,
                'postFlags': <String, Object?>{'held': 3, 'trusted': 2},
                'personFlags': <String, Object?>{'held': 0, 'trusted': 0},
                'mediaFlags': <String, Object?>{'held': 0, 'trusted': 0},
                'actingPostFlags': 1,
                'excludedTags': <String>['mycology'],
              },
              <String, Object?>{
                'labelerPubkey': muted,
                'overallTrust': 0.51,
                'flagTrust': 0.09,
                'postFlags': <String, Object?>{'held': 2, 'trusted': 0},
                'personFlags': <String, Object?>{'held': 1, 'trusted': 0},
                'mediaFlags': <String, Object?>{'held': 0, 'trusted': 0},
                'actingPostFlags': 0,
                'excludedTags': <String>[''],
              },
            ],
            'actingIncomplete': false,
          },
          'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
          // The picker's state source (standing_roles_provider): the
          // device-local exclusion set and the published vouch set.
          // Uncanned, the mock's bare ack fails the reads fail-open and
          // every row photographed Standard — the excluded fixture row
          // below never showed its role.
          'moderation.flaggerPolicy.get': <String, Object?>{
            'excluded': <String>[muted],
          },
          'moderation.vouches.get': <String, Object?>{
            'pubkeys': <String>[active],
            'published': true,
          },
        };
    await pumpLocalizedApp(
      tester,
      const FlaggerRosterScreen(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: responses,
      onSend: (EngineRequest request) {
        if (request.module == 'profile' && request.operation == 'get') {
          final String pubkey = request.payload['pubkey']?.toString() ?? '';
          final String name;
          if (pubkey == active) {
            name = 'Dana Viharay';
          } else if (pubkey == scoped) {
            name = 'Ivo Mareš';
          } else {
            name = 'Petra Konečná';
          }
          responses['profile.get'] = <String, Object?>{
            'success': true,
            'name': name,
          };
        }
      },
    );
    await _settle(tester);
    await _capture(tester, 'flagger_roster');
  });

  // The detail view: every effect kind the backend annotates — an
  // acting hide, an acting blur, an applied badge, an inert trusted
  // flag, an excluded row, and the viewer's own vote record — for the
  // flagger whose per-tag switch is half-closed.
  testWidgets('flagger detail: per-flag effects and votes', (tester) async {
    await tester.binding.setSurfaceSize(const Size(390, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final String scoped = 'bb' * 32;
    await pumpLocalizedApp(
      tester,
      FlaggerDetailScreen(labeler: scoped),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerDetail': <String, Object?>{
          'labelerPubkey': scoped,
          'overallTrust': 0.64,
          'flagTrust': 0.42,
          'excludedTags': <String>['mycology'],
          'flags': <Object?>[
            <String, Object?>{
              'kind': 'post',
              'targetId': 'post-1',
              'namespace': 'ugc',
              'value': 'spam',
              'reason': 'unsolicited shop links in every reply',
              'createdAt': 1765300000,
              'viewerVote': true,
              'acting': true,
              'effect': 'hide',
              'weight': 0.72,
            },
            <String, Object?>{
              'kind': 'post',
              'targetId': 'post-2',
              'namespace': 'ugc',
              'value': 'cw-gore',
              'reason': 'unmarked surgical photos',
              'createdAt': 1765200000,
              'acting': true,
              'effect': 'blur',
              'weight': 0.55,
            },
            <String, Object?>{
              'kind': 'person',
              'targetId': 'dd' * 32,
              'namespace': 'ugc',
              'value': 'harassment',
              'reason': 'dm pile-on after a disagreement',
              'createdAt': 1765100000,
              'viewerVote': false,
              'acting': true,
              'effect': 'badge',
              'weight': 0.0,
            },
            <String, Object?>{
              'kind': 'media',
              'targetId': 'ee' * 32,
              'namespace': 'ugc',
              'value': 'nsfw',
              'reason': '',
              'createdAt': 1765000000,
              'acting': false,
              'effect': '',
              'weight': 0.0,
            },
            <String, Object?>{
              'kind': 'post',
              'targetId': 'post-3',
              'namespace': 'ugc',
              'value': 'spam',
              'reason': 'same shop, different thread',
              'createdAt': 1764900000,
              'acting': false,
              'effect': 'excluded',
              'weight': 0.0,
            },
          ],
          'actingIncomplete': false,
        },
        'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
        'profile.get': <String, Object?>{'success': true, 'name': 'Ivo Mareš'},
      },
    );
    await _settle(tester);
    await _capture(tester, 'flagger_detail');
  });

  testWidgets('report sheet: opaque over image content', (tester) async {
    await tester.binding.setSurfaceSize(const Size(780, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final recorder = ui.PictureRecorder();
    final canvas = ui.Canvas(recorder);
    canvas.drawRect(
      const ui.Rect.fromLTWH(0, 0, 400, 400),
      ui.Paint()..color = HyfaeTokens.accent,
    );
    canvas.drawRect(
      const ui.Rect.fromLTWH(200, 0, 200, 400),
      ui.Paint()..color = HyfaeTokens.red,
    );
    canvas.drawCircle(
      const ui.Offset(200, 200),
      140,
      ui.Paint()..color = HyfaeTokens.textSecondary,
    );
    final backdrop = await recorder.endRecording().toImage(400, 400);
    addTearDown(backdrop.dispose);

    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: Stack(
          fit: StackFit.expand,
          children: <Widget>[
            RawImage(image: backdrop, fit: BoxFit.cover),
            Center(
              child: Builder(
                builder: (BuildContext context) => FilledButton(
                  onPressed: () => ModerationSheet.show(
                    context,
                    postId: 'post-report',
                    postAuthorPubkey: _authorPubkey,
                    authorNickname: _authorName,
                    postTags: const <String>['bluesky', 'art'],
                    media: const <MediaAttachment>[
                      MediaAttachment(sha256: 'aa', mimeType: 'image/jpeg'),
                    ],
                  ),
                  child: const Text('Open report'),
                ),
              ),
            ),
          ],
        ),
      ),
      responses: _responses(posts: _feedPosts()),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await tester.tap(find.text('Open report'));
    await _settle(tester);

    expect(find.byType(ModerationSheet), findsOneWidget);
    final BuildContext sheetContext = tester.element(
      find.byType(ModerationSheet),
    );
    final Material? surface = sheetContext
        .findAncestorWidgetOfExactType<Material>();
    expect(surface?.color, HyfaeTokens.surface);
    await _capture(tester, 'report_sheet_over_media');
  });

  testWidgets('connected moderation: account evidence and canonical report', (
    tester,
  ) async {
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await _pumpConnected(
      tester,
      const NetworkContextScreen(pubkey: _authorPubkey),
    );
    expect(find.text('Direct reports'), findsOneWidget);
    expect(find.text('Curator endorsements'), findsOneWidget);
    expect(find.text('careful'), findsOneWidget);
    await _capture(tester, 'connected_network');

    await tester.tap(find.text('careful'));
    await _settle(tester);
    expect(find.text('Report and evidence'), findsOneWidget);
    expect(find.text('Evidence'), findsOneWidget);
    expect(find.text('Curated-list citations'), findsOneWidget);
    await _capture(tester, 'connected_report');

    await tester.binding.setSurfaceSize(const Size(320, 900));
    await _settle(tester);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'connected_report_320');
  });

  testWidgets('connected moderation: list proposals and revision diffs', (
    tester,
  ) async {
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await _pumpConnected(
      tester,
      const CuratedListDetailScreen(
        listRef: CuratedListRef(author: _selfPubkey, listId: 'connected-list'),
      ),
    );
    expect(find.text('Reviewed manipulation'), findsOneWidget);
    expect(find.text('1 pending proposal'), findsOneWidget);
    await _capture(tester, 'connected_list');

    await _showAndExpectOnScreen(tester, find.text('Revision history'));
    await tester.tap(find.text('Revision history'));
    await _settle(tester);
    expect(find.text('+1 / -0 entries'), findsWidgets);
    await _capture(tester, 'connected_list_revisions');

    await tester.binding.setSurfaceSize(const Size(320, 900));
    await _settle(tester);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'connected_list_320');
  });

  testWidgets('connected moderation: custom label editor and settings', (
    tester,
  ) async {
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final definition = LabelDefinition.fromJson(
      (_connectedResponses()['moderation.labelDefinition.list']!['items']
                  as List<Object?>)
              .single
          as Map<String, Object?>,
    );
    await _pumpConnected(
      tester,
      Scaffold(body: LabelDefinitionEditorSheet(existing: definition)),
    );
    expect(find.text('Custom label definition'), findsOneWidget);
    expect(find.text('Effect preview'), findsOneWidget);
    expect(find.textContaining('selected tag feeds'), findsWidgets);
    await _capture(tester, 'connected_label_editor');

    await tester.binding.setSurfaceSize(const Size(320, 900));
    await _settle(tester);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'connected_label_editor_320');

    await _pumpConnected(tester, const ModerationScreen());
    await _showAndExpectOnScreen(tester, find.text('Custom label responses'));
    expect(find.text('Coordinated manipulation'), findsOneWidget);
    expect(find.text('Curated moderation lists'), findsOneWidget);
    await _capture(tester, 'connected_moderation_settings');
    await tester.binding.setSurfaceSize(const Size(320, 900));
    await _settle(tester);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'connected_moderation_settings_320');

    await tester.tap(find.text('Content-warning responses'));
    await _settle(tester);
    await tester.tap(find.text('Violence & distress'));
    await _settle(tester);
    await _showAndExpectOnScreen(tester, find.text('Gore'));
    expect(find.text('strobe → flashing'), findsOneWidget);
    await _capture(tester, 'cw_settings_expanded_320');
  });

  testWidgets('connected moderation: collapsed post reveal at narrow width', (
    tester,
  ) async {
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final post = Post(
      id: 'collapsed-post',
      author: const Profile(pubkey: _authorPubkey, nickname: _authorName),
      content: 'This post remains held behind the local reveal decision.',
      timestamp: DateTime.utc(2026, 1, 1),
      collapsed: true,
    );
    await _pumpConnected(
      tester,
      Scaffold(
        body: ListView(children: [PostCard(post: post)]),
      ),
      size: const Size(320, 900),
    );
    expect(
      find.textContaining('Collapsed by your moderation settings'),
      findsOneWidget,
    );
    expect(
      find.text('This post remains held behind the local reveal decision.'),
      findsNothing,
    );
    await _capture(tester, 'connected_collapsed_post_320');
    await tester.tap(find.text('Show anyway'));
    await _settle(tester);
    expect(
      find.text('This post remains held behind the local reveal decision.'),
      findsOneWidget,
    );
  });

  testWidgets('activity filters: mutual people and recent posts', (
    tester,
  ) async {
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await _pumpConnected(
      tester,
      const Scaffold(body: ProfileActivityTab(authorPubkey: _authorPubkey)),
      size: const Size(390, 844),
    );
    await _settle(tester);
    expect(find.text('Following'), findsNWidgets(2));
    expect(find.text('Followers'), findsNWidgets(2));
    await _capture(tester, 'activity_all');

    await tester.tap(find.text('Mutual'));
    await _settle(tester);
    expect(find.text(npub.shortPubkey(_namelessPubkey)), findsOneWidget);
    expect(find.text(npub.shortPubkey(_selfPubkey)), findsNothing);
    await _capture(tester, 'activity_mutual');

    await tester.tap(find.text('Recent posts'));
    await _settle(tester);
    expect(find.text('A held recent post'), findsOneWidget);
    expect(find.text('A held reply'), findsNothing);
    await _capture(tester, 'activity_posts');

    await tester.binding.setSurfaceSize(const Size(320, 900));
    await _settle(tester);
    expect(tester.takeException(), isNull);
    await _capture(tester, 'activity_posts_320');
  });

  testWidgets('account screen: local deletion confirmation', (tester) async {
    await tester.binding.setSurfaceSize(const Size(780, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final control = _DeleteAccountControl();
    await pumpLocalizedApp(
      tester,
      const AccountScreen(),
      responses: <String, Map<String, Object?>>{
        ..._responses(),
        'identity.state': <String, Object?>{
          'pubkey': _selfPubkey,
          'npub': _selfNpub,
          'custody': 'local',
          'revealable': true,
        },
      },
      appTheme: true,
      overrides: <Override>[appControlProvider.overrideWithValue(control)],
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await tester.dragUntilVisible(
      find.text('Delete account'),
      find.byType(ListView),
      const Offset(0, -240),
    );
    await _settle(tester);
    expect(find.text('Delete account'), findsOneWidget);
    await tester.tap(find.text('Delete account'));
    await _settle(tester);

    expect(find.text('Delete account from this device?'), findsOneWidget);
    expect(find.textContaining('sealed key, local database'), findsOneWidget);
    expect(control.deleted, isEmpty);
    await _capture(tester, 'account_delete_confirm');

    await tester.tap(find.widgetWithText(FilledButton, 'Delete account'));
    await _settle(tester);
    expect(control.deleted, <String>[_selfPubkey]);
  });

  testWidgets('account picker: local deletion confirmation', (tester) async {
    await tester.binding.setSurfaceSize(const Size(780, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    const slot = AccountSlot(
      pubkey8: 'a4311d4f',
      pubkey: _authorPubkey,
      mode: 'local',
      displayName: _authorName,
    );
    await pumpLocalizedApp(
      tester,
      AccountGate(
        failure: EngineInitException(
          stage: 'identity',
          reason: AccountReasons.chooseAccount,
          message: 'choose an account',
        ),
        onBoot: (_) => Future<bool>.value(true),
      ),
      appTheme: true,
      overrides: <Override>[
        accountSlotsProvider.overrideWith(
          (Ref ref) => Future<List<AccountSlot>>.value(<AccountSlot>[slot]),
        ),
      ],
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text(_authorName), findsOneWidget);
    await tester.tap(find.byTooltip('Delete account'));
    await _settle(tester);

    expect(find.text('Delete account from this device?'), findsOneWidget);
    expect(find.textContaining('$_authorName will be removed'), findsOneWidget);
    await _capture(tester, 'account_picker_delete_confirm');
  });

  testWidgets('sharing availability: live planes and archive coverage', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(780, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await pumpLocalizedApp(
      tester,
      const SharingScreen(),
      responses: sharingResponses(),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    expect(find.text('Serving'), findsOneWidget);
    await tester.drag(find.byType(ListView).first, const Offset(0, -400));
    await _settle(tester);
    expect(find.text('Archive coverage'), findsOneWidget);
    expect(find.textContaining('12 verified events held'), findsOneWidget);
    expect(
      find.textContaining('5 / 7 referenced objects verified'),
      findsOneWidget,
    );
    await _capture(tester, 'sharing_overview');

    await tester.tap(find.widgetWithText(Tab, 'Storage'));
    await _settle(tester);
    expect(find.text('Retention & storage'), findsOneWidget);
    expect(find.text('120 days'), findsOneWidget);
    expect(find.text('Total evictable cache limit'), findsOneWidget);
    expect(find.text('768 MiB'), findsOneWidget);
    await _capture(tester, 'sharing_storage');

    await tester.tap(find.text('Total evictable cache limit'));
    await _settle(tester);
    expect(find.text('Total evictable cache (MiB)'), findsOneWidget);
    await _capture(tester, 'sharing_storage_total');
    await tester.tap(find.text('Cancel'));
    await _settle(tester);

    await tester.tap(find.widgetWithText(Tab, 'Network'));
    await _settle(tester);
    expect(find.text('Sharing bandwidth'), findsOneWidget);
    expect(find.text('Reset sharing defaults'), findsOneWidget);
    await _capture(tester, 'sharing_network');

    await tester.tap(find.widgetWithText(Tab, 'Devices'));
    await _settle(tester);
    expect(find.text('Add availability device'), findsOneWidget);
    await _capture(tester, 'sharing_devices');
    await tester.tap(find.text('Add availability device'));
    await _settle(tester);
    expect(find.textContaining('-roster-version 4'), findsOneWidget);
    await _capture(tester, 'sharing_device_add');
    await tester.tap(find.text('Cancel'));
    await _settle(tester);
  });
}
