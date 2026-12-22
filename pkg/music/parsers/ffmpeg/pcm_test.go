package ffmpeg

import (
	"slices"
	"testing"
)

func TestNewPCMCommandHeadersEncodesSortedHeaders(t *testing.T) {
	t.Parallel()
	cmd := NewPCMCommandHeaders("https://cdn/audio.m4s", 3, true, "test",
		"UA/1", map[string]string{
			"Referer": "https://www.bilibili.com/",
			"X-Test":  "value",
		})
	args := cmd.Args

	ua := slices.Index(args, "-user_agent")
	if ua < 0 || args[ua+1] != "UA/1" {
		t.Fatalf("user agent args = %v", args)
	}
	headers := slices.Index(args, "-headers")
	if headers < 0 {
		t.Fatalf("no -headers argument: %v", args)
	}
	want := "Referer: https://www.bilibili.com/\r\nX-Test: value\r\n"
	if args[headers+1] != want {
		t.Fatalf("headers arg = %q, want %q", args[headers+1], want)
	}
	if input := slices.Index(args, "-i"); input < 0 || args[input+1] != "https://cdn/audio.m4s" {
		t.Fatalf("input args = %v", args)
	}
}

func TestNewPCMCommandWithoutHeadersKeepsOldArgs(t *testing.T) {
	t.Parallel()
	cmd := NewPCMCommandUA("https://cdn/audio.m4s", 0, false, "test", "")
	if slices.Contains(cmd.Args, "-headers") {
		t.Fatalf("headers arg should be absent: %v", cmd.Args)
	}
	if slices.Contains(cmd.Args, "-user_agent") {
		t.Fatalf("user_agent arg should be absent: %v", cmd.Args)
	}
}
