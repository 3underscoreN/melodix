package bilibili

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/keshon/melodix/pkg/music/bilibiliapi"
	"github.com/keshon/melodix/pkg/music/sources"
)

func TestMatch(t *testing.T) {
	t.Parallel()
	s := New()
	cases := map[string]bool{
		"https://www.bilibili.com/video/BV1tk4y1m7oR": true,
		"https://m.bilibili.com/video/BV1tk4y1m7oR":   true,
		"https://www.bilibili.com/video/av754037068":  true,
		"https://b23.tv/abc123":                       true,
		"https://www.bilibili.com/":                   false,
		"https://soundcloud.com/artist/track":         false,
		"not a url":                                   false,
	}
	for input, want := range cases {
		if got := s.Match(input); got != want {
			t.Errorf("Match(%q) = %v, want %v", input, got, want)
		}
	}
}

func testSource(t *testing.T) *Source {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"bvid":"BV1tk4y1m7oR","title":"Get <em>lucky</em>",
			"pic":"http://i0.hdslb.com/bfs/archive/cover.jpg","duration":365
		}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	api := &bilibiliapi.Client{HTTP: srv.Client(), APIBase: srv.URL}
	return &Source{api: api, searcher: &Searcher{api: api}}
}

func TestResolveDirectURLCanonicalizesAndFetchesMetadata(t *testing.T) {
	t.Parallel()
	s := testSource(t)
	got, err := s.Resolve(
		" https://www.bilibili.com/video/BV1tk4y1m7oR?p=2&spm_id_from=333 ",
		sources.ParserBilibiliLink)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("tracks = %d, want 1", len(got))
	}
	track := got[0]
	if track.URL != "https://www.bilibili.com/video/BV1tk4y1m7oR?p=2" {
		t.Fatalf("url = %q", track.URL)
	}
	if track.SourceName != Name || track.Title != "Get lucky" {
		t.Fatalf("track = %+v", track)
	}
	if track.ThumbnailURL != "https://i0.hdslb.com/bfs/archive/cover.jpg" {
		t.Fatalf("thumbnail = %q", track.ThumbnailURL)
	}
	want := []string{sources.ParserBilibiliLink, sources.ParserYtdlpPipe}
	if !slices.Equal(track.AvailableParsers, want) {
		t.Fatalf("parsers = %v, want %v", track.AvailableParsers, want)
	}
}

func TestResolveKeepsShortLinkWhenLookupUnavailable(t *testing.T) {
	t.Parallel()
	s := &Source{}
	got, err := s.Resolve("https://b23.tv/abc123", "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(got) != 1 || got[0].URL != "https://b23.tv/abc123" {
		t.Fatalf("tracks = %+v", got)
	}
	want := []string{sources.ParserYtdlpPipe, sources.ParserBilibiliLink}
	if !slices.Equal(got[0].AvailableParsers, want) {
		t.Fatalf("parsers = %v, want %v", got[0].AvailableParsers, want)
	}
}

func TestResolveRejectsUnknownParser(t *testing.T) {
	t.Parallel()
	s := New()
	if _, err := s.Resolve("https://www.bilibili.com/video/BV1tk4y1m7oR",
		sources.ParserFFmpegLink); err == nil {
		t.Fatal("unsupported parser must be refused")
	}
	if _, err := s.Resolve("https://example.com/video/BV1tk4y1m7oR", ""); err == nil {
		t.Fatal("non-bilibili URL must be refused")
	}
}

func TestResolveQueryUsesSearch(t *testing.T) {
	t.Parallel()
	s := &Source{searcher: testSearcher(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"result":[
			{"bvid":"BV1tk4y1m7oR","title":"Get <em class=\"keyword\">lucky</em>","author":"Davis","duration":"6:5","pic":"//i0.hdslb.com/cover.jpg"}
		]}}`)
	})}

	got, err := s.Resolve("get lucky", "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("tracks = %d, want 1", len(got))
	}
	if got[0].URL != "https://www.bilibili.com/video/BV1tk4y1m7oR" ||
		got[0].Title != "Get lucky" || got[0].SourceName != Name ||
		got[0].ThumbnailURL != "https://i0.hdslb.com/cover.jpg" {
		t.Fatalf("track = %+v", got[0])
	}
}

func testSearcher(t *testing.T, search http.HandlerFunc) *Searcher {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":-101,"data":{"wbi_img":{
			"img_url":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
			"sub_url":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png"}}}`)
	})
	mux.HandleFunc("/x/web-interface/search/type", search)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	api := &bilibiliapi.Client{HTTP: srv.Client(), APIBase: srv.URL}
	return &Searcher{api: api}
}

func TestSearchParsesHits(t *testing.T) {
	t.Parallel()
	s := testSearcher(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("keyword") != "daft punk" || q.Get("page_size") != "5" {
			t.Errorf("query = %v", q)
		}
		io.WriteString(w, `{"code":0,"data":{"result":[
			{"bvid":"BV1VP41187bY","title":"Daft Punk <em class=\"keyword\">mix</em> &amp; more","author":"A","duration":"54:2"},
			{"bvid":"BV1Ly4y1J7JK","title":"Random Access Memories","author":"B","duration":"1:00:02"}
		]}}`)
	})

	got, err := s.Search("daft punk", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("results = %d, want 2", len(got))
	}
	if got[0].ID != "BV1VP41187bY" || got[0].Title != "Daft Punk mix & more" {
		t.Fatalf("first = %+v", got[0])
	}
	if got[0].URL != "https://www.bilibili.com/video/BV1VP41187bY" {
		t.Fatalf("url = %q", got[0].URL)
	}
	if got[0].Author != "A" || got[0].Duration != 3242*time.Second {
		t.Fatalf("author/duration = %q/%v", got[0].Author, got[0].Duration)
	}
	if got[0].ThumbnailURL != "" {
		t.Fatalf("thumbnail = %q, want empty when the hit has no pic", got[0].ThumbnailURL)
	}
	if got[1].Duration != 3602*time.Second {
		t.Fatalf("hh:mm:ss duration = %v", got[1].Duration)
	}
}

func TestSearchRespectsLimitAndSkipsEmptyIDs(t *testing.T) {
	t.Parallel()
	s := testSearcher(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"result":[
			{"bvid":"","title":"no id"},
			{"bvid":"BV1","title":"one","duration":"1:00"},
			{"bvid":"BV2","title":"two","duration":"2:00"},
			{"bvid":"BV3","title":"three","duration":"3:00"}
		]}}`)
	})
	got, err := s.Search("q", 2)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 2 || got[0].ID != "BV1" || got[1].ID != "BV2" {
		t.Fatalf("got = %+v", got)
	}
}

func TestSearchNoMatches(t *testing.T) {
	t.Parallel()
	s := testSearcher(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"result":[]}}`)
	})
	if _, err := s.Search("nothing", 5); !errors.Is(err, ErrNoVideoMatch) {
		t.Fatalf("err = %v, want ErrNoVideoMatch", err)
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	t.Parallel()
	s := testSearcher(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("must not reach the network for an empty query")
	})
	if _, err := s.Search("   ", 5); err == nil ||
		!strings.Contains(err.Error(), "empty search query") {
		t.Fatalf("err = %v, want empty query error", err)
	}
}

func TestParseClockDuration(t *testing.T) {
	t.Parallel()
	cases := map[string]time.Duration{
		"4:02":    242 * time.Second,
		"54:2":    3242 * time.Second,
		"1:00:02": 3602 * time.Second,
		"":        0,
		"LIVE":    0,
		"a:b":     0,
		"1:2:3:4": 0,
	}
	for in, want := range cases {
		if got := parseClockDuration(in); got != want {
			t.Errorf("parseClockDuration(%q) = %v, want %v", in, got, want)
		}
	}
}
