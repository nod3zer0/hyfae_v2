// Package preview fetches and caches the OpenGraph metadata behind the
// objects feature's link cards (.scratch/objects/spec.md, grilling
// Q11/Q12). The owner's accepted posture change: the node speaks plain
// HTTP to the open internet for exactly one purpose — one GET per
// normalized URL, no cookies, no scripts, a short body cap and a short
// timeout, refused entirely for non-public addresses (the media plane's
// own gate, the sweep's security M3). Results are cache policy: a
// failed fetch writes the negative cache so a hostile origin costs one
// attempt per TTL window, never one per render.
package preview

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&Preview{})
}

// fetchTimeout bounds one preview fetch. Tighter than the media plane's:
// a preview is best-effort decoration, and a slow origin must not hold
// the read.
const fetchTimeout = 5 * time.Second

// maxFetchBytes bounds one fetch's body (the media plane's byte-cap
// rule, scaled to metadata: OpenGraph lives in the document head).
const maxFetchBytes = 512 << 10

// freshTTL is how long a successful row answers without a refetch.
const freshTTL = 7 * 24 * time.Hour

// failedTTL is the negative cache's window: a dead or lying origin is
// retried once an hour, not once a render.
const failedTTL = time.Hour

// maxRowsPerCall caps one op's batch: the wire stays bounded and the
// total fetch budget stays finite.
const maxRowsPerCall = 20

// fetchBudget bounds one op's total fetching: the cached rows answer
// instantly, and at most this much wall-clock goes to uncached origins
// before the rest of the batch reports pending. Var, not const: the
// budget test needs a shrunken window.
var fetchBudget = 8 * time.Second

// Fetcher is the injectable fetch seam: the module's tests substitute a
// httptest origin, the sim tier its loopback stand-ins.
type Fetcher func(ctx context.Context, targetURL string) ([]byte, error)

// Preview is the module.
type Preview struct {
	store repository.PreviewRepository
	// fetch is the active fetcher; Provision installs defaultFetch
	// unless the composition root substituted one first.
	fetch Fetcher
	// AllowPrivate is the sim tier's opt-out from the address gate,
	// the same exception HTTPSource documents.
	AllowPrivate bool
}

var (
	_ module.Provisioner = (*Preview)(nil)
	_ module.Validator   = (*Preview)(nil)
	_ module.Handler     = (*Preview)(nil)
)

func (*Preview) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "preview",
		New: func() module.Module { return &Preview{} },
	}
}

func (p *Preview) Provision(ctx module.Context) error {
	p.store = nil
	if ctx.Store != nil {
		if previews, ok := ctx.Store.(interface {
			Previews() repository.PreviewRepository
		}); ok {
			p.store = previews.Previews()
		}
	}
	if p.fetch == nil {
		p.fetch = p.defaultFetch
	}
	return nil
}

func (p *Preview) Validate() error {
	if p.store == nil {
		return fmt.Errorf("preview: no store configured")
	}
	return nil
}

// GetRequest asks for the previews behind a page of link objects — the
// URLs exactly as the census carried them (normalized). Missing rows
// fetch, subject to the per-call budget; rows still uncached when the
// budget closes are reported Pending so the caller re-asks instead of
// assuming absence.
type GetRequest struct {
	URLs []string `json:"urls"`
}

// GetResponse carries one row per URL that answered, cached or fetched.
// Rows lists only hits; Pending lists the URLs a caller should re-ask
// for.
type GetResponse struct {
	Rows    []repository.URLPreview `json:"rows"`
	Pending []string                `json:"pending"`
}

func (p *Preview) Operations() []module.Operation {
	return []module.Operation{
		module.Op("get", p.handleGet),
	}
}

func (p *Preview) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	if p.store == nil {
		return GetResponse{}, fmt.Errorf("preview: no store configured")
	}
	// Normalize defensively: the census already sends normalized URLs,
	// and re-normalizing is what makes cache keys and census keys the
	// same string even when a future caller forgets.
	requested := make([]string, 0, len(req.URLs))
	seen := map[string]struct{}{}
	for _, raw := range req.URLs {
		normalized := network.NormalizeURL(raw)
		if normalized == "" {
			continue
		}
		if _, dup := seen[normalized]; dup {
			continue
		}
		seen[normalized] = struct{}{}
		requested = append(requested, normalized)
		if len(requested) >= maxRowsPerCall {
			break
		}
	}
	if len(requested) == 0 {
		return GetResponse{Rows: []repository.URLPreview{}, Pending: []string{}}, nil
	}
	cached, err := p.store.GetURLPreviews(ctx, requested)
	if err != nil {
		return GetResponse{}, fmt.Errorf("preview: cache read: %w", err)
	}
	byURL := make(map[string]repository.URLPreview, len(cached))
	for _, row := range cached {
		byURL[row.URL] = row
	}
	now := time.Now().Unix()
	out := make([]repository.URLPreview, 0, len(requested))
	pending := []string{}
	deadline := time.Now().Add(fetchBudget)
	for _, target := range requested {
		row, ok := byURL[target]
		if ok && !stale(row, now) {
			out = append(out, row)
			continue
		}
		if time.Now().After(deadline) {
			pending = append(pending, target)
			continue
		}
		fetched := p.fetchOne(ctx, target)
		out = append(out, fetched)
	}
	return GetResponse{Rows: out, Pending: pending}, nil
}

func stale(row repository.URLPreview, now int64) bool {
	ttl := int64(freshTTL / time.Second)
	if row.Failed {
		ttl = int64(failedTTL / time.Second)
	}
	return row.FetchedAt == 0 || now-row.FetchedAt >= ttl
}

// fetchOne runs one fetch-and-cache attempt. A failure is cached as the
// negative row and still returned (Failed true) — the caller renders
// the bare URL, and the cache absorbs the retry cost.
func (p *Preview) fetchOne(ctx context.Context, target string) repository.URLPreview {
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	body, err := p.fetch(fetchCtx, target)
	if err != nil {
		row := repository.URLPreview{URL: target, Failed: true, FetchedAt: time.Now().Unix()}
		if p.store != nil {
			if err := p.store.SaveURLPreview(ctx, row); err != nil {
				return row // the fetch result stands even if the cache write failed
			}
		}
		return row
	}
	row := parseOpenGraph(target, body)
	row.FetchedAt = time.Now().Unix()
	if p.store != nil {
		if err := p.store.SaveURLPreview(ctx, row); err != nil {
			row.Failed = true // report the miss honestly rather than a phantom hit
		}
	}
	return row
}

// defaultFetch is the real fetcher: resolve, refuse non-public
// addresses, one plain GET, body capped. No cookies jar, no redirects
// beyond the client default — the media plane's posture, applied to
// metadata.
func (p *Preview) defaultFetch(ctx context.Context, target string) ([]byte, error) {
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("preview: refusing non-http scheme %q", parsed.Scheme)
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, fmt.Errorf("preview: url without a host")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("preview: resolving %s: %w", host, err)
	}
	if !p.AllowPrivate {
		for _, ip := range ips {
			if ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsLinkLocalMulticast() || ip.IP.IsUnspecified() {
				return nil, fmt.Errorf("preview: refusing non-public address for %s", host)
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html")
	// No cookies, no credentials, no referrer: the fetch says nothing
	// about this node beyond "some client asked for this URL".
	client := &http.Client{Timeout: fetchTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("preview: http %d for %s", resp.StatusCode, target)
	}
	body := make([]byte, 0, 4096)
	buf := make([]byte, 32<<10)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if len(body)+n > maxFetchBytes {
				body = append(body, buf[:maxFetchBytes-len(body)]...)
				break
			}
			body = append(body, buf[:n]...)
		}
		if readErr != nil {
			break
		}
	}
	return body, nil
}

// parseOpenGraph extracts the three OG fields the cards render — title,
// description, og:image — plus the <title> fallback. The tokenizer, not
// a regex: attribute order varies across generators.
func parseOpenGraph(target string, body []byte) repository.URLPreview {
	row := repository.URLPreview{URL: target}
	var titleFallback string
	tokenizer := html.NewTokenizer(strings.NewReader(string(body)))
	depth := 0
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			goto done
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := tokenizer.Token()
			switch tok.Data {
			case "meta":
				var property, content string
				for _, attr := range tok.Attr {
					switch attr.Key {
					case "property", "name":
						if property == "" {
							property = attr.Val
						}
					case "content":
						content = attr.Val
					}
				}
				switch property {
				case "og:title":
					if row.Title == "" {
						row.Title = content
					}
				case "og:description", "description":
					if row.Description == "" {
						row.Description = content
					}
				case "og:image":
					if row.ImageURL == "" {
						row.ImageURL = content
					}
				}
			case "title":
				if tokenizer.Next() == html.TextToken {
					titleFallback = strings.TrimSpace(tokenizer.Token().Data)
				}
				depth++
			case "body":
				// The head is behind us; nothing past it matters.
				goto done
			}
		case html.EndTagToken:
			tok := tokenizer.Token()
			if tok.Data == "title" && depth > 0 {
				depth--
			}
		}
	}
done:
	if row.Title == "" {
		row.Title = titleFallback
	}
	row.Title = strings.TrimSpace(row.Title)
	row.Description = strings.TrimSpace(row.Description)
	row.ImageURL = strings.TrimSpace(row.ImageURL)
	return row
}
