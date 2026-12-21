// Command hyfcollect is the collector half of user-testing ticket 08: it
// receives telemetry batches from the test builds, appends them to one JSONL
// file per UTC day, and can summarize a day's file so the daily read is one
// command. No database, no dashboard - the ticket's rule, holding until there
// is traffic that needs more.
//
// The privacy line of the whole ticket is enforced here a second time. The
// client's event struct has no payload field (telemetry_service.dart), and
// this collector re-keys every incoming line through knownFields: a client
// bug, an old build, or a curious tester editing the file cannot push a new
// field through here, because unknown fields are dropped before anything is
// written. The written file is what we would hand to a tester who asks what
// was collected - so it only ever contains fields this list approved.
//
// There is deliberately no access log: Go's net/http logs only handler
// errors, and adding a request log would put tester IP addresses next to the
// install ids, which is the join this ticket exists to prevent.
//
// CORS: the browser tier POSTs from the app's origin to wherever the owner
// hosts this, so /ingest answers OPTIONS and every POST reply carries
// Access-Control-Allow-Origin: *. That is safe *because* of the allowlist:
// this endpoint only ever accepts the fixed event shape and returns counts,
// so any origin on the internet can already learn nothing by POSTing here,
// and no credential or response body worth reading comes back. That settles
// the ticket's "settle CORS before writing client code" question: the client
// may POST cross-origin with a Content-Type header and no credentials.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// maxBatchFlagBytesDefault is 1 MiB: the client's flush is far smaller (its
// own bounded pending buffer caps well below this), so hitting this limit
// means a broken client, which is exactly what the 413 is for.
const maxBatchFlagBytesDefault = 1 << 20

// knownFields is the event allowlist - the server twin of the client's
// TelemetryEvent. Keep the two in step the way protocol fields are kept in
// step; the comment in telemetry_service.dart names this file as its pair.
//
// Nothing in the list can hold content: `screen` is a name the app chose,
// `module`/`op` are op names, `message`/`detail` arrive only on diag events
// and are the capped engine/render texts ticket 07 already vets, `installId`
// is a random id that rotates on account delete and is never the npub.
var knownFields = map[string]bool{
	"v":         true, // event schema version
	"ts":        true, // client's own clock, ISO 8601
	"installId": true,
	"kind":      true, // nav | op | query | diag | boot
	"screen":    true,
	"module":    true,
	"op":        true,
	"result":    true, // ok | engineError | opTimeout | opRefused | opNoData (DiagnosticsKind names)
	"latencyMs": true,
	"rows":      true, // page size of a successful query
	"diagKind":  true,
	"message":   true,
	"detail":    true,
	"health":    true, // closed relay-health schema; graph remains intentionally dropped
	"cohort":    true, // identifiable first-cohort snapshot (owner's named testers)
	// Study stamp fields (user-testing dashboard ticket): the build stamp
	// the make recipe baked in and the platform tier, both optional strings
	// the app adds to every event line for the study cohort breakdown.
	"build": true,
	"tier":  true,
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "listen address for /ingest")
	dir := flag.String("dir", "./telemetry", "directory for events-YYYY-MM-DD.jsonl files")
	maxBatch := flag.Int64("max-batch", maxBatchFlagBytesDefault, "reject request bodies larger than this many bytes")
	summarize := flag.Bool("summarize", false, "print a count summary of -dir's files and exit")
	flag.Parse()

	if *summarize {
		if err := summarizeDir(*dir, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "hyfcollect:", err)
			os.Exit(1)
		}
		return
	}

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "hyfcollect:", err)
		os.Exit(1)
	}
	srv := &http.Server{
		Addr:    *addr,
		Handler: newMux(maxBatchOr(*maxBatch), *dir),
		// A stalled tester browser should not park a goroutine forever;
		// batches are tiny, so these are generous by any real need.
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Fprintf(os.Stderr, "hyfcollect: listening on %s, writing %s\n", *addr, *dir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "hyfcollect:", err)
		os.Exit(1)
	}
}

func maxBatchOr(v int64) int64 {
	if v <= 0 {
		return maxBatchFlagBytesDefault
	}
	return v
}

func newMux(maxBatch int64, dir string) *http.ServeMux {
	mux := http.NewServeMux()
	h := &ingestHandler{maxBatch: maxBatch, dir: dir}
	mux.HandleFunc("/ingest", h.handle)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

type ingestHandler struct {
	maxBatch int64
	// dir is the flag's directory, created by main before serving; tests
	// point it at a temp dir.
	dir string
}

func (h *ingestHandler) handle(w http.ResponseWriter, r *http.Request) {
	// CORS for the browser tier; see the package comment for why * is safe.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	switch r.Method {
	case http.MethodOptions:
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", "POST, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, oversized := readCapped(r, h.maxBatch)
	if oversized {
		http.Error(w, "batch too large", http.StatusRequestEntityTooLarge)
		return
	}

	accepted, rejected, err := appendEvents(h.dir, body, time.Now().UTC())
	if err != nil {
		http.Error(w, "write failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{
		"accepted": accepted,
		"rejected": rejected,
	})
}

// readCapped reads at most max+1 bytes; the caller treats the one-over read
// as "oversized" without trusting Content-Length, which a browser is free to
// omit on a streamed POST.
func readCapped(r *http.Request, max int64) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, max+1))
	if err != nil || int64(len(body)) > max {
		return body, true
	}
	return body, false
}

// appendEvents parses the NDJSON batch, re-keys every line through
// knownFields, stamps receivedAt, and appends the kept lines to the UTC-day
// file. A line that is not a JSON object, or an object whose known keys are
// none, is rejected (counted, not written); one bad line never rejects its
// batch, because a retry of the batch would fail on the same line forever.
func appendEvents(dir string, body []byte, now time.Time) (accepted, rejected int, err error) {
	day := now.Format("2006-01-02")
	path := filepath.Join(dir, "events-"+day+".jsonl")

	out := make([]byte, 0, len(body)+64)
	sc := bufio.NewScanner(strings.NewReader(string(body)))
	// Same cap as the request cap keeps the scanner from failing on a long
	// line it would otherwise reject with its 64 KiB default.
	sc.Buffer(make([]byte, 64*1024), maxBatchFlagBytesDefault)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw map[string]any
		if json.Unmarshal([]byte(line), &raw) != nil {
			rejected++
			continue
		}
		kept := make(map[string]any, len(raw))
		for k, v := range raw {
			if knownFields[k] {
				kept[k] = v
			}
		}
		if len(kept) == 0 {
			rejected++
			continue
		}
		kept["receivedAt"] = now.Format(time.RFC3339)
		encoded, merr := json.Marshal(kept)
		if merr != nil {
			rejected++
			continue
		}
		out = append(out, encoded...)
		out = append(out, '\n')
		accepted++
	}
	if err := sc.Err(); err != nil {
		// A line beyond the buffer cap: count it rejected and finish; the
		// batch shape is the client's, and the client cannot produce this.
		rejected++
	}

	if accepted == 0 {
		return 0, rejected, nil
	}
	f, oerr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if oerr != nil {
		return 0, rejected, oerr
	}
	defer f.Close()
	if _, werr := f.Write(out); werr != nil {
		return 0, rejected, werr
	}
	return accepted, rejected, nil
}

// summarizeDir prints, per file and overall, counts by event kind - and for
// op and diag events, broken out the way the ticket asks to read them (per
// module, per result). One command for the daily look, per the ticket.
func summarizeDir(dir string, w io.Writer) error {
	files, err := filepath.Glob(filepath.Join(dir, "events-*.jsonl"))
	if err != nil { // only bad pattern, impossible for this literal
		return err
	}
	if len(files) == 0 {
		fmt.Fprintf(w, "no event files under %s\n", dir)
		return nil
	}
	sort.Strings(files)

	byKind := map[string]int{}
	byOpResult := map[string]int{}
	byDiagKind := map[string]int{}
	total := 0
	for _, file := range files {
		f, oerr := os.Open(file)
		if oerr != nil {
			return oerr
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), maxBatchFlagBytesDefault)
		for sc.Scan() {
			var ev map[string]any
			if json.Unmarshal(sc.Bytes(), &ev) != nil {
				continue
			}
			total++
			kind, _ := ev["kind"].(string)
			if kind == "" {
				kind = "(none)"
			}
			byKind[kind]++
			switch kind {
			case "op":
				module, _ := ev["module"].(string)
				result, _ := ev["result"].(string)
				byOpResult[module+" "+result]++
			case "diag":
				dk, _ := ev["diagKind"].(string)
				byDiagKind[dk]++
			}
		}
		if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
			f.Close()
			return err
		}
		f.Close()
	}

	fmt.Fprintf(w, "events: %d\n", total)
	for _, section := range []struct {
		title string
		count map[string]int
	}{
		{"by kind", byKind},
		{"op by module+result", byOpResult},
		{"diag by kind", byDiagKind},
	} {
		if len(section.count) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s:\n", section.title)
		keys := make([]string, 0, len(section.count))
		for k := range section.count {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "  %s: %d\n", k, section.count[k])
		}
	}
	return nil
}
