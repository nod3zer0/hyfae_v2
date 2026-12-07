//go:build !js

package blobfile

import (
	"io"
	"io/fs"
	"os"
	"sync/atomic"
)

// File is an open blob on the native tier: os.File verbatim. Every
// function here delegates without adding policy — the media module's
// semantics (ErrNotExist identities on open/remove, truncate on
// Create, exclusive CreateTemp, PathError details) are whatever os
// does, because that is exactly what the code that calls this package
// has always been tested against.
type File struct{ *os.File }

// tempBase is the directory "" (os.TempDir semantics) resolves to when
// set. SetTempBase wires it to the engine's own data dir: on Android
// Go's os.TempDir() falls back to /data/local/tmp, which the app's UID
// cannot write — every media temp died there with "permission denied"
// (live 2026-11-23) and android media never worked in the app at all.
// The env-var route (Setenv TMPDIR) was tried first and leaked across
// the process's other temp users.
var tempBase atomic.Value // string; empty until SetTempBase

// SetTempBase points ""-dir CreateTemp calls at dir. Call once at
// engine boot, before any op; not concurrency-safe by design.
func SetTempBase(dir string) {
	if dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		tempBase.Store(dir)
	}
}

// CreateTemp creates a temp blob; dir/pattern mean what they mean to
// os.CreateTemp — with "" resolving through the wired temp base.
func CreateTemp(dir, pattern string) (*File, error) {
	if dir == "" {
		if base, ok := tempBase.Load().(string); ok && base != "" {
			dir = base
		}
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return &File{f}, nil
}

// Create creates or truncates the blob at path.
func Create(path string) (*File, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return &File{f}, nil
}

// Open opens the blob at path for reading (and seeking).
func Open(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &File{f}, nil
}

// Remove deletes the blob; a missing blob yields an error matching
// fs.ErrNotExist, like os.Remove.
func Remove(path string) error { return os.Remove(path) }

// Stat returns the blob's size in bytes.
func Stat(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// MkdirAll ensures a blob directory exists (meaningful only here).
func MkdirAll(path string) error { return os.MkdirAll(path, 0o755) }

// DirEntry is one immediate child of a blob directory. The browser twin
// synthesizes the same view from its path-keyed in-memory namespace.
type DirEntry struct {
	Name string
	Dir  bool
}

func (e DirEntry) IsDir() bool { return e.Dir }

// ReadDir lists the immediate children of path. It deliberately returns
// metadata only; chunk reads still go through ReadFile in either tier.
func ReadDir(path string) ([]DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]DirEntry, len(entries))
	for i, entry := range entries {
		out[i] = DirEntry{Name: entry.Name(), Dir: entry.IsDir()}
	}
	return out, nil
}

// ReadFile returns the whole blob at path.
func ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// IsVolatilePath is always false on the native tier: every path here
// names a real file on durable storage, whose absence IS corruption
// and the corrupt-row posture applies unmodified. The js twin answers
// true for its in-memory keys — media's pinned-row rule reads this
// instead of importing build tags.
func IsVolatilePath(path string) bool { return false }

// WriteFile writes data as the whole content of the blob at path.
func WriteFile(path string, data []byte) error { return os.WriteFile(path, data, 0o644) }

// ensure the read-seek-close shape the serve path relies on holds.
var _ interface {
	io.ReadWriteSeeker
	io.Closer
	Name() string
	Stat() (fs.FileInfo, error)
} = (*File)(nil)
