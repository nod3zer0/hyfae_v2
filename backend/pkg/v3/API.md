# Hyfae v3 API

Generated from the module registry — do not hand-edit; regenerate instead (see cmd/apidocgen).

Scope note: this lists the statically-registered modules. The composition root's host modules (`relayhost`, `suggesthost`, `net`) are registered at boot in cmd/hyfae_ffi and documented there, not here.

## calendar

### calendar.agenda

**Request**

| Field | Type |
|---|---|
| `since` | `int64` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `events` | `[]calendar.Event` |

### calendar.attendees

**Request**

| Field | Type |
|---|---|
| `eventId` | `string` |

**Response**

| Field | Type |
|---|---|
| `attendees` | `[]calendar.Attendee` |

### calendar.create

**Request**

| Field | Type |
|---|---|
| `d` | `string` |
| `title` | `string` |
| `summary` | `string` |
| `description` | `string` |
| `media` | `[]network.MediaAttachment` |
| `location` | `string` |
| `g` | `string` |
| `placeTag` | `string` |
| `tags` | `[]string` |
| `start` | `int64` |
| `end` | `int64` |

**Response**

| Field | Type |
|---|---|
| `event` | `calendar.Event` |
| `published` | `bool` |

### calendar.delete

**Request**

| Field | Type |
|---|---|
| `eventId` | `string` |

**Response**

| Field | Type |
|---|---|
| `deleted` | `bool` |
| `notesGone` | `int` |
| `published` | `bool` |

### calendar.deleteProximityAlert

**Request**

| Field | Type |
|---|---|
| `id` | `string` |

**Response**

| Field | Type |
|---|---|
| `deleted` | `bool` |

### calendar.feed

**Request**

| Field | Type |
|---|---|
| `askNetwork` | `bool` |
| `tags` | `[]string` |
| `placeTag` | `string` |
| `authors` | `[]string` |
| `attendingBy` | `[]string` |
| `boostedBy` | `[]string` |
| `nearGeohash` | `string` |
| `radiusMeters` | `int64` |
| `since` | `int64` |
| `limit` | `int` |
| `sort` | `string` |

**Response**

| Field | Type |
|---|---|
| `events` | `[]calendar.Event` |

### calendar.get

**Request**

| Field | Type |
|---|---|
| `eventId` | `string` |
| `coordinate` | `string` |
| `askNetwork` | `bool` |

**Response**

| Field | Type |
|---|---|
| `event` | `calendar.Event` |

### calendar.proximityAlerts

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `alerts` | `[]calendar.ProximityAlert` |

### calendar.rsvp

**Request**

| Field | Type |
|---|---|
| `eventId` | `string` |
| `status` | `string` |

**Response**

| Field | Type |
|---|---|
| `event` | `calendar.Event` |
| `status` | `string` |
| `published` | `bool` |

### calendar.setProximityAlert

**Request**

| Field | Type |
|---|---|
| `id` | `string` |
| `name` | `string` |
| `geohash` | `string` |
| `radiusMeters` | `int64` |

**Response**

| Field | Type |
|---|---|
| `alert` | `calendar.ProximityAlert` |

## circle

### circle.boost

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `content` | `string` |
| `tags` | `[]string` |
| `media` | `[]circle.MediaDescriptor` |
| `lang` | `string` |
| `translations` | `[]circle.PostTranslation` |
| `mentionPubkeys` | `[]string` |
| `geohash` | `string` |
| `eventCoordinate` | `string` |
| `quoteId` | `string` |
| `repostOf` | `string` |
| `parentId` | `string` |
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `post` | `circle.postEnvelope` |

### circle.comment

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `content` | `string` |
| `tags` | `[]string` |
| `media` | `[]circle.MediaDescriptor` |
| `lang` | `string` |
| `translations` | `[]circle.PostTranslation` |
| `mentionPubkeys` | `[]string` |
| `geohash` | `string` |
| `eventCoordinate` | `string` |
| `quoteId` | `string` |
| `repostOf` | `string` |
| `parentId` | `string` |
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `post` | `circle.postEnvelope` |

### circle.create

**Request**

| Field | Type |
|---|---|
| `name` | `string` |
| `visibility` | `string` |
| `invites` | `[]circle.MemberGrant` |
| `publicMailbox` | `bool` |

**Response**

| Field | Type |
|---|---|
| `circle` | `circle.CircleInfo` |

### circle.feed

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]circle.postEnvelope` |

### circle.invite

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `pubkey` | `string` |
| `role` | `string` |

**Response**

| Field | Type |
|---|---|
| `inviteId` | `string` |
| `circleId` | `string` |
| `circleName` | `string` |
| `visibility` | `string` |
| `inviter` | `string` |
| `invitee` | `string` |
| `role` | `string` |
| `status` | `string` |
| `createdAt` | `int64` |
| `updatedAt` | `int64` |
| `responseAt` | `int64` |
| `rev` | `int64` |
| `sig` | `string` |

### circle.list

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `circles` | `[]circle.CircleInfo` |

### circle.media

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `cid` | `string` |
| `sha256` | `string` |

**Response**

| Field | Type |
|---|---|
| `dataBase64` | `string` |
| `mimeType` | `string` |
| `name` | `string` |
| `size` | `int64` |

### circle.membershipState

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `invitations` | `[]circle.Invitation` |
| `requests` | `[]circle.JoinRequest` |

### circle.post

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `content` | `string` |
| `tags` | `[]string` |
| `media` | `[]circle.MediaDescriptor` |
| `lang` | `string` |
| `translations` | `[]circle.PostTranslation` |
| `mentionPubkeys` | `[]string` |
| `geohash` | `string` |
| `eventCoordinate` | `string` |
| `quoteId` | `string` |
| `repostOf` | `string` |
| `parentId` | `string` |
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `post` | `circle.postEnvelope` |

### circle.putMedia

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `filePath` | `string` |
| `dataBase64` | `string` |
| `mimeType` | `string` |
| `name` | `string` |
| `width` | `int` |
| `height` | `int` |

**Response**

| Field | Type |
|---|---|
| `descriptor` | `circle.MediaDescriptor` |

### circle.rate

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `postId` | `string` |
| `agreement` | `float64` |
| `quality` | `float64` |

**Response**

| Field | Type |
|---|---|
| `numRaters` | `int` |
| `avgQuality` | `float64` |
| `avgAgreement` | `float64` |

### circle.removeMember

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `pubkey` | `string` |
| `role` | `string` |

**Response**

| Field | Type |
|---|---|
| `circle` | `circle.CircleInfo` |

### circle.requestKey

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `epoch` | `int64` |

**Response**

| Field | Type |
|---|---|
| `requested` | `bool` |

### circle.requestMembership

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `role` | `string` |
| `message` | `string` |

**Response**

| Field | Type |
|---|---|
| `requestId` | `string` |
| `circleId` | `string` |
| `circleName` | `string` |
| `requester` | `string` |
| `role` | `string` |
| `message` | `string` |
| `status` | `string` |
| `createdAt` | `int64` |
| `updatedAt` | `int64` |
| `responseAt` | `int64` |
| `reviewer` | `string` |
| `rev` | `int64` |
| `sig` | `string` |

### circle.respondInvitation

**Request**

| Field | Type |
|---|---|
| `inviteId` | `string` |
| `accept` | `bool` |

**Response**

| Field | Type |
|---|---|
| `inviteId` | `string` |
| `circleId` | `string` |
| `circleName` | `string` |
| `visibility` | `string` |
| `inviter` | `string` |
| `invitee` | `string` |
| `role` | `string` |
| `status` | `string` |
| `createdAt` | `int64` |
| `updatedAt` | `int64` |
| `responseAt` | `int64` |
| `rev` | `int64` |
| `sig` | `string` |

### circle.reviewMembershipRequest

**Request**

| Field | Type |
|---|---|
| `requestId` | `string` |
| `accept` | `bool` |
| `role` | `string` |

**Response**

| Field | Type |
|---|---|
| `requestId` | `string` |
| `circleId` | `string` |
| `circleName` | `string` |
| `requester` | `string` |
| `role` | `string` |
| `message` | `string` |
| `status` | `string` |
| `createdAt` | `int64` |
| `updatedAt` | `int64` |
| `responseAt` | `int64` |
| `reviewer` | `string` |
| `rev` | `int64` |
| `sig` | `string` |

### circle.setOutboundSharing

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `outboundSharing` | `string` |

**Response**

| Field | Type |
|---|---|
| `circle` | `circle.CircleInfo` |

### circle.setRole

**Request**

| Field | Type |
|---|---|
| `circleId` | `string` |
| `pubkey` | `string` |
| `role` | `string` |

**Response**

| Field | Type |
|---|---|
| `circle` | `circle.CircleInfo` |

### circle.share

**Request**

| Field | Type |
|---|---|
| `sourceCircleId` | `string` |
| `postId` | `string` |
| `destinationCircleId` | `string` |

**Response**

| Field | Type |
|---|---|
| `post` | `circle.postEnvelope` |
| `publicPostId` | `string` |
| `published` | `bool` |

## comment

### comment.activeThreads

**Request**

| Field | Type |
|---|---|
| `since` | `int64` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `threads` | `[]comment.ActiveThread` |

### comment.create

**Request**

| Field | Type |
|---|---|
| `rootId` | `string` |
| `parentId` | `string` |
| `content` | `string` |
| `media` | `[]network.MediaAttachment` |
| `quote` | `string` |
| `prefix` | `string` |
| `suffix` | `string` |
| `agreement` | `float64` |
| `quality` | `float64` |
| `mentionPubkeys` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `comment` | `network.Note` |
| `published` | `bool` |

### comment.list

**Request**

| Field | Type |
|---|---|
| `rootId` | `string` |
| `sort` | `string` |
| `askNetwork` | `bool` |

**Response**

| Field | Type |
|---|---|
| `comments` | `[]network.Note` |
| `agreements` | `map[string]float64` |
| `agreementMeans` | `map[string]float64` |
| `pending` | `bool` |
| `queryId` | `string` |
| `askIssued` | `bool` |
| `hidden` | `int` |

## dm

### dm.conversations

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `conversations` | `[]repository.DM` |

### dm.history

**Request**

| Field | Type |
|---|---|
| `peerPubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `messages` | `[]repository.DM` |

### dm.send

**Request**

| Field | Type |
|---|---|
| `peerPubkey` | `string` |
| `content` | `string` |
| `refs` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `message` | `repository.DM` |

## follow

### follow.add

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |

### follow.list

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

### follow.person

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `following` | `[]string` |
| `followers` | `[]string` |

### follow.remove

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |

## identity

### identity.changePassword

**Request**

| Field | Type |
|---|---|
| `current` | `string` |
| `next` | `string` |

**Response**

| Field | Type |
|---|---|
| `changed` | `bool` |
| `reason` | `string` |
| `sealedKey` | `string` |

### identity.exportEncrypted

**Request**

| Field | Type |
|---|---|
| `password` | `string` |

**Response**

| Field | Type |
|---|---|
| `ncryptsec` | `string` |
| `reason` | `string` |

### identity.reveal

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `mnemonic` | `string` |

### identity.state

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `npub` | `string` |
| `custody` | `string` |
| `revealable` | `bool` |
| `legacyPlaintext` | `string` |

### identity.whoami

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `npub` | `string` |
| `anonymous` | `bool` |

## mailbox

### mailbox.configure

**Request**

| Field | Type |
|---|---|
| `family` | `string` |

**Response**

| Field | Type |
|---|---|
| `family` | `string` |

## media

### media.get

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |
| `sha256` | `string` |
| `url` | `string` |
| `fallbacks` | `[]string` |
| `expectedSize` | `int64` |
| `author` | `string` |
| `tags` | `[]string` |
| `authoredAt` | `int64` |
| `background` | `bool` |

**Response**

| Field | Type |
|---|---|
| `source` | `string` |
| `path` | `string` |
| `sha256` | `string` |
| `cid` | `string` |
| `kept` | `bool` |
| `transient` | `bool` |
| `notKeptReason` | `string` |

### media.outbox.cancel

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |

**Response**

_None._

### media.outbox.enqueue

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |

**Response**

_None._

### media.outbox.get

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |

**Response**

| Field | Type |
|---|---|
| `row` | `repository.MediaOutboxRow` |

### media.outbox.list

**Request**

| Field | Type |
|---|---|
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `rows` | `[]repository.MediaOutboxRow` |
| `pendingCount` | `int` |

### media.outbox.retry

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |

**Response**

_None._

### media.pin

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |

**Response**

| Field | Type |
|---|---|
| `pinned` | `bool` |

### media.put

**Request**

| Field | Type |
|---|---|
| `filePath` | `string` |
| `dataBase64` | `string` |

**Response**

| Field | Type |
|---|---|
| `cid` | `string` |
| `sha256` | `string` |
| `size` | `int64` |
| `url` | `string` |

### media.stats

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `totalBytes` | `int64` |
| `pinnedBytes` | `int64` |
| `pinnedCount` | `int` |
| `cacheCount` | `int` |
| `totalCount` | `int` |
| `latestLastAccessUnix` | `int64` |
| `physical` | `repository.MediaPhysicalUsage` |
| `physicalSemantics` | `string` |
| `authorshipSemantics` | `string` |

### media.transport.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `blossomServer` | `string` |
| `turnServers` | `[]rtc.ICEServer` |

### media.transport.set

**Request**

| Field | Type |
|---|---|
| `blossomServer` | `string` |
| `turnServers` | `[]rtc.ICEServer` |

**Response**

_None._

### media.unpin

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |

**Response**

| Field | Type |
|---|---|
| `pinned` | `bool` |

## moderation

### moderation.attestMigration

**Request**

| Field | Type |
|---|---|
| `newPubkey` | `string` |
| `fromPubkey` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PersonLabel` |
| `published` | `bool` |

### moderation.attestRealPerson

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PersonLabel` |
| `published` | `bool` |

### moderation.claimMigration

**Request**

| Field | Type |
|---|---|
| `fromPubkey` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PersonLabel` |
| `published` | `bool` |

### moderation.curatedList.decide

**Request**

| Field | Type |
|---|---|
| `proposalEventId` | `string` |
| `accept` | `bool` |
| `note` | `string` |

**Response**

| Field | Type |
|---|---|
| `decision` | `moderation.ModerationDecision` |
| `list` | `moderation.CuratedListView` |
| `published` | `bool` |

### moderation.curatedList.exception

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `except` | `bool` |

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `except` | `bool` |

### moderation.curatedList.get

**Request**

| Field | Type |
|---|---|
| `author` | `string` |
| `listId` | `string` |

**Response**

| Field | Type |
|---|---|
| `list` | `moderation.CuratedListView` |
| `revisions` | `[]moderation.CuratedListRevision` |
| `proposals` | `[]moderation.CuratedListProposalView` |

### moderation.curatedList.index

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `items` | `[]moderation.CuratedListView` |

### moderation.curatedList.propose

**Request**

| Field | Type |
|---|---|
| `author` | `string` |
| `listId` | `string` |
| `reportEventId` | `string` |
| `action` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `proposal` | `moderation.ModerationProposal` |
| `published` | `bool` |

### moderation.curatedList.save

**Request**

| Field | Type |
|---|---|
| `listId` | `string` |
| `name` | `string` |
| `scope` | `string` |
| `policy` | `string` |
| `forkedAuthor` | `string` |
| `forkedListId` | `string` |

**Response**

| Field | Type |
|---|---|
| `list` | `moderation.CuratedListView` |
| `published` | `bool` |

### moderation.curatedList.subscribe

**Request**

| Field | Type |
|---|---|
| `author` | `string` |
| `listId` | `string` |
| `policy` | `string` |

**Response**

| Field | Type |
|---|---|
| `author` | `string` |
| `listId` | `string` |
| `policy` | `string` |

### moderation.cwCategories

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `categories` | `[]moderation.CwCategoryCount` |

### moderation.cwSettings.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `unblurred` | `[]string` |
| `blur` | `[]string` |

### moderation.cwSettings.set

**Request**

| Field | Type |
|---|---|
| `unblurred` | `[]string` |
| `blur` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `unblurred` | `[]string` |
| `blur` | `[]string` |

### moderation.declareCompromised

**Request**

| Field | Type |
|---|---|
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PersonLabel` |
| `published` | `bool` |

### moderation.effectPrefs.get

**Request**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |
| `scopes` | `map[string][]string` |

**Response**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |
| `scopes` | `map[string][]string` |

### moderation.effectPrefs.set

**Request**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |
| `scopes` | `map[string][]string` |

**Response**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |
| `scopes` | `map[string][]string` |

### moderation.flag

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PostLabel` |
| `published` | `bool` |

### moderation.flagMedia

**Request**

| Field | Type |
|---|---|
| `sha256` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.MediaLabel` |
| `published` | `bool` |

### moderation.flagObject

**Request**

| Field | Type |
|---|---|
| `url` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.URLLabel` |
| `published` | `bool` |

### moderation.flagPerson

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PersonLabel` |
| `published` | `bool` |

### moderation.flaggerDetail

**Request**

| Field | Type |
|---|---|
| `labeler` | `string` |

**Response**

| Field | Type |
|---|---|
| `labelerPubkey` | `string` |
| `overallTrust` | `float64` |
| `flagTrust` | `float64` |
| `excludedTags` | `[]string` |
| `flags` | `[]moderation.FlaggerDetailFlag` |
| `axisTrust` | `[]moderation.FlaggerAxis` |
| `actingIncomplete` | `bool` |

### moderation.flaggerPolicy.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `excluded` | `[]string` |

### moderation.flaggerPolicy.set

**Request**

| Field | Type |
|---|---|
| `excluded` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `excluded` | `[]string` |

### moderation.flaggerRoster

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `items` | `[]moderation.FlaggerRosterItem` |
| `actingIncomplete` | `bool` |

### moderation.friendFlags

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `flags` | `[]moderation.FriendFlag` |

### moderation.getEffects

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `enabled` | `bool` |

### moderation.hiddenLog

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `mutedAuthors` | `[]moderation.HiddenMutedAuthor` |
| `blockedTags` | `[]moderation.HiddenBlockedTag` |
| `applied` | `[]moderation.HiddenAppliedVerdict` |
| `suppressions` | `[]moderation.HiddenSuppression` |

### moderation.identityStatus

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `compromised` | `bool` |
| `continues` | `[]moderation.Migration` |
| `succeededBy` | `[]moderation.Migration` |

### moderation.labelDefinition.list

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `items` | `[]moderation.LabelDefinition` |

### moderation.labelDefinition.save

**Request**

| Field | Type |
|---|---|
| `value` | `string` |
| `displayName` | `string` |
| `description` | `string` |
| `targets` | `[]string` |
| `evidenceGuidance` | `string` |
| `effect` | `string` |
| `tagScopes` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `definition` | `moderation.LabelDefinition` |
| `published` | `bool` |

### moderation.mediaFlags

**Request**

| Field | Type |
|---|---|
| `sha256` | `string` |

**Response**

| Field | Type |
|---|---|
| `trusted` | `[]moderation.TrustedMediaLabel` |
| `untrusted` | `[]moderation.TrustedMediaLabel` |
| `cwBlur` | `[]string` |

### moderation.mediaTagSuggestions

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `suggestions` | `[]moderation.MediaTagSuggestion` |

### moderation.mute

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

### moderation.mutes

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

### moderation.networkContext

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `firstSeen` | `int64` |
| `followers` | `[]moderation.NetworkPerson` |
| `vouchers` | `[]moderation.NetworkPerson` |
| `observedAttestationCount` | `int` |
| `trustedAttestationCount` | `int` |
| `trustedAttesters` | `[]moderation.NetworkPerson` |
| `reports` | `[]moderation.NetworkReport` |
| `listCitations` | `[]moderation.NetworkListCitation` |
| `listException` | `bool` |

### moderation.objectFlags

**Request**

| Field | Type |
|---|---|
| `url` | `string` |

**Response**

| Field | Type |
|---|---|
| `trusted` | `[]moderation.TrustedURLLabel` |
| `untrusted` | `[]moderation.TrustedURLLabel` |

### moderation.personFlagInbox

**Request**

| Field | Type |
|---|---|
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `items` | `[]moderation.PersonFlagInboxItem` |

### moderation.personFlags

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `trusted` | `[]moderation.TrustedPersonLabel` |
| `untrusted` | `[]moderation.TrustedPersonLabel` |

### moderation.postLabels

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `trusted` | `[]moderation.TrustedLabel` |
| `untrusted` | `[]moderation.TrustedLabel` |
| `applied` | `[]moderation.AppliedLabel` |
| `prompt` | `[]moderation.AppliedLabel` |
| `effectsEnabled` | `bool` |
| `cwBlur` | `[]string` |

### moderation.postLabelsBatch

**Request**

| Field | Type |
|---|---|
| `postIds` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]moderation.PostLabelsBatchItem` |
| `effectsEnabled` | `bool` |
| `cwBlur` | `[]string` |

### moderation.realPersonStanding

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `attestedCount` | `int` |
| `trustedCount` | `int` |
| `trustedAttesters` | `[]string` |

### moderation.reportDetail

**Request**

| Field | Type |
|---|---|
| `reportEventId` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PersonLabel` |
| `agreeVoters` | `[]string` |
| `disagreeVoters` | `[]string` |
| `evidence` | `[]repository.PostLabel` |
| `responses` | `[]moderation.ModerationProposal` |
| `proposals` | `[]moderation.ModerationProposal` |
| `citations` | `[]repository.ModerationListEntry` |

### moderation.reportResponse

**Request**

| Field | Type |
|---|---|
| `reportEventId` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `proposal` | `moderation.ModerationProposal` |
| `published` | `bool` |

### moderation.setEffects

**Request**

| Field | Type |
|---|---|
| `enabled` | `bool` |

**Response**

| Field | Type |
|---|---|
| `enabled` | `bool` |

### moderation.setFlaggerExclusion

**Request**

| Field | Type |
|---|---|
| `labeler` | `string` |
| `tag` | `string` |
| `excluded` | `bool` |

**Response**

| Field | Type |
|---|---|
| `tags` | `[]string` |

### moderation.setLabelSuppression

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `suppressed` | `bool` |

**Response**

| Field | Type |
|---|---|
| `suppressed` | `bool` |

### moderation.setVouches

**Request**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |
| `published` | `bool` |

### moderation.tagPost

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `tag` | `string` |
| `reason` | `string` |

**Response**

| Field | Type |
|---|---|
| `label` | `repository.PostLabel` |
| `published` | `bool` |

### moderation.unflag

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `namespace` | `string` |
| `value` | `string` |

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |
| `removed` | `bool` |

### moderation.unmute

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

### moderation.vote

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `labeler` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `agree` | `bool` |

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |
| `flaggerTrust` | `float64` |

### moderation.votePerson

**Request**

| Field | Type |
|---|---|
| `labelEventId` | `string` |
| `labeler` | `string` |
| `namespace` | `string` |
| `value` | `string` |
| `agree` | `bool` |

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |
| `flaggerTrust` | `float64` |

### moderation.vouches.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |
| `published` | `bool` |

## noticetrust

### noticetrust.audit

**Request**

| Field | Type |
|---|---|
| `forwarder` | `string` |
| `author` | `string` |
| `postId` | `string` |
| `noticedAt` | `time.Time` |
| `found` | `bool` |
| `signerPubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `verdict` | `string` |
| `applied` | `bool` |

## notification

### notification.list

**Request**

| Field | Type |
|---|---|
| `unreadOnly` | `bool` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `items` | `[]notification.ListItem` |
| `unreadCount` | `int` |

### notification.markRead

**Request**

| Field | Type |
|---|---|
| `ids` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `unreadCount` | `int` |

### notification.raise

**Request**

| Field | Type |
|---|---|
| `type` | `string` |
| `payload` | `[]uint8` |

**Response**

| Field | Type |
|---|---|
| `id` | `string` |

### notification.refreshContribution

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `raised` | `int` |

### notification.refreshImpact

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `raised` | `int` |

## post

### post.answerDeletionAsk

**Request**

| Field | Type |
|---|---|
| `noteId` | `string` |
| `answer` | `string` |

**Response**

_None._

### post.authorTagVerdicts

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `verdicts` | `[]repository.AuthorTagVerdictRow` |

### post.blockAuthor

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `purged` | `int` |

### post.blockObject

**Request**

| Field | Type |
|---|---|
| `kind` | `string` |
| `value` | `string` |

**Response**

_None._

### post.blockTag

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `purged` | `int` |

### post.blockTagFrom

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `purged` | `int` |

### post.blockedAuthorVerdicts

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `verdicts` | `[]repository.AuthorBlockVerdict` |

### post.blockedAuthors

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

### post.blockedObjects

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `objects` | `[]repository.BlockedObject` |

### post.boosts

**Request**

| Field | Type |
|---|---|
| `reposter` | `string` |
| `limit` | `int` |
| `before` | `post.BoostCursor` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]post.PostWithEngagement` |
| `hasMore` | `bool` |
| `nextCursor` | `post.BoostCursor` |

### post.create

**Request**

| Field | Type |
|---|---|
| `content` | `string` |
| `tags` | `[]string` |
| `media` | `[]network.MediaAttachment` |
| `mentionsPostId` | `string` |
| `mentionPubkeys` | `[]string` |
| `lang` | `string` |
| `translateOf` | `string` |
| `quoteId` | `string` |
| `g` | `string` |
| `eventId` | `string` |

**Response**

| Field | Type |
|---|---|
| `note` | `network.Note` |
| `published` | `bool` |

### post.delete

**Request**

| Field | Type |
|---|---|
| `id` | `string` |

**Response**

| Field | Type |
|---|---|
| `deleted` | `bool` |
| `notesGone` | `int` |
| `published` | `bool` |

### post.discoveryFeed

**Request**

| Field | Type |
|---|---|
| `limit` | `int` |
| `offset` | `int` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]post.PostWithEngagement` |
| `consultedRelays` | `[]string` |
| `pending` | `bool` |
| `queryId` | `string` |
| `askIssued` | `bool` |
| `hidden` | `post.FeedHidden` |
| `hasMore` | `bool` |
| `nextCursor` | `post.FeedCursor` |
| `sparseLocality` | `[]string` |
| `ask` | `repository.FeedAsk` |

### post.editions

**Request**

| Field | Type |
|---|---|
| `id` | `string` |

**Response**

| Field | Type |
|---|---|
| `editions` | `[]post.EditionSummary` |

### post.feed

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `_intent` | `string` |
| `authors` | `[]string` |
| `boostedBy` | `[]string` |
| `limit` | `int` |
| `tags` | `[]string` |
| `exclude` | `[]string` |
| `objects` | `[]repository.ObjectRef` |
| `matchAll` | `bool` |
| `rank` | `post.FeedRankParams` |
| `widen` | `bool` |
| `includeRead` | `bool` |
| `hasMedia` | `bool` |
| `askNetwork` | `bool` |
| `before` | `post.FeedCursor` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]post.PostWithEngagement` |
| `consultedRelays` | `[]string` |
| `pending` | `bool` |
| `queryId` | `string` |
| `askIssued` | `bool` |
| `hidden` | `post.FeedHidden` |
| `hasMore` | `bool` |
| `nextCursor` | `post.FeedCursor` |
| `sparseLocality` | `[]string` |
| `ask` | `repository.FeedAsk` |

`boostedBy` unions followed reposters' targets into the ordinary author/tag
feed before moderation, ranking, and paging. Rows remain the original target;
`PostWithEngagement.boostedBy` lists reposters and `boostedAt` is the newest
observed boost time. Wrapper events are never emitted as separate feed rows.

### post.fetchById

**Request**

| Field | Type |
|---|---|
| `id` | `string` |
| `relays` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `note` | `network.Note` |
| `found` | `bool` |
| `kept` | `bool` |
| `transient` | `bool` |
| `notKeptReason` | `string` |

### post.get

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `post` | `post.PostWithEngagement` |

### post.markRead

**Request**

| Field | Type |
|---|---|
| `postIds` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `marked` | `int` |

### post.mentions

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]post.PostWithEngagement` |

### post.muteTag

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

_None._

### post.muteTagFrom

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `purged` | `int` |

### post.mutedTags

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `tags` | `[]string` |

### post.personContent

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]network.Note` |
| `comments` | `[]network.Note` |

### post.pinDeletionAsks

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `asks` | `[]post.DeletionAsk` |

### post.pinNote

**Request**

| Field | Type |
|---|---|
| `noteId` | `string` |
| `scope` | `string` |
| `value` | `string` |

**Response**

| Field | Type |
|---|---|
| `noteId` | `string` |
| `scope` | `string` |
| `owner` | `string` |
| `value` | `string` |
| `pinnedAt` | `int64` |

### post.pinState

**Request**

| Field | Type |
|---|---|
| `noteId` | `string` |

**Response**

| Field | Type |
|---|---|
| `saved` | `bool` |
| `evidence` | `bool` |

### post.related

**Request**

| Field | Type |
|---|---|
| `tags` | `[]string` |
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]post.RelatedPost` |

### post.repost

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `repost` | `repository.Repost` |
| `published` | `bool` |

### post.savedList

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `notes` | `[]network.Note` |

### post.shelf

**Request**

| Field | Type |
|---|---|
| `author` | `string` |
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `posts` | `[]post.PostWithEngagement` |

### post.suggestTags

**Request**

| Field | Type |
|---|---|
| `content` | `string` |
| `tags` | `[]string` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `suggestions` | `[]post.TagSuggestion` |

### post.tagCounts

**Request**

| Field | Type |
|---|---|
| `prefix` | `string` |

**Response**

| Field | Type |
|---|---|
| `tags` | `[]repository.TagCount` |
| `blocked` | `[]string` |

### post.tagNewest

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `newest` | `map[string]int64` |

### post.tombstone

**Request**

| Field | Type |
|---|---|
| `id` | `string` |

**Response**

| Field | Type |
|---|---|
| `found` | `bool` |
| `kind` | `string` |
| `tag` | `string` |
| `author` | `string` |
| `stillBlocked` | `bool` |

### post.trendingObjects

**Request**

| Field | Type |
|---|---|
| `windowHours` | `int` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `objects` | `[]repository.ObjectCount` |

### post.trendingTags

**Request**

| Field | Type |
|---|---|
| `windowHours` | `int` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `tags` | `[]repository.TagCount` |

### post.unblockAuthor

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

_None._

### post.unblockObject

**Request**

| Field | Type |
|---|---|
| `kind` | `string` |
| `value` | `string` |

**Response**

_None._

### post.unblockTag

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

_None._

### post.unblockTagFrom

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `purged` | `int` |

### post.unmuteTag

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

_None._

### post.unmuteTagFrom

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `purged` | `int` |

### post.unpinNote

**Request**

| Field | Type |
|---|---|
| `noteId` | `string` |
| `scope` | `string` |
| `value` | `string` |

**Response**

_None._

## preview

### preview.get

**Request**

| Field | Type |
|---|---|
| `urls` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `rows` | `[]repository.URLPreview` |
| `pending` | `[]string` |

## profile

### profile.fetch

**Request**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `fetched` | `int` |

### profile.get

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `name` | `string` |
| `avatarUrl` | `string` |
| `about` | `string` |
| `website` | `string` |
| `avatarCid` | `string` |
| `avatarSha256` | `string` |
| `capabilities` | `[]string` |

### profile.set

**Request**

| Field | Type |
|---|---|
| `name` | `string` |
| `avatarUrl` | `string` |
| `about` | `string` |
| `website` | `string` |
| `avatarCid` | `string` |
| `avatarSha256` | `string` |

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |

## rating

### rating.acceptAliases

**Request**

| Field | Type |
|---|---|
| `eventIds` | `[]string` |
| `pinnedTags` | `[]string` |
| `confirmGroupKey` | `string` |

**Response**

| Field | Type |
|---|---|
| `accepted` | `bool` |
| `conflicts` | `[]rating.AliasConflict` |

### rating.aliasOverview

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `declarations` | `[]repository.TagAlias` |
| `suggestions` | `[]rating.AliasSuggestion` |
| `dismissed` | `[]rating.AliasSuggestion` |
| `groups` | `[]rating.AliasGroup` |
| `withdrawals` | `[]repository.TagAliasWithdrawal` |

### rating.aliasPreview

**Request**

| Field | Type |
|---|---|
| `eventIds` | `[]string` |
| `pinnedTags` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `groups` | `[]rating.AliasGroup` |
| `conflicts` | `[]rating.AliasConflict` |
| `wantTags` | `[]string` |
| `key` | `string` |

### rating.aliasesFor

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `aliases` | `[]rating.AliasEntry` |

### rating.declareAlias

**Request**

| Field | Type |
|---|---|
| `tagA` | `string` |
| `tagB` | `string` |

**Response**

| Field | Type |
|---|---|
| `alias` | `repository.TagAlias` |
| `published` | `bool` |

### rating.dismissAliases

**Request**

| Field | Type |
|---|---|
| `eventIds` | `[]string` |

**Response**

_None._

### rating.dispute

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `dispute` | `repository.TagDispute` |
| `published` | `bool` |

### rating.disputesFor

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `disputes` | `[]repository.TagDispute` |

### rating.followedAgreements

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `agreements` | `[]rating.FriendAgreement` |
| `split` | `rating.FriendSplit` |

### rating.followedTrustOf

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `tags` | `[]rating.FriendTrustTag` |

### rating.get

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `rated` | `bool` |
| `agreement` | `float64` |
| `quality` | `float64` |
| `source` | `string` |

### rating.history

**Request**

| Field | Type |
|---|---|
| `person` | `string` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `ratings` | `[]repository.RatingHistoryItem` |

### rating.rate

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `agreement` | `float64` |
| `quality` | `float64` |

**Response**

| Field | Type |
|---|---|
| `rating` | `repository.Rating` |
| `updatedTrust` | `map[string]float64` |
| `published` | `bool` |

### rating.removeAliases

**Request**

| Field | Type |
|---|---|
| `eventIds` | `[]string` |

**Response**

_None._

### rating.resolveDispute

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `tag` | `string` |
| `disputerPubkey` | `string` |
| `valid` | `bool` |

**Response**

| Field | Type |
|---|---|
| `dispute` | `repository.TagDispute` |

### rating.selfVector

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `entries` | `[]rating.SelfVectorEntry` |

### rating.setAliasDisplay

**Request**

| Field | Type |
|---|---|
| `members` | `[]string` |
| `displayTag` | `string` |

**Response**

_None._

### rating.setTrust

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `person` | `string` |
| `score` | `float64` |

**Response**

| Field | Type |
|---|---|
| `score` | `float64` |

### rating.trust

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `person` | `string` |
| `literal` | `bool` |

**Response**

| Field | Type |
|---|---|
| `score` | `float64` |
| `found` | `bool` |

### rating.trustBreakdown

**Request**

| Field | Type |
|---|---|
| `person` | `string` |
| `tags` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `tags` | `map[string]rating.TrustBreakdownTag` |

### rating.trustForPerson

**Request**

| Field | Type |
|---|---|
| `person` | `string` |
| `tags` | `[]string` |
| `literal` | `bool` |

**Response**

| Field | Type |
|---|---|
| `trust` | `map[string]float64` |

### rating.undoDismissAlias

**Request**

| Field | Type |
|---|---|
| `tagA` | `string` |
| `tagB` | `string` |

**Response**

_None._

### rating.undoRemoveAliases

**Request**

| Field | Type |
|---|---|
| `eventIds` | `[]string` |

**Response**

_None._

### rating.withdrawAlias

**Request**

| Field | Type |
|---|---|
| `eventId` | `string` |

**Response**

| Field | Type |
|---|---|
| `declaration` | `repository.TagAlias` |
| `published` | `bool` |

## relay

### relay.add

**Request**

| Field | Type |
|---|---|
| `url` | `string` |
| `relayType` | `string` |

**Response**

| Field | Type |
|---|---|
| `ok` | `bool` |

### relay.list

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `items` | `[]relay.ListItem` |

### relay.map

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `self` | `relay.MapSelf` |
| `relays` | `[]relay.MapRelay` |
| `tags` | `[]relay.MapTag` |
| `peers` | `[]relay.MapPeer` |

### relay.remove

**Request**

| Field | Type |
|---|---|
| `url` | `string` |

**Response**

| Field | Type |
|---|---|
| `ok` | `bool` |

### relay.set_enabled

**Request**

| Field | Type |
|---|---|
| `url` | `string` |
| `enabled` | `bool` |

**Response**

| Field | Type |
|---|---|
| `ok` | `bool` |

### relay.set_profile

**Request**

| Field | Type |
|---|---|
| `profile` | `string` |

**Response**

| Field | Type |
|---|---|
| `ok` | `bool` |
| `budget` | `int` |

### relay.set_serve_capacity

**Request**

| Field | Type |
|---|---|
| `capacity` | `int` |

**Response**

| Field | Type |
|---|---|
| `ok` | `bool` |
| `capacity` | `int` |

### relay.set_type

**Request**

| Field | Type |
|---|---|
| `url` | `string` |
| `relayType` | `string` |

**Response**

| Field | Type |
|---|---|
| `ok` | `bool` |

### relay.state

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `profile` | `string` |
| `budget` | `int` |
| `capacity` | `int` |

## rendezvous

### rendezvous.contribution

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `self` | `rendezvous.ContributionPeer` |
| `peers` | `[]rendezvous.ContributionPeer` |

### rendezvous.coverage.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `totalFollows` | `int` |
| `reachableFollows` | `int` |
| `coverageRatio` | `float64` |
| `perRelay` | `[]rendezvous.RelayCoverageItem` |

### rendezvous.graph

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `self` | `string` |
| `people` | `[]rendezvous.GraphPerson` |
| `follows` | `[]rendezvous.GraphFollowEdge` |
| `relays` | `[]rendezvous.GraphRelay` |
| `selfRelays` | `[]rendezvous.GraphSelfRelay` |

### rendezvous.noticeCoverage

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `entries` | `[]rendezvous.NoticeCoverageEntry` |

### rendezvous.participation

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `self` | `rendezvous.ParticipationPeer` |
| `peers` | `[]rendezvous.ParticipationPeer` |

### rendezvous.people.activeInTag

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |

**Response**

| Field | Type |
|---|---|
| `tag` | `string` |
| `people` | `[]rendezvous.ActivePerson` |

### rendezvous.people.recommend

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `people` | `[]rendezvous.ActivePerson` |

### rendezvous.relayList.fetch

**Request**

| Field | Type |
|---|---|
| `pubkeys` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `fetched` | `int` |

### rendezvous.relayList.publish

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `published` | `bool` |
| `relays` | `[]string` |

### rendezvous.studyCohort

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `self` | `rendezvous.StudyCohortIdentity` |
| `follows` | `[]rendezvous.GraphFollowEdge` |
| `relays` | `[]rendezvous.GraphRelay` |
| `ownRelays` | `[]rendezvous.GraphSelfRelay` |
| `postCounts` | `map[string]int` |
| `posts` | `[]rendezvous.StudyCohortPost` |

`posts` is the bounded authored-content stream: kinds 1 (post), 1111
(comment), 6/16 (post/calendar repost), and 31923 (calendar event). Each row
carries text, topic tags, author, ID, creation time, and observed relay
origins. Repost rows also carry `targetId`, `targetKind`, and `targetAuthor`.
Calendar rows and calendar-repost targets carry `title`, `location`, `start`,
and `end` when present. `postCounts` uses the same kind keys.

### rendezvous.studySnapshot

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `self` | `string` |
| `people` | `[]rendezvous.StudyPerson` |
| `follows` | `[]rendezvous.GraphFollowEdge` |
| `relays` | `[]rendezvous.GraphRelay` |
| `selfRelays` | `[]rendezvous.GraphSelfRelay` |
| `relaysTruncated` | `int` |

### rendezvous.wantlist.broadcast

**Request**

| Field | Type |
|---|---|
| `type` | `string` |
| `tag` | `string` |
| `author` | `string` |
| `since` | `int64` |
| `until` | `int64` |
| `mode` | `string` |
| `eventId` | `string` |
| `dTag` | `string` |
| `kind` | `int` |
| `query` | `string` |

**Response**

| Field | Type |
|---|---|
| `queryId` | `string` |
| `handle` | `string` |

### rendezvous.watermark.check

**Request**

| Field | Type |
|---|---|
| `author` | `string` |
| `week` | `string` |
| `counts` | `map[string]int` |

**Response**

| Field | Type |
|---|---|
| `gap` | `bool` |
| `kind` | `string` |
| `miss` | `int` |
| `since` | `int64` |

### rendezvous.watermark.publish

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `week` | `string` |
| `counts` | `map[string]int` |

## retention

### retention.apply

**Request**

| Field | Type |
|---|---|
| `planId` | `string` |
| `confirm` | `bool` |

**Response**

| Field | Type |
|---|---|
| `planId` | `string` |
| `status` | `string` |
| `preparedAt` | `int64` |
| `proposedConfig` | `repository.RetentionConfig` |
| `requiresConfirmation` | `bool` |
| `selected` | `[]retention.Candidate` |
| `removed` | `[]retention.Candidate` |
| `reported` | `[]retention.Candidate` |
| `retainSkips` | `[]repository.RetainSkip` |
| `scopes` | `[]retention.ScopeStatus` |
| `uniqueCandidateCount` | `int` |
| `excessUniqueItems` | `int` |
| `currentEvictableMediaBytes` | `int64` |
| `targetEvictableMediaBytes` | `int64` |
| `excessEvictableMediaBytes` | `int64` |
| `mediaSelected` | `[]repository.MediaEviction` |
| `mediaState` | `string` |
| `execution` | `repository.EvictionExecution` |
| `mediaRemovedBytes` | `int64` |

### retention.cancel

**Request**

| Field | Type |
|---|---|
| `planId` | `string` |

**Response**

| Field | Type |
|---|---|
| `cancelled` | `bool` |
| `config` | `repository.RetentionConfig` |

### retention.diagnostics

**Request**

| Field | Type |
|---|---|
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `rows` | `[]repository.RetentionDiagnostic` |
| `semantics` | `string` |

### retention.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `config` | `repository.RetentionConfig` |
| `storedPosts` | `int` |
| `pending` | `retention.Plan` |
| `activeInterests` | `[]repository.ActiveInterest` |
| `groupPolicies` | `[]retention.GroupPolicyStatus` |
| `groupPoliciesError` | `string` |

### retention.groupPolicies

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `policies` | `[]retention.GroupPolicyStatus` |
| `resolutionErrors` | `[]string` |

### retention.interest.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `rows` | `[]repository.ActiveInterest` |
| `sources` | `string` |

### retention.interest.set

**Request**

| Field | Type |
|---|---|
| `tags` | `[]string` |
| `objects` | `[]repository.ObjectRef` |

**Response**

| Field | Type |
|---|---|
| `tags` | `[]string` |
| `objects` | `[]repository.ObjectRef` |
| `planId` | `string` |

### retention.interest.touch

**Request**

| Field | Type |
|---|---|
| `scope` | `string` |

**Response**

_None._

### retention.preview

**Request**

| Field | Type |
|---|---|
| `config` | `repository.RetentionConfig` |
| `scope` | `string` |
| `count` | `int` |
| `limits` | `repository.RetentionLimits` |
| `removeScope` | `bool` |
| `planId` | `string` |
| `confirm` | `bool` |

**Response**

| Field | Type |
|---|---|
| `planId` | `string` |
| `status` | `string` |
| `preparedAt` | `int64` |
| `proposedConfig` | `repository.RetentionConfig` |
| `requiresConfirmation` | `bool` |
| `selected` | `[]retention.Candidate` |
| `removed` | `[]retention.Candidate` |
| `reported` | `[]retention.Candidate` |
| `retainSkips` | `[]repository.RetainSkip` |
| `scopes` | `[]retention.ScopeStatus` |
| `uniqueCandidateCount` | `int` |
| `excessUniqueItems` | `int` |
| `currentEvictableMediaBytes` | `int64` |
| `targetEvictableMediaBytes` | `int64` |
| `excessEvictableMediaBytes` | `int64` |
| `mediaSelected` | `[]repository.MediaEviction` |
| `mediaState` | `string` |
| `execution` | `repository.EvictionExecution` |
| `mediaRemovedBytes` | `int64` |

### retention.run

**Request**

| Field | Type |
|---|---|
| `subscribedTags` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `evicted` | `int64` |
| `mediaBytesRemoved` | `int64` |
| `status` | `string` |
| `plan` | `retention.Plan` |

### retention.set

**Request**

| Field | Type |
|---|---|
| `config` | `repository.RetentionConfig` |
| `scope` | `string` |
| `count` | `int` |
| `limits` | `repository.RetentionLimits` |
| `removeScope` | `bool` |
| `planId` | `string` |
| `confirm` | `bool` |

**Response**

| Field | Type |
|---|---|
| `status` | `string` |
| `config` | `repository.RetentionConfig` |
| `plan` | `retention.Plan` |

### retention.subscription.list

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `rows` | `[]repository.NoticeSubscription` |

### retention.subscription.remove

**Request**

| Field | Type |
|---|---|
| `subject` | `string` |
| `value` | `string` |

**Response**

| Field | Type |
|---|---|
| `scope` | `string` |

### retention.subscription.set

**Request**

| Field | Type |
|---|---|
| `subject` | `string` |
| `value` | `string` |

**Response**

| Field | Type |
|---|---|
| `scope` | `string` |
| `kind` | `string` |

## search

### search.query

**Request**

| Field | Type |
|---|---|
| `query` | `string` |
| `scopes` | `[]string` |
| `limit` | `int` |
| `askNetwork` | `bool` |

**Response**

| Field | Type |
|---|---|
| `people` | `[]search.PersonHit` |
| `tags` | `[]search.TagHit` |
| `posts` | `[]search.PostHit` |

`posts` contains target-shaped kind-1 posts and kind-31923 calendar events.
Each hit carries `kind`, text, tags, and author; calendar hits also carry
`title`, `location`, `start`, and `end` when present. Reposts resolve to their
embedded target and merge `boostedBy`/`boostedAt` attribution into that one
hit rather than returning a separate wrapper result. `askNetwork` emits one
content-search want per primary kind (1 and 31923).

### search.standingQueries

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `queries` | `[]search.StandingQueryGathered` |

## sharing

### sharing.activity.list

**Request**

| Field | Type |
|---|---|
| `direction` | `string` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `observations` | `[]network.ServeObservation` |

### sharing.content.list

**Request**

| Field | Type |
|---|---|
| `author` | `string` |
| `tag` | `string` |
| `filter` | `string` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `items` | `[]sharing.ContentItem` |
| `total` | `int` |

### sharing.creator.get

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `pubkey` | `string` |
| `state` | `string` |
| `presenceAt` | `int64` |
| `lastSuccessAt` | `int64` |
| `eventsSupported` | `bool` |
| `mediaSupported` | `bool` |
| `devices` | `[]sharing.DeviceStatus` |

### sharing.device.enroll

**Request**

| Field | Type |
|---|---|
| `proof` | `nostr.Event` |

**Response**

| Field | Type |
|---|---|
| `roster` | `nostr.Event` |

### sharing.device.proof

**Request**

| Field | Type |
|---|---|
| `family` | `string` |
| `deviceId` | `string` |
| `version` | `uint64` |

**Response**

| Field | Type |
|---|---|
| `proof` | `nostr.Event` |

### sharing.device.revoke

**Request**

| Field | Type |
|---|---|
| `pubkey` | `string` |

**Response**

| Field | Type |
|---|---|
| `roster` | `nostr.Event` |

### sharing.policy.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `policy` | `sharing.PolicyConfig` |

### sharing.policy.reset

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `policy` | `sharing.PolicyConfig` |

### sharing.policy.set

**Request**

| Field | Type |
|---|---|
| `policy` | `sharing.PolicyConfig` |

**Response**

| Field | Type |
|---|---|
| `policy` | `sharing.PolicyConfig` |

### sharing.policy.simulate

**Request**

| Field | Type |
|---|---|
| `request` | `network.ServeRequest` |

**Response**

| Field | Type |
|---|---|
| `decision` | `network.Decision` |
| `rule` | `sharing.Rule` |

### sharing.status.get

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `observedAt` | `int64` |
| `selfPubkey` | `string` |
| `familyId` | `string` |
| `rosterVersion` | `uint64` |
| `serving` | `bool` |
| `posture` | `string` |
| `reason` | `string` |
| `connectedRelays` | `int` |
| `knownRelays` | `int` |
| `usedBytes` | `int64` |
| `dailyCapBytes` | `int64` |
| `serveCapacity` | `int` |
| `events` | `sharing.PlaneStatus` |
| `media` | `sharing.PlaneStatus` |
| `sync` | `sharing.PlaneStatus` |
| `mirror` | `sharing.MirrorStatus` |
| `coverage` | `sharing.Coverage` |
| `devices` | `[]sharing.DeviceStatus` |

## storage

### storage.categories

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `AttributionRows` | `storage.AttributionRows` |
| `categories` | `[]storage.CategoryUsage` |

### storage.compact

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `supported` | `bool` |
| `state` | `string` |
| `progress` | `[]storage.CompactProgress` |
| `workingSpaceEstimate` | `repository.ByteMeasurement` |
| `workingSpaceSemantics` | `string` |
| `walCheckpointed` | `bool` |
| `physicalBefore` | `repository.PhysicalStorageUsage` |
| `physicalAfter` | `repository.PhysicalStorageUsage` |
| `physicalBytesReclaimed` | `repository.ByteMeasurement` |
| `reducedPhysicalUsage` | `bool` |
| `errors` | `[]storage.PurgeOperationError` |
| `automaticallyTriggered` | `bool` |

### storage.media

**Request**

| Field | Type |
|---|---|
| `limit` | `int` |
| `offset` | `int` |

**Response**

| Field | Type |
|---|---|
| `items` | `[]storage.MediaInstance` |
| `totalCount` | `int` |
| `total` | `repository.MediaPhysicalUsage` |
| `nonAdditiveAttribution` | `bool` |

### storage.orphans

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `rows` | `[]storage.OrphanRow` |

### storage.people

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `AttributionRows` | `storage.AttributionRows` |
| `people` | `[]storage.PersonUsage` |

### storage.protected

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `rows` | `[]storage.ProtectedInventoryRow` |
| `mediaPayloadBytes` | `repository.ByteMeasurement` |
| `semantics` | `string` |

### storage.purgeExecute

**Request**

| Field | Type |
|---|---|
| `scope` | `storage.PurgeScope` |
| `part` | `storage.PurgePart` |
| `pubkey` | `string` |
| `tag` | `string` |
| `groupKey` | `string` |
| `displayTag` | `string` |
| `cid` | `string` |
| `sha256` | `string` |
| `includeSharedMedia` | `bool` |
| `deletePinnedMedia` | `bool` |

**Response**

| Field | Type |
|---|---|
| `activeAccountRechecked` | `bool` |
| `complete` | `bool` |
| `partial` | `bool` |
| `uniqueObjectsRemoved` | `int64` |
| `logicalContentBytesRemoved` | `int64` |
| `uniqueMediaItemsRemoved` | `int64` |
| `mediaLogicalBytesRemoved` | `int64` |
| `databaseReusablePagesBefore` | `int64` |
| `databaseReusablePagesAfter` | `int64` |
| `databasePagesNewlyReusable` | `int64` |
| `physicalBefore` | `repository.PhysicalStorageUsage` |
| `physicalAfter` | `repository.PhysicalStorageUsage` |
| `physicalBytesReclaimed` | `repository.ByteMeasurement` |
| `errors` | `[]storage.PurgeOperationError` |
| `autoCompacted` | `bool` |
| `rediscoveryGuaranteed` | `bool` |
| `rediscoverySemantics` | `string` |

### storage.purgePreview

**Request**

| Field | Type |
|---|---|
| `scope` | `storage.PurgeScope` |
| `part` | `storage.PurgePart` |
| `pubkey` | `string` |
| `tag` | `string` |
| `groupKey` | `string` |
| `displayTag` | `string` |
| `cid` | `string` |
| `sha256` | `string` |
| `includeSharedMedia` | `bool` |
| `deletePinnedMedia` | `bool` |

**Response**

| Field | Type |
|---|---|
| `scope` | `storage.PurgeScope` |
| `part` | `storage.PurgePart` |
| `activeAccountRechecked` | `bool` |
| `objects` | `[]storage.PurgeObjectPreview` |
| `media` | `[]storage.PurgeMediaPreview` |
| `uniqueObjectCount` | `int64` |
| `uniqueLogicalContentBytes` | `int64` |
| `uniqueMediaItemCount` | `int64` |
| `uniqueMediaLogicalBytes` | `int64` |
| `multiTagObjectCount` | `int64` |
| `sharedMediaItemCount` | `int64` |
| `sharedMediaLogicalBytes` | `int64` |
| `protectedExclusions` | `[]storage.PurgeExclusion` |
| `likelyRefetchObjectCount` | `int64` |
| `likelyRefetchMediaCount` | `int64` |
| `rediscoveryGuaranteed` | `bool` |
| `rediscoverySemantics` | `string` |

### storage.rebuildable

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `rows` | `[]storage.RebuildableRow` |

### storage.summary

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `logical` | `storage.LogicalSummary` |
| `physical` | `repository.PhysicalStorageUsage` |
| `includes` | `string` |

### storage.tags

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `AttributionRows` | `storage.AttributionRows` |
| `tags` | `[]storage.TagUsage` |

## sync

### sync.conflict.review

**Request**

| Field | Type |
|---|---|
| `stream` | `string` |
| `recordId` | `string` |
| `deviceId` | `string` |
| `revision` | `int64` |

**Response**

_None._

### sync.conflicts

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `conflicts` | `[]sync.ConflictView` |

### sync.device

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `deviceId` | `string` |

### sync.devices

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `devices` | `[]sync.DeviceStatus` |

### sync.list

**Request**

| Field | Type |
|---|---|
| `stream` | `string` |

**Response**

| Field | Type |
|---|---|
| `records` | `[]sync.Record` |
| `conflicts` | `[]sync.Record` |

### sync.upsert

**Request**

| Field | Type |
|---|---|
| `stream` | `string` |
| `recordId` | `string` |
| `revision` | `int64` |
| `deleted` | `bool` |
| `payload` | `[]uint8` |
| `rawEvent` | `string` |
| `apply` | `sync.Apply` |

**Response**

| Field | Type |
|---|---|
| `record` | `sync.Record` |
| `merged` | `bool` |

## topic

### topic.autoSignals

**Request**

| Field | Type |
|---|---|
| `enabled` | `bool` |

**Response**

| Field | Type |
|---|---|
| `enabled` | `bool` |

### topic.candidates

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `max` | `int` |

**Response**

| Field | Type |
|---|---|
| `tag` | `string` |
| `candidates` | `[]topic.Candidate` |

### topic.retract

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `relay` | `string` |

**Response**

| Field | Type |
|---|---|
| `tag` | `string` |
| `relays` | `[]string` |
| `published` | `bool` |

### topic.signal

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `relay` | `string` |

**Response**

| Field | Type |
|---|---|
| `tag` | `string` |
| `relays` | `[]string` |
| `published` | `bool` |

