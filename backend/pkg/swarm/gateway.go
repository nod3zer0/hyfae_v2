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

	"nod3zer0/hyfae-v2/backend/pkg/store"
)

const (
	GatewayReadTimeout  = 30 * time.Second
	GatewayWriteTimeout = 120 * time.Second
)

type Gateway struct {
	db     *store.DB
	bs     *SQLiteBlockstore
	server *http.Server
	port   int
}

func NewGateway(db *store.DB, bs *SQLiteBlockstore, port int) *Gateway {
	return &Gateway{
		db:   db,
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
		Addr:         fmt.Sprintf(":%d", gw.port),
		Handler:      mux,
		ReadTimeout:  GatewayReadTimeout,
		WriteTimeout: GatewayWriteTimeout,
		BaseContext:  func(net.Listener) context.Context { return ctx },
	}

	ln, err := net.Listen("tcp", gw.server.Addr)
	if err != nil {
		return fmt.Errorf("gateway listen: %w", err)
	}

	go func() {
		log.Printf("[gateway] HTTP server listening on :%d", gw.port)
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

func (gw *Gateway) Addr() string {
	return fmt.Sprintf("http://localhost:%d", gw.port)
}

func (gw *Gateway) handleBlockServe(w http.ResponseWriter, r *http.Request) {
	// HEAD must be accepted alongside GET: resolver.probeGateway and the
	// Prefetcher both probe liveness with HTTP HEAD before downloading.
	// http.ServeFile already handles HEAD correctly (headers only, no body).
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cidStr := strings.TrimPrefix(r.URL.Path, "/blocks/")
	if cidStr == "" {
		http.Error(w, "missing CID", http.StatusBadRequest)
		return
	}

	block, err := gw.db.Q.GetP2PBlock(r.Context(), cidStr)
	if err != nil {
		sha256Block, err2 := gw.db.Q.GetP2PBlockBySHA256(r.Context(), cidStr)
		if err2 != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		block = sha256Block
	}

	http.ServeFile(w, r, block.DataPath)
}

