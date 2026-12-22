package music

import (
	"errors"
	"testing"

	"github.com/keshon/melodix/internal/config"
	"github.com/rs/zerolog"
)

func TestSearchRefusesRadio(t *testing.T) {
	t.Parallel()
	s := New(&config.Config{}, zerolog.Nop(), Hooks{})
	if _, err := s.Search("radio", "anything", 5); !errors.Is(err, ErrNotSearchable) {
		t.Fatalf("err = %v, want ErrNotSearchable", err)
	}
	if _, err := s.HitURL("bandcamp", "123"); !errors.Is(err, ErrNotSearchable) {
		t.Fatalf("HitURL err = %v, want ErrNotSearchable", err)
	}
}

func TestHitURLRebuildsYouTubeOffline(t *testing.T) {
	t.Parallel()
	s := New(&config.Config{}, zerolog.Nop(), Hooks{})
	// YouTube rebuilds offline; reaching the network here would be a bug.
	url, err := s.HitURL("youtube", "K0HSD_i2DvA")
	if err != nil || url != "https://www.youtube.com/watch?v=K0HSD_i2DvA" {
		t.Fatalf("url = %q, err = %v", url, err)
	}
}

func TestHitURLRebuildsBilibiliOffline(t *testing.T) {
	t.Parallel()
	s := New(&config.Config{}, zerolog.Nop(), Hooks{})
	// Bilibili video ids rebuild offline just like YouTube's.
	url, err := s.HitURL("bilibili", "BV1tk4y1m7oR")
	if err != nil || url != "https://www.bilibili.com/video/BV1tk4y1m7oR" {
		t.Fatalf("url = %q, err = %v", url, err)
	}
}
