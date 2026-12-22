package resolve

import (
	"slices"
	"testing"

	"github.com/keshon/melodix/pkg/music/sources"
)

func TestAutoDetectResolvesBilibiliURL(t *testing.T) {
	t.Parallel()
	r := New()
	tracks, err := r.Resolve("https://www.bilibili.com/video/BV1tk4y1m7oR?spm_id_from=1",
		"", "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("tracks = %d, want 1", len(tracks))
	}
	track := tracks[0]
	if track.SourceName != sources.Bilibili {
		t.Fatalf("source = %q, want bilibili", track.SourceName)
	}
	if track.URL != "https://www.bilibili.com/video/BV1tk4y1m7oR" {
		t.Fatalf("url = %q", track.URL)
	}
	want := []string{sources.ParserYtdlpPipe, sources.ParserBilibiliLink}
	if !slices.Equal(track.AvailableParsers, want) {
		t.Fatalf("parsers = %v, want %v", track.AvailableParsers, want)
	}
}

func TestExplicitBilibiliSourceResolvesURL(t *testing.T) {
	t.Parallel()
	r := New()
	tracks, err := r.Resolve("https://b23.tv/abc123", sources.Bilibili, sources.ParserBilibiliLink)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(tracks) != 1 || tracks[0].SourceName != sources.Bilibili {
		t.Fatalf("tracks = %+v", tracks)
	}
	if tracks[0].AvailableParsers[0] != sources.ParserBilibiliLink {
		t.Fatalf("parsers = %v", tracks[0].AvailableParsers)
	}
}
