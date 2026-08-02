package media

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"

	"github.com/nbd-wtf/go-nostr/keyer"
	"github.com/nbd-wtf/go-nostr/nipb0/blossom"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
)

const defaultBlossomServer = "https://blossom.primal.net"

type Service struct {
	db *store.DB
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

type MediaAttachment struct {
	URL      string `json:"url"`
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
		UseP2P   bool   `json:"useP2P"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.FilePath == "" {
		return nil, fmt.Errorf("filePath is required")
	}

	ctx := context.Background()

	if req.UseP2P {
		if p2pEnabled, _ := s.db.Q.GetConfig(ctx, "swarm.enabled"); p2pEnabled == "true" {
			p2pResult, err := swarm.RequestCooperativeUpload(ctx, s.db, req.FilePath)
			if err != nil {
				log.Printf("[media] P2P upload attempt failed: %v, falling back to Blossom", err)
			} else if p2pResult != nil {
				width, height := getImageDimensions(req.FilePath)
				url := p2pResult.CID
				if gwURL, err := s.db.Q.GetConfig(ctx, "swarm.gateway_url"); err == nil && gwURL != "" {
					url = gwURL + "/blocks/" + p2pResult.SHA256
				}
				result := MediaAttachment{
					URL:      url,
					SHA256:   p2pResult.SHA256,
					MimeType: "",
					Width:    width,
					Height:   height,
				}
				log.Printf("[media] P2P upload complete: sha256=%s source=%s", p2pResult.SHA256, p2pResult.Source)
				return json.Marshal(result)
			}
			log.Printf("[media] No P2P volunteer available, falling back to Blossom")
		}
	}

	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("no active user")
	}

	serverURL := s.getBlossomServer(ctx)

	ks, err := keyer.NewPlainKeySigner(me.EncryptedNostrPriv)
	if err != nil {
		return nil, fmt.Errorf("failed to create signer: %w", err)
	}

	client := blossom.NewClient(serverURL, &ks)

	log.Printf("[media] Uploading %s to %s", req.FilePath, serverURL)
	bd, err := client.UploadFile(ctx, req.FilePath)
	if err != nil {
		return nil, fmt.Errorf("blossom upload failed: %w", err)
	}

	width, height := getImageDimensions(req.FilePath)

	result := MediaAttachment{
		URL:      bd.URL,
		SHA256:   bd.SHA256,
		MimeType: bd.Type,
		Width:    width,
		Height:   height,
		FileSize: bd.Size,
	}

	log.Printf("[media] Upload complete: url=%s sha256=%s", bd.URL, bd.SHA256)
	return json.Marshal(result)
}

func (s *Service) configGet() (json.RawMessage, error) {
	ctx := context.Background()
	url := s.getBlossomServer(ctx)
	return json.Marshal(map[string]string{"blossomServer": url})
}

func (s *Service) configSet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		BlossomServer string `json:"blossomServer"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	if req.BlossomServer == "" {
		return nil, fmt.Errorf("blossomServer is required")
	}

	ctx := context.Background()
	if err := s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
		Key:   "blossom.server_url",
		Value: req.BlossomServer,
	}); err != nil {
		return nil, fmt.Errorf("failed to save config: %w", err)
	}

	log.Printf("[media] Blossom server set to: %s", req.BlossomServer)
	return json.Marshal(map[string]any{"success": true})
}

func (s *Service) getBlossomServer(ctx context.Context) string {
	if val, err := s.db.Q.GetConfig(ctx, "blossom.server_url"); err == nil && val != "" {
		return val
	}
	return defaultBlossomServer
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
