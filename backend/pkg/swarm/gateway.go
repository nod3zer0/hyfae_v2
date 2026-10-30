//go:build !nop2p

package swarm

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	GatewayReadTimeout  = 30 * time.Second
	GatewayWriteTimeout = 120 * time.Second
)

// Gateway serves this device's own already-fetched content to its own UI
// over loopback HTTP — the Flutter frontend loads media via real OS
// networking (Image.network), entirely outside the Go FFI boundary, so it
// needs a normal http:// URL even though the rest of the app talks to Go
// directly. Serving content to *other* peers is Bitswap's job (see
// pkg/swarm/host.go/prefetch.go) — it needs no HTTP listener of its own,
// since Bitswap's server answers any connected peer's request for a block
// this node already has.
type Gateway struct {
	p2p    repository.P2PRepository
	bs     *SQLiteBlockstore
	server *http.Server
	port   int
}

func NewGateway(p2p repository.P2PRepository, bs *SQLiteBlockstore, port int) *Gateway {
	return &Gateway{
		p2p:  p2p,
		bs:   bs,
		port: port,
	}
}

func (gw *Gateway) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/blocks/", gw.handleBlockServe)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	})

	gw.server = &http.Server{
		Handler:      mux,
		ReadTimeout:  GatewayReadTimeout,
		WriteTimeout: GatewayWriteTimeout,
		BaseContext:  func(net.Listener) context.Context { return ctx },
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", gw.port))
	if err != nil {
		return fmt.Errorf("gateway listen: %w", err)
	}

	go func() {
		log.Printf("[gateway] HTTP server listening on %s", ln.Addr())
		if err := gw.server.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("[gateway] HTTP server error: %v", err)
		}
	}()

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		gw.server.Shutdown(shutCtx)
	}()

	return nil
}

func (gw *Gateway) Stop() error {
	if gw.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return gw.server.Shutdown(ctx)
	}
	return nil
}

// LocalAddr is the loopback URL for this device's own UI to resolve its own
// media through (e.g. swarm.gateway_url).
func (gw *Gateway) LocalAddr() string {
	return fmt.Sprintf("http://127.0.0.1:%d", gw.port)
}

func (gw *Gateway) handleBlockServe(w http.ResponseWriter, r *http.Request) {
	// HEAD must be accepted alongside GET for basic liveness probing.
	// http.ServeContent already handles HEAD correctly (headers only, no body).
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cidStr := strings.TrimPrefix(r.URL.Path, "/blocks/")
	if cidStr == "" {
		http.Error(w, "missing CID", http.StatusBadRequest)
		return
	}

	block, err := gw.p2p.GetBlock(r.Context(), cidStr)
	if err != nil {
		sha256Block, err2 := gw.p2p.GetBlockBySHA256(r.Context(), cidStr)
		if err2 != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		block = sha256Block
	}

	root, err := cid.Decode(block.CID)
	if err != nil {
		http.Error(w, "corrupt block record", http.StatusInternalServerError)
		return
	}

	// nil exchange: this gateway only serves content this node already has
	// locally — it must not trigger outbound Bitswap fetches on behalf of an
	// HTTP requester. A multi-block file's root row's DataPath held only the
	// root dag-pb node's own serialized bytes, not the reassembled file —
	// OpenFile reconstructs the real content for both that case and the
	// single raw-block case. http.ServeContent (not ServeFile) keeps Range
	// support since DagReader implements io.ReadSeeker.
	reader, err := gw.bs.OpenFile(r.Context(), root, nil)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer reader.Close()

	http.ServeContent(w, r, cidStr, time.Time{}, reader)
}
