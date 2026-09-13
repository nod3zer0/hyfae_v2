//go:build nop2p

package swarm

// operations mirrors the real build's list (operations.go) minus
// "media.cached", which pkg/swarm/service_stub.go's Handle has no case
// for on this platform — advertising it here would let the engine dispatch
// to an operation the stub can only answer with "unknown swarm operation".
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
}
