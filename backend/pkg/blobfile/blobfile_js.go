//go:build js

package blobfile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The js twin is the browser tier's file plane: same path strings the
// native code derives (store paths, temp patterns, GetResponse.Path),
// but naming bytes held in this tab's memory instead of on a disk the
// browser never gave Go. It exists because js/wasm syscall answers
// every fs call with ENOSYS in a browser — without this twin no media
// source can be reached at all, since handleGet verifies every fetch
// by opening a path that cannot exist.
//
// The one semantic no os.File has (and every caller here tolerates): a
// written blob becomes visible to Open/Stat only at Close, and an
// Open of a path never written is a plain not-exist. Nothing in the
// media plane reads a temp blob before its writer closed it — the walk
// is strictly write → close → verify → adopt → remove — so this is
// invisible where it matters and honest where it doesn't: in a browser
// a blob lives exactly as long as the tab, and the module's own
// corrupt-row self-heal turns the post-reload dead pointer into a
// silent re-fetch (see blobfile.go's package doc).

// store holds every closed blob, keyed by path.
var store = struct {
	sync.Mutex
	blobs map[string][]byte
}{blobs: map[string][]byte{}}

// File is an open blob. Write-mode files (CreateTemp/Create) buffer
// privately and register their bytes at Close; read-mode files (Open)
// are a cursor over the stored snapshot and share it — a blob is never
// mutated while open, because adoption always copies into a new key.
type File struct {
	name string
	mu   sync.Mutex
	w    []byte // write mode
	r    []byte // read mode
	off  int64
	done bool // closed
}

// CreateTemp makes a temp blob. dir is ignored — a browser has no
// temp dirs — the pattern (its "*" if present) names the blob.
func CreateTemp(dir, pattern string) (*File, error) {
	sum := make([]byte, 6)
	if _, err := rand.Read(sum); err != nil {
		return nil, err
	}
	name := strings.ReplaceAll(pattern, "*", hex.EncodeToString(sum))
	if name == pattern {
		name += hex.EncodeToString(sum)
	}
	return &File{name: memRoot + "/" + name}, nil
}

// The reload test's volatile path shape (browser_reload_js_test.go):
// temp keys name this root; store keys may name anything.
const memRoot = "/hyfae-mem"

// Create registers (at Close) under exactly the path given — the
// store's content-addressed path is decided by the caller's filename
// discipline, not here. An existing blob under path is replaced,
// matching os.Create's truncate.
func Create(path string) (*File, error) { return &File{name: path}, nil }

// Open opens a closed blob for reading. A path never written (or
// already removed, or left by a previous tab session) is ErrNotExist.
func Open(path string) (*File, error) {
	store.Lock()
	b, ok := store.blobs[path]
	store.Unlock()
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return &File{name: path, r: b}, nil
}

// Remove forgets a blob; a missing one errors like os.Remove's.
func Remove(path string) error {
	store.Lock()
	defer store.Unlock()
	if _, ok := store.blobs[path]; !ok {
		return &fs.PathError{Op: "remove", Path: path, Err: fs.ErrNotExist}
	}
	delete(store.blobs, path)
	return nil
}

// Stat reports a closed blob's size.
func Stat(path string) (int64, error) {
	store.Lock()
	defer store.Unlock()
	b, ok := store.blobs[path]
	if !ok {
		return 0, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}
	return int64(len(b)), nil
}

// MkdirAll is a no-op: a memory namespace has no directories, and
// storeBlob's path is a key, not a placement.
func MkdirAll(path string) error { return nil }

// Directory entries are derived from stored path keys; a memory namespace
// does not need separately materialized directories.
type DirEntry struct {
	Name string
	Dir  bool
}

func (e DirEntry) IsDir() bool { return e.Dir }

// ReadDir lists immediate virtual children. The native twin returns the same
// small directory shape from os.ReadDir.
func ReadDir(path string) ([]DirEntry, error) {
	prefix := filepath.Clean(path) + string(filepath.Separator)
	store.Lock()
	defer store.Unlock()
	seen := map[string]bool{}
	var out []DirEntry
	for name := range store.blobs {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := strings.TrimPrefix(name, prefix)
		child, rest, directory := strings.Cut(rest, string(filepath.Separator))
		if directory && rest == "" {
			continue
		}
		if !seen[child] {
			seen[child] = true
			out = append(out, DirEntry{Name: child, Dir: directory})
		}
	}
	return out, nil
}

// ReadFile returns a closed blob's bytes.
func ReadFile(path string) ([]byte, error) {
	f, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := make([]byte, len(f.r))
	copy(out, f.r)
	return out, nil
}

// WriteFile registers data as path's whole content.
func WriteFile(path string, data []byte) error {
	f, err := Create(path)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Close()
}

// Name is the path this file was created or opened under.
func (f *File) Name() string { return f.name }

// Write appends to a write-mode file's buffer.
func (f *File) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return 0, &fs.PathError{Op: "write", Path: f.name, Err: fs.ErrClosed}
	}
	if f.r != nil {
		return 0, &fs.PathError{Op: "write", Path: f.name, Err: errors.New("blobfile: read-only file")}
	}
	f.w = append(f.w, p...)
	return len(p), nil
}

// Read serves from a read-mode file's snapshot.
func (f *File) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return 0, &fs.PathError{Op: "read", Path: f.name, Err: fs.ErrClosed}
	}
	if f.r == nil {
		return 0, &fs.PathError{Op: "read", Path: f.name, Err: errors.New("blobfile: not open for reading")}
	}
	if f.off >= int64(len(f.r)) {
		return 0, io.EOF
	}
	n := copy(p, f.r[f.off:])
	f.off += int64(n)
	return n, nil
}

// Seek moves the read cursor (OpenServe rewinds after its verify pass
// exactly as it does on a real file).
func (f *File) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return 0, &fs.PathError{Op: "seek", Path: f.name, Err: fs.ErrClosed}
	}
	var abs int64
	switch whence {
	case 0:
		abs = offset
	case 1:
		abs = f.off + offset
	case 2:
		abs = int64(len(f.r)) + offset
	default:
		return 0, errors.New("blobfile: invalid whence")
	}
	if abs < 0 {
		return 0, &fs.PathError{Op: "seek", Path: f.name, Err: fs.ErrInvalid}
	}
	f.off = abs
	return abs, nil
}

// Close finishes a writer (registering its bytes under Name, a copy —
// the caller may reuse nothing it wrote) or releases a reader. A
// second Close reports ErrClosed like os.File's; callers that defer
// one behind an explicit close already ignore it.
func (f *File) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return &fs.PathError{Op: "close", Path: f.name, Err: fs.ErrClosed}
	}
	f.done = true
	if f.r == nil {
		b := make([]byte, len(f.w))
		copy(b, f.w)
		store.Lock()
		store.blobs[f.name] = b
		store.Unlock()
	}
	return nil
}

// Stat reports this file's own size (handlePut/adoptBlob take the
// length from it, the way they take it from an *os.File's Stat).
func (f *File) Stat() (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done && f.r == nil {
		return nil, &fs.PathError{Op: "stat", Path: f.name, Err: fs.ErrClosed}
	}
	n := int64(len(f.r))
	if f.r == nil {
		n = int64(len(f.w))
	}
	return memInfo{name: filepath.Base(f.name), size: n}, nil
}

// memInfo is the fs.FileInfo the file's Stat reports — callers read
// Size and nothing else (verifyPath's gate is the hash, not the disk).
type memInfo struct {
	name string
	size int64
}

func (m memInfo) Name() string       { return m.name }
func (m memInfo) Size() int64        { return m.size }
func (m memInfo) Mode() fs.FileMode  { return 0 }
func (m memInfo) ModTime() time.Time { return time.Time{} }
func (m memInfo) IsDir() bool        { return false }
func (m memInfo) Sys() any           { return nil }

// SetTempBase is the native tier's seam; the js twin's temps are
// in-memory keyed by path (the browser never gives Go a filesystem),
// so there is no base to point anywhere.
func SetTempBase(dir string) {}

// IsVolatilePath reports whether path names a blob the js twin keeps
// in this process's memory rather than any durable storage. Media's
// pinned-row rule reads it: a row whose bytes died with the last tab
// is an index the reload outlives, never a corrupt file.
//
// Every path is volatile here. The twin answers open/stat/read for ANY
// path from one process-lifetime map — store rows included, however
// durable their /opfs-prefixed keys look — and nothing blobfile serves
// on this tier outlives the tab (OPFS sync handles belong to the
// sqlite VFS; the recorded follow-up to back blob files with OPFS has
// not landed). A path-prefix test was tried first and deleted real
// pinned rows: storeBlob keys under dataDir/media/<cid>, not the temp
// root, so the prefix matched only what no production writer writes.
func IsVolatilePath(path string) bool {
	return true
}
