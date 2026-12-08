package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// forcing.go holds the harness-side reshaping the 2026-10-19 overnight
// run proved necessary: weak local models comment forever and never
// post (0 persona posts in 400 turns), put bool/number into
// string-typed request fields, invent moderation namespaces, and re-flag
// the same post every single turn. Everything here reshapes advisory
// model output BEFORE dispatch — the engine contract is untouched.

// mustPost reports whether p owes the workload a top-level post.
// postEveryTurns is relative to that persona's own turns and therefore
// independent of cast size. The older global forcePostEvery setting remains
// available for legacy workload configs, but replay bypasses forcing.
func (d *Driver) mustPost(p *Persona) bool {
	pc := d.cfg.Persona(p.Name)
	if pc == nil || d.brain == nil || len(pc.Script) > 0 {
		return false
	}
	if pc.PostEveryTurns > 0 {
		done := d.personaTurnsDone(p.Name)
		d.forcingMu.Lock()
		defer d.forcingMu.Unlock()
		return done-d.lastPostPersona[p.Name] >= pc.PostEveryTurns
	}
	if d.cfg.ForcePostEvery <= 0 {
		return false
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	return d.turns.load()-d.lastPost[p.Name] >= int64(d.cfg.ForcePostEvery)
}

// enforcePostShape converts any content-bearing action into a
// post.create when the persona owes a post — the prompt asked, the
// driver collects. Actions without usable content (rate, follow, idle)
// pass through: the harness never fabricates content the model did not
// produce. DM sends are exempt: private text belongs to its recipient,
// and promoting it to a public top-level post is a visibility
// escalation the harness must not cause. Reshaping keeps content and
// tags and drops thread fields, which are meaningless on a top-level
// post.
func enforcePostShape(action ScriptedAction, must bool) ScriptedAction {
	if !must || (action.Module == "post" && action.Op == "create") || action.Module == "dm" {
		return action
	}
	var req map[string]any
	if err := json.Unmarshal([]byte(action.Request), &req); err != nil {
		return action
	}
	content, _ := req["content"].(string)
	if strings.TrimSpace(content) == "" {
		return action
	}
	out := map[string]any{"content": content}
	if tags, ok := req["tags"].([]any); ok && len(tags) > 0 {
		out["tags"] = tags
	} else {
		// ADR 0029 makes tags mandatory on every post; a reshaped post
		// without one would bounce at the engine and the forcing clock
		// would silently never close. The fallback is a content-free
		// label — the harness never invents a topical claim.
		out["tags"] = []any{fallbackPostTag}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return action
	}
	action.Module, action.Op, action.Request = "post", "create", RawJSON(b)
	return action
}

// fallbackPostTag labels posts the model never tagged: ADR 0029 makes
// at least one tag a hard engine rule, and a content-free "general"
// keeps the harness's rescue honest — it guarantees discoverability
// without inventing a topical claim the model did not make.
const fallbackPostTag = "general"

// ensurePostTags gives a post.create request the one tag the engine now
// demands when the model omitted them. Requests that already carry tags
// come back byte-identical (the harness never edits a model's tags, and
// whether odd tags survive the engine's normalization is the engine's
// call, not this rescue's).
func ensurePostTags(module, op string, req json.RawMessage) (json.RawMessage, bool) {
	if module != "post" || op != "create" {
		return req, false
	}
	var m map[string]any
	if err := json.Unmarshal(req, &m); err != nil {
		return req, false
	}
	if tags, ok := m["tags"].([]any); ok && len(tags) > 0 {
		return req, false
	}
	// A bare string tag ("tags":"linux") is the same field-type confusion
	// coerceRequest repairs elsewhere: keep the model's word, fix the
	// shape. Only a truly empty field falls back to the label.
	if s, ok := m["tags"].(string); ok && strings.TrimSpace(s) != "" {
		m["tags"] = []any{strings.TrimSpace(s)}
		b, err := json.Marshal(m)
		if err != nil {
			return req, false
		}
		return b, true
	}
	m["tags"] = []any{fallbackPostTag}
	b, err := json.Marshal(m)
	if err != nil {
		return req, false
	}
	return b, true
}

// postWithoutTags reports whether an action is a post.create carrying no
// usable tags — the shape the brain retries once for, mirroring
// commentWithoutRating: the prompt reminder fixes this lapse more
// reliably than the fallback label does, and the model's own tag beats
// "general" every time.
func postWithoutTags(a ScriptedAction) bool {
	if a.Module != "post" || a.Op != "create" {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(a.Request), &m) != nil {
		return false
	}
	if s, ok := m["tags"].(string); ok && strings.TrimSpace(s) != "" {
		return false // a bare string tag: ensurePostTags reshapes it, no retry needed
	}
	tags, ok := m["tags"].([]any)
	return !ok || len(tags) == 0
}

// coercedToStringed are the request fields the engines declare as
// string while models confidently emit bool or number for them
// (quote:true, value:5 — the two error families of the 2026-10-19
// run). Open question recorded in ticket 04: this table (and the
// namespace set below) is hand-copied engine schema; the durable shape
// drives it off ActionSpace.Schemas field types instead.
var coercedToStringed = map[string]bool{
	"quote": true, "prefix": true, "suffix": true, "value": true,
	"reason": true, "content": true, "postId": true, "rootId": true,
	"parentId": true, "noteId": true, "pubkey": true, "lang": true,
	"mentionsPostId": true, "translateOf": true,
}

// coerceRequest repairs the two schema families observed in the wild:
// scalars in string fields (stringified, never dropped — the model's
// intent survives) and off-list moderation namespaces on flags and
// votes (mapped to "ugc", the only namespace a post-label claim can
// sensibly carry). Requests that already validate come back
// byte-identical.
func coerceRequest(module, op string, req json.RawMessage) json.RawMessage {
	if len(req) == 0 || string(req) == "null" {
		return req
	}
	var m map[string]any
	if err := json.Unmarshal(req, &m); err != nil {
		return req
	}
	changed := false
	for k, v := range m {
		switch v.(type) {
		case bool, float64, json.Number, nil:
			if coercedToStringed[k] {
				m[k] = scalarToString(v)
				changed = true
			}
		}
	}
	if module == "moderation" && (op == "flag" || op == "vote") {
		// The 2026-10-22 run added votes to the observed family: the
		// model writes a community-verdict label name ("off-topic")
		// where the namespace goes, and once a namespace carrying a
		// zero-width space ("ug​c"). The invisible characters are
		// stripped before the validity check; ugc is the only
		// namespace a post-label claim can sensibly carry.
		ns, _ := m["namespace"].(string)
		if clean := stripInvisible(ns); clean != ns {
			ns, m["namespace"], changed = clean, clean, true
		}
		if ns != "ugc" && ns != "annotation" && ns != "appreciation" {
			m["namespace"] = "ugc"
			changed = true
		}
	}
	if !changed {
		return req
	}
	b, err := json.Marshal(m)
	if err != nil {
		return req
	}
	return b
}

// stripInvisible removes the zero-width and bidi control characters
// weak models scatter into identifiers — the 2026-10-22 run's
// namespace "ug​c" parsed as nothing the engine recognizes. Only
// the format controls go (Cf category); every visible rune survives.
func stripInvisible(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

func scalarToString(v any) string {
	switch t := v.(type) {
	case bool:
		return strconv.FormatBool(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', -1, 64)
	case json.Number:
		return t.String()
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// commentWithoutRating reports a comment missing either required score.
// The brain retries once with explicit values rather than inventing a verdict.
func commentWithoutRating(a ScriptedAction) bool {
	if a.Module != "comment" || a.Op != "create" {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(a.Request), &m) != nil {
		return false
	}
	_, hasA := m["agreement"]
	_, hasQ := m["quality"]
	return !hasA || !hasQ
}

// ratingFloat reads a rating score from whatever the model wrote into
// the field: a number, or a numeric string ("0.7", the mirror image of
// the bool-in-string-field family coerceRequest repairs). A bool is not
// a score and never becomes one.

// flagTarget extracts the dedup key of a flag request — the post it
// targets, under whichever name the model called it. Empty means
// untargetable (no dedup). The granularity is deliberately coarse:
// one flag per persona per post, ever. A persona that wants to add a
// second, different verdict about the same post has a comment for it;
// the carol-problem this repairs (the same flag re-fired every turn)
// is worth more than the rare multi-verdict flag.
func flagTarget(req json.RawMessage) string {
	var m map[string]any
	if err := json.Unmarshal(req, &m); err != nil {
		return ""
	}
	for _, k := range []string{"postId", "noteId", "rootId", "id"} {
		if s, _ := m[k].(string); s != "" {
			return k + "\x00" + s
		}
	}
	return ""
}

// alreadyFlagged / noteFlagged implement the persona-local flag dedup:
// once p has landed a flag on a post, further flags of the same post
// are dropped before dispatch (the carol-problem: 57 near-identical
// moderation events for one post in a single overnight run).
func (d *Driver) alreadyFlagged(p *Persona, module, op string, req json.RawMessage) bool {
	if module != "moderation" || op != "flag" {
		return false
	}
	key := flagTarget(req)
	if key == "" {
		return false
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	return d.flagged[p.Name+"\x00"+key]
}

func (d *Driver) noteFlagged(p *Persona, req json.RawMessage) {
	key := flagTarget(req)
	if key == "" {
		return
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	d.flagged[p.Name+"\x00"+key] = true
}

// postRefFields are the request fields that can carry a post reference
// a scripted action writes as an @by: placeholder. Person-ref fields
// similarly carry @pk: placeholders: rating.trustForPerson's "person",
// moderation.vote-style "labeler", post.attachContext-style
// "authorPubkey", the generic "pubkey". Scripted scenarios (the
// subjective-logic validation runs) need both: the rating a script
// issues names the post its own script caused, and the probe it runs
// at the end names the persona whose trust it reads.
var postRefFields = map[string]bool{
	"postId": true, "rootId": true, "parentId": true, "mentionsPostId": true,
}
var personRefFields = map[string]bool{
	"pubkey": true, "person": true, "authorPubkey": true, "labeler": true, "peerPubkey": true,
	// A scripted post.feed's authors array (the author-composed
	// viewport). Only the scalar string fields above resolve per-op;
	// these name every member of the array's pubkey list.
	"authors": true,
	// A scripted moderation.setVouches's whole-set replace: the vouch
	// list carries @pk: placeholders exactly like authors does.
	"pubkeys": true,
}

// Placeholder prefixes for scenario scripts. A real post id or pubkey
// can never begin with '@', so the prefixes are unambiguous.
const (
	postByPrefix   = "@by:" // newest post by a persona; "#N" suffix indexes creation order
	personByPrefix = "@pk:" // a persona's pubkey
)

// resolveScenarioRefs rewrites the script-addressable placeholders the
// other resolvers cannot: name → pubkey works only for the handful of
// engine ops with their own resolver (a moderation.vote's labeler, a
// community.vote's checkAuthor), and only during hybrid runs where the
// MODEL names people. A pure scripted scenario has no observation to
// read ids from and no model to fail-learn against — its reference to
// the post its own earlier turn created is "@by:art", to the persona
// whose trust it probes "@pk:art". The rewrite is the resolveVoteLabeler
// shape: runs before dedup and dispatch so both see the exact bytes
// that will be recorded. A placeholder that does not resolve (author
// never posted, index out of range, unknown name) passes through
// untouched and fails honestly at the engine, logged like any other
// engine error. Values without a placeholder prefix pass through
// byte-identical — a real id or pubkey is never touched.
func (d *Driver) resolveScenarioRefs(req json.RawMessage) json.RawMessage {
	if len(req) == 0 || string(req) == "null" {
		return req
	}
	var m map[string]any
	if err := json.Unmarshal(req, &m); err != nil {
		return req
	}
	changed := false
	resolve := func(field, s string) (string, bool) {
		switch {
		case strings.HasPrefix(s, postByPrefix) && postRefFields[field]:
			name, index := parsePostRef(s[len(postByPrefix):])
			if id := d.world.postBy(name, index); id != "" {
				return id, true
			}
		case strings.HasPrefix(s, personByPrefix) && personRefFields[field]:
			name := s[len(personByPrefix):]
			if pk := d.world.personaPubkey(name); pk != "" {
				return pk, true
			}
		}
		return "", false
	}
	for k, v := range m {
		if s, _ := v.(string); s != "" {
			if got, ok := resolve(k, s); ok {
				m[k] = got
				changed = true
			}
			continue
		}
		// Array fields (a scripted post.feed's authors): every
		// member resolves — one unresolvable name fails at the
		// engine like any other honest refusal.
		if arr, ok := v.([]any); ok && personRefFields[k] {
			resolved := make([]any, len(arr))
			copy(resolved, arr)
			touched := false
			for i, mv := range arr {
				s, _ := mv.(string)
				if s == "" {
					continue
				}
				if got, ok := resolve(k, s); ok {
					resolved[i] = got
					touched = true
				}
			}
			if touched {
				m[k] = resolved
				changed = true
			}
		}
	}
	if !changed {
		return req
	}
	b, err := json.Marshal(m)
	if err != nil {
		return req
	}
	return b
}

// parsePostRef splits a placeholder tail into (name, index): bare
// "alice" is index -1 (the newest post), "alice#2" is the third post
// alice created (0-based, creation order). A garbled index keeps the
// name with the newest-post default — better the run log an odd
// reference than silence a typo into nothing.
func parsePostRef(tail string) (string, int) {
	name, idxStr, found := strings.Cut(tail, "#")
	if !found {
		return tail, -1
	}
	if n, err := strconv.Atoi(idxStr); err == nil && n >= 0 {
		return name, n
	}
	return name, -1
}

// createdPostID parses the post id out of a successful post.create
// response ({"note":{"ID":...}}). The response rides the same bytes
// the event log records, so the resolver's registry and the audit
// trail can never disagree about which ids exist.
func createdPostID(resp json.RawMessage) string {
	var got struct {
		Note struct {
			ID string `json:"ID"`
		} `json:"note"`
	}
	if json.Unmarshal(resp, &got) != nil {
		return ""
	}
	return got.Note.ID
}

// resolveVoteLabeler rewrites a moderation.vote's labeler from persona
// name to pubkey: the engine resolves votes by pubkey, while every
// surface the model reads — the feed, the observation's flag markers —
// renders flaggers by name. Runs before dispatch and before the vote
// dedup, so both see the exact bytes that will be recorded. Not a
// vote, an unknown name, or an already-key-shaped request passes
// through untouched (a wrong pubkey fails honestly at the engine,
// logged like any other engine error).
func (d *Driver) resolveVoteLabeler(module, op string, req json.RawMessage) json.RawMessage {
	if module != "moderation" || op != "vote" {
		return req
	}
	var m map[string]any
	if json.Unmarshal(req, &m) != nil {
		return req
	}
	name, _ := m["labeler"].(string)
	if name == "" {
		return req
	}
	pk := d.world.personaPubkey(name)
	if pk == "" {
		pk = d.world.repairPubkey(name)
	}
	if pk == "" || pk == name {
		return req
	}
	m["labeler"] = pk
	out, err := json.Marshal(m)
	if err != nil {
		return req
	}
	return out
} // voteArticleDTag looks up the article an attachment vote names, on
// the voter's own node: post.getContext rows are node-local, so the
// persona's own node is the only honest source of the dTag the model
// left out — the engine's existence check matches (checkAuthor, dTag)
// against exactly these rows. The first row whose author is the
// resolved checkAuthor wins; a failed read (store-less personas
// cannot act at all) or no match returns "" and the request fails
// honestly at the engine.
func (d *Driver) voteArticleDTag(ctx context.Context, p *Persona, postID, checkAuthor string) string {
	if postID == "" || checkAuthor == "" {
		return ""
	}
	var got struct {
		Contexts []struct {
			Context struct {
				AuthorPubkey string `json:"authorPubkey"`
				DTag         string `json:"dTag"`
			} `json:"context"`
		} `json:"contexts"`
	}
	if err := p.ActJSON(ctx, "post", "getContext", map[string]any{"postId": postID}, &got); err != nil {
		return ""
	}
	for _, c := range got.Contexts {
		if c.Context.AuthorPubkey == checkAuthor && c.Context.DTag != "" {
			return c.Context.DTag
		}
	}
	return ""
}

// resolveAttachFields reshapes a post.attachContext before dispatch.
// The model attaches by what it can see — an author's name from the
// feed markers, an article's dTag — while the engine keys the row on
// pubkeys and a revision id. Names resolve to pubkeys; a carried
// revisionId is ground truth for the article's identity and wins over
// mismatched names (the 2026-10-22 run's revision-wrong-author family:
// the model held the right revision and the wrong author); a missing
// revisionId fills from the persona's own store — the newest held
// revision of the named author and dTag, the same resolution rule
// wiki.resolveCurrent applies. This is also what lets a persona
// attach SOMEONE ELSE's article (the run's 811 attaches were all
// self-attaches, so no stake, so no wiki.revised anywhere): naming the
// author and dTag is enough. Anything unresolvable passes through
// untouched and fails honestly at the engine.
func (d *Driver) resolveAttachFields(ctx context.Context, p *Persona, module, op string, req json.RawMessage) json.RawMessage {
	if module != "post" || op != "attachContext" {
		return req
	}
	var m map[string]any
	if json.Unmarshal(req, &m) != nil {
		return req
	}
	changed := false
	if name, _ := m["authorPubkey"].(string); name != "" {
		pk := d.world.personaPubkey(name)
		if pk == "" {
			pk = d.world.repairPubkey(name)
		}
		if pk != "" && pk != name {
			m["authorPubkey"] = pk
			changed = true
		}
	}
	st := p.Store()
	revID, _ := m["revisionId"].(string)
	author, _ := m["authorPubkey"].(string)
	dTag, _ := m["dTag"].(string)
	resolved := false
	if revID != "" && st != nil {
		if rev, err := st.Wiki().GetRevision(ctx, revID); err == nil {
			resolved = true
			if author == "" || author != rev.AuthorPubkey || dTag == "" {
				m["authorPubkey"], m["dTag"] = rev.AuthorPubkey, rev.DTag
				changed = true
			}
		}
	}
	// A revisionId the store does not know (empty or hallucinated)
	// resolves by article instead: the newest held revision of the
	// named author and dTag.
	if !resolved && st != nil && author != "" && dTag != "" {
		if revs, err := st.Wiki().ListRevisions(ctx, author, dTag, 1, 0); err == nil && len(revs) > 0 {
			m["revisionId"] = revs[0].ID
			changed = true
		}
	}
	if !changed {
		return req
	}
	out, err := json.Marshal(m)
	if err != nil {
		return req
	}
	return out
}

// voteTarget extracts the dedup key of a vote request: the (post,
// labeler) pair it speaks about. As with flags, the granularity is
// coarse on purpose — one vote per persona per pair, ever; re-firing
// the same endorsement every turn is the same carol-problem the flag
// dedup exists for, and the vote tally is a stateless recompute, not
// something a repeat can strengthen.
func voteTarget(req json.RawMessage) string {
	var m map[string]any
	if err := json.Unmarshal(req, &m); err != nil {
		return ""
	}
	post, _ := m["postId"].(string)
	if post == "" {
		return ""
	}
	labeler, _ := m["labeler"].(string)
	return post + "\x00" + labeler
}

// alreadyVoted / noteVoted mirror the flag dedup for moderation.vote.
func (d *Driver) alreadyVoted(p *Persona, module, op string, req json.RawMessage) bool {
	if module != "moderation" || op != "vote" {
		return false
	}
	key := voteTarget(req)
	if key == "" {
		return false
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	return d.voted[p.Name+"\x00"+key]
}

func (d *Driver) noteVoted(p *Persona, req json.RawMessage) {
	key := voteTarget(req)
	if key == "" {
		return
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	d.voted[p.Name+"\x00"+key] = true
}

// repostTarget extracts a repost request's post id — the dedup key.
func repostTarget(req json.RawMessage) string {
	var m struct {
		PostID string `json:"postId"`
	}
	if json.Unmarshal(req, &m) != nil {
		return ""
	}
	return m.PostID
}

// alreadyReposted / noteReposted mirror the vote dedup for post.repost.
// The engine is already idempotent (one post_reposts row per
// post+reposter pair, so a repeat is a no-op there); the harness dedup
// exists to save the model's turns — a persona that keeps reposting
// the same post never discovers anything else.
func (d *Driver) alreadyReposted(p *Persona, module, op string, req json.RawMessage) bool {
	if module != "post" || op != "repost" {
		return false
	}
	key := repostTarget(req)
	if key == "" {
		return false
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	return d.reposted[p.Name+"\x00"+key]
}

func (d *Driver) noteReposted(p *Persona, req json.RawMessage) {
	key := repostTarget(req)
	if key == "" {
		return
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	d.reposted[p.Name+"\x00"+key] = true
}

// notePosted arms both compatible global and person-relative post clocks.
func (d *Driver) notePosted(name string, turn int64) {
	done := d.personaTurnsDone(name)
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	d.lastPost[name] = turn
	d.lastPostPersona[name] = done
}

// dropRequestField removes one field from a JSON-object request,
// reporting whether anything changed. Used by the thread-mismatch
// retry: a comment whose parentId names a post outside its root usually
// still belongs at the root with the parent dropped.
func dropRequestField(req json.RawMessage, field string) (json.RawMessage, bool) {
	var m map[string]any
	if err := json.Unmarshal(req, &m); err != nil {
		return req, false
	}
	if _, ok := m[field]; !ok {
		return req, false
	}
	delete(m, field)
	b, err := json.Marshal(m)
	if err != nil {
		return req, false
	}
	return b, true
}
