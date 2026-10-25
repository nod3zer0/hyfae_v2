//go:build !nop2p

// Command mediaspike is the ticket-01 measurement harness
// (.scratch/media-webrtc/issues/01): it fetches one 5 MiB blob through the
// REAL media priority walk (engine op media.get -> handleGet ->
// verifyPath), once per source tier, N times, and prints a markdown table.
//
// Tiers measured:
//
//   - local:  sanity baseline — the fetcher already holds the blob.
//   - ygg:    Bitswap over two embedded Yggdrasil hosts (the shipping p2p
//     tier, production code paths: SQLiteBlockstore.PutFileChunked
//     on the server, OpenFile on the fetcher).
//   - webrtc-direct: go-libp2p's bundled WebRTC transport added to a
//     spike-built host (host candidates only — ADR 0038 records why this
//     can never be the production path; the column is evidence).
//   - webrtc-pion: a throwaway pion-direct session carrying exactly the
//     OPEN/OK/DATA/END frame shape docs/nips/webrtc-signaling.md
//     specifies, minus the Nostr signaling (the SDP is handed over
//     in-process — the spike measures the transport, signaling is
//     ticket 02's subject).
//   - http:   the production HTTPSource fetch shape (GET the raw file to
//     a temp path), instrumented so first-byte is observable at the
//     source like the other transport columns.
//
// Two behavior cases ride the same harness: a TAMPERED pion stream (one
// DATA byte mutated in flight at the receiver) must be rejected by
// handleGet's sha256 gate — media.get errors, nothing is served — and an
// ICE-FAILED source (server peer gathers zero candidates) must fall
// through so the next tier serves the blob: the fail-open posture ADR
// 0038 promises.
//
// The netem pass must be set up by the caller (it changes the machine's
// loopback, which is why the harness never does it itself):
//
//	taskset -c 0-3 sudo tc qdisc add dev lo root netem delay 100ms loss 1%
//	taskset -c 0-3 go run ./cmd/mediaspike -n 20
//	sudo tc qdisc del dev lo root
//
// The harness detects netem (`tc qdisc show dev lo`) and labels the pass
// honestly ("loopback" vs "netem") rather than lying by omission.
//
// First-byte semantics are source-scoped and labelled per row: for the
// transport tiers it is the first application byte inside the spike-owned
// fetch; for http the first streamed body byte after the request went
// out. Totals are the whole media.get operation, as the app calls it.
package main

import (
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ipfs/boxo/bitswap"
	"github.com/ipfs/boxo/bitswap/network/bsnet"
	cid "github.com/ipfs/go-cid"
	libp2p "github.com/libp2p/go-libp2p"
	routinghelpers "github.com/libp2p/go-libp2p-routing-helpers"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	libp2pwebrtc "github.com/libp2p/go-libp2p/p2p/transport/webrtc"
	pion "github.com/pion/webrtc/v4"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/yggdrasil"
)

var (
	flagN     = flag.Int("n", 20, "iterations per tier")
	flagSize  = flag.Int("size", 5, "blob size in MiB")
	flagTiers = flag.String("tiers", "local,ygg,webrtc-direct,webrtc-pion,http", "comma-separated subset of tiers to run")
	flagOut   = flag.String("out", "", "also append the report to this file (ticket 01 pastes from stdout)")
)

const (
	spikeYggPort  = 4001            // libp2p-over-Yggdrasil port inside each node's private netstack (harness_test.go's convention)
	pionChunkSize = 16 * 1024       // data-channel message size safe for browser interop
	pionBufferHi  = uint64(4 << 20) // pause streaming above this SCTP backlog
	pionTimeout   = 15 * time.Second
	iceFailCap    = 5 * time.Second // stands in for the production first-byte cap
)

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mediaspike:", err)
		os.Exit(1)
	}
}

// blob is the single measured attachment: pseudorandom incompressible
// bytes (a patterned blob would flatter whatever gets lucky with
// scheduling). CID is learned from the production media.put path.
type blob struct {
	data   []byte
	path   string // on-disk copy, for the blockstore seed paths
	sha256 string
	cid    string
}

func run() error {
	if *flagN <= 0 {
		return errors.New("-n must be positive")
	}
	data := make([]byte, *flagSize*1024*1024)
	if _, err := crand.Read(data); err != nil {
		return err
	}
	f, err := os.CreateTemp("", "mediaspike-blob-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		return err
	}
	f.Close()

	// Bootstrap node: learns the CID through the real put path and doubles
	// as the local-tier fetcher (it holds the blob).
	boot, bootCleanup, err := newNode()
	if err != nil {
		return err
	}
	defer bootCleanup()
	put, err := boot.put(f.Name())
	if err != nil {
		return fmt.Errorf("bootstrap put: %w", err)
	}
	b := &blob{data: data, path: f.Name(), sha256: put.SHA256, cid: put.CID}

	pass := detectNetem()
	report := []string{
		fmt.Sprintf("pass: %s | n=%d | size=%d MiB | sha256=%s… | cid=%s",
			pass, *flagN, *flagSize, b.sha256[:12], b.cid),
		"",
		"| tier | ok/n | total ms (p50/p90/max) | first byte ms (p50/p90/max) |",
		"|---|---|---|---|",
	}

	for _, t := range strings.Split(*flagTiers, ",") {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		fmt.Fprintf(os.Stderr, "mediaspike: running tier %s…\n", t)
		res, err := runTier(t, b, boot)
		if err != nil {
			report = append(report, fmt.Sprintf("| %s | SKIPPED: %v | - | - |", t, err))
			continue
		}
		report = append(report, row(res))
		if len(res.errs) > 0 {
			seen := map[string]bool{}
			var uniq []string
			for _, e := range res.errs {
				if !seen[e] {
					seen[e] = true
					uniq = append(uniq, e)
				}
			}
			report = append(report, "", fmt.Sprintf("`%s` failure samples: %s", res.tier, strings.Join(uniq, "; ")))
		}
	}

	cases, failures := runBehaviorCases(b)
	report = append(report, "", "## behavior cases", "")
	report = append(report, cases...)

	for _, line := range report {
		fmt.Println(line)
	}
	if *flagOut != "" {
		fh, err := os.OpenFile(*flagOut, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer fh.Close()
		fmt.Fprintln(fh, strings.Join(report, "\n"))
	}
	if failures > 0 {
		return fmt.Errorf("%d behavior case(s) FAILED", failures)
	}
	return nil
}

// ---------------------------------------------------------------- harness --

// spikeNode is one app-shaped node: a real v3 engine with ONLY the media
// module (the media_test harness shape), so media.get runs the real
// priority walk over exactly the sources this run forces. A fresh node per
// iteration means a fresh (empty) v3 store — the local tier can never hit
// by accident.
type spikeNode struct {
	engine *engine.Engine
}

func newNode(sources ...media.Source) (*spikeNode, func(), error) {
	id, err := identity.Generate()
	if err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp("", "mediaspike-node-*")
	if err != nil {
		return nil, nil, err
	}
	st, err := sqlstore.NewStore(":memory:")
	if err != nil {
		return nil, nil, err
	}
	net := &enginetest.FakeNetwork{}
	mod := &media.Media{}
	for _, s := range sources {
		mod.AddSource(s)
	}
	info := mod.HyfaeModule()
	info.New = func() module.Module { return mod }
	e, err := engine.New(map[string]module.ModuleInfo{"media": info},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(st),
		engine.WithDataDir(dir),
	)
	if err != nil {
		st.Close()
		os.RemoveAll(dir)
		return nil, nil, err
	}
	net.Register(e)
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = e.Shutdown(ctx)
		st.Close()
		os.RemoveAll(dir)
	}
	return &spikeNode{engine: e}, cleanup, nil
}

func (n *spikeNode) put(path string) (media.PutResponse, error) {
	return call[media.PutResponse](n.engine, "put", media.PutRequest{FilePath: path})
}

func (n *spikeNode) get(req media.GetRequest) (media.GetResponse, error) {
	return call[media.GetResponse](n.engine, "get", req)
}

func call[T any](e *engine.Engine, op string, req any) (T, error) {
	var out T
	payload, err := json.Marshal(req)
	if err != nil {
		return out, err
	}
	raw, err := e.Handle(context.Background(), "media", op, payload)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

// stamped records the first byte arrival per attempt (fresh per iteration;
// tiers run strictly sequentially), plus the source's own last error —
// handleGet's walk error doesn't quote why a source declined, and the
// failure sample is worthless without it.
type stamped struct {
	first  *time.Duration
	srcErr error
}

func (s *stamped) mark(d time.Duration) {
	if s.first == nil {
		v := d
		s.first = &v
	}
}

// cause returns the source-level error when the walk masked it.
func (s *stamped) cause(err error) error {
	if s.srcErr != nil {
		return s.srcErr
	}
	return err
}

// ------------------------------------------------------------------ tiers --

type tierResult struct {
	tier       string
	ok, failed int
	totalMs    []float64
	firstMs    []float64
	firstLabel string
	errs       []string // sampled failure reasons, printed under the table so failed rows stay honest
}

func (res *tierResult) fail(err error) {
	res.failed++
	if len(res.errs) < 5 {
		res.errs = append(res.errs, shortErr(err))
	}
}

func runTier(tier string, b *blob, boot *spikeNode) (*tierResult, error) {
	switch tier {
	case "local":
		return runLocal(b, boot)
	case "http":
		return runHTTP(b)
	case "ygg":
		return runYgg(b)
	case "webrtc-direct":
		return runWebrtcDirect(b)
	case "webrtc-pion":
		return runPion(b)
	default:
		return nil, fmt.Errorf("unknown tier %q", tier)
	}
}

func record(res *tierResult, total time.Duration, first *time.Duration) {
	res.totalMs = append(res.totalMs, float64(total.Microseconds())/1000.0)
	if first != nil {
		res.firstMs = append(res.firstMs, float64(first.Microseconds())/1000.0)
	}
}

func runLocal(b *blob, boot *spikeNode) (*tierResult, error) {
	res := &tierResult{tier: "local"}
	for i := 0; i < *flagN; i++ {
		t0 := time.Now()
		_, err := boot.get(media.GetRequest{SHA256: b.sha256, CID: b.cid})
		if err != nil {
			res.fail(err)
			continue
		}
		res.ok++
		record(res, time.Since(t0), nil)
	}
	return res, nil
}

// instrumentedHTTPSource is the production HTTPSource's fetch shape (GET
// the blob to a temp path) with a first-byte stamp.
type instrumentedHTTPSource struct{ st *stamped }

func (instrumentedHTTPSource) Kind() string { return "http" }

func (s instrumentedHTTPSource) Fetch(ctx context.Context, q media.FetchQuery) (string, error) {
	u := q.URL
	if u == "" {
		u = q.Fallback
	}
	if u == "" {
		return "", errors.New("no url hint")
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	path, err := media.NewTempFilePath()
	if err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, 32*1024)
	for {
		nr, rerr := resp.Body.Read(buf)
		if nr > 0 {
			s.st.mark(time.Since(start))
			if _, werr := f.Write(buf[:nr]); werr != nil {
				return "", werr
			}
		}
		if rerr == io.EOF {
			return path, nil
		}
		if rerr != nil {
			return "", rerr
		}
	}
}

func runHTTP(b *blob) (*tierResult, error) {
	res := &tierResult{tier: "http", firstLabel: "first body byte after request"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(b.data)
	}))
	defer srv.Close()
	for i := 0; i < *flagN; i++ {
		st := &stamped{}
		node, cleanup, err := newNode(instrumentedHTTPSource{st: st})
		if err != nil {
			return nil, err
		}
		t0 := time.Now()
		_, err = node.get(media.GetRequest{SHA256: b.sha256, CID: b.cid, URL: srv.URL + "/blob"})
		total := time.Since(t0)
		cleanup()
		if err != nil {
			res.fail(st.cause(err))
			continue
		}
		res.ok++
		record(res, total, st.first)
	}
	return res, nil
}

// -------------------------------------------------------------------- ygg --

// spikeYggPeer is one swarm participant on the private two-node test mesh
// (pkg/swarm/harness_test.go's construction, minus testing.T).
type spikeYggPeer struct {
	db      *store.DB
	dataDir string
	host    *swarm.SwarmHost
}

func newSpikeYggPeer(ctx context.Context, name string, yggPeers []string, yggNode *yggdrasil.Node) (*spikeYggPeer, error) {
	dataDir, err := os.MkdirTemp("", "mediaspike-swarm-*")
	if err != nil {
		return nil, err
	}
	db, err := store.Open(":memory:")
	if err != nil {
		return nil, err
	}
	if err := db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           name,
		EncryptedNostrPriv: "spike-priv-" + name,
		Nickname:           name,
	}); err != nil {
		db.Close()
		return nil, err
	}
	if err := db.Q.InsertNode(ctx, name); err != nil {
		db.Close()
		return nil, err
	}
	h, err := swarm.NewSwarmHost(ctx, db, dataDir, 0, yggNode)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &spikeYggPeer{db: db, dataDir: dataDir, host: h}, nil
}

func (p *spikeYggPeer) Close() {
	p.host.Close()
	p.db.Close()
	os.RemoveAll(p.dataDir)
}

func yggSeed() []byte {
	s := make([]byte, 32)
	if _, err := crand.Read(s); err != nil {
		panic(err)
	}
	return s
}

// yggPeerURI rewrites a node's wildcard listen address to loopback so
// another in-process node can peer to it (harness_test.go convention).
func yggPeerURI(n *yggdrasil.Node) string {
	_, port, err := net.SplitHostPort(n.ListenAddr)
	if err != nil {
		panic(fmt.Sprintf("yggPeerURI: %v", err))
	}
	return fmt.Sprintf("tcp://127.0.0.1:%s", port)
}

func waitForPair(yggFrom, yggTo *yggdrasil.Node, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	addr := fmt.Sprintf("[%s]:%d", yggTo.Address, spikeYggPort)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		conn, err := yggFrom.Stack.DialContext(ctx, "tcp6", addr)
		cancel()
		if err == nil {
			conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("ygg mesh did not converge: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runYgg(b *blob) (*tierResult, error) {
	res := &tierResult{tier: "ygg/bitswap", firstLabel: "first block byte via bitswap"}
	ctx := context.Background()

	yggS, err := yggdrasil.NewNode(yggSeed(), spikeYggPort, nil)
	if err != nil {
		return nil, err
	}
	defer yggS.Close()
	yggF, err := yggdrasil.NewNode(yggSeed(), spikeYggPort, []string{yggPeerURI(yggS)})
	if err != nil {
		return nil, err
	}
	defer yggF.Close()

	// The netstack :4001 listener is the SERVER's libp2p host, so the host
	// must exist before the mesh probe can succeed (harness_test.go creates
	// all peers before waiting for the mesh for the same reason).
	srv, err := newSpikeYggPeer(ctx, "spike-srv", nil, yggS)
	if err != nil {
		return nil, err
	}
	defer srv.Close()
	if err := waitForPair(yggF, yggS, 30*time.Second); err != nil {
		return nil, err
	}

	root, sha, err := srv.host.BS.PutFileChunked(ctx, b.path)
	if err != nil {
		return nil, err
	}
	if root.String() != b.cid || sha != b.sha256 {
		return nil, fmt.Errorf("blockstore seed disagrees with media.put: root=%s sha=%s", root, sha[:12])
	}
	srvAddr := peer.AddrInfo{ID: srv.host.PeerID, Addrs: srv.host.Host.Addrs()}

	rootCID, err := cid.Decode(b.cid)
	if err != nil {
		return nil, err
	}

	for i := 0; i < *flagN; i++ {
		// Fresh fetcher swarm host every iteration: an empty blockstore, so
		// every pass pays the real network cost (a reused host would answer
		// later iterations from its own SQLite blockstore). The whole
		// host+dial is retried because what flakes under CPU contention is
		// the embedded netstack's host state mid-handshake, not the address
		// (see the waitForYggMesh note in pkg/swarm/harness_test.go); a tier
		// that needed a retry is data, not a skipped tier.
		var cli *spikeYggPeer
		var connErr error
		for attempt := 0; attempt < 4; attempt++ {
			c, err := newSpikeYggPeer(ctx, fmt.Sprintf("spike-cli-%d-%d", i, attempt), nil, yggF)
			if err != nil {
				return nil, err
			}
			dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			connErr = c.host.ConnectPeer(dialCtx, srvAddr)
			cancel()
			if connErr == nil {
				cli = c
				break
			}
			c.Close()
			time.Sleep(time.Duration(250*(1<<attempt)) * time.Millisecond)
		}
		if cli == nil {
			res.fail(fmt.Errorf("fresh host+dial failed 4x: %w", connErr))
			continue
		}
		st := &stamped{}
		src := media.NewSourceFunc("ygg/bitswap", func(ctx context.Context, q media.FetchQuery) (path string, err error) {
			defer func() {
				if err != nil {
					st.srcErr = err
				}
			}()
			dr, err := cli.host.BS.OpenFile(ctx, rootCID, cli.host.Bitswap)
			if err != nil {
				return "", err
			}
			defer dr.Close()
			path, err = media.NewTempFilePath()
			if err != nil {
				return "", err
			}
			f, err := os.Create(path)
			if err != nil {
				return "", err
			}
			defer f.Close()
			start := time.Now()
			buf := make([]byte, 32*1024)
			for {
				nr, rerr := dr.Read(buf)
				if nr > 0 {
					st.mark(time.Since(start))
					if _, werr := f.Write(buf[:nr]); werr != nil {
						return "", werr
					}
				}
				if rerr == io.EOF {
					return path, nil
				}
				if rerr != nil {
					return "", rerr
				}
			}
		})
		node, cleanup, err := newNode(src)
		if err != nil {
			cli.Close()
			return nil, err
		}
		t0 := time.Now()
		_, err = node.get(media.GetRequest{SHA256: b.sha256, CID: b.cid})
		total := time.Since(t0)
		cleanup()
		cli.Close()
		if err != nil {
			res.fail(st.cause(err))
			continue
		}
		res.ok++
		record(res, total, st.first)
	}
	return res, nil
}

// ----------------------------------------------------------- webrtc-direct --

// spikeLibp2pHost builds a bitswap-capable libp2p host speaking only
// go-libp2p's webrtc-direct transport over loopback UDP. Deliberately a
// spike-owned host (not NewSwarmHost, whose option list is closed) — the
// whole point of this column is testing a transport list we ship nowhere.
type spikeLibp2pHost struct {
	h      host.Host
	bs     *swarm.SQLiteBlockstore
	ex     *bitswap.Bitswap
	dir    string
	db     *store.DB
	cancel context.CancelFunc
}

func newSpikeWdHost(ctx context.Context) (*spikeLibp2pHost, error) {
	priv, _, err := crypto.GenerateKeyPairWithReader(crypto.Ed25519, -1, crand.Reader)
	if err != nil {
		return nil, err
	}
	h, err := libp2p.New(
		libp2p.Identity(priv),
		libp2p.Transport(libp2pwebrtc.New, libp2pwebrtc.WithDialerVersion(2)),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/udp/0/webrtc-direct"),
		libp2p.Security(noise.ID, noise.New),
		libp2p.Muxer(yamux.ID, yamux.DefaultTransport),
		libp2p.DisableRelay(),
	)
	if err != nil {
		return nil, fmt.Errorf("libp2p webrtc-direct host: %w", err)
	}
	dir, err := os.MkdirTemp("", "mediaspike-wd-*")
	if err != nil {
		h.Close()
		return nil, err
	}
	db, err := store.Open(":memory:")
	if err != nil {
		h.Close()
		return nil, err
	}
	bs, err := swarm.NewSQLiteBlockstore(db, dir)
	if err != nil {
		h.Close()
		db.Close()
		return nil, err
	}
	bsCtx, cancel := context.WithCancel(ctx)
	ex := bitswap.New(bsCtx, bsnet.NewFromIpfsHost(h), routinghelpers.Null{}, bs)
	return &spikeLibp2pHost{h: h, bs: bs, ex: ex, dir: dir, db: db, cancel: cancel}, nil
}

func (sh *spikeLibp2pHost) addrInfo() peer.AddrInfo {
	pid, err := peer.IDFromPrivateKey(sh.h.Peerstore().PrivKey(sh.h.ID()))
	if err != nil {
		panic(err)
	}
	return peer.AddrInfo{ID: pid, Addrs: sh.h.Addrs()}
}

func (sh *spikeLibp2pHost) Close() {
	sh.ex.Close()
	sh.cancel()
	sh.h.Close()
	sh.db.Close()
	os.RemoveAll(sh.dir)
}

func runWebrtcDirect(b *blob) (*tierResult, error) {
	res := &tierResult{tier: "webrtc-direct", firstLabel: "first block byte via bitswap"}
	ctx := context.Background()

	srv, err := newSpikeWdHost(ctx)
	if err != nil {
		return nil, err
	}
	defer srv.Close()
	if len(srv.h.Addrs()) == 0 {
		return nil, errors.New("webrtc-direct host got no listen address")
	}
	root, _, err := srv.bs.PutFileChunked(ctx, b.path)
	if err != nil {
		return nil, err
	}
	rootCID, err := cid.Decode(b.cid)
	if err != nil {
		return nil, err
	}
	if root.String() != b.cid {
		return nil, fmt.Errorf("seed root %s != media cid %s", root, b.cid)
	}

	for i := 0; i < *flagN; i++ {
		cli, err := newSpikeWdHost(ctx)
		if err != nil {
			return nil, err
		}
		dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err = cli.h.Connect(dialCtx, srv.addrInfo())
		cancel()
		if err != nil {
			cli.Close()
			res.fail(fmt.Errorf("connect: %w", err))
			continue
		}
		st := &stamped{}
		src := media.NewSourceFunc("webrtc-direct", func(ctx context.Context, q media.FetchQuery) (path string, err error) {
			defer func() {
				if err != nil {
					st.srcErr = err
				}
			}()
			dr, err := cli.bs.OpenFile(ctx, rootCID, cli.ex)
			if err != nil {
				return "", err
			}
			defer dr.Close()
			path, err = media.NewTempFilePath()
			if err != nil {
				return "", err
			}
			f, err := os.Create(path)
			if err != nil {
				return "", err
			}
			defer f.Close()
			start := time.Now()
			buf := make([]byte, 32*1024)
			for {
				nr, rerr := dr.Read(buf)
				if nr > 0 {
					st.mark(time.Since(start))
					if _, werr := f.Write(buf[:nr]); werr != nil {
						return "", werr
					}
				}
				if rerr == io.EOF {
					return path, nil
				}
				if rerr != nil {
					return "", rerr
				}
			}
		})
		node, cleanup, err := newNode(src)
		if err != nil {
			cli.Close()
			return nil, err
		}
		t0 := time.Now()
		_, err = node.get(media.GetRequest{SHA256: b.sha256, CID: b.cid})
		total := time.Since(t0)
		cleanup()
		cli.Close()
		if err != nil {
			res.fail(st.cause(err))
			continue
		}
		res.ok++
		record(res, total, st.first)
	}
	return res, nil
}

// ---------------------------------------------------------------- pion ----

// Frame types per docs/nips/webrtc-signaling.md (the spike speaks the real
// frame shape so its numbers transfer to the production protocol).
const (
	frameOpen byte = 0
	frameOK   byte = 1
	frameData byte = 2
	frameEnd  byte = 3
	frameErr  byte = 4
)

type pionOpts struct {
	tamper      bool // flip one received DATA byte in flight at the client
	serverBlind bool // server peer gathers zero ICE candidates => ICE fails
	timeout     time.Duration
}

func encodeFrame(t byte, body any) []byte {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	out := make([]byte, 1+len(payload))
	out[0] = t
	copy(out[1:], payload)
	return out
}

// pionSource runs one throwaway pion-direct session per Fetch: fetcher
// offers, trickle ICE, ordered data channel "hyfae-media/1", OPEN/OK/DATA
// x n/END. The "server" side holds the blob in memory (the spike measures
// transport, not storage).
func pionSource(data []byte, opts pionOpts, st *stamped) media.Source {
	return media.NewSourceFunc("webrtc-pion", func(ctx context.Context, q media.FetchQuery) (path string, err error) {
		defer func() {
			if err != nil {
				st.srcErr = err
			}
		}()
		timeout := opts.timeout
		if timeout == 0 {
			timeout = pionTimeout
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		// Loopback-only ICE: binding the gather to lo with loopback
		// candidates kept makes every pair 127.0.0.1<->127.0.0.1. Letting
		// LAN interfaces in made both peers pick a hairpinned LAN<->LAN pair
		// on this machine, and ~1 in 6 of those DTLS handshakes blackholed
		// (ice=connected, dtls=connecting forever). The spike measures the
		// transport over the link it claims to measure.
		var se pion.SettingEngine
		se.SetIncludeLoopbackCandidate(true)
		se.SetInterfaceFilter(func(n string) bool { return n == "lo" })
		fetcherAPI := pion.NewAPI(pion.WithSettingEngine(se))
		seSrv := se
		if opts.serverBlind {
			seSrv.SetInterfaceFilter(func(string) bool { return false })
		}
		serverAPI := pion.NewAPI(pion.WithSettingEngine(seSrv))

		pcS, err := serverAPI.NewPeerConnection(pion.Configuration{})
		if err != nil {
			return "", err
		}
		defer pcS.Close()
		pcF, err := fetcherAPI.NewPeerConnection(pion.Configuration{})
		if err != nil {
			return "", err
		}
		defer pcF.Close()

		// Trickle discipline: a candidate that fires before the receiver has
		// a remote description would be dropped on the floor (AddICECandidate
		// refuses), which shows up as an ICE stall ~1 run in 4. Queue until
		// the SDP is in, flush after — the same ordering the production NIP
		// gets from exchanging ice events only after offer/answer.
		type candQueue struct {
			mu    sync.Mutex
			ready bool
			pend  []pion.ICECandidateInit
			pc    *pion.PeerConnection
		}
		pushTo := func(q *candQueue) func(pion.ICECandidateInit) {
			return func(c pion.ICECandidateInit) {
				q.mu.Lock()
				defer q.mu.Unlock()
				if q.ready {
					q.pc.AddICECandidate(c)
					return
				}
				q.pend = append(q.pend, c)
			}
		}
		startQ := func(q *candQueue) {
			q.mu.Lock()
			defer q.mu.Unlock()
			q.ready = true
			for _, c := range q.pend {
				q.pc.AddICECandidate(c)
			}
			q.pend = nil
		}
		qF := &candQueue{pc: pcF}
		qS := &candQueue{pc: pcS}
		pushF, pushS := pushTo(qF), pushTo(qS)
		pcS.OnICECandidate(func(c *pion.ICECandidate) {
			if c != nil {
				pushF(c.ToJSON())
			}
		})
		pcF.OnICECandidate(func(c *pion.ICECandidate) {
			if c != nil {
				pushS(c.ToJSON())
			}
		})

		pcS.OnDataChannel(func(d *pion.DataChannel) {
			var streaming bool
			d.OnMessage(func(m pion.DataChannelMessage) {
				if len(m.Data) == 0 || streaming {
					return
				}
				if m.Data[0] != frameOpen {
					d.Send(encodeFrame(frameErr, map[string]string{"reason": "expected OPEN"}))
					d.Close()
					return
				}
				streaming = true
				go func() {
					// serve loop: OK, then DATA chunks with SCTP backpressure
					if err := d.Send(encodeFrame(frameOK, map[string]int64{"size": int64(len(data))})); err != nil {
						return
					}
					for off := 0; off < len(data); {
						end := off + pionChunkSize
						if end > len(data) {
							end = len(data)
						}
						for d.BufferedAmount() > pionBufferHi {
							select {
							case <-ctx.Done():
								return
							default:
							}
							time.Sleep(2 * time.Millisecond)
						}
						if err := d.Send(append([]byte{frameData}, data[off:end]...)); err != nil {
							return
						}
						off = end
					}
					d.Send(encodeFrame(frameEnd, nil))
					d.Close()
				}()
			})
		})

		ordered := true
		dc, err := pcF.CreateDataChannel("hyfae-media/1", &pion.DataChannelInit{Ordered: &ordered})
		if err != nil {
			return "", err
		}
		opened := make(chan struct{})
		dc.OnOpen(func() { close(opened) })
		dc.OnError(func(error) {})

		offer, err := pcF.CreateOffer(nil)
		if err != nil {
			return "", err
		}
		if err := pcF.SetLocalDescription(offer); err != nil {
			return "", err
		}
		if err := pcS.SetRemoteDescription(offer); err != nil {
			return "", err
		}
		startQ(qS)
		answer, err := pcS.CreateAnswer(nil)
		if err != nil {
			return "", err
		}
		if err := pcS.SetLocalDescription(answer); err != nil {
			return "", err
		}
		if err := pcF.SetRemoteDescription(answer); err != nil {
			return "", err
		}
		startQ(qF)

		start := time.Now()
		select {
		case <-opened:
		case <-ctx.Done():
			return "", fmt.Errorf("ice/sctp not up within %v (pcF ice=%s conn=%s, pcS ice=%s conn=%s): %w",
				timeout, pcF.ICEConnectionState(), pcF.ConnectionState(),
				pcS.ICEConnectionState(), pcS.ConnectionState(), ctx.Err())
		}

		path, err = media.NewTempFilePath()
		if err != nil {
			return "", err
		}
		f, err := os.Create(path)
		if err != nil {
			return "", err
		}
		finished := make(chan error, 1)
		var recv int64
		var flipped bool
		half := len(data) / 2
		dc.OnMessage(func(m pion.DataChannelMessage) {
			if len(m.Data) == 0 {
				return
			}
			payload := m.Data[1:]
			switch m.Data[0] {
			case frameOK:
				// transfer begins; first-byte stamped on the first DATA
			case frameData:
				st.mark(time.Since(start))
				if opts.tamper && !flipped && recv+int64(len(payload)) > int64(half) {
					idx := int64(half) - recv
					if idx >= 0 && idx < int64(len(payload)) {
						payload[idx] ^= 0xFF
						flipped = true
					}
				}
				recv += int64(len(payload))
				if _, werr := f.Write(payload); werr != nil {
					finished <- werr
				}
			case frameEnd:
				finished <- nil
			case frameErr:
				finished <- fmt.Errorf("server error frame: %s", string(payload))
			}
		})
		if err := dc.Send(encodeFrame(frameOpen, map[string]string{"sha256": q.SHA256, "cid": q.CID})); err != nil {
			f.Close()
			return "", err
		}
		select {
		case err := <-finished:
			f.Close()
			if err != nil {
				os.Remove(path)
				return "", err
			}
			return path, nil
		case <-ctx.Done():
			f.Close()
			os.Remove(path)
			return "", ctx.Err()
		}
	})
}

func runPion(b *blob) (*tierResult, error) {
	res := &tierResult{tier: "webrtc-pion", firstLabel: "first DATA frame"}
	for i := 0; i < *flagN; i++ {
		st := &stamped{}
		node, cleanup, err := newNode(pionSource(b.data, pionOpts{}, st))
		if err != nil {
			return nil, err
		}
		t0 := time.Now()
		_, err = node.get(media.GetRequest{SHA256: b.sha256, CID: b.cid})
		total := time.Since(t0)
		cleanup()
		if err != nil {
			res.fail(st.cause(err))
			continue
		}
		res.ok++
		record(res, total, st.first)
	}
	return res, nil
}

// --------------------------------------------------------- behavior cases --

func runBehaviorCases(b *blob) ([]string, int) {
	var lines []string
	failures := 0

	// Case 1: tampered pion stream must die at the sha256 gate, with no
	// fall-through source present — media.get must error.
	{
		node, cleanup, err := newNode(pionSource(b.data, pionOpts{tamper: true}, &stamped{}))
		if err != nil {
			lines = append(lines, "- tamper case setup failed:", err.Error())
			failures++
		} else {
			_, err = node.get(media.GetRequest{SHA256: b.sha256, CID: b.cid})
			cleanup()
			if err != nil {
				lines = append(lines, fmt.Sprintf("- **tamper**: one DATA byte flipped in flight; media.get returned %v; nothing served: PASS", shortErr(err)))
			} else {
				lines = append(lines, "- **tamper**: media.get SUCCEEDED on a corrupted stream — sha256 gate failed to gate: FAIL")
				failures++
			}
		}
	}

	// Case 2: ICE failure (server gathers no candidates) must fall through
	// to the next tier silently.
	{
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write(b.data)
		}))
		defer srv.Close()
		node, cleanup, err := newNode(
			pionSource(b.data, pionOpts{serverBlind: true, timeout: iceFailCap}, &stamped{}),
			instrumentedHTTPSource{st: &stamped{}},
		)
		if err != nil {
			lines = append(lines, "- ice-fail case setup failed:", err.Error())
			failures++
		} else {
			t0 := time.Now()
			resp, err := node.get(media.GetRequest{SHA256: b.sha256, CID: b.cid, URL: srv.URL + "/blob"})
			total := time.Since(t0)
			cleanup()
			if err == nil && resp.Source == "http" {
				lines = append(lines, fmt.Sprintf("- **ice-failure**: webrtc source timed out at %v cap, walk fell through; source=%q in %.1fs: PASS", iceFailCap, resp.Source, total.Seconds()))
			} else if err != nil {
				lines = append(lines, fmt.Sprintf("- **ice-failure**: media.get errored instead of falling through: FAIL (%v)", shortErr(err)))
				failures++
			} else {
				lines = append(lines, fmt.Sprintf("- **ice-failure**: fell through but source=%q (expected http): FAIL", resp.Source))
				failures++
			}
		}
	}
	return lines, failures
}

func shortErr(err error) string {
	s := strings.Join(strings.Fields(err.Error()), " ")
	if len(s) > 200 {
		s = s[:120] + "…" + s[len(s)-60:]
	}
	return s
}

// ----------------------------------------------------------------- output --

func row(res *tierResult) string {
	first := "n/a"
	if len(res.firstMs) > 0 {
		first = percentiles(res.firstMs)
		if res.firstLabel != "" {
			first += " (" + res.firstLabel + ")"
		}
	}
	return fmt.Sprintf("| %s | %d/%d | %s | %s |",
		res.tier, res.ok, res.ok+res.failed, percentiles(res.totalMs), first)
}

func percentiles(xs []float64) string {
	if len(xs) == 0 {
		return "-"
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	p := func(q float64) float64 { return s[int(q*float64(len(s)-1))] }
	return fmt.Sprintf("%.0f / %.0f / %.0f", p(0.5), p(0.9), s[len(s)-1])
}

func detectNetem() string {
	out, err := exec.Command("tc", "qdisc", "show", "dev", "lo").Output()
	if err == nil && strings.Contains(string(out), "netem") {
		return "netem (detected on lo)"
	}
	return "loopback (no netem: `sudo tc qdisc add dev lo root netem delay 100ms loss 1%` first for the honest second pass)"
}
