package bilibili

import (
	"os"
	"strings"
	"testing"
)

// Live canary for Bilibili search. Opt-in:
// MELODIX_LIVE_TESTS=1 go test -run Live -v ./pkg/music/sources/bilibili

func TestLiveSearch(t *testing.T) {
	if os.Getenv("MELODIX_LIVE_TESTS") == "" {
		t.Skip("set MELODIX_LIVE_TESTS=1 to hit real Bilibili")
	}

	hits, err := NewSearcher().Search("daft punk", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("no hits")
	}
	for i, h := range hits {
		if h.ID == "" || h.URL == "" || strings.TrimSpace(h.Title) == "" {
			t.Fatalf("result %d is unusable: %+v", i, h)
		}
		t.Logf("%d. %s | %s | %s | %v", i+1, h.ID, h.Title, h.Author, h.Duration)
	}
}

func TestLiveResolveShortLink(t *testing.T) {
	if os.Getenv("MELODIX_LIVE_TESTS") == "" {
		t.Skip("set MELODIX_LIVE_TESTS=1 to hit real Bilibili")
	}

	tracks, err := New().Resolve("https://b23.tv/4EF5qKM", "")
	if err != nil {
		t.Fatalf("Resolve short link: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("tracks = %d, want 1", len(tracks))
	}
	track := tracks[0]
	if !strings.HasPrefix(track.URL, "https://www.bilibili.com/video/BV") {
		t.Fatalf("url = %q, want a canonical video URL", track.URL)
	}
	if track.Title == "" || track.ThumbnailURL == "" {
		t.Fatalf("missing metadata: %+v", track)
	}
	t.Logf("short link resolved to %s: %q", track.URL, track.Title)
}
