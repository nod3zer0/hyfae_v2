package circle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// mediaModuleID is the sibling this module routes all blob storage
// through. No second media store exists here: the ciphertext bytes are
// just bytes with a hash, and the media module's addressing, admission,
// retention, and fetch planes all apply to them unchanged.
const mediaModuleID = "media"

// mediaOps resolves the media module's operations once per process.
// A host without the media module reports the missing sibling on first
// use rather than at Provision, so a store-less test shape fails only
// when it actually touches media.
func (c *Circle) resolveMediaOps() (map[string]module.Operation, error) {
	c.mediaOnce.Do(func() {
		sibling, err := c.mediaHost.Module(mediaModuleID)
		if err != nil {
			c.mediaErr = fmt.Errorf("circle: media module is required for media: %w", err)
			return
		}
		handler, ok := sibling.(module.Handler)
		if !ok {
			c.mediaErr = fmt.Errorf("circle: media module does not expose operations")
			return
		}
		ops := map[string]module.Operation{}
		for _, op := range handler.Operations() {
			ops[op.Name] = op
		}
		c.mediaOpsMap = ops
	})
	return c.mediaOpsMap, c.mediaErr
}

// invokeMediaOp marshals req, invokes one media op, and unmarshals the
// response into out. out may be nil for ops with no interesting result.
func (c *Circle) invokeMediaOp(name string, req any, out any) error {
	ops, err := c.resolveMediaOps()
	if err != nil {
		return err
	}
	op, ok := ops[name]
	if !ok {
		return fmt.Errorf("circle: media module has no %s operation", name)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("circle: encode media %s: %w", name, err)
	}
	resp, err := op.Invoke(context.Background(), raw)
	if err != nil {
		return fmt.Errorf("circle: media %s: %w", name, err)
	}
	if out != nil && len(resp) > 0 {
		if err := json.Unmarshal(resp, out); err != nil {
			return fmt.Errorf("circle: decode media %s: %w", name, err)
		}
	}
	return nil
}

// mediaPutRequest is the wire shape into the media module's put op
// (media.PutRequest's fields, restated locally because sibling request
// types are deliberately not imported — the op boundary is JSON).
type mediaPutRequest struct {
	FilePath   string `json:"filePath"`
	DataBase64 string `json:"dataBase64"`
}

type mediaPutResponse struct {
	CID    string `json:"cid"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type mediaGetRequest struct {
	CID    string `json:"cid,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

type mediaGetResponse struct {
	Source string `json:"source"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	CID    string `json:"cid,omitempty"`
	Kept   bool   `json:"kept"`
}

// handlePutMedia encrypts plaintext bytes with the circle's current
// epoch key and stores the ciphertext through the media module. The
// returned descriptor addresses ciphertext only: relays and bystanders
// holding the blob learn nothing but an opaque hash.
func (c *Circle) handlePutMedia(ctx context.Context, req MediaPutRequest) (MediaPutResponse, error) {
	if (req.FilePath == "") == (req.DataBase64 == "") {
		return MediaPutResponse{}, fmt.Errorf("circle: exactly one of filePath and dataBase64 is required")
	}

	c.mu.Lock()
	key, _, err := c.currentKey(ctx, req.CircleID)
	c.mu.Unlock()
	if err != nil {
		return MediaPutResponse{}, err
	}

	plaintext, cleanup, err := readMediaInput(req.FilePath, req.DataBase64)
	if err != nil {
		return MediaPutResponse{}, err
	}
	defer cleanup()
	if len(plaintext) > maxMediaPlaintext {
		return MediaPutResponse{}, fmt.Errorf("circle: media exceeds the %d-byte cap", maxMediaPlaintext)
	}

	nonce, ciphertext, err := encryptMedia(key, plaintext)
	if err != nil {
		return MediaPutResponse{}, err
	}
	// Stage the ciphertext for the media module's put: base64 when the
	// input came base64 (browser tier symmetry), temp file either way
	// is avoided — the put op itself accepts dataBase64, so the
	// ciphertext crosses as base64 in the op payload exactly like a
	// browser-tier put.
	staged := mediaPutRequest{DataBase64: b64(ciphertext)}
	if req.DataBase64 == "" {
		// A native filePath input keeps the streaming shape: write the
		// ciphertext to a temp blob and hand the path over, so a large
		// photo never materializes fully in memory beyond the encrypt
		// pass we already needed.
		tmp, err := blobfile.CreateTemp("", "circle-media-*")
		if err != nil {
			return MediaPutResponse{}, fmt.Errorf("circle: stage ciphertext: %w", err)
		}
		if _, err := tmp.Write(ciphertext); err != nil {
			tmp.Close()
			blobfile.Remove(tmp.Name())
			return MediaPutResponse{}, fmt.Errorf("circle: stage ciphertext: %w", err)
		}
		if err := tmp.Close(); err != nil {
			blobfile.Remove(tmp.Name())
			return MediaPutResponse{}, fmt.Errorf("circle: stage ciphertext: %w", err)
		}
		defer blobfile.Remove(tmp.Name())
		staged = mediaPutRequest{FilePath: tmp.Name()}
	}

	var put mediaPutResponse
	if err := c.invokeMediaOp("put", staged, &put); err != nil {
		return MediaPutResponse{}, err
	}

	desc := MediaDescriptor{
		CID:             put.CID,
		SHA256:          put.SHA256,
		Nonce:           b64(nonce),
		Size:            put.Size,
		MIMEType:        req.MIMEType,
		Width:           req.Width,
		Height:          req.Height,
		Name:            req.Name,
		DecryptedSHA256: sha256Hex(plaintext),
	}
	c.recordMediaSidecar(ctx, req.CircleID, desc)
	return MediaPutResponse{Descriptor: desc}, nil
}

// readMediaInput materializes the plaintext from exactly one of the two
// inputs, with a cleanup func for the staged copy. The native path
// streams into memory once — media caps keep that bounded.
func readMediaInput(filePath, dataBase64 string) ([]byte, func(), error) {
	if dataBase64 != "" {
		data, err := decodeBase64(dataBase64)
		if err != nil {
			return nil, nil, fmt.Errorf("circle: dataBase64 is not valid base64: %w", err)
		}
		return data, func() {}, nil
	}
	src, err := blobfile.Open(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("circle: read file: %w", err)
	}
	defer src.Close()
	data, err := io.ReadAll(src)
	if err != nil {
		return nil, nil, fmt.Errorf("circle: read file: %w", err)
	}
	return data, func() {}, nil
}

func decodeBase64(s string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// handleMediaGet resolves a stored ciphertext blob through the media
// module and decrypts it for authorized members only: the media key is
// the circle's epoch key, held by exactly the current roster.
func (c *Circle) handleMediaGet(ctx context.Context, req MediaGetRequest) (MediaGetResponse, error) {
	if req.CID == "" && req.SHA256 == "" {
		return MediaGetResponse{}, fmt.Errorf("circle: cid or sha256 is required")
	}
	// Local-post media decrypts under the descriptor's own per-media
	// key (delivered inside the encrypted post payload); the
	// "local:<group>" circle id routes here without a circle roster.
	if strings.HasPrefix(req.CircleID, localMediaPrefix) {
		return c.mediaGetLocal(ctx, req)
	}
	c.mu.Lock()
	key, _, err := c.currentKey(ctx, req.CircleID)
	c.mu.Unlock()
	if err != nil {
		return MediaGetResponse{}, err
	}

	nonceB64, err := c.mediaNonce(ctx, req.CircleID, req.SHA256)
	if err != nil {
		return MediaGetResponse{}, err
	}
	nonce, err := decodeBase64(nonceB64)
	if err != nil {
		return MediaGetResponse{}, fmt.Errorf("circle: bad nonce encoding: %w", err)
	}
	return c.decryptStoredBlobWithNonce(ctx, key, req, nonce)
}

// decryptStoredBlob resolves the ciphertext blob through the media
// module and decrypts it with the given key and nonce.
func (c *Circle) decryptStoredBlob(ctx context.Context, key [32]byte, req MediaGetRequest) (MediaGetResponse, error) {
	return c.decryptStoredBlobWithNonce(ctx, key, req, nil)
}

// decryptStoredBlobWithNonce is the nonce-carrying form; a nil nonce
// reads the sidecar for the blob's hash.
func (c *Circle) decryptStoredBlobWithNonce(ctx context.Context, key [32]byte, req MediaGetRequest, nonce []byte) (MediaGetResponse, error) {
	var blob mediaGetResponse
	if err := c.invokeMediaOp("get", mediaGetRequest{CID: req.CID, SHA256: req.SHA256}, &blob); err != nil {
		return MediaGetResponse{}, err
	}
	file, err := blobfile.Open(blob.Path)
	if err != nil {
		return MediaGetResponse{}, fmt.Errorf("circle: open ciphertext: %w", err)
	}
	defer file.Close()
	ciphertext, err := io.ReadAll(io.LimitReader(file, maxMediaPlaintext+1<<10))
	if err != nil {
		return MediaGetResponse{}, fmt.Errorf("circle: read ciphertext: %w", err)
	}
	if nonce == nil {
		nonceB64, err := c.mediaNonce(ctx, req.CircleID, blob.SHA256)
		if err != nil {
			return MediaGetResponse{}, err
		}
		nonce, err = decodeBase64(nonceB64)
		if err != nil {
			return MediaGetResponse{}, fmt.Errorf("circle: bad nonce encoding: %w", err)
		}
	}
	plaintext, err := decryptMedia(key, nonce, ciphertext)
	if err != nil {
		return MediaGetResponse{}, err
	}
	return MediaGetResponse{DataBase64: b64(plaintext), Size: int64(len(plaintext))}, nil
}

// mediaNonce reads the stored nonce sidecar for one ciphertext blob.
// Nonces are stored locally at put time; a recipient learns it from the
// post's encrypted payload and stores it on first view (ingestMediaDesc).
func (c *Circle) mediaNonce(ctx context.Context, circleID, sha256Hex string) (string, error) {
	if c.docs == nil {
		return "", fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace+circleID, mediaDocID(sha256Hex))
	if err != nil {
		return "", fmt.Errorf("circle: media nonce for %s: %w", sha256Hex, err)
	}
	var sidecar mediaSidecar
	if err := json.Unmarshal([]byte(d.Body), &sidecar); err != nil {
		return "", fmt.Errorf("circle: media nonce corrupt: %w", err)
	}
	return sidecar.Nonce, nil
}

// mediaSidecar is the local per-blob nonce record, keyed by ciphertext
// hash inside the circle's namespace. It is a local convenience index,
// not a wire artifact: the nonce's authoritative delivery is the
// encrypted post payload.
type mediaSidecar struct {
	SHA256 string `json:"sha256"`
	Nonce  string `json:"nonce"`
}

func mediaDocID(sha256Hex string) string { return "media/" + sha256Hex }

// putLocalMedia encrypts one local-post attachment under its own random
// per-media key and stores the ciphertext through the media module.
// The key is returned for inclusion in the encrypted payload.
func (c *Circle) putLocalMedia(ctx context.Context, groupID string, in LocalMediaInput) (MediaDescriptor, error) {
	if (in.FilePath == "") == (in.DataBase64 == "") {
		return MediaDescriptor{}, fmt.Errorf("circle: exactly one of filePath and dataBase64 is required")
	}
	plaintext, cleanup, err := readMediaInput(in.FilePath, in.DataBase64)
	if err != nil {
		return MediaDescriptor{}, err
	}
	defer cleanup()
	if len(plaintext) > maxMediaPlaintext {
		return MediaDescriptor{}, fmt.Errorf("circle: media exceeds the %d-byte cap", maxMediaPlaintext)
	}
	keyB64, keyRaw, err := randomKey()
	if err != nil {
		return MediaDescriptor{}, err
	}
	nonce, ciphertext, err := encryptMedia(keyRaw, plaintext)
	if err != nil {
		return MediaDescriptor{}, err
	}
	staged := mediaPutRequest{DataBase64: b64(ciphertext)}
	if in.DataBase64 == "" {
		tmp, err := blobfile.CreateTemp("", "circle-media-*")
		if err != nil {
			return MediaDescriptor{}, fmt.Errorf("circle: stage ciphertext: %w", err)
		}
		if _, err := tmp.Write(ciphertext); err != nil {
			tmp.Close()
			blobfile.Remove(tmp.Name())
			return MediaDescriptor{}, fmt.Errorf("circle: stage ciphertext: %w", err)
		}
		if err := tmp.Close(); err != nil {
			blobfile.Remove(tmp.Name())
			return MediaDescriptor{}, fmt.Errorf("circle: stage ciphertext: %w", err)
		}
		defer blobfile.Remove(tmp.Name())
		staged = mediaPutRequest{FilePath: tmp.Name()}
	}
	var put mediaPutResponse
	if err := c.invokeMediaOp("put", staged, &put); err != nil {
		return MediaDescriptor{}, err
	}
	desc := MediaDescriptor{
		CID:             put.CID,
		SHA256:          put.SHA256,
		Nonce:           b64(nonce),
		Size:            put.Size,
		MIMEType:        in.MIMEType,
		Width:           in.Width,
		Height:          in.Height,
		Name:            in.Name,
		PerMediaKey:     keyB64,
		DecryptedSHA256: sha256Hex(plaintext),
	}
	// The per-media descriptor is the local media's sidecar: it carries
	// the key AND the nonce the recipient's later media fetch needs.
	if c.docs != nil {
		raw, err := json.Marshal(desc)
		if err == nil {
			_ = c.docs.Put(ctx, repository.Document{
				Namespace: RosterNamespace + groupID,
				ID:        mediaDocID(desc.SHA256),
				Body:      string(raw),
				Revision:  1,
			})
		}
	}
	return desc, nil
}

// recordMediaSidecar stores one descriptor's nonce for later media
// fetches. Called on put and on ingest of a post payload.
func (c *Circle) recordMediaSidecar(ctx context.Context, circleID string, desc MediaDescriptor) {
	if c.docs == nil || desc.SHA256 == "" || desc.Nonce == "" {
		return
	}
	raw, err := json.Marshal(mediaSidecar{SHA256: desc.SHA256, Nonce: desc.Nonce})
	if err != nil {
		return
	}
	if err := c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + circleID,
		ID:        mediaDocID(desc.SHA256),
		Body:      string(raw),
		Revision:  1,
	}); err != nil {
		c.warn("circle: media sidecar write failed", "err", err)
	}
}

// localMediaPrefix scopes media gets to a local post's per-media key.
const localMediaPrefix = "local:"

// mediaGetLocal decrypts one local post's media with the per-media key
// the encrypted payload delivered. Authorization is the descriptor
// itself: the per-media key exists only inside deliveries the recipient
// was individually sealed, so holding a decryptable descriptor IS the
// grant. The nonce sidecar is written when the payload was ingested.
func (c *Circle) mediaGetLocal(ctx context.Context, req MediaGetRequest) (MediaGetResponse, error) {
	group := strings.TrimPrefix(req.CircleID, localMediaPrefix)
	var desc MediaDescriptor
	if err := c.localMediaDescriptor(ctx, group, req.SHA256, &desc); err != nil {
		return MediaGetResponse{}, err
	}
	if desc.PerMediaKey == "" {
		return MediaGetResponse{}, fmt.Errorf("circle: local media descriptor carries no per-media key")
	}
	key, err := decodeKey(desc.PerMediaKey)
	if err != nil {
		return MediaGetResponse{}, err
	}
	nonce, err := decodeBase64(desc.Nonce)
	if err != nil {
		return MediaGetResponse{}, fmt.Errorf("circle: bad nonce encoding: %w", err)
	}
	return c.decryptStoredBlobWithNonce(ctx, key, req, nonce)
}

// localMediaDescriptor reads the stored per-media descriptor sidecar.
func (c *Circle) localMediaDescriptor(ctx context.Context, group, sha256Hex string, out *MediaDescriptor) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RosterNamespace+group, mediaDocID(sha256Hex))
	if err != nil {
		return fmt.Errorf("circle: local media descriptor for %s: %w", sha256Hex, err)
	}
	if err := json.Unmarshal([]byte(d.Body), out); err != nil {
		return fmt.Errorf("circle: local media descriptor corrupt: %w", err)
	}
	return nil
}

// recordLocalMediaDescriptor stores a delivered local post's media
// descriptor under the per-post group's namespace: the recipient's
// authorization record for a later media fetch.
func (c *Circle) recordLocalMediaDescriptor(ctx context.Context, group string, desc MediaDescriptor) {
	if c.docs == nil || desc.SHA256 == "" || desc.PerMediaKey == "" {
		return
	}
	raw, err := json.Marshal(desc)
	if err != nil {
		return
	}
	if err := c.docs.Put(ctx, repository.Document{
		Namespace: RosterNamespace + group,
		ID:        mediaDocID(desc.SHA256),
		Body:      string(raw),
		Revision:  1,
	}); err != nil {
		c.warn("circle: local media descriptor write failed", "err", err)
	}
}
