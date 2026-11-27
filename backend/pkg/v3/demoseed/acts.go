package demoseed

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// Act is one scripted op call: persona Who issues Module.Op with the
// given request object — the same triple hyfsim's ScriptedAction
// carries (pkg/hyfsim/config.go:204), so a proven sim act transcribes
// here verbatim. Request values may carry scenario refs
// (@pk:<name>, @by:<name>[#N]) — see resolveRefs.
type Act struct {
	Who     string
	Module  string
	Op      string
	Request map[string]any
}

// Batch is one "day" of the story: before its acts run, the rating
// module clock is pinned to anchor + DayOffset*24h. Decay floors
// evidence age to whole days (pkg/v3/wot/wot.go:139-146), so day
// granularity is the only resolution that exists — and event
// timestamps keep riding nostr.Now() (not fakeable), which is why the
// spec caps the aged-age promise at the trust/corrections surfaces.
type Batch struct {
	// DayOffset is whole days away from the seed's end anchor
	// (negative into the past).
	DayOffset int
	Acts      []Act
}

// NOTE on clock discipline: rating.Now is a package var the rating
// module's Provision closes over (rating.go:198/:214), so rebinding it
// between batches takes effect for every subsequent engine — and must
// be restored before Seed returns, because hy_demo_seed runs inside
// the app process and the next hy_init provisions SetNow from the same
// var.
func setClockDay(base time.Time, off int) {
	day := base.Add(time.Duration(off) * 24 * time.Hour)
	rating.Now = func() time.Time { return day }
}

// posts records created post ids per author name — the @by:name[#N]
// ref target (hyfsim's World.notePost/resolvePostRef pattern,
// forcing.go:411/455): a script cannot know a post id ahead of time,
// it names posts by author and ordinal in creation order.
//
// media records the attachment identities media.put returns for the
// fixtures (@media:<name> ref); pngs holds the fixture bytes
// (@png:<name> ref expands to the put's dataBase64 payload). Both
// exist for one reason (the objects feature in the showcase): a post's
// imeta must carry exactly the identity the demo store's put computed,
// which content-addressing guarantees as long as the same bytes are
// the only source of both.
type registry struct {
	posts map[string][]string
	media map[string]map[string]any
	pngs  map[string][]byte
}

func (r *registry) notePost(author, id string) {
	r.posts[strings.ToLower(author)] = append(r.posts[strings.ToLower(author)], id)
}

// noteMedia records one put response under the fixture's name, folded
// into the shape a post.create request's media entry carries.
func (r *registry) noteMedia(name string, resp struct {
	CID    string `json:"cid"`
	SHA256 string `json:"sha256"`
}) {
	f, ok := mediaFixtureByName(name)
	if !ok {
		return
	}
	r.media[name] = map[string]any{
		"cid":      resp.CID,
		"sha256":   resp.SHA256,
		"mimeType": mediaMIME,
		"width":    f.width,
		"height":   f.height,
	}
}

func (r *registry) postRef(author string, index int) (string, error) {
	ids := r.posts[strings.ToLower(author)]
	if index < 0 {
		index = len(ids) - 1 // default: the author's newest
	}
	if index < 0 || index >= len(ids) {
		return "", fmt.Errorf("demoseed: no post #%d by %q (%d recorded)", index, author, len(ids))
	}
	return ids[index], nil
}

// resolveString expands one scalar ref; non-ref strings pass through.
func (r *registry) resolveString(cast map[string]*persona, s string) (string, error) {
	switch {
	case strings.HasPrefix(s, "@pk:"):
		p := cast[strings.ToLower(strings.TrimPrefix(s, "@pk:"))]
		if p == nil {
			return "", fmt.Errorf("demoseed: unknown persona in ref %q", s)
		}
		return p.pubkey(), nil
	case strings.HasPrefix(s, "@by:"):
		name := strings.TrimPrefix(s, "@by:")
		index := -1
		if i := strings.LastIndex(name, "#"); i >= 0 {
			n, err := strconv.Atoi(name[i+1:])
			if err != nil {
				return "", fmt.Errorf("demoseed: bad post ref %q: %w", s, err)
			}
			name, index = name[:i], n
		}
		return r.postRef(name, index)
	case strings.HasPrefix(s, "@png:"):
		name := strings.TrimPrefix(s, "@png:")
		data, ok := r.pngs[name]
		if !ok {
			return "", fmt.Errorf("demoseed: unknown media fixture %q", s)
		}
		return base64.StdEncoding.EncodeToString(data), nil
	default:
		return s, nil
	}
}

// resolveRefs walks the request mapping refs anywhere a string appears
// (values, nested maps, slices). One map special case: {"@media":
// "<fixture>"} expands to the attachment identity media.put recorded
// for that fixture — a post's media entry is written exactly that way.
func (r *registry) resolveRefs(cast map[string]*persona, v any) (any, error) {
	switch x := v.(type) {
	case string:
		return r.resolveString(cast, x)
	case map[string]any:
		if len(x) == 1 {
			if name, ok := x["@media"]; ok {
				s, isStr := name.(string)
				if !isStr {
					return nil, fmt.Errorf("demoseed: @media ref must be a fixture name string")
				}
				attachment, ok := r.media[s]
				if !ok {
					return nil, fmt.Errorf("demoseed: @media ref %q names no recorded put", s)
				}
				return attachment, nil
			}
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			rval, err := r.resolveRefs(cast, val)
			if err != nil {
				return nil, err
			}
			out[k] = rval
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			rval, err := r.resolveRefs(cast, val)
			if err != nil {
				return nil, err
			}
			out[i] = rval
		}
		return out, nil
	default:
		return v, nil
	}
}

// createResponse mirrors post.CreateResponse just far enough to fish
// the created note's id out of an op response (network.Note serializes
// with Go field names — there are no json tags on it).
type createResponse struct {
	Note struct {
		ID string
	} `json:"note"`
}

type publishResponse struct {
	Revision struct {
		ID string `json:"id"`
	} `json:"revision"`
}

// runBatch executes one batch's acts against the live cast, resolving
// refs and recording creates for later refs. Synchronous FakeNetwork
// delivery means every subscription-side ingest of a published act is
// complete when Handle returns — the debounced trust-share broadcast
// is the only async leg (drained separately).
func runBatch(ctx context.Context, cast map[string]*persona, reg *registry, b Batch) error {
	for i, a := range b.Acts {
		p := cast[strings.ToLower(a.Who)]
		if p == nil {
			return fmt.Errorf("demoseed: act %d (day %+d): unknown persona %q", i, b.DayOffset, a.Who)
		}
		req, err := reg.resolveRefs(cast, a.Request)
		if err != nil {
			return fmt.Errorf("demoseed: act %d (day %+d): %w", i, b.DayOffset, err)
		}
		// A media put carries its fixture name as a metadata key the
		// resolver passes through; the runner strips it before the
		// wire and uses it to record the response's attachment
		// identity. The put runs on whichever persona's engine the act
		// names — the demo's own put is what leaves the bytes locally
		// resolvable in the surviving store.
		fixture := ""
		if a.Module == "media" && a.Op == "put" {
			if m, ok := req.(map[string]any); ok {
				if name, ok := m["@fixture"].(string); ok {
					fixture = name
					delete(m, "@fixture")
				}
			}
		}
		payload, err := json.Marshal(req)
		if err != nil {
			return fmt.Errorf("demoseed: act %d (day %+d): marshal %s.%s request: %w", i, b.DayOffset, a.Module, a.Op, err)
		}
		out, err := p.eng.Handle(ctx, a.Module, a.Op, payload)
		if err != nil {
			return fmt.Errorf("demoseed: act %d (day %+d): %s.%s: %w", i, b.DayOffset, a.Module, a.Op, err)
		}
		if a.Module == "post" && a.Op == "create" && len(out) > 0 {
			var resp createResponse
			if err := json.Unmarshal(out, &resp); err != nil {
				return fmt.Errorf("demoseed: act %d (day %+d): read create response: %w", i, b.DayOffset, err)
			}
			if resp.Note.ID == "" {
				return fmt.Errorf("demoseed: act %d (day %+d): post.create returned no note id", i, b.DayOffset)
			}
			reg.notePost(p.name, resp.Note.ID)
		}
		if a.Module == "media" && a.Op == "put" && fixture != "" && len(out) > 0 {
			var resp struct {
				CID    string `json:"cid"`
				SHA256 string `json:"sha256"`
			}
			if err := json.Unmarshal(out, &resp); err != nil {
				return fmt.Errorf("demoseed: act %d (day %+d): read media.put response: %w", i, b.DayOffset, err)
			}
			if resp.CID == "" || resp.SHA256 == "" {
				return fmt.Errorf("demoseed: act %d (day %+d): media.put returned no identity for %q", i, b.DayOffset, fixture)
			}
			reg.noteMedia(fixture, resp)
		}
	}
	return nil
}
