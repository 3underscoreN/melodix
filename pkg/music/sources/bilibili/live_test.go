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
