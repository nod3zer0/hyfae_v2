//go:build !nop2p

package swarm

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

const (
	GatewayMaxUploadSize = 100 << 20 // 100 MB
	GatewayReadTimeout   = 30 * time.Second
	GatewayWriteTimeout  = 120 * time.Second
)

type Gateway struct {
	db     *store.DB
	bs     *SQLiteBlockstore
	server *http.Server
	port   int

	mu     sync.RWMutex
	tokens map[string]uploadToken
}

type uploadToken struct {
	sha256Hash string
	mimeType   string
	fileSize   int64
	uploadID   string
	expiresAt  time.Time
}

func NewGateway(db *store.DB, bs *SQLiteBlockstore, port int) *Gateway {
	return &Gateway{
		db:     db,
		bs:     bs,
		port:   port,
		tokens: make(map[string]uploadToken),
	}
}

func (gw *Gateway) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/blocks/", gw.handleBlockServe)
	mux.HandleFunc("/upload", gw.handleUpload)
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

// IssueUploadToken creates a time-limited token for an authorized upload.
func (gw *Gateway) IssueUploadToken(sha256Hash, mimeType string, fileSize int64, uploadID string) string {
	tokenBytes := make([]byte, 32)
	rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)

	gw.mu.Lock()
	gw.tokens[token] = uploadToken{
		sha256Hash: sha256Hash,
		mimeType:   mimeType,
		fileSize:   fileSize,
		uploadID:   uploadID,
		expiresAt:  time.Now().Add(10 * time.Minute),
	}
	gw.mu.Unlock()

	return token
}

func (gw *Gateway) handleBlockServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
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

func (gw *Gateway) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tokenStr := r.Header.Get("X-Upload-Token")
	if tokenStr == "" {
		tokenStr = r.URL.Query().Get("token")
	}
	if tokenStr == "" {
		http.Error(w, "missing upload token", http.StatusUnauthorized)
		return
	}

	gw.mu.Lock()
	tok, ok := gw.tokens[tokenStr]
	if ok {
		delete(gw.tokens, tokenStr)
	}
	gw.mu.Unlock()

	if !ok {
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)
		return
	}
	if time.Now().After(tok.expiresAt) {
		http.Error(w, "token expired", http.StatusUnauthorized)
		return
	}

	body := http.MaxBytesReader(w, r.Body, GatewayMaxUploadSize)
	defer body.Close()

	hasher := sha256.New()
	data, err := io.ReadAll(io.TeeReader(body, hasher))
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}

	computedHash := hex.EncodeToString(hasher.Sum(nil))
	if computedHash != tok.sha256Hash {
		gw.db.Q.UpdateP2PUploadFailed(r.Context(), dbgen.UpdateP2PUploadFailedParams{
			ErrorMessage: "SHA256 mismatch",
			ID:           tok.uploadID,
		})
		http.Error(w, "SHA256 mismatch", http.StatusBadRequest)
		return
	}

	c, err := SHA256ToCID(tok.sha256Hash)
	if err != nil {
		http.Error(w, "CID error", http.StatusInternalServerError)
		return
	}

	blockPath := gw.bs.blockPath(c)
	if err := writeFileAtomic(blockPath, data); err != nil {
		http.Error(w, "store error", http.StatusInternalServerError)
		return
	}

	if err := gw.db.Q.UpsertP2PBlock(r.Context(), dbgen.UpsertP2PBlockParams{
		Cid:        c.String(),
		Sha256Hash: tok.sha256Hash,
		DataPath:   blockPath,
		SizeBytes:  int64(len(data)),
		Pinned:     1,
	}); err != nil {
		os.Remove(blockPath)
		http.Error(w, "index error", http.StatusInternalServerError)
		return
	}

	gw.db.Q.UpdateP2PUploadComplete(r.Context(), dbgen.UpdateP2PUploadCompleteParams{
		Nip94EventID: "",
		ID:           tok.uploadID,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"cid":"%s","sha256":"%s"}`, c.String(), tok.sha256Hash)
}

func writeFileAtomic(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}
