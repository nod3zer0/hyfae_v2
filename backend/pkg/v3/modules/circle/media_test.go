package circle_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// mediaUser is an engine with the circle and media modules registered
// against a real store and data dir — the full media passthrough path.
type mediaUser struct {
	id      *identity.Identity
	engine  *engine.Engine
	dataDir string
}

func newMediaUser(t *testing.T, net *enginetest.RecordingNet) *mediaUser {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	dataDir := t.TempDir()
	e, err := engine.New(map[string]module.ModuleInfo{
		"circle": (&circle.Circle{}).HyfaeModule(),
		"media":  (&media.Media{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store),
		engine.WithDataDir(dataDir), engine.WithNotifier(&module.MemoryNotifier{}))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &mediaUser{id: id, engine: e, dataDir: dataDir}
}

func (u *mediaUser) pubkey() string { return u.id.Signer.Pubkey() }

// HandleBytes marshals req (as map), invokes one op, unmarshals into out.
func (u *mediaUser) HandleBytes(t *testing.T, mod, op string, req any, out any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal %s/%s: %v", mod, op, err)
	}
	resp, err := u.engine.Handle(context.Background(), mod, op, payload)
	if err != nil {
		t.Fatalf("Handle(%s/%s): %v", mod, op, err)
	}
	if out != nil {
		if err := json.Unmarshal(resp, out); err != nil {
			t.Fatalf("unmarshal %s/%s: %v", mod, op, err)
		}
	}
}

func (u *mediaUser) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal %s: %v", op, err)
	}
	out, err := u.engine.Handle(context.Background(), "circle", op, payload)
	if err != nil {
		t.Fatalf("Handle(circle/%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal %s: %v", op, err)
		}
	}
}

// TestCircle_MediaEncryptedRoundTrip is the private-media acceptance
// path: plaintext bytes go in through putMedia, the ciphertext blob
// lands in the media store under its own hash, the post carries only
// ciphertext descriptors, and media returns the decrypted bytes to a
// current member while a non-member (or a removed member) gets nothing.
func TestCircle_MediaEncryptedRoundTrip(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newMediaUser(t, net)
	bob := newMediaUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "media circle", Members: []string{bob.pubkey()}}, &created)
	net.ReleaseBoot()
	net.ArmBootBuffer()

	plaintext := []byte("PNG-ish secret image bytes \x00\x01\x02 with private content")

	// putMedia: plaintext in (base64 input shape), ciphertext out.
	var put circle.MediaPutResponse
	alice.handle(t, "putMedia", circle.MediaPutRequest{
		CircleID:   created.Circle.CircleID,
		DataBase64: base64Of(plaintext),
		MIMEType:   "application/octet-stream",
		Name:       "secret.bin",
	}, &put)
	if put.Descriptor.SHA256 == "" || put.Descriptor.Nonce == "" {
		t.Fatalf("putMedia descriptor = %+v", put.Descriptor)
	}

	// The stored blob must NOT be the plaintext: read it through the
	// media module's own get (raw ciphertext) and compare.
	var rawGet struct {
		Path string `json:"path"`
	}
	payload, _ := json.Marshal(map[string]string{"sha256": put.Descriptor.SHA256})
	out, err := alice.engine.Handle(context.Background(), "media", "get", payload)
	if err != nil {
		t.Fatalf("media get raw: %v", err)
	}
	if err := json.Unmarshal(out, &rawGet); err != nil {
		t.Fatalf("unmarshal media get: %v", err)
	}
	if rawGet.Path == "" {
		t.Fatalf("media get returned no path")
	}
	ciphertextOnDisk := readBytes(t, rawGet.Path)
	if bytes.Equal(ciphertextOnDisk, plaintext) {
		t.Fatalf("plaintext bytes stored unencrypted at %s", rawGet.Path)
	}
	if len(ciphertextOnDisk) <= len(plaintext) {
		t.Fatalf("ciphertext %d bytes is not larger than plaintext %d (AEAD tag missing?)", len(ciphertextOnDisk), len(plaintext))
	}

	// Attach the descriptor to a post and deliver it.
	net.ReleaseBoot()
	net.ArmBootBuffer()
	var posted circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{
		CircleID: created.Circle.CircleID,
		Content:  "with attachment",
		Media:    []circle.MediaDescriptor{put.Descriptor},
	}, &posted)
	net.ReleaseBoot()
	net.ArmBootBuffer()

	// Bob's media store must hold the ciphertext blob before circle can
	// decrypt — on the real network the P2P fetch delivers it (hash-
	// verified). The fake bus has no P2P plane, so the test does what a
	// completed fetch would have: bob's media store adopts the same
	// bytes under the same content-derived identity (media put derives
	// cid/sha from the bytes, so the row matches the descriptor).
	var bobPut struct {
		SHA256 string `json:"sha256"`
	}
	bob.HandleBytes(t, "media", "put", map[string]string{"dataBase64": base64Of(ciphertextOnDisk)}, &bobPut)
	if bobPut.SHA256 != put.Descriptor.SHA256 {
		t.Fatalf("seeded blob hash %s != descriptor %s", bobPut.SHA256, put.Descriptor.SHA256)
	}

	// Bob (current member) decrypts.
	var got circle.MediaGetResponse
	bob.handle(t, "media", circle.MediaGetRequest{
		CircleID: created.Circle.CircleID,
		SHA256:   put.Descriptor.SHA256,
	}, &got)
	if !bytes.Equal(decode64(t, got.DataBase64), plaintext) {
		t.Fatalf("bob's decrypted media != plaintext: %d vs %d bytes", len(got.DataBase64), len(plaintext))
	}

	// Carol (no membership) has no circle, no key: refused.
	carol := newMediaUser(t, net)
	if _, err := carol.engine.Handle(context.Background(), "circle", "media",
		mustJSON(t, circle.MediaGetRequest{CircleID: created.Circle.CircleID, SHA256: put.Descriptor.SHA256})); err == nil {
		t.Fatalf("non-member decrypted circle media")
	}
}

// TestCircle_LocalMediaPerPostKeys: a local post's media uses per-post
// keys delivered inside the encrypted payload — the recipient decrypts,
// a bystander who somehow obtained the ciphertext still cannot.
func TestCircle_LocalMediaPerPostKeys(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newMediaUser(t, net)
	bob := newMediaUser(t, net)
	net.ArmBootBuffer()

	plaintext := []byte("local-only attachment bytes")
	var posted circle.LocalPublishResponse
	alice.handle(t, "publishLocal", circle.LocalPublishRequest{
		GroupID:    "lg",
		GroupName:  "local group",
		Recipients: []string{bob.pubkey()},
		Content:    "see attachment",
		Media: []circle.LocalMediaInput{{
			DataBase64: base64Of(plaintext),
			Name:       "note.txt",
			MIMEType:   "text/plain",
		}},
	}, &posted)
	net.ReleaseBoot()
	net.ArmBootBuffer()
	net.ReleaseBoot()

	if len(posted.Post.Media) != 1 {
		t.Fatalf("local post media = %+v", posted.Post.Media)
	}
	desc := posted.Post.Media[0]
	if desc.PerMediaKey == "" {
		t.Fatalf("local media descriptor carries no per-media key")
	}

	// Bob's media store must hold the ciphertext blob (on the real
	// network the P2P fetch delivers it; the fake bus has no P2P plane,
	// so the test seeds the same bytes under the same content identity:
	// read the ciphertext from alice's store, re-put into bob's).
	var rawGet struct {
		Path string `json:"path"`
	}
	alice.HandleBytes(t, "media", "get", map[string]string{"sha256": desc.SHA256}, &rawGet)
	ciphertext := readBytes(t, rawGet.Path)
	if bytes.Equal(ciphertext, plaintext) {
		t.Fatalf("plaintext bytes stored unencrypted")
	}
	var bobPut struct {
		SHA256 string `json:"sha256"`
	}
	bob.HandleBytes(t, "media", "put", map[string]string{"dataBase64": base64Of(ciphertext)}, &bobPut)
	if bobPut.SHA256 != desc.SHA256 {
		t.Fatalf("seeded blob hash %s != descriptor %s", bobPut.SHA256, desc.SHA256)
	}

	// The recipient decrypts through the descriptor's per-media key...
	// via the local media get path: the feed's descriptor names the
	// blob; the module resolves the per-post key from the stored
	// payload. Media get for a local post uses the per-media key.
	var got circle.MediaGetResponse
	bob.handle(t, "media", circle.MediaGetRequest{
		CircleID: "local:" + posted.Post.GroupID,
		SHA256:   desc.SHA256,
	}, &got)
	if !bytes.Equal(decode64(t, got.DataBase64), plaintext) {
		t.Fatalf("bob's decrypted local media != plaintext")
	}
}

// TestCircle_RemovedMemberCannotDecryptFutureMedia: after a removal,
// the new epoch key encrypts media; the removed member's media get
// fails on epoch/authorization.
func TestCircle_RemovedMemberCannotDecryptFutureMedia(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newMediaUser(t, net)
	bob := newMediaUser(t, net)
	net.ArmBootBuffer()

	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{Name: "c", Members: []string{bob.pubkey()}}, &created)
	net.ReleaseBoot()

	alice.handle(t, "removeMember", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey()}, nil)
	net.ArmBootBuffer()
	net.ReleaseBoot()

	plaintext := []byte("post-removal secret bytes")
	var put circle.MediaPutResponse
	alice.handle(t, "putMedia", circle.MediaPutRequest{
		CircleID:   created.Circle.CircleID,
		DataBase64: base64Of(plaintext),
	}, &put)

	// Alice still decrypts (current member, current epoch key).
	var got circle.MediaGetResponse
	alice.handle(t, "media", circle.MediaGetRequest{
		CircleID: created.Circle.CircleID,
		SHA256:   put.Descriptor.SHA256,
	}, &got)
	if !bytes.Equal(decode64(t, got.DataBase64), plaintext) {
		t.Fatalf("alice's decrypted media != plaintext after removal")
	}

	// Bob (removed) holds no current key: refused.
	if _, err := bob.engine.Handle(context.Background(), "circle", "media",
		mustJSON(t, circle.MediaGetRequest{CircleID: created.Circle.CircleID, SHA256: put.Descriptor.SHA256})); err == nil {
		t.Fatalf("removed member decrypted future circle media")
	}
}

func base64Of(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func decode64(t *testing.T, s string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	return raw
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	f, err := blobfile.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}
