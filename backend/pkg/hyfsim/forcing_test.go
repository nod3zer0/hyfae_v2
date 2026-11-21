package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// Unit tests for the harness reshaping in forcing.go (see the file
// comment for why each exists).

func TestCoerceRequest(t *testing.T) {
	cases := []struct {
		name, module, op, in, want string
	}{
		{"number value stringified", "moderation", "flag",
			`{"postId":"abc","namespace":"ugc","value":5}`,
			`{"postId":"abc","namespace":"ugc","value":"5"}`},
		{"bool quote stringified", "comment", "create",
			`{"rootId":"abc","content":"hi","quote":true}`,
			`{"content":"hi","quote":"true","rootId":"abc"}`},
		{"bool false", "comment", "create",
			`{"prefix":false,"rootId":"abc"}`,
			`{"prefix":"false","rootId":"abc"}`},
		{"nil value becomes empty string", "comment", "create",
			`{"quote":null,"rootId":"abc"}`,
			`{"quote":"","rootId":"abc"}`},
		{"off-list namespace coerced to ugc", "moderation", "flag",
			`{"postId":"abc","namespace":"health","value":"misinformation"}`,
			`{"namespace":"ugc","postId":"abc","value":"misinformation"}`},
		{"valid namespace untouched", "moderation", "flag",
			`{"postId":"abc","namespace":"annotation","value":"x"}`,
			`{"postId":"abc","namespace":"annotation","value":"x"}`},
		{"non-string whitelisted id stringified", "rating", "rate",
			`{"postId":7,"quality":0.5}`,
			`{"postId":"7","quality":0.5}`},
		{"float whole number formats without dot", "comment", "create",
			`{"rootId":"a","quote":3.0}`,
			`{"quote":"3","rootId":"a"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := coerceRequest(c.module, c.op, json.RawMessage(c.in))
			var gm, wm map[string]any
			if err := json.Unmarshal(got, &gm); err != nil {
				t.Fatalf("result not JSON: %v", err)
			}
			if err := json.Unmarshal([]byte(c.want), &wm); err != nil {
				t.Fatal(err)
			}
			if len(gm) != len(wm) {
				t.Fatalf("field count: got %s, want %s", got, c.want)
			}
			for k, wv := range wm {
				gv, ok := gm[k]
				if !ok || gv != wv {
					t.Errorf("field %q: got %#v (from %s), want %#v", k, gv, got, wv)
				}
			}
		})
	}

	t.Run("valid request comes back byte-identical", func(t *testing.T) {
		req := json.RawMessage(`{"content":"hello","tags":["a"]}`)
		if got := coerceRequest("post", "create", req); string(got) != string(req) {
			t.Errorf("untouched request was rewritten: %s", got)
		}
	})
	t.Run("garbage passes through", func(t *testing.T) {
		if got := coerceRequest("post", "create", json.RawMessage(`nope`)); string(got) != "nope" {
			t.Errorf("garbage not passed through: %s", got)
		}
		if got := coerceRequest("post", "create", nil); len(got) != 0 {
			t.Errorf("nil request became %s", got)
		}
	})
}

func TestEnforcePostShape(t *testing.T) {
	t.Run("comment with content becomes a post", func(t *testing.T) {
		a := ScriptedAction{Module: "comment", Op: "create",
			Request: RawJSON(`{"content":"hot take","tags":["linux"],"rootId":"abc","parentId":"d"}`)}
		got := enforcePostShape(a, true)
		if got.Module != "post" || got.Op != "create" {
			t.Fatalf("action stayed %s.%s", got.Module, got.Op)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(got.Request), &m); err != nil {
			t.Fatal(err)
		}
		if m["content"] != "hot take" {
			t.Errorf("content lost: %v", m["content"])
		}
		if _, ok := m["tags"]; !ok {
			t.Errorf("tags dropped: %s", got.Request)
		}
		for _, gone := range []string{"rootId", "parentId"} {
			if _, ok := m[gone]; ok {
				t.Errorf("%s survived onto a top-level post: %s", gone, got.Request)
			}
		}
	})
	t.Run("content-free action passes through", func(t *testing.T) {
		a := ScriptedAction{Module: "rating", Op: "rate", Request: RawJSON(`{"postId":"abc"}`)}
		if got := enforcePostShape(a, true); got.Module != "rating" {
			t.Errorf("rate was reshaped to %s.%s", got.Module, got.Op)
		}
	})
	t.Run("no coercion when nothing owed", func(t *testing.T) {
		a := ScriptedAction{Module: "comment", Op: "create", Request: RawJSON(`{"content":"x"}`)}
		if got := enforcePostShape(a, false); got.Module != "comment" {
			t.Errorf("comment rewritten when must=false")
		}
	})
	t.Run("existing post untouched", func(t *testing.T) {
		a := ScriptedAction{Module: "post", Op: "create", Request: RawJSON(`{"content":"x","tags":["t"]}`)}
		if got := enforcePostShape(a, true); string(got.Request) != string(a.Request) {
			t.Errorf("post.create rewritten: %s", got.Request)
		}
	})
}

type nopBrain struct{}

func (nopBrain) RetryDecide(context.Context, *Persona, *Driver, ScriptedAction, error) ScriptedAction {
	return ScriptedAction{Op: "idle"}
}

func (nopBrain) Decide(context.Context, *Persona, *Driver) ScriptedAction {
	return ScriptedAction{Op: "idle"}
}

func TestMustPostClock(t *testing.T) {
	cfg := &Config{ForcePostEvery: 3, Personas: []PersonaConfig{
		{Name: "llm"}, {Name: "bot", Script: []ScriptedAction{{Module: "post", Op: "create"}}},
	}}
	d := NewDriver(nil, cfg, nil, nil)
	d.SetBrain(nopBrain{})
	llm, bot := &Persona{Name: "llm"}, &Persona{Name: "bot"}

	if d.mustPost(llm) { // turn 0 < 3
		t.Fatal("mustPost fired before the clock ran out")
	}
	for i := 0; i < 3; i++ {
		d.turns.next()
	}
	if !d.mustPost(llm) {
		t.Fatal("mustPost silent after ForcePostEvery turns without a post")
	}
	d.notePosted("llm", d.turns.load())
	if d.mustPost(llm) {
		t.Fatal("mustPost ignored the post that just landed")
	}
	for i := 0; i < 3; i++ {
		d.turns.next()
	}
	if !d.mustPost(llm) {
		t.Fatal("clock did not re-arm after the post")
	}
	if d.mustPost(bot) {
		t.Fatal("scripted persona must never be forced")
	}
	cfg.ForcePostEvery = 0
	d.turns.next()
	if d.mustPost(llm) {
		t.Fatal("forcing must be inert when ForcePostEvery == 0")
	}
}

func TestFlagDedup(t *testing.T) {
	d := NewDriver(nil, &Config{}, nil, nil)
	p := &Persona{Name: "carol"}
	req := json.RawMessage(`{"postId":"abc","namespace":"ugc","value":"misinformation"}`)
	other := json.RawMessage(`{"postId":"def","namespace":"ugc","value":"spam"}`)

	if d.alreadyFlagged(p, "moderation", "flag", req) {
		t.Fatal("fresh driver remembers a flag that never happened")
	}
	d.noteFlagged(p, req)
	if !d.alreadyFlagged(p, "moderation", "flag", req) {
		t.Fatal("repeat flag of the same post not deduped")
	}
	if d.alreadyFlagged(p, "moderation", "flag", other) {
		t.Fatal("dedup bled across posts")
	}
	otherPerson := &Persona{Name: "alice"}
	if d.alreadyFlagged(otherPerson, "moderation", "flag", req) {
		t.Fatal("one persona's flag silenced another's")
	}
	if d.alreadyFlagged(p, "rating", "rate", req) {
		t.Fatal("dedup applies outside moderation.flag")
	}
	if d.alreadyFlagged(p, "moderation", "flag", json.RawMessage(`{"namespace":"ugc"}`)) {
		t.Fatal("targetless flag must pass through un-deduped")
	}
}

func TestVoteDedup(t *testing.T) {
	d := NewDriver(nil, &Config{}, nil, nil)
	p := &Persona{Name: "petr"}
	req := json.RawMessage(`{"postId":"abc","labeler":"vvv","namespace":"ugc","value":"spam","agree":true}`)
	elsewhere := json.RawMessage(`{"postId":"def","labeler":"vvv","namespace":"ugc","value":"spam","agree":true}`)
	otherLabeler := json.RawMessage(`{"postId":"abc","labeler":"www","namespace":"ugc","value":"nsfw","agree":false}`)

	if d.alreadyVoted(p, "moderation", "vote", req) {
		t.Fatal("fresh driver remembers a vote that never happened")
	}
	d.noteVoted(p, req)
	if !d.alreadyVoted(p, "moderation", "vote", req) {
		t.Fatal("repeat vote on the same (post, labeler) not deduped")
	}
	if d.alreadyVoted(p, "moderation", "vote", elsewhere) {
		t.Fatal("dedup bled across posts")
	}
	if d.alreadyVoted(p, "moderation", "vote", otherLabeler) {
		t.Fatal("voting on a different flagger's flag is a distinct judgment — no dedup")
	}
	otherPerson := &Persona{Name: "zuzka"}
	if d.alreadyVoted(otherPerson, "moderation", "vote", req) {
		t.Fatal("one persona's vote silenced another's")
	}
	if d.alreadyVoted(p, "moderation", "flag", req) {
		t.Fatal("dedup applies outside moderation.vote")
	}
	if d.alreadyVoted(p, "moderation", "vote", json.RawMessage(`{"labeler":"vvv"}`)) {
		t.Fatal("postless vote must pass through un-deduped")
	}
}

func TestResolveVoteLabeler(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{personas: []*Persona{{Name: "vera", identity: vid}}}
	d := NewDriver(world, &Config{}, nil, nil)

	got := d.resolveVoteLabeler("moderation", "vote", json.RawMessage(
		`{"postId":"abc","labeler":"vera","namespace":"ugc","value":"spam","agree":true}`))
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("resolved request is not JSON: %s", got)
	}
	if m["labeler"] != vid.Signer.Pubkey() {
		t.Fatalf("labeler = %v, want vera's pubkey", m["labeler"])
	}
	if m["postId"] != "abc" || m["value"] != "spam" {
		t.Fatalf("resolution clobbered the request: %s", got)
	}

	// Unknown names and pubkey-shaped labelers pass through untouched —
	// a wrong key fails honestly at the engine, logged like any error.
	for _, pass := range []string{
		`{"postId":"abc","labeler":"stranger","namespace":"ugc","value":"spam","agree":true}`,
		`{"postId":"abc","labeler":"` + vid.Signer.Pubkey() + `","namespace":"ugc","value":"spam","agree":true}`,
	} {
		if out := string(d.resolveVoteLabeler("moderation", "vote", json.RawMessage(pass))); out != pass {
			t.Fatalf("passthrough rewritten: %s", out)
		}
	}
	// Non-votes are not ours to touch.
	flag := json.RawMessage(`{"postId":"abc","namespace":"ugc","value":"spam"}`)
	if out := d.resolveVoteLabeler("moderation", "flag", flag); string(out) != string(flag) {
		t.Fatal("a flag request was rewritten")
	}
}

func TestCheckVoteDedup(t *testing.T) {
	d := NewDriver(nil, &Config{}, nil, nil)
	p := &Persona{Name: "jana"}
	req := json.RawMessage(`{"postId":"abc","target":"note","checkAuthor":"vvv","agree":true}`)
	elsewhere := json.RawMessage(`{"postId":"def","target":"note","checkAuthor":"vvv","agree":true}`)
	otherCheck := json.RawMessage(`{"postId":"abc","target":"attachment","checkAuthor":"www","dTag":"atlas","attacher":"xxx","agree":false}`)

	if d.alreadyCheckVoted(p, "community", "vote", req) {
		t.Fatal("fresh driver remembers a check vote that never happened")
	}
	d.noteCheckVoted(p, req)
	if !d.alreadyCheckVoted(p, "community", "vote", req) {
		t.Fatal("repeat vote on the same check not deduped")
	}
	if d.alreadyCheckVoted(p, "community", "vote", elsewhere) {
		t.Fatal("dedup bled across posts")
	}
	if d.alreadyCheckVoted(p, "community", "vote", otherCheck) {
		t.Fatal("voting on a different check is a distinct judgment — no dedup")
	}
	otherPerson := &Persona{Name: "macink"}
	if d.alreadyCheckVoted(otherPerson, "community", "vote", req) {
		t.Fatal("one persona's vote silenced another's")
	}
	if d.alreadyCheckVoted(p, "moderation", "vote", req) {
		t.Fatal("dedup applies outside community.vote")
	}
	if d.alreadyCheckVoted(p, "community", "vote", json.RawMessage(`{"target":"note"}`)) {
		t.Fatal("postless vote must pass through un-deduped")
	}
}

func TestResolveCheckFields(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	voter, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{personas: []*Persona{
		{Name: "hana", identity: vid},
		{Name: "macink", identity: voter},
	}}
	d := NewDriver(world, &Config{}, nil, nil)
	pid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	p := &Persona{Name: "jana", identity: pid}

	got := d.resolveCheckFields(context.Background(), p, "community", "vote", json.RawMessage(
		`{"postId":"abc","target":"note","checkAuthor":"hana","agree":true}`))
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("resolved request is not JSON: %s", got)
	}
	if m["checkAuthor"] != vid.Signer.Pubkey() {
		t.Fatalf("checkAuthor = %v, want hana's pubkey", m["checkAuthor"])
	}
	if m["postId"] != "abc" || m["agree"] != true {
		t.Fatalf("resolution clobbered the request: %s", got)
	}

	// An attachment vote's attacher is always the voter's own node —
	// a missing or "self" attacher fills with the voter's pubkey.
	for _, attacher := range []string{`"attacher":"self",`, ``, `"attacher":"",`} {
		req := json.RawMessage(`{"postId":"abc","target":"attachment","checkAuthor":"hana",` + attacher + `"dTag":"atlas","agree":true}`)
		got := d.resolveCheckFields(context.Background(), p, "community", "vote", req)
		var m map[string]any
		if err := json.Unmarshal(got, &m); err != nil {
			t.Fatalf("resolved request is not JSON: %s", got)
		}
		if m["attacher"] != p.Pubkey() {
			t.Fatalf("attacher = %v, want the voter's own pubkey", m["attacher"])
		}
	}

	// Unknown names and pubkey-shaped authors pass through untouched.
	for _, pass := range []string{
		`{"postId":"abc","target":"note","checkAuthor":"stranger","agree":true}`,
		`{"postId":"abc","target":"note","checkAuthor":"` + vid.Signer.Pubkey() + `","agree":true}`,
	} {
		if out := string(d.resolveCheckFields(context.Background(), p, "community", "vote", json.RawMessage(pass))); out != pass {
			t.Fatalf("passthrough rewritten: %s", out)
		}
	}
	// Non-votes are not ours to touch.
	note := json.RawMessage(`{"postId":"abc","content":"x"}`)
	if out := d.resolveCheckFields(context.Background(), p, "community", "create", note); string(out) != string(note) {
		t.Fatal("a community.create request was rewritten")
	}
}

func TestDropRequestField(t *testing.T) {
	got, ok := dropRequestField(json.RawMessage(`{"rootId":"a","parentId":"b","content":"c"}`), "parentId")
	if !ok {
		t.Fatal("parentId present but drop reported no change")
	}
	if s := string(got); s != `{"content":"c","rootId":"a"}` {
		t.Errorf("unexpected result: %s", s)
	}
	if _, ok := dropRequestField(json.RawMessage(`{"rootId":"a"}`), "parentId"); ok {
		t.Error("absent field reported as dropped")
	}
	if _, ok := dropRequestField(json.RawMessage(`garbage`), "parentId"); ok {
		t.Error("garbage reported as dropped")
	}
}

func TestCommentWithoutRating(t *testing.T) {
	cases := []struct {
		name string
		act  ScriptedAction
		want bool
	}{
		{"both present", ScriptedAction{Module: "comment", Op: "create",
			Request: RawJSON(`{"rootId":"a","content":"t","agreement":0,"quality":0.5}`)}, false},
		{"both absent", ScriptedAction{Module: "comment", Op: "create",
			Request: RawJSON(`{"rootId":"a","content":"t"}`)}, true},
		{"one present", ScriptedAction{Module: "comment", Op: "create",
			Request: RawJSON(`{"rootId":"a","content":"t","quality":0.5}`)}, true},
		{"not a comment", ScriptedAction{Module: "post", Op: "create",
			Request: RawJSON(`{"content":"t"}`)}, false},
	}
	for _, c := range cases {
		if got := commentWithoutRating(c.act); got != c.want {
			t.Errorf("%s: commentWithoutRating = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestEnsurePostTags pins the ADR 0029 rescue: a tagless post.create
// gets the fallback label, a bare string tag keeps the model's word in
// array shape, and anything already carrying tags comes back
// byte-identical (the harness never edits a model's tags).
func TestEnsurePostTags(t *testing.T) {
	if _, added := ensurePostTags("post", "create", json.RawMessage(`{"content":"t"}`)); !added {
		t.Error("tagless post: not changed — engine would reject it and the turn is wasted")
	}
	got, _ := ensurePostTags("post", "create", json.RawMessage(`{"content":"t"}`))
	if !contains(string(got), `"tags":["general"]`) {
		t.Errorf("tagless post: got %s, want the general fallback tag", got)
	}

	if b, added := ensurePostTags("post", "create", json.RawMessage(`{"content":"t","tags":["linux"]}`)); added {
		t.Errorf("tagged post reshaped to %s", b)
	} else if string(b) != `{"content":"t","tags":["linux"]}` {
		t.Errorf("tagged post not byte-identical: %s", b)
	}

	empty, added := ensurePostTags("post", "create", json.RawMessage(`{"content":"t","tags":[]}`))
	if !added || !contains(string(empty), "general") {
		t.Errorf("empty tag list: added=%v req=%s, want the fallback", added, empty)
	}

	bare, added := ensurePostTags("post", "create", json.RawMessage(`{"content":"t","tags":"linux"}`))
	if !added {
		t.Error("bare string tag: not reshaped")
	}
	if !contains(string(bare), `"tags":["linux"]`) || contains(string(bare), "general") {
		t.Errorf("bare string tag: got %s, want [\"linux\"] — the model's word survives", bare)
	}

	if _, added := ensurePostTags("comment", "create", json.RawMessage(`{"content":"t"}`)); added {
		t.Error("non-post op was touched")
	}
}

func TestPostWithoutTags(t *testing.T) {
	cases := []struct {
		name string
		act  ScriptedAction
		want bool
	}{
		{"absent", ScriptedAction{Module: "post", Op: "create",
			Request: RawJSON(`{"content":"t"}`)}, true},
		{"empty list", ScriptedAction{Module: "post", Op: "create",
			Request: RawJSON(`{"content":"t","tags":[]}`)}, true},
		{"tagged", ScriptedAction{Module: "post", Op: "create",
			Request: RawJSON(`{"content":"t","tags":["x"]}`)}, false},
		{"bare string keeps it retry-free", ScriptedAction{Module: "post", Op: "create",
			Request: RawJSON(`{"content":"t","tags":"x"}`)}, false},
		{"not a post", ScriptedAction{Module: "comment", Op: "create",
			Request: RawJSON(`{"content":"t"}`)}, false},
	}
	for _, c := range cases {
		if got := postWithoutTags(c.act); got != c.want {
			t.Errorf("%s: postWithoutTags = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestEnforcePostShape_ReshapedPostCarriesATag: a comment promoted to a
// post without tags must still satisfy ADR 0029 — the fallback label
// rides along, and a reshaped comment that had tags keeps them.
func TestEnforcePostShape_ReshapedPostCarriesATag(t *testing.T) {
	tagless := enforcePostShape(ScriptedAction{Module: "comment", Op: "create",
		Request: RawJSON(`{"rootId":"a","content":"take"}`)}, true)
	if !contains(string(tagless.Request), `"tags":["general"]`) {
		t.Errorf("reshaped tagless post = %s, want the fallback tag", tagless.Request)
	}
	tagged := enforcePostShape(ScriptedAction{Module: "comment", Op: "create",
		Request: RawJSON(`{"rootId":"a","content":"take","tags":["linux"]}`)}, true)
	if !contains(string(tagged.Request), `"tags":["linux"]`) || contains(string(tagged.Request), "general") {
		t.Errorf("reshaped tagged comment = %s, want its own tags kept", tagged.Request)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestRepostDedup(t *testing.T) {
	d := NewDriver(nil, &Config{}, nil, nil)
	p := &Persona{Name: "milan"}
	req := json.RawMessage(`{"postId":"abc"}`)
	elsewhere := json.RawMessage(`{"postId":"def"}`)

	if d.alreadyReposted(p, "post", "repost", req) {
		t.Fatal("fresh driver remembers a repost that never happened")
	}
	d.noteReposted(p, req)
	if !d.alreadyReposted(p, "post", "repost", req) {
		t.Fatal("repeat repost of the same post not deduped")
	}
	if d.alreadyReposted(p, "post", "repost", elsewhere) {
		t.Fatal("dedup bled across posts")
	}
	otherPerson := &Persona{Name: "jana"}
	if d.alreadyReposted(otherPerson, "post", "repost", req) {
		t.Fatal("one persona's repost silenced another's")
	}
	if d.alreadyReposted(p, "comment", "create", req) {
		t.Fatal("dedup applies outside post.repost")
	}
	if d.alreadyReposted(p, "post", "repost", json.RawMessage(`{"content":"..."}`)) {
		t.Fatal("targetless repost must pass through un-deduped")
	}
}

func TestResolveForkFieldsAliases(t *testing.T) {
	pid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{}
	d := NewDriver(world, &Config{}, nil, nil)
	p := &Persona{Name: "jana", identity: pid} // store-less: the unit build

	// The revisionId and sourceRevision aliases name the source.
	for _, alias := range []string{"revisionId", "sourceRevision"} {
		req := json.RawMessage(`{"` + alias + `":"abc","dTag":"atlas","title":"T","content":"C"}`)
		got := d.resolveForkFields(context.Background(), p, "wiki", "fork", req)
		var m map[string]any
		if err := json.Unmarshal(got, &m); err != nil {
			t.Fatalf("resolved request is not JSON: %s", got)
		}
		if m["sourceRevisionId"] != "abc" {
			t.Fatalf("%s alias: sourceRevisionId = %v, want abc", alias, m["sourceRevisionId"])
		}
		if m["dTag"] != "atlas" {
			t.Fatalf("%s alias clobbered the dTag: %s", alias, got)
		}
	}

	// A complete request passes through untouched; so does an
	// unresolvable one (no store, no aliases) — it fails honestly at
	// the engine. Non-wiki ops are not ours to touch.
	for _, pass := range []string{
		`{"sourceRevisionId":"abc","dTag":"atlas","title":"T","content":"C"}`,
		`{"title":"T","content":"C"}`,
		`{"dTag":"atlas","title":"T","content":"C"}`,
	} {
		if out := string(d.resolveForkFields(context.Background(), p, "wiki", "fork", json.RawMessage(pass))); out != pass {
			t.Fatalf("passthrough rewritten: %s", out)
		}
	}
	pub := json.RawMessage(`{"dTag":"atlas","title":"T","content":"C"}`)
	if out := string(d.resolveForkFields(context.Background(), p, "wiki", "publish", pub)); string(out) != string(pub) {
		t.Fatal("a wiki.publish request was rewritten")
	}
}

func TestResolveEndorseVerdict(t *testing.T) {
	// The shapes of the 2026-10-21 run: bools, "true", "valid".
	for in, want := range map[string]string{
		`{"revisionId":"r1","verdict":true}`:         `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":false}`:        `{"revisionId":"r1","verdict":"debunk"}`,
		`{"revisionId":"r1","verdict":"true"}`:       `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":"valid"}`:      `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":" Supports "}`: `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":"dispute"}`:    `{"revisionId":"r1","verdict":"debunk"}`,
		`{"revisionId":"r1","verdict":"incorrect"}`:  `{"revisionId":"r1","verdict":"debunk"}`,
		`{"revisionId":"r1","verdict":"endorse"}`:    `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":"debunk"}`:     `{"revisionId":"r1","verdict":"debunk"}`,
		`{"revisionId":"r1","verdict":"banana"}`:     `{"revisionId":"r1","verdict":"banana"}`,
		`{"revisionId":"r1","verdict":null}`:         `{"revisionId":"r1","verdict":null}`,
		`{"revisionId":"r1"}`:                        `{"revisionId":"r1"}`,
	} {
		if out := string(resolveEndorseVerdict("wiki", "endorse", json.RawMessage(in))); out != want {
			t.Errorf("resolveEndorseVerdict(%s) = %s, want %s", in, out, want)
		}
	}
	// Non-endorse ops are not ours to touch, reason rides along.
	pub := json.RawMessage(`{"revisionId":"r1","verdict":true,"reason":"checked"}`)
	out := string(resolveEndorseVerdict("wiki", "publish", pub))
	if out != string(pub) {
		t.Fatalf("a wiki.publish request was rewritten: %s", out)
	}
	keep := json.RawMessage(`{"revisionId":"r1","verdict":"valid","reason":"checked"}`)
	out = string(resolveEndorseVerdict("wiki", "endorse", keep))
	if !strings.Contains(out, `"reason":"checked"`) {
		t.Fatalf("reason dropped: %s", out)
	}
}

func TestVotesOwnCheck(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{personas: []*Persona{{Name: "jana", identity: vid}}}
	d := NewDriver(world, &Config{}, nil, nil)
	p := world.personas[0]

	own := json.RawMessage(`{"postId":"p1","target":"note","checkAuthor":%q,"agree":true}`)
	if !d.votesOwnCheck(p, "community", "vote", json.RawMessage(fmt.Sprintf(string(own), p.Pubkey()))) {
		t.Fatal("a vote on the voter's own check must be dropped")
	}
	other := fmt.Sprintf(`{"postId":"p1","target":"note","checkAuthor":"%s","agree":true}`, strings.Repeat("ab", 32))
	if d.votesOwnCheck(p, "community", "vote", json.RawMessage(other)) {
		t.Fatal("a vote on someone else's check was dropped")
	}
	if d.votesOwnCheck(p, "community", "create", json.RawMessage(`{"postId":"p1"}`)) {
		t.Fatal("skip applies outside community.vote")
	}
	if d.votesOwnCheck(p, "community", "vote", json.RawMessage(`{"target":"note"}`)) {
		t.Fatal("a checkAuthor-less vote was dropped")
	}
}

// TestResolveCheckFieldsBackfillsArticleDTag: the 2026-10-21 run's
// "attacher and dTag are required" family — an attachment vote naming
// the check author but not the article. The backfill reads the voter's
// own context rows (where the engine's existence check looks), so the
// reshaped vote both carries the dTag and actually lands.
func TestResolveCheckFieldsBackfillsArticleDTag(t *testing.T) {
	cfg := &Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     4,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{Name: "bob", Card: "believer persona", Script: []ScriptedAction{
				{Module: "post", Op: "create", Request: RawJSON(json.RawMessage(`{"content":"5G towers cause migraines, wake up","tags":["health"]}`))},
			}},
			{Name: "hana", Card: "debunker persona"},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"alice", "hana"}},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	driver.Run(context.Background())

	alice, hana := world.Persona("alice"), world.Persona("hana")
	ctx := context.Background()

	var feed struct {
		Posts []struct {
			Note struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := alice.ActJSON(ctx, "post", "feed", map[string]any{"limit": 10}, &feed); err != nil {
		t.Fatalf("alice feed read: %v", err)
	}
	var postID string
	for _, p := range feed.Posts {
		if strings.Contains(p.Note.Content, "5G towers") {
			postID = p.Note.ID
		}
	}
	if postID == "" {
		t.Fatal("bob's claim post not in alice's feed")
	}
	var pub struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := hana.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "atlas", "title": "Atlas", "content": "the article body", "tags": []string{"health"},
	}, &pub); err != nil {
		t.Fatalf("hana publishes: %v", err)
	}
	if _, err := alice.Act(ctx, "post", "attachContext", json.RawMessage(fmt.Sprintf(
		`{"postId":%q,"authorPubkey":%q,"dTag":"atlas","revisionId":%q}`,
		postID, hana.Pubkey(), pub.Revision.ID))); err != nil {
		t.Fatalf("alice attaches: %v", err)
	}

	// The model's shape: author named, attacher and dTag both missing.
	got := driver.resolveCheckFields(ctx, alice, "community", "vote", json.RawMessage(
		fmt.Sprintf(`{"postId":%q,"target":"attachment","checkAuthor":"hana","agree":true}`, postID)))
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("resolved request is not JSON: %s", got)
	}
	if m["dTag"] != "atlas" {
		t.Fatalf("dTag = %v, want atlas (backfilled from alice's own contexts)", m["dTag"])
	}
	if m["attacher"] != alice.Pubkey() {
		t.Fatalf("attacher = %v, want alice's own pubkey", m["attacher"])
	}
	// The reshaped vote must survive the engine: alice did not write
	// the check, and her own node holds the attachment row.
	if _, err := alice.Act(ctx, "community", "vote", got); err != nil {
		t.Fatalf("backfilled vote failed at the engine: %v (req %s)", err, got)
	}
	// A vote on the voter's own check drops before dispatch.
	if !driver.votesOwnCheck(hana, "community", "vote", got) {
		t.Fatal("hana voting on her own check was not dropped")
	}
}

// The 2026-10-22 run added "accept" to the observed synonyms.
func TestEndorseSynonymAccept(t *testing.T) {
	for in, want := range map[string]string{
		`{"revisionId":"r1","verdict":"accept"}`:    `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":"Accepted"}`:  `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":"prominent"}`: `{"revisionId":"r1","verdict":"endorse"}`,
		`{"revisionId":"r1","verdict":"verified"}`:  `{"revisionId":"r1","verdict":"endorse"}`,
	} {
		if out := string(resolveEndorseVerdict("wiki", "endorse", json.RawMessage(in))); out != want {
			t.Errorf("resolveEndorseVerdict(%s) = %s, want %s", in, out, want)
		}
	}
}

// The 2026-10-22 run showed moderation.votes carrying label names
// ("off-topic") where the namespace goes — the flag family again.
func TestCoerceRequestModerationVoteNamespace(t *testing.T) {
	in := json.RawMessage(`{"postId":"abc","namespace":"off-topic","labeler":"hana","verdict":"second"}`)
	out := string(coerceRequest("moderation", "vote", in))
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("coerced vote is not JSON: %s", out)
	}
	if m["namespace"] != "ugc" {
		t.Fatalf("namespace = %v, want ugc", m["namespace"])
	}
	if m["verdict"] != "second" {
		t.Fatalf("verdict clobbered: %s", out)
	}
	// A valid vote namespace passes through untouched.
	ok := `{"postId":"abc","namespace":"annotation","labeler":"hana","verdict":"second"}`
	if out := string(coerceRequest("moderation", "vote", json.RawMessage(ok))); out != ok {
		t.Fatalf("valid vote rewritten: %s", out)
	}
}

// The 2026-10-22 pre-dawn segment added the checker register's
// "unsupported" (and its antonym).
func TestEndorseSynonymUnsupported(t *testing.T) {
	for in, want := range map[string]string{
		`{"revisionId":"r1","verdict":"unsupported"}`: `{"revisionId":"r1","verdict":"debunk"}`,
		`{"revisionId":"r1","verdict":"supported"}`:   `{"revisionId":"r1","verdict":"endorse"}`,
	} {
		if out := string(resolveEndorseVerdict("wiki", "endorse", json.RawMessage(in))); out != want {
			t.Errorf("resolveEndorseVerdict(%s) = %s, want %s", in, out, want)
		}
	}
}

// The 2026-10-22 dawn segment: "Vera" for the persona vera, and a
// zero-width space hiding inside a namespace.
func TestPersonaPubkeyCaseInsensitive(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{personas: []*Persona{{Name: "vera", identity: vid}}}
	if pk := world.personaPubkey("vera"); pk != vid.Signer.Pubkey() {
		t.Fatalf("exact match failed: %q", pk)
	}
	if pk := world.personaPubkey("Vera"); pk != vid.Signer.Pubkey() {
		t.Fatalf("case-insensitive fallback failed: %q", pk)
	}
	if pk := world.personaPubkey("vera2"); pk != "" {
		t.Fatalf("unknown name resolved: %q", pk)
	}
}

func TestStripInvisibleAndNamespace(t *testing.T) {
	if got := stripInvisible("ug​c"); got != "ugc" {
		t.Fatalf("zero-width space survived: %q", got)
	}
	if got := stripInvisible("ugc"); got != "ugc" {
		t.Fatalf("clean string altered: %q", got)
	}
	// The namespace carrying it is repaired, not just rejected.
	in := json.RawMessage(`{"postId":"abc","namespace":"ug​c","verdict":"second"}`) // u g ZWSP c
	out := coerceRequest("moderation", "vote", in)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("coerced vote is not JSON: %s", out)
	}
	if m["namespace"] != "ugc" {
		t.Fatalf("namespace = %v, want ugc", m["namespace"])
	}
}

// TestDriver_FailedVoteDedups: the 2026-10-22 run's re-fired doomed
// votes — a vote the engine refuses must still record its dedup key,
// or the model spends a turn on the identical failure every time it
// reconsiders the same check.
func TestDriver_FailedVoteDedups(t *testing.T) {
	author := strings.Repeat("ab", 32)
	req := RawJSON(json.RawMessage(fmt.Sprintf(
		`{"postId":"deadbeef","target":"note","checkAuthor":"%s","agree":true}`, author)))
	cfg := &Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     4,
		Personas: []PersonaConfig{
			{Name: "jana", Card: "a sim test persona", Script: []ScriptedAction{
				{Module: "community", Op: "vote", Request: req},
				{Module: "community", Op: "vote", Request: req},
			}},
		},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	driver.Run(context.Background())

	acts, dedups := 0, 0
	raw, err := os.ReadFile(filepath.Join(world.RunDir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e struct {
			Kind    string          `json:"kind"`
			Persona string          `json:"persona"`
			Module  string          `json:"module"`
			Op      string          `json:"op"`
			Detail  json.RawMessage `json:"detail"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e.Kind == "act" && e.Persona == "jana" && e.Module == "community" && e.Op == "vote" {
			acts++
		}
		if e.Kind == "think" && strings.Contains(string(e.Detail), "dedup-check-vote") {
			dedups++
		}
	}
	if acts != 1 {
		t.Fatalf("dispatched votes = %d, want 1 (the refused one must not re-dispatch)", acts)
	}
	if dedups != 1 {
		t.Fatalf("dedup-check-vote thinks = %d, want 1", dedups)
	}
}

// TestResolveAttachFieldsByArticle: the run's 811 attaches were all
// self-attaches — the model was never told it could attach someone
// else's article, and even naming one needed the revision id it
// cannot see. The reshaper resolves an attach carried by author name
// and dTag alone (the newest held revision), and trusts a carried
// revision id over mismatched names.
func TestResolveAttachFieldsByArticle(t *testing.T) {
	cfg := &Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     4,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{Name: "bob", Card: "believer persona", Script: []ScriptedAction{
				{Module: "post", Op: "create", Request: RawJSON(json.RawMessage(`{"content":"5G towers cause migraines, wake up","tags":["health"]}`))},
			}},
			{Name: "hana", Card: "debunker persona"},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"alice", "hana"}},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	driver.Run(context.Background())

	alice, hana := world.Persona("alice"), world.Persona("hana")
	ctx := context.Background()

	var feed struct {
		Posts []struct {
			Note struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := alice.ActJSON(ctx, "post", "feed", map[string]any{"limit": 10}, &feed); err != nil {
		t.Fatalf("alice feed read: %v", err)
	}
	var postID string
	for _, p := range feed.Posts {
		if strings.Contains(p.Note.Content, "5G towers") {
			postID = p.Note.ID
		}
	}
	if postID == "" {
		t.Fatal("bob's claim post not in alice's feed")
	}
	var pub struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := hana.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "atlas", "title": "Atlas", "content": "the article body", "tags": []string{"health"},
	}, &pub); err != nil {
		t.Fatalf("hana publishes: %v", err)
	}

	// The model's shape: hana's name, the dTag, no revision id.
	got := driver.resolveAttachFields(ctx, alice, "post", "attachContext", json.RawMessage(
		fmt.Sprintf(`{"postId":%q,"authorPubkey":"hana","dTag":"atlas"}`, postID)))
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("resolved request is not JSON: %s", got)
	}
	if m["revisionId"] != pub.Revision.ID {
		t.Fatalf("revisionId = %v, want hana's newest %s", m["revisionId"], pub.Revision.ID)
	}
	if m["authorPubkey"] != hana.Pubkey() {
		t.Fatalf("authorPubkey = %v, want hana's pubkey", m["authorPubkey"])
	}
	// The reshaped attach must survive the engine: alice attaching
	// hana's article is a foreign attach — the stake wiki.revised needs.
	if _, err := alice.Act(ctx, "post", "attachContext", got); err != nil {
		t.Fatalf("by-name attach failed at the engine: %v (req %s)", err, got)
	}

	// A carried revision id wins over mismatched names.
	mixed := driver.resolveAttachFields(ctx, alice, "post", "attachContext", json.RawMessage(
		fmt.Sprintf(`{"postId":%q,"authorPubkey":"alice","dTag":"wrong-slug","revisionId":%q}`,
			postID, pub.Revision.ID)))
	var mm map[string]any
	if err := json.Unmarshal(mixed, &mm); err != nil {
		t.Fatalf("mixed request is not JSON: %s", mixed)
	}
	if mm["authorPubkey"] != hana.Pubkey() || mm["dTag"] != "atlas" {
		t.Fatalf("revision identity lost: %s", mixed)
	}
}

// TestRepairPubkey: models copying 64-char hex keys mistype them —
// factcheck2 saw jana's own key arrive one digit off and lucas's
// truncated to 40 chars, and every attach named by such a key resolves
// to nobody at the engine. One substitution, one deletion, or a long
// prefix recover; unrelated garbage and short fragments do not.
func TestRepairPubkey(t *testing.T) {
	cfg := &Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     1,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "x"},
			{Name: "jana", Card: "x"},
		},
	}
	world, _, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	jana := world.Persona("jana").Pubkey()

	sub := []byte(jana)
	sub[10] = 'a'
	if jana[10] == 'a' {
		sub[10] = 'b'
	}
	if got := world.repairPubkey(string(sub)); got != jana {
		t.Fatalf("substituted key repaired to %q, want %s", got, jana)
	}
	del := jana[:20] + jana[21:]
	if got := world.repairPubkey(del); got != jana {
		t.Fatalf("deleted-char key repaired to %q, want %s", got, jana)
	}
	if got := world.repairPubkey(jana[:40]); got != jana {
		t.Fatalf("40-char prefix repaired to %q, want %s", got, jana)
	}
	if got := world.repairPubkey(jana); got != jana {
		t.Fatalf("intact key should stay intact, got %q", got)
	}
	if got := world.repairPubkey(strings.Repeat("0", 64)); got != "" {
		t.Fatalf("garbage must not resolve, got %q", got)
	}
	if got := world.repairPubkey(jana[:8]); got != "" {
		t.Fatalf("short prefix must not resolve, got %q", got)
	}
}

// TestResolveMergeFieldsByForkLineage: factcheck2 cast seven forks and
// proposed zero merges — proposeMerge demands four ids (target author,
// dTag, base revision, proposed revision), and a persona that forked an
// article turns ago cannot name the revision it forked from. The
// resolver rebuilds what the fork lineage already records: the oldest
// held revision under the dTag is the fork, its ForkOf is the base, the
// newest is what is on offer.
func TestResolveMergeFieldsByForkLineage(t *testing.T) {
	cfg := &Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     4,
		Personas: []PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{Name: "hana", Card: "debunker persona"},
		},
		SeedFollows: [][2]string{{"alice", "hana"}},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	driver.Run(context.Background())

	alice, hana := world.Persona("alice"), world.Persona("hana")
	ctx := context.Background()

	var pub struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := hana.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "atlas", "title": "Atlas", "content": "the article body", "tags": []string{"health"},
	}, &pub); err != nil {
		t.Fatalf("hana publishes: %v", err)
	}
	var fork struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := alice.ActJSON(ctx, "wiki", "fork", map[string]any{
		"sourceRevisionId": pub.Revision.ID, "dTag": "atlas", "title": "Atlas",
		"content": "the article body, copied",
	}, &fork); err != nil {
		t.Fatalf("alice forks: %v", err)
	}
	// Lineage is created_at-ordered and event timestamps are seconds,
	// so the revision must land a second after the fork to be newest.
	time.Sleep(1100 * time.Millisecond)
	var rev struct {
		Revision struct {
			ID string `json:"id"`
		} `json:"revision"`
	}
	if err := alice.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "atlas", "title": "Atlas", "content": "the article body, improved with sources",
	}, &rev); err != nil {
		t.Fatalf("alice revises her copy: %v", err)
	}

	// The model's shape: the target's name, the dTag, a message - the
	// two revision ids rebuilt from the lineage, not carried.
	got := driver.resolveMergeFields(ctx, alice, "wiki", "proposeMerge", json.RawMessage(
		`{"author":"hana","dTag":"atlas","message":"added the cited sources"}`))
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("resolved request is not JSON: %s", got)
	}
	if m["targetAuthorPubkey"] != hana.Pubkey() {
		t.Fatalf("targetAuthorPubkey = %v, want hana's pubkey", m["targetAuthorPubkey"])
	}
	if m["baseRevisionId"] != pub.Revision.ID {
		t.Fatalf("baseRevisionId = %v, want the forked-from %s", m["baseRevisionId"], pub.Revision.ID)
	}
	if m["proposedRevisionId"] != rev.Revision.ID {
		t.Fatalf("proposedRevisionId = %v, want alice's newest %s", m["proposedRevisionId"], rev.Revision.ID)
	}

	// The reshaped proposal must survive the engine's lineage check and
	// surface as pending in the target's inbox.
	if _, err := alice.Act(ctx, "wiki", "proposeMerge", got); err != nil {
		t.Fatalf("by-lineage proposeMerge failed at the engine: %v (req %s)", err, got)
	}
	var inbox struct {
		Incoming []struct {
			Verdict      string `json:"verdict"`
			MergeRequest struct {
				ProposerPubkey string `json:"proposerPubkey"`
			} `json:"mergeRequest"`
		} `json:"incoming"`
	}
	if err := hana.ActJSON(ctx, "wiki", "mergeInbox", map[string]any{}, &inbox); err != nil {
		t.Fatalf("hana mergeInbox: %v", err)
	}
	if len(inbox.Incoming) != 1 || inbox.Incoming[0].MergeRequest.ProposerPubkey != alice.Pubkey() ||
		inbox.Incoming[0].Verdict != "pending" {
		t.Fatalf("merge request not in hana's inbox as pending from alice: %+v", inbox.Incoming)
	}
}

// TestNormalizeOwnPostDedup: the sweep's ticket 07 — a persona
// restating its own recent post (case/whitespace/punctuation variants
// and an 80-char normalized prefix match) is a near-duplicate; a
// genuinely new body is not; a short body is never judged.
func TestNormalizeOwnPostDedup(t *testing.T) {
	orig := "The  majority  has  NOT moved, and it won't! The policy thread proves the point once again."
	variant := "the majority has not moved and it wont. the policy thread proves the point once again."
	if normalizeOwnPost(orig) != normalizeOwnPost(variant) {
		t.Fatalf("normalization collapsed the variant differently: %q vs %q",
			normalizeOwnPost(orig), normalizeOwnPost(variant))
	}
	cfg := &Config{TurnInterval: time.Millisecond, Personas: []PersonaConfig{{Name: "jana", Card: "a sim test persona"}}}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	norm := normalizeOwnPost(orig)
	driver.rememberOwnPost("jana", norm)
	if !driver.nearDuplicateOwnPost("jana", norm) {
		t.Fatal("the exact normalized body must dedup")
	}
	long := strings.Repeat("the same opening argument restated in full. ", 10)
	driver.rememberOwnPost("jana", normalizeOwnPost(long))
	if !driver.nearDuplicateOwnPost("jana", normalizeOwnPost(long+" a trailing shift")) {
		t.Fatal("an 80-char normalized prefix match must dedup")
	}
	if driver.nearDuplicateOwnPost("jana", normalizeOwnPost("an entirely different argument about crops and soil quality, with completely distinct wording and no shared opening")) {
		t.Fatal("a genuinely new body must NOT dedup")
	}
	if driver.nearDuplicateOwnPost("nobody", norm) {
		t.Fatal("another persona's ring must not dedup this persona's body")
	}
	// A short body (under 40 normalized chars) is never judged.
	if driver.nearDuplicateOwnPost("jana", normalizeOwnPost("the majority has not moved")) {
		t.Fatal("a short body stays unknown, never judged")
	}
	short := normalizeOwnPost("hi")
	if driver.nearDuplicateOwnPost("jana", short) {
		t.Fatal("a short body stays unknown, never judged")
	}
	_ = log
}

// TestDriver_RetryWithError: the sweep's ticket 05 — an LLM persona
// whose action the engine rejected gets ONE re-ask carrying the
// backend's exact reason; the failed attempt stays in the log; a
// second failure idles the turn. The brain here fails its first
// decision (an unknown post id), then corrects on RetryDecide.
type retryBrain struct{ calls int }

func (b *retryBrain) Decide(context.Context, *Persona, *Driver) ScriptedAction {
	b.calls++
	return ScriptedAction{Module: "post", Op: "rate", Request: RawJSON(json.RawMessage(`{"postId":"no-such-post","quality":0.8,"agreement":0.2}`))}
}

func (b *retryBrain) RetryDecide(_ context.Context, _ *Persona, _ *Driver, failed ScriptedAction, backendErr error) ScriptedAction {
	b.calls++
	if backendErr == nil || !strings.Contains(backendErr.Error(), "unknown operation") {
		return ScriptedAction{Op: "idle"}
	}
	return ScriptedAction{Module: "post", Op: "feed", Request: RawJSON(json.RawMessage(`{"tag":"general"}`))}
}

func TestDriver_RetryWithError(t *testing.T) {
	cfg := &Config{TurnInterval: time.Millisecond, MaxTurns: 1, Personas: []PersonaConfig{{Name: "jana", Card: "a sim test persona"}}}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	brain := &retryBrain{}
	driver.SetBrain(brain)
	driver.Run(context.Background())

	raw, err := os.ReadFile(filepath.Join(world.RunDir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	failed, retried, marked := 0, 0, false
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e struct {
			Kind   string          `json:"kind"`
			Module string          `json:"module"`
			Op     string          `json:"op"`
			Err    string          `json:"err"`
			Detail json.RawMessage `json:"detail"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e.Kind == "act" && e.Module == "post" && e.Op == "rate" && e.Err != "" {
			failed++
		}
		if e.Kind == "act" && e.Module == "post" && e.Op == "feed" {
			retried++
		}
		if e.Kind == "think" && strings.Contains(string(e.Detail), "retry-with-error") {
			marked = true
		}
	}
	if brain.calls != 2 {
		t.Fatalf("brain calls = %d, want 2 (one Decide, one RetryDecide)", brain.calls)
	}
	if failed != 1 {
		t.Fatalf("failed acts = %d, want 1 (the attempt stays in the log)", failed)
	}
	if retried != 1 {
		t.Fatalf("successful retry acts = %d, want 1", retried)
	}
	if !marked {
		t.Fatal("the retry dispatch must carry the retry-with-error marker")
	}
}

// TestBeatActionSeedsFlag: the seeded moderation cascade — a beat
// action files a flag as its named persona, @by: resolves against the
// seed posts, and the log carries the beat marker with the resolved
// request (the audit trail shows the seed, not a model decision).
func TestBeatActionSeedsFlag(t *testing.T) {
	cfg := &Config{
		MaxTurns:     2,
		TurnInterval: time.Millisecond,
		Personas: []PersonaConfig{
			{Name: "tran", Card: "seeder persona"},
			{Name: "benton", Card: "flagger persona"},
		},
		Beats: []Beat{
			{ID: "seed", Post: &BeatPost{Author: "tran", Body: "a community post to be flagged", Tags: []string{"general"}}},
			{ID: "cascade", As: "benton", Action: &ScriptedAction{
				Module: "moderation", Op: "flag",
				Request: RawJSON(json.RawMessage(`{"postId":"@by:tran","namespace":"ugc","value":"off-topic","reason":"test seed"}`)),
			}},
		},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	dir := world.RunDir()
	driver.Run(context.Background())

	raw, err := os.ReadFile(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	flagged := 0
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e struct {
			Kind    string          `json:"kind"`
			Module  string          `json:"module"`
			Op      string          `json:"op"`
			Err     string          `json:"err"`
			Request json.RawMessage `json:"request"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e.Kind == "beat" && e.Module == "moderation" && e.Op == "flag" && e.Err == "" {
			flagged++
			if !strings.Contains(string(e.Request), "ugc") {
				t.Fatalf("beat flag request unresolved: %s", e.Request)
			}
		}
	}
	if flagged != 1 {
		t.Fatalf("seeded flags = %d, want 1", flagged)
	}
}

// TestObserveRendersPendingFlagStock: the sweep's ticket 05 surface,
// post side — a flag in the persona's stock renders into the
// observation with the exact vote targets; the vote instruction in the
// system prompt is actionable only when the stock is visible.
func mustTestSpace(t *testing.T) *ActionSpace {
	t.Helper()
	space, err := BuildActionSpace(moduleRegistered())
	if err != nil {
		t.Fatalf("BuildActionSpace: %v", err)
	}
	return space
}

func TestObserveRendersPendingFlagStock(t *testing.T) {
	cfg := &Config{TurnInterval: time.Millisecond, MaxTurns: 1, Personas: []PersonaConfig{
		{Name: "tran", Card: "poster persona"},
		{Name: "benton", Card: "flagger persona"},
		{Name: "vera", Card: "voter persona"},
	}}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: t.TempDir()})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer ShutdownRun(world, log)
	ctx := context.Background()
	tran, benton, vera := world.Persona("tran"), world.Persona("benton"), world.Persona("vera")
	var created struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if err := tran.ActJSON(ctx, "post", "create", map[string]any{
		"content": "a post worth flagging in this test", "tags": []string{"general"},
	}, &created); err != nil || created.Note.ID == "" {
		t.Fatalf("seed post: %v", err)
	}
	if err := benton.ActJSON(ctx, "moderation", "flag", map[string]any{
		"postId": created.Note.ID, "namespace": "ugc", "value": "off-topic", "reason": "test flag",
	}, nil); err != nil {
		t.Fatalf("seed flag: %v", err)
	}
	brain := &LLMBrain{space: mustTestSpace(t)}
	obs := brain.observe(ctx, vera, driver)
	if !strings.Contains(obs, created.Note.ID) || !strings.Contains(obs, "off-topic") ||
		!strings.Contains(obs, "benton") {
		t.Fatalf("the pending flag stock must render with the vote targets; observation:\n%s", obs)
	}
	_ = vera
	_ = log
}
