package swarm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

const (
	VolunteerWaitTimeout = 5 * time.Second
	MinP2PFileSize       = 100 * 1024 // 100 KB minimum for P2P to be worthwhile
)

// UploadResult holds the outcome of a cooperative upload attempt.
type UploadResult struct {
	CID      string `json:"cid,omitempty"`
	SHA256   string `json:"sha256"`
	Source   string `json:"source"` // "p2p" or "blossom"
	UploadID string `json:"uploadId,omitempty"`
}

// PendingAccepts tracks upload accept responses keyed by upload ID.
var pendingAccepts = struct {
	sync.Mutex
	m map[string]chan *UploadAccept
}{m: make(map[string]chan *UploadAccept)}

// RegisterAcceptWaiter sets up a channel to receive an upload accept for a given upload ID.
func RegisterAcceptWaiter(uploadID string) chan *UploadAccept {
	ch := make(chan *UploadAccept, 1)
	pendingAccepts.Lock()
	pendingAccepts.m[uploadID] = ch
	pendingAccepts.Unlock()
	return ch
}

// DeliverAccept sends an upload accept to the waiting requester.
func DeliverAccept(accept *UploadAccept) {
	pendingAccepts.Lock()
	ch, ok := pendingAccepts.m[accept.UploadID]
	if ok {
		delete(pendingAccepts.m, accept.UploadID)
	}
	pendingAccepts.Unlock()

	if ok {
		select {
		case ch <- accept:
		default:
		}
	}
}

// RequestCooperativeUpload attempts to upload a file via a P2P volunteer.
// Returns nil if no volunteer is available (caller should fall back to Blossom).
func RequestCooperativeUpload(ctx context.Context, db *store.DB, filePath string) (*UploadResult, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	if int64(len(data)) < MinP2PFileSize {
		return nil, nil
	}

	hash := sha256.Sum256(data)
	sha256Hex := hex.EncodeToString(hash[:])

	mimeType := http.DetectContentType(data)

	uploadID := fmt.Sprintf("upload-%s-%d", sha256Hex[:8], time.Now().UnixMilli())

	if err := db.Q.InsertP2PUpload(ctx, dbgen.InsertP2PUploadParams{
		ID:         uploadID,
		Sha256Hash: sha256Hex,
		FileSize:   int64(len(data)),
		MimeType:   mimeType,
	}); err != nil {
		return nil, fmt.Errorf("track upload: %w", err)
	}

	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	acceptCh := RegisterAcceptWaiter(uploadID)

	db.Q.UpdateP2PUploadStatus(ctx, dbgen.UpdateP2PUploadStatusParams{
		Status: "requesting",
		ID:     uploadID,
	})

	evt := BuildUploadRequest(UploadRequest{
		SHA256:   sha256Hex,
		FileSize: int64(len(data)),
		MimeType: mimeType,
		UploadID: uploadID,
	})

	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("sign request: %w", err)
	}

	relay.PublishToRelays(ctx, db, &evt)
	log.Printf("[upload] Published upload request %s (sha256=%s, size=%d)", uploadID, sha256Hex[:8], len(data))

	var accept *UploadAccept
	select {
	case accept = <-acceptCh:
	case <-time.After(VolunteerWaitTimeout):
		db.Q.UpdateP2PUploadFailed(ctx, dbgen.UpdateP2PUploadFailedParams{
			ErrorMessage: "no volunteer responded",
			ID:           uploadID,
		})
		log.Printf("[upload] No volunteer responded for %s, falling back to Blossom", uploadID)
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	db.Q.UpdateP2PUploadVolunteer(ctx, dbgen.UpdateP2PUploadVolunteerParams{
		VolunteerPub:  sql.NullString{String: accept.AuthorPub, Valid: true},
		VolunteerPeer: sql.NullString{},
		UploadUrl:     accept.UploadURL,
		UploadToken:   accept.UploadToken,
		ID:            uploadID,
	})

	db.Q.UpdateP2PUploadStatus(ctx, dbgen.UpdateP2PUploadStatusParams{
		Status: "uploading",
		ID:     uploadID,
	})

	result, err := doHTTPUpload(ctx, accept.UploadURL, accept.UploadToken, data)
	if err != nil {
		db.Q.UpdateP2PUploadFailed(ctx, dbgen.UpdateP2PUploadFailedParams{
			ErrorMessage: err.Error(),
			ID:           uploadID,
		})
		log.Printf("[upload] HTTP upload failed for %s: %v, falling back to Blossom", uploadID, err)
		return nil, nil
	}

	db.Q.UpdateP2PUploadComplete(ctx, dbgen.UpdateP2PUploadCompleteParams{
		Nip94EventID: "",
		ID:           uploadID,
	})

	return &UploadResult{
		CID:      result,
		SHA256:   sha256Hex,
		Source:   "p2p",
		UploadID: uploadID,
	}, nil
}

func doHTTPUpload(ctx context.Context, uploadURL, token string, data []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("X-Upload-Token", token)
	req.Header.Set("Content-Type", "application/octet-stream")

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP upload: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upload rejected: %s (status %d)", string(body), resp.StatusCode)
	}

	return string(body), nil
}
