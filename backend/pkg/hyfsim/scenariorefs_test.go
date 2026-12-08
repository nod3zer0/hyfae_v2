package hyfsim

import (
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// The @by:/@pk: scripted-reference vocabulary (subjective-logic ticket
// 11): a scripted scenario can only ever name what the run knows by
// NAME (the persona) — never the post id its own earlier turn created
// or the mnemonic-random pubkey. These tests pin the resolution rules:
// newest by default, #N by creation order, unresolvable placeholders
// pass through untouched (the request fails honestly at the engine),
// and a request carrying real ids comes back byte-identical.
func TestResolveScenarioRefs_PostPlaceholders(t *testing.T) {
	world := &World{posts: map[string][]string{
		"art": {"first-post", "second-post"},
	}}
	d := NewDriver(world, &Config{}, nil, nil)

	tests := []struct {
		in   string
		want string
	}{
		// Bare name → the author's newest post, in every ref field.
		{`{"postId":"@by:art","agreement":1}`, `{"postId":"second-post","agreement":1}`},
		{`{"rootId":"@by:art"}`, `{"rootId":"second-post"}`},
		{`{"parentId":"@by:art"}`, `{"parentId":"second-post"}`},
		// #N indexes creation order, 0-based.
		{`{"postId":"@by:art#0"}`, `{"postId":"first-post"}`},
		{`{"postId":"@by:art#1"}`, `{"postId":"second-post"}`},
	}
	for _, tt := range tests {
		got := d.resolveScenarioRefs(json.RawMessage(tt.in))
		assertJSONEqual(t, got, tt.want)
	}
}

func TestResolveScenarioRefs_PassesThrough(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{
		personas: []*Persona{{Name: "art", identity: vid}},
		posts:    map[string][]string{"art": {"a-post"}},
	}
	d := NewDriver(world, &Config{}, nil, nil)

	// Everything here must come back byte-identical: real ids are never
	// touched, an author who never posted leaves the placeholder in
	// place, an out-of-range index too, a placeholder in a non-ref
	// field too, and an unknown persona name likewise. In every case
	// the engine sees the raw request and fails honestly, logged.
	passes := []string{
		`{"postId":"a-real-post-id","agreement":1}`,
		`{"postId":"@by:stranger"}`,
		`{"postId":"@by:art#5"}`,
		`{"content":"@by:art in prose is not a reference"}`,
		`{"person":"@pk:stranger","tags":["science"]}`,
	}
	for _, in := range passes {
		if got := string(d.resolveScenarioRefs(json.RawMessage(in))); got != in {
			t.Errorf("resolveScenarioRefs(%s) = %s, want untouched", in, got)
		}
	}
}

func TestResolveScenarioRefs_PersonPlaceholder(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{personas: []*Persona{{Name: "art", identity: vid}}}
	d := NewDriver(world, &Config{}, nil, nil)

	got := d.resolveScenarioRefs(json.RawMessage(`{"person":"@pk:art","tags":["science"]}`))
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("resolved request is not JSON: %s", got)
	}
	if m["person"] != vid.Signer.Pubkey() {
		t.Fatalf("person = %v, want art's pubkey", m["person"])
	}
	if tags, _ := m["tags"].([]any); len(tags) != 1 {
		t.Fatalf("resolution clobbered the request: %s", got)
	}

	// The labeler field is the one place two vocabularies share a
	// field: the @pk: prefix resolves, a plain name does NOT (that is
	// resolveVoteLabeler's moderation.vote job — a plain "art" here is
	// an honest pass-through, not a fuzzy guess).
	if out := string(d.resolveScenarioRefs(json.RawMessage(`{"labeler":"art"}`))); out != `{"labeler":"art"}` {
		t.Fatalf("plain name in labeler = %s, want untouched", out)
	}
}

func TestParsePostRef(t *testing.T) {
	tests := []struct {
		tail string
		name string
		idx  int
	}{
		{"art", "art", -1},
		{"art#0", "art", 0},
		{"art#3", "art", 3},
		{"art#xyz", "art", -1}, // garbled index → newest, still a reference
		{"art#-1", "art", -1},  // negative indices are not a script word
	}
	for _, tt := range tests {
		name, idx := parsePostRef(tt.tail)
		if name != tt.name || idx != tt.idx {
			t.Errorf("parsePostRef(%q) = (%q, %d), want (%q, %d)", tt.tail, name, idx, tt.name, tt.idx)
		}
	}
}

func TestCreatedPostID(t *testing.T) {
	if id := createdPostID(json.RawMessage(`{"note":{"ID":"pid-1","Content":"x"},"published":true}`)); id != "pid-1" {
		t.Fatalf("createdPostID = %q, want pid-1", id)
	}
	for _, resp := range []string{`{"note":{}}`, `not-json`, `null`} {
		if id := createdPostID(json.RawMessage(resp)); id != "" {
			t.Fatalf("createdPostID(%s) = %q, want empty", resp, id)
		}
	}
}

// assertJSONEqual compares two JSON documents semantically (key order
// in a rewritten request is the encoder's, not the test's).
func assertJSONEqual(t *testing.T, got json.RawMessage, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("rewritten request is not JSON: %s", got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("test's own expectation is not JSON: %s", want)
	}
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Fatalf("resolveScenarioRefs = %s, want %s", gb, wb)
	}
}

func TestResolveScenarioRefs_PubkeysArray(t *testing.T) {
	vid, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	world := &World{
		personas: []*Persona{{Name: "vera", identity: vid}},
		posts:    map[string][]string{},
	}
	d := NewDriver(world, &Config{}, nil, nil)

	// The 6a vouch wiring: a scripted moderation.setVouches's pubkeys
	// array carries @pk: placeholders exactly like post.feed's authors.
	got := d.resolveScenarioRefs(json.RawMessage(`{"pubkeys":["@pk:vera"]}`))
	var parsed struct {
		Pubkeys []string `json:"pubkeys"`
	}
	if err := json.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(parsed.Pubkeys) != 1 || parsed.Pubkeys[0] != vid.Signer.Pubkey() {
		t.Fatalf("pubkeys = %v, want [%s]", parsed.Pubkeys, vid.Signer.Pubkey())
	}
	// Unknown name passes through untouched (fails honestly at the engine).
	if got := string(d.resolveScenarioRefs(json.RawMessage(`{"pubkeys":["@pk:stranger"]}`))); got != `{"pubkeys":["@pk:stranger"]}` {
		t.Errorf("unknown name = %s, want untouched", got)
	}
	// Non-placeholder values stay byte-identical.
	if got := string(d.resolveScenarioRefs(json.RawMessage(`{"pubkeys":["abc123"]}`))); got != `{"pubkeys":["abc123"]}` {
		t.Errorf("real pubkey = %s, want untouched", got)
	}
}
