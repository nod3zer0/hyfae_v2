// Command nodedrv drives one live Hyfae engine against the real seeded
// relays for the relay-run test harness (2026-11-22 session): boot an
// account in a scratch datadir, then run scripted steps — publish, feed
// polling, follow, name search, media put/get — printing one line per
// step result so the harness can assert on them.
//
// One engine per process (the ffi package's globals are process-wide);
// two nodes = two processes with separate -dir values.
//go:build nodedrv

// The relay-run harness driver, compiled INTO the ffi package with
// -tags nodedrv: the engine's dispatch globals are package-private, so
// the driver must live here to drive them. The default build (c-shared)
// never sees this file.

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type pending struct {
	ch chan []byte
}

type driver struct {
	mu      sync.Mutex
	nextID  int
	waiting map[int]*pending
	events  chan []byte
}

func newDriver() *driver {
	d := &driver{waiting: map[int]*pending{}, events: make(chan []byte, 4096)}
	return d
}

func (d *driver) sink(b []byte) {
	var evt struct {
		Type      string          `json:"type"`
		RequestID int             `json:"requestId"`
		Payload   json.RawMessage `json:"payload"`
		Module    string          `json:"module"`
		Operation string          `json:"operation"`
	}
	if json.Unmarshal(b, &evt) != nil {
		return
	}
	d.mu.Lock()
	if p, ok := d.waiting[evt.RequestID]; ok {
		delete(d.waiting, evt.RequestID)
		d.mu.Unlock()
		p.ch <- b
		return
	}
	d.mu.Unlock()
	select {
	case d.events <- b:
	default:
	}
}

// call runs one op and returns the result payload (or an error).
func (d *driver) call(module, op string, payload any, timeout time.Duration) (json.RawMessage, error) {
	d.mu.Lock()
	d.nextID++
	id := d.nextID
	p := &pending{ch: make(chan []byte, 1)}
	d.waiting[id] = p
	d.mu.Unlock()

	req := map[string]any{
		"requestId": id, "module": module, "operation": op, "type": "query",
	}
	if payload != nil {
		b, _ := json.Marshal(payload)
		req["payload"] = json.RawMessage(b)
	}
	raw, _ := json.Marshal(req)
	if !EnqueueRequest(string(raw)) {
		return nil, fmt.Errorf("queue refused")
	}
	select {
	case b := <-p.ch:
		var evt struct {
			Payload json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(b, &evt) != nil {
			return nil, fmt.Errorf("bad result event")
		}
		return evt.Payload, nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("timeout after %s", timeout)
	}
}

func main() {
	// The driver is the profiling harness: a CPU/heap profile endpoint on
	// loopback answers the "where do the resources go" questions without
	// touching the product binary.
	go func() { _ = http.ListenAndServe("127.0.0.1:6060", nil) }()
	dir := flag.String("dir", "", "datadir (scratch)")
	script := flag.String("script", "", "semicolon-separated steps")
	flag.Parse()

	if *dir == "" || *script == "" {
		log.Fatal("usage: nodedrv -dir <datadir> -script <steps>")
	}
	abs, _ := filepath.Abs(*dir)
	if err := os.MkdirAll(abs, 0o755); err != nil {
		log.Fatal(err)
	}
	state := map[string]string{}
	statePath := filepath.Join(abs, "nodedrv-state.json")
	if b, err := os.ReadFile(statePath); err == nil {
		json.Unmarshal(b, &state)
	}

	d := newDriver()
	SetEventSink(d.sink)

	cfg := map[string]any{
		"dataDir":      abs,
		"identityMode": "local",
		"password":     "relayrun-pass",
	}
	if pk, ok := state["pubkey"]; ok {
		cfg["accountPubkey"] = pk
	} else {
		cfg["createAccount"] = true
	}
	cb, _ := json.Marshal(cfg)
	if err := InitEngine(string(cb)); err != nil {
		log.Fatalf("init: %v", err)
	}
	defer ShutdownEngine()

	// Capture the identity immediately: every step that names this node
	// (state.json for the paired node's follow) reads it from here.
	if payload, err := d.call("identity", "whoami", nil, 15*time.Second); err == nil {
		var who struct {
			Pubkey string `json:"pubkey"`
		}
		if json.Unmarshal(payload, &who) == nil && who.Pubkey != "" {
			state["pubkey"] = who.Pubkey
		}
	}

	for _, step := range strings.Split(*script, ";") {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		runStep(d, step, state, abs)
		if b, err := json.Marshal(state); err == nil {
			os.WriteFile(statePath, b, 0o644)
		}
	}
}

func runStep(d *driver, step string, state map[string]string, abs string) {
	parts := strings.SplitN(step, " ", 2)
	name := parts[0]
	arg := ""
	if len(parts) > 1 {
		arg = strings.TrimSpace(parts[1])
	}
	switch name {
	case "whoami":
		payload, err := d.call("identity", "whoami", nil, 10*time.Second)
		out(err, payload)
	case "sleep":
		var secs float64
		fmt.Sscanf(arg, "%f", &secs)
		time.Sleep(time.Duration(secs * float64(time.Second)))
		fmt.Printf("OK slept %s\n", arg)
	case "setname":
		payload, err := d.call("profile", "set", map[string]any{"name": arg}, 15*time.Second)
		out(err, payload)
	case "say":
		// say <tag>:<text>
		kv := strings.SplitN(arg, ":", 2)
		payload, err := d.call("post", "create", map[string]any{
			"content": kv[1], "tags": []string{kv[0]},
		}, 20*time.Second)
		out(err, payload)
	case "follow":
		payload, err := d.call("follow", "add", map[string]any{"pubkey": arg}, 20*time.Second)
		out(err, payload)
	case "follows":
		payload, err := d.call("follow", "list", nil, 10*time.Second)
		out(err, payload)
	case "feed":
		payload, err := d.call("post", "feed", map[string]any{}, 15*time.Second)
		out(err, payload)
	case "waitpost":
		// waitpost <tag> <substring> <timeout-s>: poll post.feed until a
		// post in the tag feed contains the substring.
		kv := strings.SplitN(arg, " ", 3)
		if len(kv) < 3 {
			fmt.Println("FAIL waitpost needs tag substring timeout")
			return
		}
		deadline := time.Now().Add(time.Duration(atof(kv[2])) * time.Second)
		for time.Now().Before(deadline) {
			payload, err := d.call("post", "feed", map[string]any{}, 15*time.Second)
			if err == nil {
				var resp struct {
					Posts []struct {
						ID      string `json:"id"`
						Content string `json:"content"`
						Author  string `json:"author"`
					} `json:"posts"`
				}
				if json.Unmarshal(payload, &resp) == nil {
					for _, p := range resp.Posts {
						if strings.Contains(p.Content, kv[1]) {
							fmt.Printf("OK found %s in feed id=%s author=%s\n", kv[1], p.ID, short(p.Author))
							return
						}
					}
				}
			}
			time.Sleep(2 * time.Second)
		}
		fmt.Printf("FAIL waitpost %s not seen in %ss\n", kv[1], kv[2])
	case "search":
		// search <name> <timeout-s>: broadcast the name-search want, then
		// poll search.query people until the name appears (the fix's
		// contract: the answered profile ingests into the nodes table).
		kv := strings.SplitN(arg, " ", 2)
		timeout := "30"
		if len(kv) > 1 {
			timeout = kv[1]
		}
		if _, err := d.call("rendezvous", "wantlist.broadcast", map[string]any{
			"type": "name-search", "query": kv[0],
		}, 15*time.Second); err != nil {
			fmt.Printf("FAIL search broadcast: %v\n", err)
			return
		}
		deadline := time.Now().Add(time.Duration(atof(timeout)) * time.Second)
		for time.Now().Before(deadline) {
			payload, err := d.call("search", "query", map[string]any{
				"query": kv[0], "scopes": []string{"people"}, "limit": 20,
			}, 15*time.Second)
			if err == nil {
				var resp struct {
					People []struct {
						Pubkey string `json:"pubkey"`
						Name   string `json:"name"`
					} `json:"people"`
				}
				if json.Unmarshal(payload, &resp) == nil {
					for _, p := range resp.People {
						if strings.Contains(strings.ToLower(p.Name), strings.ToLower(kv[0])) {
							fmt.Printf("OK search hit %s pubkey=%s\n", p.Name, short(p.Pubkey))
							return
						}
					}
				}
			}
			time.Sleep(3 * time.Second)
		}
		fmt.Printf("FAIL search %s not resolved in %ss\n", kv[0], timeout)
	case "has":
		// has <id>: does this node's store hold the note?
		if _, err := d.call("post", "get", map[string]any{"id": arg}, 15*time.Second); err != nil {
			fmt.Printf("FAIL has %s: %v\n", short(arg), err)
			return
		}
		fmt.Printf("OK has %s held=true\n", short(arg))
	case "media-up":
		payload, err := d.call("media", "put", map[string]any{"filePath": arg}, 60*time.Second)
		out(err, payload)
	case "media-get":
		// media-get <sha256> <author> <timeout-s> — the author is the
		// strongest holder hint; without it a cold view asks nobody.
		kv := strings.SplitN(arg, " ", 3)
		deadline := time.Now().Add(time.Duration(atof(kv[2])) * time.Second)
		for time.Now().Before(deadline) {
			payload, err := d.call("media", "get", map[string]any{"sha256": kv[0], "author": kv[1]}, 70*time.Second)
			if err == nil && payload != nil {
				var resp struct {
					Path   string `json:"path"`
					Source string `json:"source"`
				}
				json.Unmarshal(payload, &resp)
				if resp.Path != "" {
					fmt.Printf("OK media %s via %s path=%s\n", short(kv[0]), resp.Source, filepath.Base(resp.Path))
					return
				}
			}
			time.Sleep(3 * time.Second)
		}
		fmt.Printf("FAIL media %s unresolved in %ss\n", short(kv[0]), kv[1])
	case "followstate":
		// followstate <nodedir>: follow the pubkey in that node's
		// nodedrv-state.json — the paired node's identity, whoever it is
		// this run.
		b, err := os.ReadFile(filepath.Join(arg, "nodedrv-state.json"))
		if err != nil {
			fmt.Printf("FAIL followstate read: %v\n", err)
			return
		}
		var st map[string]string
		if json.Unmarshal(b, &st) != nil || st["pubkey"] == "" {
			fmt.Println("FAIL followstate: no pubkey in state")
			return
		}
		runStep(d, "follow "+st["pubkey"], state, abs)
	default:
		fmt.Printf("FAIL unknown step %q\n", name)
	}
}

func atof(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func out(err error, payload json.RawMessage) {
	if err != nil {
		fmt.Printf("FAIL %v\n", err)
		return
	}
	fmt.Printf("OK %s\n", string(payload))
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
