package main

// anonymousSession is true only between a successful anonymous InitEngine and
// its shutdown. The signer generated for that boot exists for signed public
// relay/media requests; it is not an account and cannot unlock social writes.
var anonymousSession bool

// anonymousReadOps is deliberately an allowlist, not a denylist: a new module
// or operation is unavailable to a signed-out reader until its public-read
// semantics have been reviewed. FetchById and media.get write only volatile
// session cache; the content they retrieve is public and sha/signature gated.
var anonymousReadOps = map[string]map[string]bool{
	"sharing":  {"creator.get": true},
	"identity": {"whoami": true},
	"post": {
		"get": true, "feed": true, "fetchById": true, "editions": true,
		"related": true, "tombstone": true, "pinState": true,
		"tagNewest": true, "trendingTags": true, "trendingObjects": true,
	},
	"comment": {"list": true},
	"profile": {"get": true, "fetch": true},
	"media":   {"get": true, "stats": true},
	"rating": {
		"disputesFor": true, "aliasesFor": true, "get": true,
		"trustForPerson": true, "trustBreakdown": true,
	},
	"relay":  {"list": true, "map": true, "state": true},
	"search": {"query": true},
}

func anonymousOperationAllowed(module, operation string) bool {
	return anonymousReadOps[module][operation]
}
