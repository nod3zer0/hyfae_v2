// Command relayprobe measures what a cold node would actually get from a set
// of bootstrap relays (user-testing ticket 02).
//
// It exists because the seed list in pkg/v3/network/bootstrap.go is a claim
// about other people's servers, and two of the three hosts it names were
// recently measured as unreachable from a network the developer was on. Such a
// claim cannot be checked from the source file: it needs a REQ for the app's
// OWN kinds, because a public relay that happily serves kind:1 is no evidence
// at all about kind:30007 (ADR 0023's 8801/8802, 8818-8824, 30005-30008,
// 21001-21002 are exactly the ones an operator may not have whitelisted).
//
// So the probe asks three questions per host and answers none of them with a
// guess: does it serve a NIP-11 document, does a websocket open, and does it
// ANSWER a request for the custom kinds (EOSE within the bound, with any
// NOTICE it sent along). It reads only — it publishes nothing to a server
// nobody owns — and it prints one line per relay plus the set's cold cost.
//
// It is a human instrument, run once before changing the seed list, and it is
// NOT something to put in a CI loop: relays rate-limit connections per IP. On
// the run that produced the numbers in bootstrap.go, wss://relay.damus.io
// answered several times, then refused the handshake ("expected handshake
// response status code 101"), answered again after a minute's pause, and refused
// again on the next run. A probe that has been rate-limited measures its own
// polling instead of the relay, and will report a good seed as dead — so space
// the runs out, and re-check a refusal before removing anything over it.
//
// Usage:
//
//	go run ./cmd/relayprobe                     // the compiled-in seed set + candidates
//	go run ./cmd/relayprobe wss://relay.example // a set you name
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// probeKinds are the custom kinds the app's own features live on, one per
// family: an annotation (30007), a wiki revision (30005), a relay-module kind
// (8801) and a pull-path wantlist (30008, network.KindWantList — moved out of
// the ephemeral range by relays-as-trackers ticket 12). A relay that EOSEs
// the whole set accepts the app's shape of traffic; one that NOTICEs or goes
// silent on a subset is telling us which feature would be dead on it.
var probeKinds = []int{30007, 30005, 8801, network.KindWantList}

// controlKind is the kind:1 REQ the custom one is compared against, so "no
// answer" distinguishes a relay that is down or filtered from one that
// answers ordinary notes and refuses our kinds.
const controlKind = 1

// answerBound bounds one REQ. It is deliberately shorter than the network
// layer's 10s query budget: the probe's job is to characterise seeds for a
// human choosing them, and a host that needs more than 6s to EOSE an empty
// result set is not a seed worth cold-starting on.
const answerBound = 6 * time.Second

// dialBound matches network.defaultDialTimeout so what the probe reports is
// what the app would feel, not what a more patient client would.
const dialBound = 3 * time.Second

// candidates are the hosts characterised alongside the compiled-in seeds: the
// project's own live-test relay first (ticket 02's "add our own relay", blocked
// on that host answering at all), then the relays that answered on the last run
// and were still left out of the seed set for a stated reason. Those stay here
// deliberately: the reason a paid or in-memory relay is not a seed is a fact
// about its NIP-11 document, and a document changes. A run that finds
// nostr.wine dropping its payment wall, or nrl.ceskar.xyz finally serving a
// document, is a run worth having made.
//
// Hosts that did not resolve or did not handshake on 2026-10-24
// (mutinywallet, 0xchat, abstergo, current.fyi, satoshidnc, purify.damus,
// nostr1.com, relay.nostr.bg, lnoether.ai, grvstr.jp, plebstr, nostr.lu.ke)
// were dropped from this list rather than kept as a memorial: a probe that
// measures nine dead hosts says nothing about the four live ones faster.
var candidates = []string{
	"wss://nrl.ceskar.xyz",
	"wss://relay.snort.social",
	"wss://nostr.bitcoiner.social",
	"wss://nostr.wine",
	"wss://nostr21.com",
}

// report is one relay's whole answer. It is a struct rather than printed
// inline so the set summary can be computed from the same numbers a human
// reads, instead of from a second measurement pass.
type report struct {
	URL       string
	NIP11     string
	NIP11Name string
	Dial      time.Duration
	DialErr   string
	Control   answer
	Custom    answer

	// noticeMu guards notices, which arrive on go-nostr's read goroutine while
	// a REQ is still outstanding. Reports are held by pointer throughout for
	// the same reason: copying this struct would copy the lock.
	noticeMu sync.Mutex
	notices  []string
}

type answer struct {
	Answered bool
	Events   int
	Latency  time.Duration
	Err      string
}

func (a answer) String() string {
	if !a.Answered {
		if a.Err == "" {
			return "silent"
		}
		return "error(" + a.Err + ")"
	}
	return fmt.Sprintf("answered(%d events, %s)", a.Events, a.Latency.Round(time.Millisecond))
}

func (r *report) addNotice(msg string) {
	r.noticeMu.Lock()
	defer r.noticeMu.Unlock()
	r.notices = append(r.notices, msg)
}

func (r *report) lastNotice() string {
	r.noticeMu.Lock()
	defer r.noticeMu.Unlock()
	if len(r.notices) == 0 {
		return ""
	}
	return r.notices[len(r.notices)-1]
}

func (r *report) allNotices() []string {
	r.noticeMu.Lock()
	defer r.noticeMu.Unlock()
	return append([]string{}, r.notices...)
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: relayprobe [-v] [wss://relay ...]")
		flag.PrintDefaults()
	}
	verbose := flag.Bool("v", false, "print every NOTICE verbatim under its relay's line")
	flag.Parse()

	relays := flag.Args()
	if len(relays) == 0 {
		relays = defaultSet()
	}

	reports := probeAll(relays)
	for _, r := range reports {
		fmt.Println(r.line())
		if *verbose {
			for _, n := range r.allNotices() {
				fmt.Printf("    notice: %s\n", n)
			}
		}
	}
	fmt.Println(coldStartLine(reports))
}

// defaultSet is the compiled-in seed set plus the candidates, deduplicated: a
// run of the bare command characterises the list as it stands AND the hosts
// that might join it, which is the comparison the ticket asks for.
func defaultSet() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, seed := range network.DefaultBootstrapRelays {
		for _, addr := range seed.Addresses {
			if !seen[addr.Addr] {
				seen[addr.Addr] = true
				out = append(out, addr.Addr)
			}
		}
	}
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// probeAll runs every relay concurrently, which is how the app reads its seed
// set since the fan-out was parallelised: the set's cost is its slowest
// member, not the sum, so measuring serially would report a number no user
// ever pays.
func probeAll(relays []string) []*report {
	reports := make([]*report, len(relays))
	var wg sync.WaitGroup
	for i, url := range relays {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reports[i] = probe(url)
		}()
	}
	wg.Wait()
	return reports
}

func probe(url string) *report {
	r := &report{URL: url}
	r.NIP11, r.NIP11Name = fetchNIP11(url)

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), dialBound)
	relay, err := nostr.RelayConnect(ctx, url, nostr.WithNoticeHandler(r.addNotice))
	cancel()
	r.Dial = time.Since(start)
	if err != nil {
		r.DialErr = err.Error()
		return r
	}
	defer relay.Close()

	r.Control = ask(relay, []int{controlKind})
	r.Custom = ask(relay, probeKinds)
	return r
}

// ask sends one REQ and waits for EOSE, counting events on the way. Silence is
// a result, not an error to retry: "never answers" is precisely the property
// the ticket wants recorded about a seed.
func ask(relay *nostr.Relay, kinds []int) answer {
	ctx, cancel := context.WithTimeout(context.Background(), answerBound)
	defer cancel()

	start := time.Now()
	sub, err := relay.Subscribe(ctx, nostr.Filters{{Kinds: kinds, Limit: 5}})
	if err != nil {
		return answer{Err: err.Error()}
	}
	a := answer{}
	for {
		select {
		case _, ok := <-sub.Events:
			if !ok {
				a.Err = "closed before EOSE"
				return a
			}
			a.Events++
		case <-sub.EndOfStoredEvents:
			a.Answered = true
			a.Latency = time.Since(start)
			return a
		case <-ctx.Done():
			a.Err = "no EOSE within " + answerBound.String()
			return a
		}
	}
}

// fetchNIP11 asks for the document NIP-11 defines. It is reported, never
// required: a relay can serve events perfectly and have no document, and the
// ticket's ask is the other way round — a host we OPERATE should carry the
// document before it becomes a seed, so that a support question has an
// operator to name.
func fetchNIP11(url string) (status, name string) {
	https := strings.TrimSuffix(strings.Replace(url, "wss://", "https://", 1), "/") + "/"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, https, nil)
	if err != nil {
		return "error: " + err.Error(), ""
	}
	req.Header.Set("Accept", "application/nostr+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "no document (" + shortErr(err.Error()) + ")", ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Sprintf("http %d", resp.StatusCode), ""
	}
	var doc struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "ok, unparseable document", ""
	}
	return "ok", doc.Name
}

// line is the one-line-per-relay report, ordered so the eye reads the three
// verdicts first and the identifying details after.
func (r *report) line() string {
	out := "relay=" + r.URL
	out += " nip11=" + r.NIP11
	if r.NIP11Name != "" {
		out += " name=" + r.NIP11Name
	}
	if r.DialErr != "" {
		return out + " dial=FAILED(" + shortErr(r.DialErr) + ")"
	}
	out += fmt.Sprintf(" dial=%s", r.Dial.Round(100*time.Millisecond))
	out += " kind1=" + r.Control.String()
	out += " custom=" + r.Custom.String()
	if n := r.lastNotice(); n != "" {
		out += " notice=\"" + shortErr(n) + "\""
	}
	return out
}

// coldStartLine reports the number the ticket asks to be re-quoted: what a
// first read over THIS set costs, taken as the slowest relay that was asked,
// because the fan-out is concurrent (see probeAll).
func coldStartLine(reports []*report) string {
	worst := time.Duration(0)
	answered, silent, dialedOut := 0, 0, 0
	for _, r := range reports {
		if r.DialErr != "" {
			dialedOut++
			// A host that cannot be reached at all still holds the fan-out
			// open for the whole dial bound, in parallel with the relays that
			// work — so it belongs in the worst-case figure exactly as a
			// slow-but-live relay does.
			if dialBound > worst {
				worst = dialBound
			}
			continue
		}
		if !r.Custom.Answered {
			// Reachable but silent on our kinds: it costs the whole answer
			// bound (Latency stays 0 precisely because no EOSE came), and it is
			// the case the ticket says must be REPORTED rather than waited on
			// forever.
			silent++
			if cost := r.Dial + answerBound; cost > worst {
				worst = cost
			}
			continue
		}
		answered++
		if cost := r.Dial + r.Custom.Latency; cost > worst {
			worst = cost
		}
	}
	return fmt.Sprintf("set=%d relays, %d answered the custom kinds, %d reachable but silent on them, %d unreachable; cold read <= %s (concurrent fan-out, so the slowest single relay, not the sum)",
		len(reports), answered, silent, dialedOut, worst.Round(100*time.Millisecond))
}

// shortErr trims a raw library error to something a table row can hold; the
// full text stays available under -v through the notices.
func shortErr(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 120 {
		return s[:120] + "..."
	}
	return s
}
