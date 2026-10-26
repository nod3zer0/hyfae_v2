package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// httpTimeout bounds one HTTP fetch attempt. Generous rather than tight:
// a timeout here is the source's failure (the priority walk moves on),
// not a user-facing error worth tuning tightly yet.
const httpTimeout = 30 * time.Second

// HTTPSource is the graceful-degradation tier of the fixed priority:
// plain HTTP(S) fetches against the address hints an imeta tag carries —
// the author's hinted mirror (the `fallback` field) first, then the
// url (typically a Blossom server). The composition root adds it after
// the P2P strategies, so HTTP is only consulted when no peer could
// supply the bytes.
//
// Every fetch is sha256-verified by the module's own gate before the
// bytes are accepted — a lying server is a failed source, never a bad
// render and never a store poison.
type HTTPSource struct{}

// Kind names the source for get-response provenance.
func (HTTPSource) Kind() string { return "http" }

// Fetch downloads whichever address the query hints at, preferring the
// fallback mirror (the author's own hinted source, earlier in the
// ticket's priority than a generic Blossom) and returning a temp path
// holding the bytes. The module verifies and re-stores them.
func (HTTPSource) Fetch(ctx context.Context, q FetchQuery) (string, error) {
	url := q.Fallback
	if url == "" {
		url = q.URL
	}
	if url == "" {
		return "", os.ErrNotExist
	}
	return fetchToTemp(ctx, url)
}

// fetchToTemp streams a URL to a temp file and returns its path.
func fetchToTemp(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: httpTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("media: http %d for %s", resp.StatusCode, url)
	}

	f, err := blobfile.CreateTemp("", "hyfae-media-*")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		blobfile.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		blobfile.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
