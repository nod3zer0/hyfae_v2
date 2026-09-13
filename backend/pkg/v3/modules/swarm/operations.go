//go:build !nop2p

package swarm

// operations lists every operation pkg/swarm.Service.Handle understands on
// this platform. Kept as a single list (rather than one module.Op per
// name) because the old Service already speaks in raw json.RawMessage on
// both sides — there is no per-operation request/response type to adapt
// to, only a name to forward. Must track the real Service.Handle's own
// switch in pkg/swarm/service.go exactly: a name here that Handle doesn't
// recognize looks to a caller like a supported-but-broken operation,
// rather than the "unsupported" the plain unknown-operation error implies.
var operations = []string{
	"status",
	"start",
	"stop",
	"peers.list",
	"peers.connect",
	"seeders.find",
	"stats.local",
	"stats.community",
	"config.get",
	"config.set",
	"routes.list",
	"routes.stats",
	"peers.addrs",
	"ygg.status",
	"media.cached",
}
