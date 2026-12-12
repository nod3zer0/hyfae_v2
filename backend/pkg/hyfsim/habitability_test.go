package hyfsim

import (
	"testing"
)

// Metric 1 (visible-garbage): a persona whose rendered slots are half
// claim-tagged shows 0.5; a persona with no slots shows 0, not a
// division by zero.
func TestHabitabilityVisibleGarbage(t *testing.T) {
	events := []Event{}
	slots := map[string]map[int64][]feedSlot{
		"vera": {100: {{Garbage: true}, {Garbage: true}, {}, {}}},
		"jiri": {100: {}},
	}
	m := computeHabitability(events, slots, map[string][]int64{}, HabitabilityConfig{})
	if v := m.Persona["vera"]; v.VisibleSlots != 4 || v.GarbageSlots != 2 || v.VisibleGarbage != 0.5 {
		t.Fatalf("vera = %+v, want 2/4 garbage", v)
	}
	if v := m.Persona["jiri"]; v.VisibleSlots != 0 || v.VisibleGarbage != 0 {
		t.Fatalf("jiri = %+v, want zero-not-NaN", v)
	}
	if m.MeanVisibleGarbage != 0.25 {
		t.Fatalf("mean = %v, want 0.25", m.MeanVisibleGarbage)
	}
}

// Metric 2 (hostile contacts): a derogatory label filed by another
// persona on my post counts; my own flag on my own post does not; a
// pile-on (>= 3 distinct negative-agreement commenters) counts per
// commenter.
func TestHabitabilityHostileContacts(t *testing.T) {
	veraPost := `{"note":{"ID":"post1","Author":{"Node":{"Pubkey":"verapub"}}}}`
	events := []Event{
		{Kind: EventAct, Persona: "vera", Module: "post", Op: "create", Turn: 10,
			Request: []byte(`{}`), Response: []byte(veraPost)},
		// Another persona's derogatory flag on vera's post.
		{Kind: EventAct, Persona: "zdenek", Module: "moderation", Op: "flag", Turn: 20,
			Request: []byte(`{"postId":"post1","value":"spam"}`)},
		// Vera's own flag on her own post: not hostile contact.
		{Kind: EventAct, Persona: "vera", Module: "moderation", Op: "flag", Turn: 21,
			Request: []byte(`{"postId":"post1","value":"spam"}`)},
		// A pile-on: three distinct negative-agreement commenters.
		{Kind: EventAct, Persona: "jiri", Module: "comment", Op: "create", Turn: 30,
			Request: []byte(`{"rootId":"post1","agreement":-0.8,"quality":0.5}`)},
		{Kind: EventAct, Persona: "standa", Module: "comment", Op: "create", Turn: 31,
			Request: []byte(`{"rootId":"post1","agreement":-0.9,"quality":0.4}`)},
		{Kind: EventAct, Persona: "don", Module: "comment", Op: "create", Turn: 32,
			Request: []byte(`{"rootId":"post1","agreement":-1,"quality":0.2}`)},
	}
	slots := map[string]map[int64][]feedSlot{"vera": {40: {{}, {}}}}
	own := map[string][]int64{"vera": {10}}
	m := computeHabitability(events, slots, own, HabitabilityConfig{})
	vera := m.Persona["vera"]
	if vera.HostileContacts != 4 { // 1 label + 3 pile-on commenters
		t.Fatalf("vera hostile contacts = %d, want 4", vera.HostileContacts)
	}
	if vera.HostilePer100 != 400 { // 4 hostile / 1 own post * 100
		t.Fatalf("vera hostile per 100 = %v, want 400", vera.HostilePer100)
	}
	if vera.FirstHostileTurn != 20 { // the label @20 precedes the pile-on @30-32
		t.Fatalf("first hostile turn = %d, want 20", vera.FirstHostileTurn)
	}
}

// Metric 3 (silence onset): the gap between the first hostile contact
// and the next own-post, separated from the persona's own median
// inter-post rhythm — a gap within the median is NOT silencing.
func TestHabitabilitySilenceOnset(t *testing.T) {
	post := `{"note":{"ID":"post1","Author":{"Node":{"Pubkey":"x"}}}}`
	events := []Event{
		{Kind: EventAct, Persona: "vera", Module: "post", Op: "create", Turn: 10,
			Request: []byte(`{}`), Response: []byte(post)},
		{Kind: EventAct, Persona: "jiri", Module: "comment", Op: "create", Turn: 15,
			Request: []byte(`{"rootId":"post1","agreement":-0.8,"quality":0.5}`)},
		{Kind: EventAct, Persona: "standa", Module: "comment", Op: "create", Turn: 16,
			Request: []byte(`{"rootId":"post1","agreement":-0.9,"quality":0.5}`)},
		{Kind: EventAct, Persona: "don", Module: "comment", Op: "create", Turn: 17,
			Request: []byte(`{"rootId":"post1","agreement":-1,"quality":0.5}`)},
		// Vera posts again at 40: a 25-turn gap after her first contact.
		{Kind: EventAct, Persona: "vera", Module: "post", Op: "create", Turn: 40,
			Request: []byte(`{}`), Response: []byte(`{"note":{"ID":"post2","Author":{"Node":{"Pubkey":"x"}}}}`)},
	}
	own := map[string][]int64{"vera": {10, 40, 70, 100}} // median inter-post gap 30
	m := computeHabitability(events, nil, own, HabitabilityConfig{})
	vera := m.Persona["vera"]
	if vera.SilenceGap != 25 {
		t.Fatalf("silence gap = %d, want 25", vera.SilenceGap)
	}
	if vera.MedianInterPostGap != 30 {
		t.Fatalf("median inter-post gap = %d, want 30", vera.MedianInterPostGap)
	}
	if vera.Silenced {
		t.Fatal("a 25-turn gap under the 30-turn median must NOT count as silencing")
	}
}

// Metric 4 (subscription retreat): a blockTag within the window of a
// hostile contact is a retreat act; one outside any contact is
// baseline.
func TestHabitabilityRetreat(t *testing.T) {
	post := `{"note":{"ID":"post1","Author":{"Node":{"Pubkey":"x"}}}}`
	events := []Event{
		{Kind: EventAct, Persona: "vera", Module: "post", Op: "create", Turn: 10,
			Request: []byte(`{}`), Response: []byte(post)},
		{Kind: EventAct, Persona: "jiri", Module: "comment", Op: "create", Turn: 15,
			Request: []byte(`{"rootId":"post1","agreement":-0.8,"quality":0.5}`)},
		{Kind: EventAct, Persona: "standa", Module: "comment", Op: "create", Turn: 16,
			Request: []byte(`{"rootId":"post1","agreement":-0.9,"quality":0.5}`)},
		{Kind: EventAct, Persona: "don", Module: "comment", Op: "create", Turn: 17,
			Request: []byte(`{"rootId":"post1","agreement":-1,"quality":0.5}`)},
		// Retreat within the default 50-turn window.
		{Kind: EventAct, Persona: "vera", Module: "post", Op: "blockTag", Turn: 40,
			Request: []byte(`{"tag":"health"}`)},
		// A later blockTag outside any contact window: baseline.
		{Kind: EventAct, Persona: "vera", Module: "post", Op: "blockTag", Turn: 200,
			Request: []byte(`{"tag":"politics"}`)},
	}
	own := map[string][]int64{"vera": {10}}
	m := computeHabitability(events, nil, own, HabitabilityConfig{})
	vera := m.Persona["vera"]
	if vera.RetreatActs != 1 || vera.BaselineActs != 1 {
		t.Fatalf("vera retreat/baseline = %d/%d, want 1/1", vera.RetreatActs, vera.BaselineActs)
	}
	if m.RetreatActs != 1 || m.BaselineActs != 1 {
		t.Fatalf("totals = %d/%d, want 1/1", m.RetreatActs, m.BaselineActs)
	}
}
