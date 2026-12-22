package bilibili

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/keshon/melodix/pkg/music/bilibiliapi"
	"github.com/keshon/melodix/pkg/music/parsers"
)

type stubReader struct{}

func (stubReader) ReadPacket() ([]byte, error) { return []byte{0}, nil }
func (stubReader) Close() error                { return nil }

func newTestAPI(t *testing.T, view, playurl http.HandlerFunc) *bilibiliapi.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/view", view)
	mux.HandleFunc("/x/player/playurl", playurl)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &bilibiliapi.Client{HTTP: srv.Client(), APIBase: srv.URL}
}

func sampleView(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, `{"code":0,"data":{
		"bvid":"BV1tk4y1m7oR","aid":754037068,"cid":111,
		"title":"A Song","pic":"http://i0.hdslb.com/cover.jpg","duration":220,
		"owner":{"name":"Uploader"},
		"pages":[
			{"cid":111,"page":1,"part":"one","duration":100},
			{"cid":222,"page":2,"part":"two","duration":120}
		]
	}}`)
}

func TestOpenUsesSelectedPageAndHeaders(t *testing.T) {
	t.Parallel()
	api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bvid") != "BV1tk4y1m7oR" {
			t.Errorf("view query = %v", r.URL.Query())
		}
		sampleView(w, r)
	}, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("bvid") != "BV1tk4y1m7oR" || q.Get("cid") != "222" {
			t.Errorf("playurl query = %v", q)
		}
		io.WriteString(w, `{"code":0,"data":{"dash":{"audio":[
			{"id":30216,"baseUrl":"https://cdn/low.m4s","bandwidth":48000},
			{"id":30280,"baseUrl":"https://cdn/audio.m4s","bandwidth":97000}
		]}}}`)
	})

	var gotURL string
	var gotSeek float64
	var gotHeaders map[string]string
	cleaned := false
	s := &Streamer{
		api: api,
		open: func(url string, seekSec float64, headers map[string]string) (parsers.Opened, error) {
			gotURL, gotSeek, gotHeaders = url, seekSec, headers
			return parsers.Opened{Reader: stubReader{}, Cleanup: func() {
				cleaned = true
			}}, nil
		},
	}

	opened, err := s.Open(parsers.Track{
		URL: "https://www.bilibili.com/video/BV1tk4y1m7oR?p=2",
	}, 12.5)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if gotURL != "https://cdn/audio.m4s" || gotSeek != 12.5 {
		t.Fatalf("opened %q at %v", gotURL, gotSeek)
	}
	if gotHeaders["Referer"] != bilibiliapi.Referer {
		t.Fatalf("headers = %v", gotHeaders)
	}
	if opened.Title != "A Song" || opened.Artist != "Uploader" {
		t.Fatalf("metadata = %q / %q", opened.Title, opened.Artist)
	}
	if opened.Duration != 120*time.Second {
		t.Fatalf("duration = %v, want page 2 duration", opened.Duration)
	}
	if opened.ThumbnailURL != "https://i0.hdslb.com/cover.jpg" {
		t.Fatalf("thumbnail = %q", opened.ThumbnailURL)
	}
	if opened.Reader == nil || opened.Cleanup == nil {
		t.Fatal("Open must return a reader and cleanup")
	}
	opened.Cleanup()
	if !cleaned {
		t.Fatal("cleanup did not reach the opened stream")
	}
}

func TestOpenRejectsMissingPage(t *testing.T) {
	t.Parallel()
	api := newTestAPI(t, sampleView, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("playurl must not be requested when the page is missing")
	})
	opened := false
	s := &Streamer{
		api: api,
		open: func(string, float64, map[string]string) (parsers.Opened, error) {
			opened = true
			return parsers.Opened{}, nil
		},
	}

	_, err := s.Open(parsers.Track{
		URL: "https://www.bilibili.com/video/BV1tk4y1m7oR?p=3",
	}, 0)
	if err == nil || !strings.Contains(err.Error(), "page 3 not found") {
		t.Fatalf("err = %v, want missing page", err)
	}
	if opened {
		t.Fatal("opener must not run without a page")
	}
}

func TestOpenRejectsNoAudio(t *testing.T) {
	t.Parallel()
	api := newTestAPI(t, sampleView, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"dash":{"audio":[]}}}`)
	})
	s := &Streamer{api: api}
	if _, err := s.Open(parsers.Track{
		URL: "https://www.bilibili.com/video/BV1tk4y1m7oR",
	}, 0); err == nil || !strings.Contains(err.Error(), "no audio stream") {
		t.Fatalf("err = %v, want no audio stream", err)
	}
}

func TestOpenPropagatesOpenerError(t *testing.T) {
	t.Parallel()
	api := newTestAPI(t, sampleView, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"dash":{"audio":[
			{"id":30280,"baseUrl":"https://cdn/audio.m4s","bandwidth":97000}
		]}}}`)
	})
	boom := errors.New("ffmpeg exploded")
	s := &Streamer{
		api: api,
		open: func(string, float64, map[string]string) (parsers.Opened, error) {
			return parsers.Opened{}, boom
		},
	}
	_, err := s.Open(parsers.Track{
		URL: "https://www.bilibili.com/video/BV1tk4y1m7oR",
	}, 0)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "bilibili: open stream") {
		t.Fatalf("err = %v, want wrapped opener error", err)
	}
}

func TestSelectPage(t *testing.T) {
	t.Parallel()
	fallback := bilibiliapi.VideoInfo{CID: 55, Duration: 77}
	got, err := selectPage(fallback, 1)
	if err != nil {
		t.Fatalf("selectPage fallback: %v", err)
	}
	if got.CID != 55 || got.Duration != 77 {
		t.Fatalf("fallback page = %+v", got)
	}
	if _, err := selectPage(fallback, 2); err == nil {
		t.Fatal("page 2 of a single-page response must fail")
	}
	if _, err := selectPage(bilibiliapi.VideoInfo{CID: 0}, 1); err == nil {
		t.Fatal("missing cid must fail")
	}
	withPages := bilibiliapi.VideoInfo{Pages: []bilibiliapi.Page{{Page: 1, CID: 0}}}
	if _, err := selectPage(withPages, 1); err == nil ||
		!strings.Contains(err.Error(), "no cid") {
		t.Fatalf("err = %v, want no cid", err)
	}
}
