package ytdlp

import (
	"slices"
	"testing"
)

func TestArgsAddsChunkSizeForBilibiliURL(t *testing.T) {
	resetRuntimeDetection(t, nil)

	for _, rawURL := range []string{
		"https://www.bilibili.com/video/BV1tk4y1m7oR",
		"https://b23.tv/abc123",
	} {
		got := args("-o", "-", "-f", audioFormatSelector, rawURL)
		i := slices.Index(got, "--http-chunk-size")
		if i < 0 || got[i+1] != bilibiliHTTPChunkSize {
			t.Errorf("args(%q) = %v, want --http-chunk-size %s",
				rawURL, got, bilibiliHTTPChunkSize)
		}
	}
}

func TestArgsLeavesOtherSourcesUnchunked(t *testing.T) {
	resetRuntimeDetection(t, nil)

	got := args("-j", "-f", audioFormatSelector,
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if slices.Contains(got, "--http-chunk-size") {
		t.Fatalf("args added a chunk size to a YouTube URL: %v", got)
	}
}
