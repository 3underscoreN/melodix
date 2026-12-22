package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/keshon/datastore"
	"github.com/rs/zerolog"
)

func newTestStorage(t *testing.T) *Storage {
	t.Helper()
	s, err := NewStorage(t.TempDir(), zerolog.Nop())
	if err != nil {
		t.Fatalf("NewStorage: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// The data directory is exclusive to one process. The CLI relies on this
// surfacing as datastore.ErrLocked so it can fall back instead of dying.
func TestSecondOpenIsLocked(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage(dir, zerolog.Nop())
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	defer func() { _ = s.Close() }()

	if _, err := NewStorage(dir, zerolog.Nop()); !errors.Is(err, datastore.ErrLocked) {
		t.Fatalf("second open err = %v, want datastore.ErrLocked", err)
	}
}

// The store owns a directory, not a file: it creates the dir and its log there.
func TestStorageCreatesDirectoryLayout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "store")
	s, err := NewStorage(dir, zerolog.Nop())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()

	if _, err := os.Stat(filepath.Join(dir, "LOCK")); err != nil {
		t.Fatalf("expected a LOCK file in the data dir: %v", err)
	}
}

// State must survive a close/reopen of the same directory.
func TestStoragePersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage(dir, zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DisableGroup("g", "music"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	s2, err := NewStorage(dir, zerolog.Nop())
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = s2.Close() }()

	if disabled, err := s2.IsGroupDisabled("g", "music"); err != nil || !disabled {
		t.Fatalf("disabled group lost across reopen (%v, %v)", disabled, err)
	}
}
