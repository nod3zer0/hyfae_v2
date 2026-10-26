package blobfile

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// blobfile_test.go is the seam's dual specification: no build tags, so
// it runs against the native twin in the normal suite and against the
// js twin under Node (make wasmtest). It asserts only what both twins
// genuinely share — the two documented differences (a js blob is
// visible only after its writer closes; js has no directories) are
// asserted nowhere, so this file passing under js is a statement about
// the browser twin's behavior, not about Node's.

func TestTempWriteCloseReadRoundTrip(t *testing.T) {
	f, err := CreateTemp("", "hyfae-t-*")
	if err != nil {
		t.Fatal(err)
	}
	name := f.Name()
	if !strings.Contains(name, "hyfae-t-") {
		t.Fatalf("temp name %q lost the pattern", name)
	}
	want := []byte("media bytes streaming past one chunk")
	if _, err := f.Write(want); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("read %q, wrote %q", got, want)
	}
	size, err := Stat(name)
	if err != nil || size != int64(len(want)) {
		t.Fatalf("Stat = %d, %v; want %d, nil", size, err, len(want))
	}
	if err := Remove(name); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(name); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Open after Remove: %v, want ErrNotExist", err)
	}
}

func TestOpenMissingIsNotExistOnEveryCall(t *testing.T) {
	gone := t.TempDir() + "/never-written"
	if _, err := Open(gone); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open: %v", err)
	}
	if _, err := Stat(gone); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat: %v", err)
	}
	if _, err := ReadFile(gone); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile: %v", err)
	}
	// evictOverBudget's guard is exactly this error identity.
	if err := Remove(gone); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove: %v", err)
	}
}

func TestCreateTruncatesLikeOsCreate(t *testing.T) {
	path := t.TempDir() + "/final-blob"
	t.Cleanup(func() { _ = Remove(path) })
	if err := WriteFile(path, []byte("the first, longer content")); err != nil {
		t.Fatal(err)
	}
	f, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("short")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "short" {
		t.Fatalf("Create did not truncate: %q", got)
	}
}

func TestReadModeSeeksAndCloses(t *testing.T) {
	path := t.TempDir() + "/seekable"
	t.Cleanup(func() { _ = Remove(path) })
	if err := WriteFile(path, []byte("0123456789")); err != nil {
		t.Fatal(err)
	}
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil {
		t.Fatal(err)
	}
	if string(head) != "0123" {
		t.Fatalf("head = %q", head)
	}
	// OpenServe's exact move: verify pass to EOF, rewind, serve again.
	if _, err := io.Copy(io.Discard, f); err != nil {
		t.Fatal(err)
	}
	if off, err := f.Seek(0, io.SeekStart); err != nil || off != 0 {
		t.Fatalf("Seek(0) = %d, %v", off, err)
	}
	all, err := io.ReadAll(f)
	if err != nil || string(all) != "0123456789" {
		t.Fatalf("after rewind: %q, %v", all, err)
	}
	if size, err := f.Stat(); err != nil || size.Size() != 10 {
		t.Fatalf("f.Stat size = %v, %v", size, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	// drainTransfer defers a Close behind its explicit one: the second
	// must error without panicking (the error is ignored at every call
	// site, like os.File's ErrClosed always has been).
	if err := f.Close(); err == nil {
		t.Fatal("second Close reported success")
	}
}

func TestClosedWriterRefusesWrite(t *testing.T) {
	f, err := CreateTemp("", "hyfae-closed-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Remove(f.Name()) })
	if _, err := f.Write([]byte("late")); err == nil {
		t.Fatal("Write after Close reported success")
	}
	got, err := ReadFile(f.Name())
	if err != nil || len(got) != 0 {
		t.Fatalf("closed empty temp: %q, %v", got, err)
	}
}

func TestMkdirAllAndWriteFileRoundTrip(t *testing.T) {
	dir := t.TempDir() + "/nested/deep"
	if err := MkdirAll(dir); err != nil {
		t.Fatal(err)
	}
	path := dir + "/payload"
	t.Cleanup(func() { _ = Remove(path) })
	if err := WriteFile(path, []byte("x")); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path)
	if err != nil || string(got) != "x" {
		t.Fatalf("round trip: %q, %v", got, err)
	}
}
