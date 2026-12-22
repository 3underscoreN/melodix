package bilibili

import (
	"os"
	"testing"

	"github.com/keshon/melodix/pkg/music/parsers"
	"github.com/keshon/melodix/pkg/music/parsers/ytdlp"
)

// Live canary for the native API + ffmpeg path. Opt-in:
// MELODIX_LIVE_TESTS=1 go test -run Live -v ./pkg/music/parsers/bilibili

func TestLiveOpen(t *testing.T) {
	if os.Getenv("MELODIX_LIVE_TESTS") == "" {
		t.Skip("set MELODIX_LIVE_TESTS=1 to hit real Bilibili")
	}

	s := &Streamer{}
	opened, err := s.Open(parsers.Track{
		URL: "https://www.bilibili.com/video/BV1tk4y1m7oR",
	}, 0)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.Cleanup()

	if _, err := opened.Reader.ReadPacket(); err != nil {
		t.Fatalf("no packet from opened stream: %v", err)
	}
	if opened.Title == "" {
		t.Error("no title learned at open time")
	}
	if opened.ThumbnailURL == "" {
		t.Error("no thumbnail learned at open time")
	}
	t.Logf("opened %q by %q, duration %s", opened.Title, opened.Artist, opened.Duration)
}

func TestLiveYtdlpPipeOpensVideo(t *testing.T) {
	if os.Getenv("MELODIX_LIVE_TESTS") == "" {
		t.Skip("set MELODIX_LIVE_TESTS=1 to hit real Bilibili")
	}

	s := &ytdlp.Streamer{Mode: ytdlp.ModePipe}
	opened, err := s.Open(parsers.Track{
		URL: "https://www.bilibili.com/video/BV1tk4y1m7oR",
	}, 0)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.Cleanup()

	if _, err := opened.Reader.ReadPacket(); err != nil {
		t.Fatalf("no packet from opened stream: %v", err)
	}
	if opened.Title == "" {
		t.Error("no title learned at open time")
	}
	if opened.ThumbnailURL == "" {
		t.Error("no thumbnail learned at open time")
	}
	t.Logf("ytdlp-pipe opened %q, duration %s", opened.Title, opened.Duration)
}
