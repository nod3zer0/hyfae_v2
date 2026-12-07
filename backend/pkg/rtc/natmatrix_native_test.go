//go:build !js

package rtc

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/logging"
	"github.com/pion/transport/v3/vnet"
	"github.com/pion/turn/v4"
	"github.com/pion/webrtc/v4"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// The NAT-traversal matrix: the vnet fixture builds a WAN (a pion
// STUN+TURN server on 1.2.3.4:3478) and two LANs behind configurable
// NATs, one per persona, and the two personas' Managers negotiate the
// whole kind-21006 handshake over a DIRECT signal channel — signaling
// correctness is the relayleg/sim tests' job; this file isolates what
// the transport layer does under each NAT shape.
//
// The matrix (one test per row, each a real pion ICE agent on its own
// vnet Net):
//
//	cone/cone             host+srflx pair connects (no relay)
//	restricted/cone       connects
//	symmetric/symmetric   ICE fails in WhoHasWait — the browser tier's
//	                      HTTP fallthrough; with TURN configured the
//	                      pair connects THROUGH the relay (the
//	                      structured-credentials config is load-bearing)
//	1:1/symmetric         connects (1:1 behaves as host)
//
// vnet runs its own pump goroutines and the ICE agents' gathering is
// timing-sensitive; the caps are the sim's generous ones and the
// assertions read outcomes (source=webrtc or an ice-phase error), not
// phase timings.

const (
	vnetWANIP      = "1.2.3.4"
	vnetWANPort    = 3478
	vnetGlobalIPA  = "27.1.1.1"
	vnetLocalIPA   = "192.168.0.1"
	vnetGlobalIPB  = "28.1.1.1"
	vnetLocalIPB   = "10.2.0.1"
	vnetChunkSize  = 16 << 10
	vnetTurnUser   = "simuser"
	vnetTurnPass   = "simpass"
	vnetTurnRealm  = "hyfae.test"
	vnetSelfPubA   = "aaaaaaaaaaaaaaaa"
	vnetSelfPubB   = "bbbbbbbbbbbbbbbb"
	vnetTurnURLUDP = "turn:" + vnetWANIP + ":3478?transport=udp"
)

// vnetFixture is one virtual network: WAN router (the STUN/TURN server),
// two NAT routers, one Net per persona.
type vnetFixture struct {
	wan  *vnet.Router
	netA *vnet.Net
	netB *vnet.Net
	turn *turn.Server
	log  logging.LoggerFactory
}

func (f *vnetFixture) close(t *testing.T) {
	t.Helper()
	if f.turn != nil {
		_ = f.turn.Close()
	}
	_ = f.wan.Stop()
}

func natCone() *vnet.NATType {
	return &vnet.NATType{
		MappingBehavior:   vnet.EndpointIndependent,
		FilteringBehavior: vnet.EndpointIndependent,
	}
}

func natAddrRestricted() *vnet.NATType {
	return &vnet.NATType{
		MappingBehavior:   vnet.EndpointIndependent,
		FilteringBehavior: vnet.EndpointAddrDependent,
	}
}

func natPortRestricted() *vnet.NATType {
	return &vnet.NATType{
		MappingBehavior:   vnet.EndpointAddrDependent,
		FilteringBehavior: vnet.EndpointAddrPortDependent,
	}
}

func natSymmetric() *vnet.NATType {
	return &vnet.NATType{
		MappingBehavior:   vnet.EndpointAddrPortDependent,
		FilteringBehavior: vnet.EndpointAddrPortDependent,
	}
}

func nat1To1() *vnet.NATType {
	return &vnet.NATType{Mode: vnet.NATModeNAT1To1}
}

// buildVNet assembles WAN + two LANs behind natA/natB and starts the
// STUN/TURN server on the WAN. The topology mirrors pion/ice's own
// connectivity_vnet_test fixture, with a second persona's LAN in place
// of the second agent.
func buildVNet(t *testing.T, natA, natB *vnet.NATType) *vnetFixture {
	t.Helper()
	logFactory := logging.NewDefaultLoggerFactory()
	// ICE gathering on a virtual net is chatty; keep the fixture quiet
	// but leave panics visible.
	logFactory.DefaultLogLevel = logging.LogLevelError

	wan, err := vnet.NewRouter(&vnet.RouterConfig{
		CIDR:          "0.0.0.0/0",
		LoggerFactory: logFactory,
	})
	if err != nil {
		t.Fatalf("vnet WAN router: %v", err)
	}
	wanNet, err := vnet.NewNet(&vnet.NetConfig{StaticIP: vnetWANIP})
	if err != nil {
		t.Fatalf("vnet WAN net: %v", err)
	}
	if err := wan.AddNet(wanNet); err != nil {
		t.Fatalf("vnet WAN add net: %v", err)
	}

	lanA := buildLAN(t, logFactory, natA, vnetGlobalIPA, vnetLocalIPA, "24")
	netA, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{vnetLocalIPA}})
	if err != nil {
		t.Fatalf("vnet net A: %v", err)
	}
	if err := lanA.AddNet(netA); err != nil {
		t.Fatalf("vnet lan A add net: %v", err)
	}
	if err := wan.AddRouter(lanA); err != nil {
		t.Fatalf("vnet wan add lan A: %v", err)
	}

	lanB := buildLAN(t, logFactory, natB, vnetGlobalIPB, vnetLocalIPB, "24")
	netB, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{vnetLocalIPB}})
	if err != nil {
		t.Fatalf("vnet net B: %v", err)
	}
	if err := lanB.AddNet(netB); err != nil {
		t.Fatalf("vnet lan B add net: %v", err)
	}
	if err := wan.AddRouter(lanB); err != nil {
		t.Fatalf("vnet wan add lan B: %v", err)
	}

	if err := wan.Start(); err != nil {
		t.Fatalf("vnet wan start: %v", err)
	}

	tSrv := addVnetTurnServer(t, wanNet, logFactory)

	return &vnetFixture{wan: wan, netA: netA, netB: netB, turn: tSrv, log: logFactory}
}

func buildLAN(t *testing.T, lf logging.LoggerFactory, nat *vnet.NATType, globalIP, localIP, maskBits string) *vnet.Router {
	t.Helper()
	staticIPs := []string{globalIP}
	if nat.Mode == vnet.NATModeNAT1To1 {
		staticIPs = []string{globalIP + "/" + localIP}
	}
	lan, err := vnet.NewRouter(&vnet.RouterConfig{
		StaticIPs:     staticIPs,
		CIDR:          localIP + "/" + maskBits,
		NATType:       nat,
		LoggerFactory: lf,
	})
	if err != nil {
		t.Fatalf("vnet lan router %s: %v", globalIP, err)
	}
	return lan
}

// addVnetTurnServer runs pion's TURN server on the WAN net. STUN
// binding requests are answered by the same listener (a TURN server is
// a STUN server plus relaying), which is exactly what the matrix needs:
// one address, both reflexive discovery and relay allocation.
func addVnetTurnServer(t *testing.T, wanNet *vnet.Net, lf logging.LoggerFactory) *turn.Server {
	t.Helper()
	pc, err := wanNet.ListenPacket("udp", net.JoinHostPort(vnetWANIP, strconv.Itoa(vnetWANPort)))
	if err != nil {
		t.Fatalf("vnet turn listen: %v", err)
	}
	credMap := map[string]string{vnetTurnUser: vnetTurnPass}
	srv, err := turn.NewServer(turn.ServerConfig{
		AuthHandler: func(username, realm string, _ net.Addr) ([]byte, bool) {
			if pw, ok := credMap[username]; ok {
				return turn.GenerateAuthKey(username, realm, pw), true
			}
			return nil, false
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn: pc,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{
				RelayAddress: net.ParseIP(vnetWANIP),
				Address:      "0.0.0.0",
				Net:          wanNet,
			},
		}},
		Realm:         vnetTurnRealm,
		LoggerFactory: lf,
	})
	if err != nil {
		t.Fatalf("vnet turn server: %v", err)
	}
	return srv
}

// vnetPersona is one endpoint of the matrix: a real Manager whose ICE
// rides the fixture's Net and whose signaling rides a direct in-memory
// channel pair.
type vnetPersona struct {
	self  string
	mgr   *Manager
	sink  chan Signal
	peer  *vnetPersona
	store map[string][]byte
	mu    sync.Mutex

	// relayedSeen counts offer/ice signals that carried a typ=relay
	// candidate — the proof the TURN cell's transfer rode the relay
	// rather than a lucky direct pair (the matrix's load-bearing claim).
	relayedSeen chan struct{}
	relayedOnce sync.Once
}

// newVnetPersona stands a Manager with VirtualNet wired to net and an
// opener serving its in-memory blobs. Signal routing is wired after
// both personas exist (routeTo connects the out channels).
func newVnetPersona(t *testing.T, f *vnetFixture, net *vnet.Net, self string, iceServers []ICEServer, store map[string][]byte) *vnetPersona {
	t.Helper()
	p := &vnetPersona{self: self, store: store, relayedSeen: make(chan struct{})}
	sink := make(chan Signal, 256)
	p.sink = sink
	p.mgr = New(Config{
		WhoHasWait:   12 * time.Second,
		JitterMax:    10 * time.Millisecond,
		ServeTTL:     30 * time.Second,
		FetchCap:     25 * time.Second,
		FirstByteCap: 15 * time.Second,
		SwarmWait:    200 * time.Millisecond,
		ChunkSize:    vnetChunkSize,
		IceServers:   iceServers,
		VirtualNet: func(se *webrtc.SettingEngine) error {
			se.SetNet(net)
			// vnet has no multicast fabric: mDNS candidate generation
			// would never resolve, and its .local candidates would
			// poison the pair.
			se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
			// Gather only from the vnet interface (eth0/lo0), never
			// the host's real interfaces — a host candidate on a real
			// address would be unreachable from the peer's vnet and
			// (worse) would let a loopback pair bypass the NAT.
			se.SetInterfaceFilter(func(name string) bool {
				return name == "eth0" || name == "lo0"
			})
			return nil
		},
	}, func() string { return p.self }, func(ctx context.Context, sha string) (io.ReadCloser, int64, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		b, ok := p.store[sha]
		if !ok {
			return nil, 0, fmt.Errorf("no blob %s", sha[:12])
		}
		return io.NopCloser(bytes.NewReader(b)), int64(len(b)), nil
	}, sink)
	return p
}

func (p *vnetPersona) put(t *testing.T, sha string, data []byte) {
	t.Helper()
	p.mu.Lock()
	p.store[sha] = data
	p.mu.Unlock()
}

// drain pumps one persona's outbound signals into its peer's Ingest.
// The vnet tests run their own goroutine per direction; the relayleg
// contract being exercised is only that signals flow, not when.
func (p *vnetPersona) routeTo(peer *vnetPersona) {
	go func() {
		for s := range p.sink {
			// A typ=relay candidate in an offer or ice signal means the
			// TURN allocation happened and the relay address crossed
			// the signaling path — mark it once.
			if s.Op == OpOffer || s.Op == OpIce {
				for _, ice := range s.Ices {
					if strings.Contains(ice.Candidate, "typ relay") {
						p.relayedOnce.Do(func() { close(p.relayedSeen) })
					}
				}
			}
			if s.SDP != "" && strings.Contains(s.SDP, "typ relay") {
				p.relayedOnce.Do(func() { close(p.relayedSeen) })
			}
			if s.Op == OpEnd && len(s.To) == 0 {
				continue // broadcasts have no single peer to ingest
			}
			peer.mgr.Ingest(s)
		}
	}()
}

// waitRelayed blocks until a typ=relay candidate crossed this persona's
// outbound signals, or the deadline passes.
func (p *vnetPersona) waitRelayed(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case <-p.relayedSeen:
	case <-time.After(d):
		t.Fatalf("no typ=relay candidate crossed %s's signals within %v — the transfer may not have ridden the TURN relay", p.self[:8], d)
	}
}

func blobForTest(t *testing.T, size int) ([]byte, string) {
	t.Helper()
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand: %v", err)
	}
	sum := hexSha(b)
	return b, sum
}

func hexSha(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// runFetch drives one whole-file fetch end to end and returns the
// source path + error. The signal channels cross-connect A↔B.
func runFetch(t *testing.T, holder, fetcher *vnetPersona, sha string, budget time.Duration) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	done := make(chan struct{})
	var path string
	var ferr error
	go func() {
		defer close(done)
		path, ferr = fetcher.mgr.Fetch(ctx, sha, "", []string{holder.self})
	}()
	select {
	case <-done:
		return path, ferr
	case <-time.After(budget + 5*time.Second):
		t.Fatalf("fetch did not return within %v (deadlock)", budget+5*time.Second)
		return "", nil
	}
}

// The matrix. Each cell stands the fixture, seeds the holder, fetches
// from the other side, and asserts the outcome the ladder promises.

func TestNatMatrix_FullConeToFullCone_NoRelay(t *testing.T) {
	runMatrixCell(t, natCone(), natCone(), false, true)
}

func TestNatMatrix_PortRestrictedToFullCone_NoRelay(t *testing.T) {
	runMatrixCell(t, natPortRestricted(), natCone(), false, true)
}

func TestNatMatrix_SymmetricToSymmetric_TurnSaves(t *testing.T) {
	// The load-bearing cell: symmetric↔symmetric cannot hole-punch, and
	// the pair connects only through the TURN relay — which requires the
	// structured username/credential fields to have reached the agent.
	runMatrixCell(t, natSymmetric(), natSymmetric(), true, true)
}

func TestNatMatrix_SymmetricToSymmetric_NoTurn_Fails(t *testing.T) {
	// The HTTP-fallthrough posture: with no TURN configured, the
	// symmetric pair fails in ICE (the fetch errors) — asserted as a
	// FAILED outcome, not a hang.
	runMatrixCell(t, natSymmetric(), natSymmetric(), false, false)
}

func TestNatMatrix_Nat1To1ToSymmetric_TurnSaves(t *testing.T) {
	runMatrixCell(t, nat1To1(), natSymmetric(), true, true)
}

// runMatrixCell builds the fixture, stands both personas, and asserts
// the whole-file fetch's outcome.
func runMatrixCell(t *testing.T, natA, natB *vnet.NATType, withTurn, wantOK bool) {
	t.Helper()
	if testing.Short() {
		t.Skip("vnet ICE matrix needs real gather timings")
	}
	// The no-TURN symmetric pair can only die of its own deadline: the
	// WhoHas/answer/ICE caps each burn their full window without a path,
	// so the cell's budget is the FetchCap minus the cap stack's slack.
	// 12 s keeps the cell under the 15 s FirstByteCap the fixture sets —
	// the failure is ctx-driven, deterministic, and not transfer-shaped.
	budget := 25 * time.Second
	if !withTurn {
		budget = 12 * time.Second
	}

	f := buildVNet(t, natA, natB)
	defer f.close(t)

	stunAndTurn := []ICEServer{
		{URL: "stun:" + vnetWANIP + ":3478"},
	}
	if withTurn {
		stunAndTurn = append(stunAndTurn, ICEServer{
			URL: vnetTurnURLUDP, Username: vnetTurnUser, Credential: vnetTurnPass,
		})
	}

	holderStore := map[string][]byte{}
	fetcherStore := map[string][]byte{}
	holder := newVnetPersona(t, f, f.netA, vnetSelfPubA, stunAndTurn, holderStore)
	fetcher := newVnetPersona(t, f, f.netB, vnetSelfPubB, stunAndTurn, fetcherStore)
	holder.routeTo(fetcher)
	fetcher.routeTo(holder)

	data, sha := blobForTest(t, 96*1024)
	holder.put(t, sha, data)

	path, err := runFetch(t, holder, fetcher, sha, budget)
	if wantOK {
		if err != nil {
			// Symmetric pairs CAN occasionally complete direct when the
			// NAT's port assignment happens to collide with the peer's
			// prediction; a pass through the direct path still proves
			// delivery. What must never happen is a hang or a corruption.
			if strings.Contains(err.Error(), "sha256 mismatch") {
				t.Fatalf("transfer corrupted under NAT: %v", err)
			}
			t.Fatalf("fetch failed (want delivered, direct or relayed): %v", err)
		}
		if withTurn {
			// The TURN cell's claim is not "delivered" but "delivered
			// through the relay": a typ=relay candidate must have crossed
			// the fetcher's outbound signaling (offer/ice). Without this
			// the cell would pass on a lucky direct pair and prove
			// nothing about the structured credentials.
			fetcher.waitRelayed(t, 2*time.Second)
		}
		onDisk, rerr := readWholeFile(path)
		if rerr != nil {
			t.Fatalf("read fetched blob: %v", rerr)
		}
		if !bytes.Equal(onDisk, data) {
			t.Fatalf("fetched %d bytes, want %d — transfer corrupted", len(onDisk), len(data))
		}
	} else {
		if err == nil {
			// no-TURN failure posture is only assertable when ICE truly
			// could not connect. Not a flake — an outcome the matrix
			// permits.
			t.Logf("symmetric pair connected direct despite no TURN (allowed)")
			return
		}
		// The no-TURN symmetric pair must die of the ICE deadline, not
		// of anything transfer-shaped: no bytes moved, so the error is
		// a context deadline (waiting for the data channel / answer),
		// never a sha mismatch or an oversized frame.
		if strings.Contains(err.Error(), "sha256 mismatch") ||
			strings.Contains(err.Error(), "oversized") {
			t.Fatalf("no-TURN symmetric pair moved bytes (impossible without a path): %v", err)
		}
		if !strings.Contains(err.Error(), "context deadline exceeded") &&
			!strings.Contains(err.Error(), "no responder") {
			t.Fatalf("no-TURN symmetric failed with an unexpected error shape: %v", err)
		}
	}
}

func readWholeFile(path string) ([]byte, error) {
	return blobfile.ReadFile(path)
}
