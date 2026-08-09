package media

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/nbd-wtf/go-nostr/keyer"
	"github.com/nbd-wtf/go-nostr/nipb0/blossom"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
)

const defaultBlossomServer = "https://blossom.primal.net"

type Service struct {
	db      *store.DB
	dataDir string
}

func NewService(db *store.DB, dataDir string) *Service {
	return &Service{db: db, dataDir: dataDir}
}

type MediaAttachment struct {
	URL      string `json:"url,omitempty"`
	CID      string `json:"cid,omitempty"`
	SHA256   string `json:"sha256"`
	MimeType string `json:"mimeType"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	FileSize int    `json:"fileSize,omitempty"`
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "upload":
		return s.upload(payload)
	case "config.get":
		return s.configGet()
	case "config.set":
		return s.configSet(payload)
	default:
		return nil, fmt.Errorf("unknown media operation: %s", operation)
	}
}

func (s *Service) upload(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		FilePath string `json:"filePath"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.FilePath == "" {
		return nil, fmt.Errorf("filePath is required")
	}

	ctx := context.Background()

	mimeType, err := detectMimeType(req.FilePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	width, height := getImageDimensions(req.FilePath)

	bs, err := swarm.NewSQLiteBlockstore(s.db, s.dataDir)
	if err != nil {
		return nil, fmt.Errorf("blockstore: %w", err)
	}

	// PutFileChunked streams the file in one pass (chunking it into a DAG
	// for large-file/multi-peer support — see pkg/swarm/blockstore.go) and
	// hashes it as it goes, rather than reading the whole file into memory
	// here just to compute a hash before a separate on-disk copy.
	c, sha256Hex, err := bs.PutFileChunked(ctx, req.FilePath)
	if err != nil {
		return nil, fmt.Errorf("store block: %w", err)
	}

	st, err := os.Stat(req.FilePath)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}

	log.Printf("[media] Stored locally: cid=%s sha256=%s size=%d", c.String(), sha256Hex, st.Size())

	result := MediaAttachment{
		CID:      c.String(),
		SHA256:   sha256Hex,
		MimeType: mimeType,
		Width:    width,
		Height:   height,
		FileSize: int(st.Size()),
	}

	if s.isBlossomEnabled(ctx) {
		url, err := s.uploadToBlossom(ctx, req.FilePath)
		if err != nil {
			log.Printf("[media] Blossom upload failed (local-only): %v", err)
		} else {
			result.URL = url
		}
	}

	log.Printf("[media] Upload complete: cid=%s url=%s sha256=%s", c.String(), result.URL, sha256Hex)
	return json.Marshal(result)
}

func (s *Service) uploadToBlossom(ctx context.Context, filePath string) (string, error) {
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return "", fmt.Errorf("no active user: %w", err)
	}

	serverURL := s.getBlossomServer(ctx)
	ks, err := keyer.NewPlainKeySigner(me.EncryptedNostrPriv)
	if err != nil {
		return "", fmt.Errorf("create signer: %w", err)
	}

	client := blossom.NewClient(serverURL, &ks)
	log.Printf("[media] Uploading to Blossom: %s → %s", filePath, serverURL)

	bd, err := client.UploadFile(ctx, filePath)
	if err != nil {
		return "", fmt.Errorf("blossom upload: %w", err)
	}

	return bd.URL, nil
}

func (s *Service) isBlossomEnabled(ctx context.Context) bool {
	val, err := s.db.Q.GetConfig(ctx, "blossom.enabled")
	if err != nil || val == "" {
		return true
	}
	return val != "false"
}

func (s *Service) configGet() (json.RawMessage, error) {
	ctx := context.Background()
	blossomServer := s.getBlossomServer(ctx)
	blossomEnabled := s.isBlossomEnabled(ctx)
	return json.Marshal(map[string]any{
		"blossomServer":  blossomServer,
		"blossomEnabled": blossomEnabled,
	})
}

func (s *Service) configSet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		BlossomServer  *string `json:"blossomServer"`
		BlossomEnabled *string `json:"blossomEnabled"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}

	ctx := context.Background()

	if req.BlossomServer != nil && *req.BlossomServer != "" {
		if err := s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
			Key:   "blossom.server_url",
			Value: *req.BlossomServer,
		}); err != nil {
			return nil, fmt.Errorf("save blossom server: %w", err)
		}
		log.Printf("[media] Blossom server set to: %s", *req.BlossomServer)
	}

	if req.BlossomEnabled != nil {
		if err := s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
			Key:   "blossom.enabled",
			Value: *req.BlossomEnabled,
		}); err != nil {
			return nil, fmt.Errorf("save blossom enabled: %w", err)
		}
		log.Printf("[media] Blossom enabled set to: %s", *req.BlossomEnabled)
	}

	return json.Marshal(map[string]any{"success": true})
}

func (s *Service) getBlossomServer(ctx context.Context) string {
	if val, err := s.db.Q.GetConfig(ctx, "blossom.server_url"); err == nil && val != "" {
		return val
	}
	return defaultBlossomServer
}

// detectMimeType reads only the small prefix http.DetectContentType actually
// looks at, instead of loading the whole (possibly large) file into memory
// just to sniff its type.
func detectMimeType(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return "", err
	}
	return http.DetectContentType(buf[:n]), nil
}

func getImageDimensions(filePath string) (int, int) {
	f, err := os.Open(filePath)
	if err != nil {
		return 0, 0
	}
	defer f.Close()

	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
