// Package media_test: put-by-bytes (live-app fixes issue 08). The
// browser tier hands the engine base64, not a path, and the op's
// promise is that the two inputs are ONE upload with two doors — the
// error cases are caller bugs and have to answer with names, not with
// partial stores.
package media_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

// handlePutErr drives the op without the harness helper so the expected
// failures reach the test as errors instead of t.Fatal.
func handlePutErr(t *testing.T, u *user, req media.PutRequest) error {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	_, err = u.engine.Handle(context.Background(), "media", "put", payload)
	return err
}

// TestMedia_PutBytesDerivesTheSameIdentity proves the tier split stops
// at the input field: the same bytes arriving base64 and arriving as a
// file path come out under the same CID and sha256, pinned, with the
// original bytes on disk.
func TestMedia_PutBytesDerivesTheSameIdentity(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	fx := newFixture(t, "hello from a browser picker")

	var byBytes media.PutResponse
	alice.handle(t, "put", media.PutRequest{DataBase64: base64.StdEncoding.EncodeToString(fx.Bytes)}, &byBytes)
	var byPath media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "src.bin", fx.Bytes)}, &byPath)

	if byBytes.SHA256 != fx.SHA256 {
		t.Fatalf("put-by-bytes sha256 = %s, want the content's own %s", byBytes.SHA256, fx.SHA256)
	}
	if byBytes.CID != byPath.CID || byBytes.SHA256 != byPath.SHA256 {
		t.Fatalf("identity changed with the input field: bytes %s/%s vs path %s/%s",
			byBytes.CID, byBytes.SHA256, byPath.CID, byPath.SHA256)
	}

	blob, err := alice.store.Media().Get(context.Background(), byBytes.CID)
	if err != nil {
		t.Fatalf("blob not in store: %v", err)
	}
	if !blob.Pinned {
		t.Fatal("a wasm upload is as mine to keep as a desktop one")
	}
}

// TestMedia_PutRequiresExactlyOneInput pins the caller errors: both
// fields set and both fields empty answer with the same named rule, and
// a malformed base64 payload names the decode failure and stores
// nothing.
func TestMedia_PutRequiresExactlyOneInput(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)

	cases := []struct {
		name string
		req  media.PutRequest
		want string
	}{
		{"both set", media.PutRequest{FilePath: "x", DataBase64: base64.StdEncoding.EncodeToString([]byte("x"))}, "exactly one of filePath and dataBase64"},
		{"neither set", media.PutRequest{}, "exactly one of filePath and dataBase64"},
		{"bad base64", media.PutRequest{DataBase64: "!!! not base64 !!!"}, "dataBase64 is not valid base64"},
	}
	for _, tc := range cases {
		err := handlePutErr(t, alice, tc.req)
		if err == nil {
			t.Fatalf("%s: put succeeded, want an error naming %q", tc.name, tc.want)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: error = %q, want it to name %q", tc.name, err, tc.want)
		}
	}

	// The failure is honest: no partial store after any of the three.
	var stats media.StatsResponse
	alice.handle(t, "stats", media.StatsRequest{}, &stats)
	if stats.PinnedCount != 0 || stats.CacheCount != 0 {
		t.Fatalf("failed puts left rows behind: %+v", stats)
	}
}
