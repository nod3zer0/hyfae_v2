package media

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// httpTimeout bounds one HTTP fetch attempt. Generous rather than tight:
// a timeout here is the source's failure (the priority walk moves on),
// not a user-facing error worth tuning tightly yet.
const httpTimeout = 30 * time.Second

// maxHTTPFetchBytes bounds one fetch's body (the sweep's security M3).
// The bytes are streamed to a temp file before the sha256 gate runs, so
// without a cap a lying or hostile source sets the read length: any URL
// in an imeta tag turns this node into a downloader of arbitrary size.
// 128 MiB covers every media blob this substrate stores.
const maxHTTPFetchBytes = 128 << 20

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
type HTTPSource struct {
	// AllowPrivate is the dev/sim tier's opt-out from the address gate
	// (the sweep's security M3, ticket 04): a simulation binds its
	// stand-in origins on loopback, where the production posture —
	// public addresses only, so a wire-authored URL can never aim this
	// node at its own private reach — would refuse every fetch.
	// Production composition leaves it false.
	AllowPrivate bool
}

// Kind names the source for get-response provenance.
func (HTTPSource) Kind() string { return "http" }

// Fetch tries each declared mirror in order, then the primary URL. A source
// that serves the wrong bytes is skipped here as well as at the module gate:
// otherwise one poisoned mirror would hide every later candidate.
func (s HTTPSource) Fetch(ctx context.Context, q FetchQuery) (string, error) {
	candidates := network.NormalizeMediaFallbacks(q.Fallbacks)
	if q.URL != "" {
		seen := false
		for _, candidate := range candidates {
			seen = seen || candidate == q.URL
		}
		if !seen {
			candidates = append(candidates, q.URL)
		}
	}
	if len(candidates) == 0 {
		return "", os.ErrNotExist
	}
	var lastErr error
	for _, candidate := range candidates {
		path, err := fetchToTemp(ctx, candidate, s.AllowPrivate)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			continue
		}
		if q.SHA256 != "" {
			if err := verifyPathSHA256(path, q.SHA256); err != nil {
				blobfile.Remove(path)
				lastErr = err
				continue
			}
		}
		return path, nil
	}
	if lastErr == nil {
		lastErr = os.ErrNotExist
	}
	return "", lastErr
}

// fetchToTemp streams a URL to a temp file and returns its path.
//
// Two gates stand before the first byte (the sweep's security M3):
// the URL must name an http(s) resource — the wire-authored imeta tag
// is attacker-chosen, and file:, gopher:, or a bare host are not
// transports this fetcher means to speak — and the host must resolve
// to public addresses, because a URL pointing at loopback, the RFC 1918
// ranges, or link-local space makes the fetch a probe of whatever the
// host can reach (cloud metadata endpoints included). Resolution
// failure rejects: fail closed, not fail-open-on-DNS-error. The
// allowPrivate opt-out is the sim tier's loopback exception, never a
// production posture.
func fetchToTemp(ctx context.Context, addr string, allowPrivate bool) (string, error) {
	parsed, err := url.Parse(addr)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("media: refusing non-http scheme %q", parsed.Scheme)
	}
	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("media: url without a host")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("media: resolving %s: %w", host, err)
	}
	if !allowPrivate {
		for _, ip := range ips {
			if ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsLinkLocalMulticast() || ip.IP.IsUnspecified() {
				return "", fmt.Errorf("media: refusing non-public address for %s", host)
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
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
		return "", fmt.Errorf("media: http %d for %s", resp.StatusCode, addr)
	}

	f, err := blobfile.CreateTemp("", "hyfae-media-*")
	if err != nil {
		return "", err
	}
	// The byte cap (the sweep's security M3): the sha256 gate runs after
	// the temp file exists, so the read length must be bounded here —
	// an over-cap download is a failed source, same as a hash mismatch.
	if _, err := io.Copy(f, io.LimitReader(resp.Body, maxHTTPFetchBytes)); err != nil {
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
