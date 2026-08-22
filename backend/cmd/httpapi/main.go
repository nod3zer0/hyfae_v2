// Command httpapi is a classic HTTP frontend over the same *engine.Engine that
// the CGo/FFI shim drives. It exists to prove the engine core is transport-neutral:
//
//	POST /api/{module}/{operation}   body=JSON payload   -> module result JSON
//	GET  /api/events                 Server-Sent Events   <- module push events
//
// Note: store.Open uses SetMaxOpenConns(1) + WAL, so all DB access serializes on
// a single connection. That is the real throughput ceiling under concurrent HTTP
// load — not the router or this transport — and is left as a follow-up.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/engine"
)

func main() {
	dataDir := flag.String("data-dir", "", "directory for the SQLite database")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	eng, err := engine.New(engine.Config{DataDir: *dataDir})
	if err != nil {
		log.Fatalf("httpapi: engine init: %v", err)
	}
	defer eng.Shutdown()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/{module}/{operation}", handleRPC(eng))
	mux.HandleFunc("GET /api/events", handleEvents(eng))

	log.Printf("httpapi: listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatalf("httpapi: server: %v", err)
	}
}

// handleRPC maps POST /api/{module}/{operation} to a synchronous engine.Handle.
func handleRPC(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		module := r.PathValue("module")
		operation := r.PathValue("operation")

		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		var payload json.RawMessage
		if len(body) > 0 {
			payload = json.RawMessage(body)
		}

		res, err := eng.Handle(module, operation, payload)
		if err != nil {
			// Unknown module/operation errors are client errors; everything
			// else is treated as a server error.
			status := http.StatusInternalServerError
			if strings.HasPrefix(err.Error(), "unknown module") ||
				strings.Contains(err.Error(), "unknown ") {
				status = http.StatusNotFound
			}
			writeError(w, status, err.Error())
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if res == nil {
			// Command-style op with no body: mirror the FFI "ack".
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		_, _ = w.Write(res)
	}
}

// handleEvents streams engine push events to the client as Server-Sent Events.
func handleEvents(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeError(w, http.StatusInternalServerError, "streaming unsupported")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		// Flush the response head immediately so the client sees the 200 and
		// stream headers on connect, before any event arrives.
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()

		// Buffer events so a slow write doesn't block the engine's fan-out.
		events := make(chan engine.EngineEvent, 64)
		unsubscribe := eng.Subscribe(func(evt engine.EngineEvent) {
			select {
			case events <- evt:
			default: // drop for this slow client rather than block the engine
			}
		})
		defer unsubscribe()

		for {
			select {
			case <-r.Context().Done():
				return
			case evt := <-events:
				data, err := json.Marshal(evt)
				if err != nil {
					continue
				}
				fmt.Fprintf(w, "data: %s\n\n", data)
				flusher.Flush()
			}
		}
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"message": msg},
	})
}
