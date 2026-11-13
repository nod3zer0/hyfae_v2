package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// blossomUploadTimeout bounds one BUD-02 upload from inside the put
// path: the URL rides the put response (the composer folds it into the
// post's imeta), so the upload cannot be fire-and-forget — but it also
// cannot hold a local put that has already succeeded hostage to a slow
// mirror. A minute is the same order the HTTP fetch source allows
// itself; past it the put returns with no URL and the post publishes
// P2P-only, which media-webrtc ticket 06/07 name as the explicit
// fallback rather than an error.
const blossomUploadTimeout = 60 * time.Second

// blossomUpload is BUD-02's PUT /upload/<sha256> with NIP-98
// authorization (media-webrtc tickets 06/07): store the blob on the
// configured Blossom server and return the descriptor's URL — the
// `url` a plain Nostr client can still fetch the bytes through when it
// ignores the Hyfae `cid` and `fallback` extensions.
//
// The auth event is signed through the identity port — capability
// shaped, never key material (ADR 0027): kind 27235 with u (the exact
// request URL), method (PUT) and payload (the blob's sha256) tags, the
// same shape go-nostr's own nip96 helper mints from a raw key. A server
// that answers 2xx with a descriptor names the URL; one that answers
// 2xx without a URL is answered with the BUD-01 read path
// (GET /<sha256>), which is what the descriptor would have said.
func blossomUpload(ctx context.Context, signer identity.Signer, server, sha256Hex, dataPath string) (string, error) {
	if signer == nil {
		return "", fmt.Errorf("media: blossom upload needs the identity signer")
	}
	server = strings.TrimRight(server, "/")
	uploadURL := server + "/upload/" + sha256Hex

	auth, err := nip98Auth(signer, uploadURL, "PUT", sha256Hex)
	if err != nil {
		return "", err
	}
	size, err := blobfile.Stat(dataPath)
	if err != nil {
		return "", fmt.Errorf("media: blossom stat: %w", err)
	}
	f, err := blobfile.Open(dataPath)
	if err != nil {
		return "", fmt.Errorf("media: blossom open: %w", err)
	}
	defer f.Close()

	reqCtx, cancel := context.WithTimeout(ctx, blossomUploadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPut, uploadURL, io.Reader(f))
	if err != nil {
		return "", fmt.Errorf("media: blossom request: %w", err)
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.ContentLength = size

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("media: blossom upload: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("media: blossom upload: server answered %s", resp.Status)
	}

	var descriptor struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err == nil && len(body) > 0 {
		_ = json.Unmarshal(body, &descriptor) // a non-JSON body is not an error: the fallback URL below
	}
	if descriptor.URL != "" {
		return descriptor.URL, nil
	}
	// BUD-01: the read path is the server root plus the hash, which
	// is what a descriptor-less 2xx still serves.
	return server + "/" + sha256Hex, nil
}

// nip98Auth builds the Authorization header value for one BUD-02
// request: "Nostr " + base64(JSON event), the kind-27235 HTTP-auth
// event with u/method/payload tags, signed through the identity port.
func nip98Auth(signer identity.Signer, url, method, payload string) (string, error) {
	evt := nostr.Event{
		PubKey:    signer.Pubkey(),
		Kind:      27235,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"u", url},
			{"method", method},
			{"payload", payload},
		},
	}
	if err := signer.Sign(&evt); err != nil {
		return "", fmt.Errorf("media: sign blossom auth: %w", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	buf.WriteString("Nostr ")
	buf.WriteString(base64.StdEncoding.EncodeToString(raw))
	return buf.String(), nil
}
