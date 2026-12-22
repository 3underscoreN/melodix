package storage

import (
	"testing"

	"github.com/keshon/melodix/pkg/music/cache"
)

func TestCacheIndexRoundTrip(t *testing.T) {
	s := newTestStorage(t)
	idx := s.CacheIndex()

	if m, err := idx.Load(); err != nil || len(m) != 0 {
		t.Fatalf("empty Load = (%v,%v), want (empty,nil)", m, err)
	}

	e := cache.Entry{ID: "youtube:x", File: "abc.mxo", Bytes: 10, Packets: 2, Title: "T"}
	if err := idx.Put(e); err != nil {
		t.Fatalf("Put: %v", err)
	}
	m, err := idx.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, ok := m["youtube:x"]
	if !ok || got.File != "abc.mxo" || got.Bytes != 10 || got.Packets != 2 || got.Title != "T" {
		t.Fatalf("round-trip mismatch: %+v", m)
	}

	if err := idx.Delete("youtube:x"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if m, _ := idx.Load(); len(m) != 0 {
		t.Fatalf("entry should be gone after Delete: %+v", m)
	}
}

func TestGuildSettingsToggle(t *testing.T) {
	s := newTestStorage(t)
	if disabled, _ := s.IsGroupDisabled("g", "music"); disabled {
		t.Fatal("group should start enabled")
	}
	for i := 0; i < 2; i++ { // idempotent
		if err := s.DisableGroup("g", "music"); err != nil {
			t.Fatal(err)
		}
	}
	if groups, _ := s.DisabledGroups("g"); len(groups) != 1 {
		t.Fatalf("disabled groups = %v, want one entry", groups)
	}
	if err := s.EnableGroup("g", "music"); err != nil {
		t.Fatal(err)
	}
	if disabled, _ := s.IsGroupDisabled("g", "music"); disabled {
		t.Fatal("group should be enabled again")
	}
}
