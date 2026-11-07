//go:build !nop2p

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	p2pswarm "nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/swarm"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func TestNativeChunkBridge_RealSQLiteBlockstoreReopened(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "native.db")
	db, err := sqlstore.NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := p2pswarm.NewSQLiteBlockstore(db.P2P(), dir)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 600<<10)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "media-source")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	root, sha, err := blocks.PutFileChunked(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = sqlstore.NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	blocks, err = p2pswarm.NewSQLiteBlockstore(db.P2P(), dir)
	if err != nil {
		t.Fatal(err)
	}
	bridge := mediaChunkBridge{host: &p2pswarm.SwarmHost{BS: blocks}}
	pieces, err := bridge.Plan(ctx, root)
	if err != nil || len(pieces) < 3 {
		t.Fatalf("reopened SQLite plan: %d pieces, %v", len(pieces), err)
	}
	for _, piece := range pieces {
		body, err := bridge.Read(ctx, cid.MustParse(piece.CID))
		if err != nil || !bytes.Equal(body, data[piece.Offset:piece.Offset+piece.Size]) {
			t.Fatalf("native piece %d: %v", piece.Index, err)
		}
	}
	// The WebRTC path accepts converted bytes directly: conversion has no
	// whole-file caller, and each fetch is a short per-leaf frame.
	m := &media.Media{}
	if err := m.Provision(module.Context{DataDir: dir, Store: db}); err != nil {
		t.Fatal(err)
	}
	store := m.Chunks()
	store.SetNative(bridge)
	manifest, err := store.Manifest(ctx, sha, root.String())
	if err != nil || len(manifest.Pieces) != len(pieces) {
		t.Fatalf("media sees native plan: %+v, %v", manifest, err)
	}
	rc, err := store.ReadChunk(ctx, pieces[1])
	if err != nil {
		t.Fatal(err)
	}
	converted, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(converted, data[pieces[1].Offset:pieces[1].Offset+pieces[1].Size]) {
		t.Fatalf("converted leaf %d does not match native SQLite bytes: %v", pieces[1].Index, err)
	}
	if _, err := db.Media().GetBySHA256(ctx, sha); err == nil {
		t.Fatal("native-only test should not have a whole-file media record")
	}
	if _, err := db.P2P().GetBlock(ctx, root.String()); err != nil {
		t.Fatal("existing native block record was not preserved")
	}
	store.Release(ctx, root.String())
	if _, err := db.P2P().GetBlock(ctx, root.String()); err != nil {
		t.Fatal("media LRU must not evict the separately owned native root")
	}
}

func TestNativeOnlySeederServesNewAndLegacyWebRTCClients(t *testing.T) {
	ctx := context.Background()
	nativeDir, dataDir := t.TempDir(), t.TempDir()
	db, err := sqlstore.NewStore(filepath.Join(nativeDir, "native.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	nativeBS, err := p2pswarm.NewSQLiteBlockstore(db.P2P(), nativeDir)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 600<<10)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(nativeDir, "source")
	if err := os.WriteFile(input, data, 0o600); err != nil {
		t.Fatal(err)
	}
	root, sha, err := nativeBS.PutFileChunked(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	seederMedia := &media.Media{}
	if err := seederMedia.Provision(module.Context{DataDir: nativeDir, Store: db}); err != nil {
		t.Fatal(err)
	}
	seederMedia.Chunks().SetNative(mediaChunkBridge{host: &p2pswarm.SwarmHost{BS: nativeBS}})
	if _, err := db.Media().GetBySHA256(ctx, sha); err == nil {
		t.Fatal("native-only seeder has a whole-file media record")
	}
	consumerMedia := &media.Media{}
	if err := consumerMedia.Provision(module.Context{DataDir: dataDir, Store: db}); err != nil {
		t.Fatal(err)
	}

	serverPub, legacyPub := "11", "22"
	serverOut := make(chan rtc.Signal, 256)
	consumerOut, legacyOut := make(chan rtc.Signal, 256), make(chan rtc.Signal, 256)
	cfg := rtc.Config{
		WhoHasWait: time.Second, JitterMax: time.Millisecond,
		ServeTTL: 15 * time.Second, FetchCap: 15 * time.Second,
		FirstByteCap: 5 * time.Second, SwarmWait: 25 * time.Millisecond,
		LoopbackOnlyICE: true, MaxSources: 2,
	}
	sc := cfg
	sc.ChunkStore = seederMedia.Chunks()
	sc.ServeChunks = func(string, int64) bool { return true }
	// Production always installs the whole-file opener, even when there is no
	// matching media row. Its not-found result must still try the verified
	// native block inventory rather than ending the old-client transfer early.
	seeder := rtc.New(sc, func() string { return serverPub }, seederMedia.OpenServe, serverOut)
	cc := cfg
	cc.ChunkStore = consumerMedia.Chunks()
	consumer := rtc.New(cc, func() string { return "33" }, nil, consumerOut)
	legacy := rtc.New(cfg, func() string { return legacyPub }, nil, legacyOut)
	peers := map[string]*rtc.Manager{serverPub: seeder, "33": consumer, legacyPub: legacy}
	for _, out := range []chan rtc.Signal{serverOut, consumerOut, legacyOut} {
		stop := make(chan struct{})
		t.Cleanup(func() { close(stop) })
		go func() {
			for {
				select {
				case s := <-out:
					for _, recipient := range s.To {
						if peer := peers[recipient]; peer != nil {
							peer.Ingest(s)
						}
					}
				case <-stop:
					return
				}
			}
		}()
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	path, err := consumer.Fetch(fetchCtx, sha, root.String(), []string{serverPub})
	if err != nil {
		t.Fatalf("native-only chunk transfer: %v", err)
	}
	got, err := blobfile.ReadFile(path)
	blobfile.Remove(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("new client received wrong bytes: %v", err)
	}
	manifest, err := consumerMedia.Chunks().Manifest(ctx, sha, root.String())
	if err != nil || len(manifest.Pieces) < 3 {
		t.Fatalf("fetched chunks not retained: %+v, %v", manifest, err)
	}

	// Nil ChunkStore selects the old dialect on the requester. The native
	// server answers by streaming the same independently verified leaves as a
	// whole file; no second Dart/blobstore implementation is involved.
	legacyPath, err := legacy.Fetch(fetchCtx, sha, root.String(), []string{serverPub})
	if err != nil {
		t.Fatalf("native-only legacy whole-file transfer: %v", err)
	}
	got, err = blobfile.ReadFile(legacyPath)
	blobfile.Remove(legacyPath)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("legacy client received wrong bytes: %v", err)
	}
}
