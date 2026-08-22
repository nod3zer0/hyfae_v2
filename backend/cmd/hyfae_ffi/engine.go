package main

import (
	"encoding/json"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/engine"
)

// This file is transport glue over *engine.Engine. All backend state and
// dispatch now live in pkg/engine; the C ABI is inherently a process singleton,
// so keeping one package-level engine instance here is fine — the singleton is
// the shim, not the core.

// EngineRequest/EngineEvent are re-exported aliases so the rest of the FFI shim
// (and its tests) keep using the same names.
type EngineRequest = engine.EngineRequest
type EngineEvent = engine.EngineEvent

var eng *engine.Engine
var reqQueue chan string
var done chan struct{}

// eventSink delivers serialized events. In production main.go sets this to the
// CGo callback path; tests replace it with a channel-based collector.
var eventSink func([]byte)

func InitEngine(configJSON string) {
	var config struct {
		DataDir string `json:"dataDir"`
	}
	_ = json.Unmarshal([]byte(configJSON), &config)

	e, err := engine.New(engine.Config{DataDir: config.DataDir})
	if err != nil {
		log.Fatalf("Failed to initialize engine: %v\n", err)
	}
	eng = e

	reqQueue = make(chan string, 100)
	done = make(chan struct{})

	// Forward module-initiated push events to the frontend.
	eng.Subscribe(func(evt EngineEvent) {
		if evtBytes, err := json.Marshal(evt); err == nil {
			sinkEvent(evtBytes)
		}
	})

	go eventLoop()
}

func EnqueueRequest(reqJSON string) {
	if reqQueue != nil {
		select {
		case reqQueue <- reqJSON:
		default:
			log.Println("Request queue full, dropping request")
		}
	}
}

func ShutdownEngine() {
	if done != nil {
		close(done)
	}
	if eng != nil {
		eng.Shutdown()
	}
}

func eventLoop() {
	for {
		select {
		case <-done:
			return
		case reqRaw := <-reqQueue:
			var req EngineRequest
			if err := json.Unmarshal([]byte(reqRaw), &req); err != nil {
				log.Printf("Failed to parse request: %v\n", err)
				continue
			}

			go handleRequest(req)
		}
	}
}

// handleRequest dispatches one request and emits the FFI-specific
// result/ack/error correlation event keyed by RequestID.
func handleRequest(req EngineRequest) {
	respPayload, err := eng.Handle(req.Module, req.Operation, req.Payload)

	if err != nil {
		emitError(req, err.Error())
		return
	}

	if respPayload != nil {
		evt := EngineEvent{
			Type:      "result",
			Module:    req.Module,
			Operation: req.Operation,
			RequestID: req.RequestID,
			Payload:   respPayload,
		}

		if evtBytes, err := json.Marshal(evt); err == nil {
			sinkEvent(evtBytes)
		} else {
			emitError(req, "Failed to encode response JSON")
		}
	} else if req.Type == "command" {
		evt := EngineEvent{
			Type:      "ack",
			Module:    req.Module,
			Operation: req.Operation,
			RequestID: req.RequestID,
		}
		evtBytes, _ := json.Marshal(evt)
		sinkEvent(evtBytes)
	}
}

func sinkEvent(jsonBytes []byte) {
	if eventSink != nil {
		eventSink(jsonBytes)
	}
}

func emitError(req EngineRequest, msg string) {
	errPayload, _ := json.Marshal(map[string]string{"message": msg})
	evt := EngineEvent{
		Type:      "error",
		Module:    req.Module,
		Operation: req.Operation,
		RequestID: req.RequestID,
		Payload:   errPayload,
	}
	evtBytes, _ := json.Marshal(evt)
	sinkEvent(evtBytes)
}
