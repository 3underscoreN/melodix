package bilibiliapi

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func response(status int, location, body string) *http.Response {
	header := make(http.Header)
	if location != "" {
		header.Set("Location", location)
	}
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestParseVideoURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want VideoRef
		ok   bool
	}{
		{
			"https://www.bilibili.com/video/BV1tk4y1m7oR/?spm_id_from=333&vd_source=x",
			VideoRef{BVID: "BV1tk4y1m7oR", Page: 1}, true,
		},
		{
			"https://m.bilibili.com/video/BV1tk4y1m7oR?p=3",
			VideoRef{BVID: "BV1tk4y1m7oR", Page: 3}, true,
		},
		{
			"https://www.bilibili.com/video/av754037068?p=2",
			VideoRef{AID: 754037068, Page: 2}, true,
		},
		{
			"https://b23.tv/abc123",
			VideoRef{}, false,
		},
		{
			"https://www.bilibili.com/bangumi/play/ep1",
			VideoRef{}, false,
		},
		{
			"https://example.com/video/BV1tk4y1m7oR",
			VideoRef{}, false,
		},
		{
			"https://www.bilibili.com/video/BV-bad!",
			VideoRef{}, false,
		},
	}
	for _, c := range cases {
		got, ok := ParseVideoURL(c.raw)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseVideoURL(%q) = (%+v,%v), want (%+v,%v)",
				c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestIsVideoURL(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"https://www.bilibili.com/video/BV1tk4y1m7oR": true,
		"https://b23.tv/abc123":                       true,
		"https://www.bilibili.com/video/av754037068":  true,
		"https://www.bilibili.com/":                   false,
		"https://notbilibili.com/video/BV1tk4y1m7oR":  false,
		"not a url": false,
	}
	for raw, want := range cases {
		if got := IsVideoURL(raw); got != want {
			t.Errorf("IsVideoURL(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestVideoRefURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		ref  VideoRef
		want string
	}{
		{VideoRef{BVID: "BV1tk4y1m7oR", Page: 1},
			"https://www.bilibili.com/video/BV1tk4y1m7oR"},
		{VideoRef{BVID: "BV1tk4y1m7oR", Page: 3},
			"https://www.bilibili.com/video/BV1tk4y1m7oR?p=3"},
		{VideoRef{AID: 754037068, Page: 2},
			"https://www.bilibili.com/video/av754037068?p=2"},
	}
	for _, c := range cases {
		if got := c.ref.URL(); got != c.want {
			t.Errorf("URL(%+v) = %q, want %q", c.ref, got, c.want)
		}
	}
}

func TestResolveVideoDirectNeedsNoHTTP(t *testing.T) {
	t.Parallel()
	c := &Client{} // nil HTTP: a direct URL must not touch the network
	ref, err := c.ResolveVideo("https://www.bilibili.com/video/BV1tk4y1m7oR?p=2")
	if err != nil {
		t.Fatalf("ResolveVideo: %v", err)
	}
	if ref.BVID != "BV1tk4y1m7oR" || ref.Page != 2 {
		t.Fatalf("ref = %+v", ref)
	}
	if _, err := c.ResolveVideo("https://www.bilibili.com/bangumi/play/ep1"); err == nil {
		t.Fatal("non-video URL must fail")
	}
}

func TestResolveVideoShortLink(t *testing.T) {
	t.Parallel()
	c := &Client{HTTP: &http.Client{Transport: roundTripFunc(
		func(r *http.Request) (*http.Response, error) {
			var resp *http.Response
			switch r.URL.Host {
			case "b23.tv":
				resp = response(http.StatusFound,
					"https://www.bilibili.com/video/BV1tk4y1m7oR?p=2&spm=x", "")
			case "www.bilibili.com":
				resp = response(http.StatusOK, "", "<html></html>")
			default:
				resp = response(http.StatusNotFound, "", "")
			}
			resp.Request = r
			return resp, nil
		})}}

	ref, err := c.ResolveVideo("https://b23.tv/abc123")
	if err != nil {
		t.Fatalf("ResolveVideo short: %v", err)
	}
	if ref.BVID != "BV1tk4y1m7oR" || ref.Page != 2 {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestResolveVideoShortLinkToNonVideoFails(t *testing.T) {
	t.Parallel()
	c := &Client{HTTP: &http.Client{Transport: roundTripFunc(
		func(r *http.Request) (*http.Response, error) {
			var resp *http.Response
			if r.URL.Host == "b23.tv" {
				resp = response(http.StatusFound,
					"https://www.bilibili.com/bangumi/play/ep1", "")
			} else {
				resp = response(http.StatusOK, "", "<html></html>")
			}
			resp.Request = r
			return resp, nil
		})}}

	if _, err := c.ResolveVideo("https://b23.tv/abc123"); err == nil {
		t.Fatal("short link to non-video must fail")
	}
}
