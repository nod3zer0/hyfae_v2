# Hyfae v3 API

Generated from the module registry — do not hand-edit; regenerate instead (see cmd/apidocgen).

Scope note: this lists the statically-registered modules. The composition root's host modules (`relayhost`, `suggesthost`, `net`) are registered at boot in cmd/hyfae_ffi and documented there, not here.

## comment

### comment.create

**Request**

| Field | Type |
|---|---|
| `rootId` | `string` |
| `parentId` | `string` |
| `content` | `string` |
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

## community

### community.vote

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `target` | `string` |
| `checkAuthor` | `string` |
| `attacher` | `string` |
| `dTag` | `string` |
| `agree` | `bool` |

**Response**

| Field | Type |
|---|---|
| `vote` | `repository.CheckVote` |
| `published` | `bool` |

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

## media

### media.get

**Request**

| Field | Type |
|---|---|
| `cid` | `string` |
| `sha256` | `string` |
| `url` | `string` |
| `fallback` | `string` |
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
| `turnUrls` | `[]string` |

### media.transport.set

**Request**

| Field | Type |
|---|---|
| `blossomServer` | `string` |
| `turnUrls` | `[]string` |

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

### moderation.cwSettings.set

**Request**

| Field | Type |
|---|---|
| `unblurred` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `unblurred` | `[]string` |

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

**Response**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |

### moderation.effectPrefs.set

**Request**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |

**Response**

| Field | Type |
|---|---|
| `prefs` | `map[string]string` |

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
| `actingIncomplete` | `bool` |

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

### post.attachContext

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |
| `authorPubkey` | `string` |
| `dTag` | `string` |
| `revisionId` | `string` |

**Response**

| Field | Type |
|---|---|
| `attached` | `bool` |
| `published` | `bool` |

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

### post.detachContext

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `detached` | `bool` |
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
| `authors` | `[]string` |
| `limit` | `int` |
| `tags` | `[]string` |
| `exclude` | `[]string` |
| `objects` | `[]repository.ObjectRef` |
| `matchAll` | `bool` |
| `rank` | `post.FeedRankParams` |
| `widen` | `bool` |
| `includeRead` | `bool` |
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

### post.fetchById

**Request**

| Field | Type |
|---|---|
| `id` | `string` |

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

### post.getContext

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `contexts` | `[]post.ContextEntry` |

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
| `avatarCid` | `string` |
| `avatarSha256` | `string` |
| `capabilities` | `[]string` |

### profile.set

**Request**

| Field | Type |
|---|---|
| `name` | `string` |
| `avatarUrl` | `string` |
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
| `notifyOnly` | `bool` |

**Response**

| Field | Type |
|---|---|
| `scope` | `string` |
| `kind` | `string` |
| `notifyOnly` | `bool` |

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
| `articles` | `[]search.ArticleHit` |
| `posts` | `[]search.PostHit` |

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

## wiki

### wiki.acceptVersion

**Request**

| Field | Type |
|---|---|
| `revisionId` | `string` |
| `score` | `int` |

**Response**

| Field | Type |
|---|---|
| `accepted` | `bool` |
| `trust` | `float64` |

### wiki.backlinks

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |

**Response**

| Field | Type |
|---|---|
| `backlinks` | `[]repository.WikiBacklink` |

### wiki.blame

**Request**

| Field | Type |
|---|---|
| `revisionId` | `string` |

**Response**

| Field | Type |
|---|---|
| `revisionId` | `string` |
| `lines` | `[]wiki.BlameLine` |
| `complete` | `bool` |

### wiki.byDTag

**Request**

| Field | Type |
|---|---|
| `dTag` | `string` |

**Response**

| Field | Type |
|---|---|
| `revisions` | `[]repository.WikiRevision` |

### wiki.dag

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |
| `limit` | `int32` |
| `revisionOffset` | `int32` |
| `forkOffset` | `int32` |
| `resolutionOffset` | `int32` |

**Response**

| Field | Type |
|---|---|
| `nodes` | `[]wiki.DagNode` |
| `edges` | `[]wiki.DagEdge` |
| `hasMoreRevisions` | `bool` |
| `hasMoreForks` | `bool` |
| `hasMoreResolutions` | `bool` |
| `revisionCount` | `int` |
| `forkCount` | `int` |
| `resolutions` | `[]wiki.DagResolution` |

### wiki.endorse

**Request**

| Field | Type |
|---|---|
| `revisionId` | `string` |
| `verdict` | `string` |
| `reason` | `string` |
| `startLine` | `int` |
| `endLine` | `int` |

**Response**

| Field | Type |
|---|---|
| `endorsement` | `repository.WikiEndorsement` |
| `published` | `bool` |

### wiki.feed

**Request**

| Field | Type |
|---|---|
| `tag` | `string` |
| `limit` | `int` |

**Response**

| Field | Type |
|---|---|
| `revisions` | `[]repository.WikiRevision` |

### wiki.fork

**Request**

| Field | Type |
|---|---|
| `sourceRevisionId` | `string` |
| `dTag` | `string` |
| `title` | `string` |
| `content` | `string` |
| `tags` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `revision` | `repository.WikiRevision` |
| `published` | `bool` |

### wiki.get

**Request**

| Field | Type |
|---|---|
| `revisionId` | `string` |

**Response**

| Field | Type |
|---|---|
| `revision` | `repository.WikiRevision` |

### wiki.library

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `saved` | `[]repository.WikiLibraryEntry` |
| `authored` | `[]repository.WikiLibraryEntry` |

### wiki.listMergeRequests

**Request**

| Field | Type |
|---|---|
| `targetAuthorPubkey` | `string` |
| `targetDTag` | `string` |
| `limit` | `int32` |
| `offset` | `int32` |

**Response**

| Field | Type |
|---|---|
| `mergeRequests` | `[]repository.WikiMergeRequest` |
| `hasMore` | `bool` |

### wiki.listRevisions

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |
| `limit` | `int32` |
| `offset` | `int32` |

**Response**

| Field | Type |
|---|---|
| `revisions` | `[]repository.WikiRevision` |
| `hasMore` | `bool` |

### wiki.mergeInbox

**Request**

| Field | Type |
|---|---|
| `limit` | `int32` |
| `incomingOffset` | `int32` |
| `outgoingOffset` | `int32` |

**Response**

| Field | Type |
|---|---|
| `incoming` | `[]wiki.MergeInboxEntry` |
| `outgoing` | `[]wiki.MergeInboxEntry` |
| `incomingHasMore` | `bool` |
| `outgoingHasMore` | `bool` |

### wiki.mute

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |
| `muteRevisions` | `bool` |
| `hideAttachments` | `bool` |

**Response**

| Field | Type |
|---|---|
| `mute` | `repository.WikiMute` |

### wiki.mutes

**Request**

_None._

**Response**

| Field | Type |
|---|---|
| `mutes` | `[]repository.WikiMute` |

### wiki.proposeMerge

**Request**

| Field | Type |
|---|---|
| `targetAuthorPubkey` | `string` |
| `targetDTag` | `string` |
| `baseRevisionId` | `string` |
| `proposedRevisionId` | `string` |
| `message` | `string` |

**Response**

| Field | Type |
|---|---|
| `mergeRequest` | `repository.WikiMergeRequest` |
| `published` | `bool` |

### wiki.publish

**Request**

| Field | Type |
|---|---|
| `dTag` | `string` |
| `title` | `string` |
| `content` | `string` |
| `tags` | `[]string` |

**Response**

| Field | Type |
|---|---|
| `revision` | `repository.WikiRevision` |
| `published` | `bool` |

### wiki.resolveCurrent

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |

**Response**

| Field | Type |
|---|---|
| `revision` | `repository.WikiRevision` |
| `basis` | `string` |
| `contestedWith` | `repository.WikiRevision` |
| `published` | `bool` |
| `changedSinceRead` | `bool` |
| `lastReadRevisionId` | `string` |

### wiki.respondMerge

**Request**

| Field | Type |
|---|---|
| `mergeRequestId` | `string` |
| `verdict` | `string` |
| `adopt` | `bool` |

**Response**

| Field | Type |
|---|---|
| `response` | `repository.WikiMergeResponse` |
| `acceptedRevision` | `repository.WikiRevision` |
| `published` | `bool` |
| `adoptionPublished` | `bool` |
| `adoptionError` | `string` |

### wiki.save

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |

**Response**

| Field | Type |
|---|---|
| `saved` | `bool` |

### wiki.search

**Request**

| Field | Type |
|---|---|
| `query` | `string` |
| `limit` | `int32` |

**Response**

| Field | Type |
|---|---|
| `revisions` | `[]repository.WikiRevision` |
| `consultedRelays` | `[]string` |

### wiki.seedFromPost

**Request**

| Field | Type |
|---|---|
| `postId` | `string` |

**Response**

| Field | Type |
|---|---|
| `postId` | `string` |
| `postContent` | `string` |
| `postAuthorPubkey` | `string` |
| `postTimestamp` | `int64` |
| `tags` | `[]string` |

### wiki.trending

**Request**

| Field | Type |
|---|---|
| `limit` | `int32` |

**Response**

| Field | Type |
|---|---|
| `articles` | `[]repository.WikiArticleSummary` |
| `consultedRelays` | `[]string` |

### wiki.unmute

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |

**Response**

| Field | Type |
|---|---|
| `muted` | `bool` |

### wiki.unsave

**Request**

| Field | Type |
|---|---|
| `authorPubkey` | `string` |
| `dTag` | `string` |

**Response**

| Field | Type |
|---|---|
| `saved` | `bool` |

### wiki.viewerEndorsement

**Request**

| Field | Type |
|---|---|
| `revisionId` | `string` |

**Response**

| Field | Type |
|---|---|
| `found` | `bool` |
| `endorsement` | `repository.WikiEndorsement` |

