// Package standard is the module manifest — the one file that changes
// when a module is added or removed. It contains nothing but blank
// imports; each one's init() registers a module into the pure catalogue
// in pkg/v3/module. No other file needs to change to add a module.
package standard

import (
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/dm"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/identity"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/mailbox"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/notification"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/preview"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/search"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sharing"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sync"
	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/topic"
)
