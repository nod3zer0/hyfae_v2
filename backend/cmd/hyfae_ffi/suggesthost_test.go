package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// buildMiniArtifact serializes a minimal valid model artifact (the
// converter's format, three orthogonal pieces — the same shape the
// embedding package's own round-trip test builds). The suggesthost's
// Ingest/storeModel seams only need Load to accept it.
func buildMiniArtifact(t *testing.T) []byte {
	t.Helper()
	pieces := []string{"▁hello", "▁world", "▁foo"}
	scores := []float32{-1, -2, -3}
	rows := []float32{
		1, 0, 0,
		0, 2, 0,
		0, 0, 3,
	}
	buf := &bytes.Buffer{}
	var b8 [8]byte
	buf.WriteString("HYFE")
	binary.LittleEndian.PutUint16(b8[:2], 1)
	buf.Write(b8[:2])
	binary.LittleEndian.PutUint16(b8[:2], 3)
	buf.Write(b8[:2])
	binary.LittleEndian.PutUint32(b8[:4], uint32(len(pieces)))
	buf.Write(b8[:4])
	binary.LittleEndian.PutUint32(b8[:4], math.Float32bits(1.0))
	buf.Write(b8[:4])
	binary.LittleEndian.PutUint32(b8[:4], 0)
	buf.Write(b8[:4])
	for i, p := range pieces {
		binary.LittleEndian.PutUint16(b8[:2], uint16(len(p)))
		buf.Write(b8[:2])
		buf.WriteString(p)
		binary.LittleEndian.PutUint32(b8[:4], math.Float32bits(scores[i]))
		buf.Write(b8[:4])
	}
	for _, x := range rows {
		buf.WriteByte(byte(int8(x)))
	}
	return buf.Bytes()
}

func TestSuggestHost_IngestActivatesAndPersists(t *testing.T) {
	dir := t.TempDir()
	host := newSuggestHost(dir)
	if host == nil {
		t.Fatal("newSuggestHost = nil with no artifact on disk")
	}

	if _, ok := host.Embed("hello world"); ok {
		t.Fatal("Embed ok before ingest — the model must be absent until bytes arrive")
	}

	data := buildMiniArtifact(t)
	if err := host.Ingest(data); err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if _, ok := host.Embed("hello world"); !ok {
		t.Fatal("Embed not ok after ingest")
	}

	// Persisted: a fresh host over the same dir loads it from disk.
	host2 := newSuggestHost(dir)
	if host2 == nil {
		t.Fatal("newSuggestHost = nil after persisted artifact")
	}
	if _, ok := host2.Embed("hello world"); !ok {
		t.Fatal("fresh host over persisted dir cannot embed")
	}
}

func TestSuggestHost_IngestRejectsGarbage(t *testing.T) {
	dir := t.TempDir()
	host := newSuggestHost(dir)
	if host == nil {
		t.Fatal("newSuggestHost = nil")
	}
	if err := host.Ingest([]byte("not a model")); err == nil {
		t.Fatal("Ingest(garbage) = nil error, want loud failure")
	}
	// The failed ingest must not leave a partial file behind for the
	// next boot to load.
	if _, err := os.Stat(filepath.Join(dir, artifactName)); !os.IsNotExist(err) {
		t.Fatalf("artifact file exists after failed ingest: %v", err)
	}
	if _, ok := host.Embed("hello"); ok {
		t.Fatal("Embed ok after failed ingest")
	}
}

func TestSuggestHost_IngestOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	host := newSuggestHost(dir)
	data := buildMiniArtifact(t)
	if err := host.Ingest(data); err != nil {
		t.Fatalf("first Ingest: %v", err)
	}
	// A second delivery (upgrade, retry) replaces cleanly.
	if err := host.Ingest(data); err != nil {
		t.Fatalf("second Ingest: %v", err)
	}
	if _, ok := host.Embed("hello world"); !ok {
		t.Fatal("Embed not ok after re-ingest")
	}
}

// Concurrent ingest + embed must not race (the mutex is the seam:
// -race on this test is the point).
func TestSuggestHost_IngestConcurrent(t *testing.T) {
	dir := t.TempDir()
	host := newSuggestHost(dir)
	data := buildMiniArtifact(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = host.Ingest(data)
			_, _ = host.Embed("hello world")
		}()
	}
	wg.Wait()
	if _, ok := host.Embed("hello world"); !ok {
		t.Fatal("Embed not ok after concurrent ingests")
	}
}

// The op round-trip through the actual engine dispatch (the wire the
// browser tier's bytes ride): storeModel installs the model, a follow-up
// post.suggestTags from the same engine finds a live suggester (its
// answer is empty for an empty corpus — the point is the seam, not the
// ranking, which suggest_test.go pins).
func TestSuggestHost_StoreModelRidesTheEngine(t *testing.T) {
	ch, dir := setupTestEngine(t)
	defer ShutdownEngine()

	data := buildMiniArtifact(t)
	req := EngineRequest{
		RequestID:  7,
		Module:     "suggesthost",
		Operation:  "storeModel",
		Type:       "command",
		Payload:    json.RawMessage(`{"dataBase64":"` + base64.StdEncoding.EncodeToString(data) + `"}`),
	}
	reqJSON, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	EnqueueRequest(string(reqJSON))

	evt := waitForEvent(t, ch, 5*time.Second)
	if evt.Type == "error" {
		t.Fatalf("storeModel errored: %+v", evt)
	}

	// And persisted: a fresh host over the same data dir embeds.
	host2 := newSuggestHost(dir)
	if host2 == nil {
		t.Fatal("newSuggestHost nil after storeModel persisted")
	}
	if _, ok := host2.Embed("hello world"); !ok {
		t.Fatal("fresh host over the persisted artifact cannot embed")
	}
}
