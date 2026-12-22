package bilibiliapi

import (
	"crypto/md5"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const (
	testImgKey = "7cd084941338484aae1ad9425b84077c"
	testSubKey = "4932caff0ff746eab6f01bf08b70ac45"
	testMixin  = "ea1db124af3c7062474693fa704f4ff8"
)

func newTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &Client{HTTP: srv.Client(), APIBase: srv.URL}
}

func TestSignParamsPinsEncoding(t *testing.T) {
	t.Parallel()
	got := signParams(map[string]string{
		"search_type": "video",
		"keyword":     "daft punk",
		"page":        "1",
		"page_size":   "5",
		"order":       "totalrank",
	}, testMixin, time.Unix(1700000000, 0))

	if got.Get("wts") != "1700000000" {
		t.Fatalf("wts = %q", got.Get("wts"))
	}
	if got.Get("w_rid") != "9085b76a375f977e3a0c512650286b99" {
		t.Fatalf("w_rid = %q", got.Get("w_rid"))
	}
}

func TestSignParamsStripsReservedCharactersFromValues(t *testing.T) {
	t.Parallel()
	got := signParams(map[string]string{"keyword": "a!b'c(d)e*f"}, testMixin,
		time.Unix(1700000000, 0))
	if got.Get("keyword") != "abcdef" {
		t.Fatalf("keyword = %q, want reserved characters stripped", got.Get("keyword"))
	}
}

func TestWBIKeyFromNav(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":-101,"message":"not logged in","data":{"wbi_img":{
			"img_url":"https://i0.hdslb.com/bfs/wbi/`+testImgKey+`.png",
			"sub_url":"https://i0.hdslb.com/bfs/wbi/`+testSubKey+`.png"}}}`)
	})
	c := newTestClient(t, mux)

	key, err := c.wbiKey()
	if err != nil {
		t.Fatalf("wbiKey: %v", err)
	}
	if key != testMixin {
		t.Fatalf("key = %q, want %q", key, testMixin)
	}
}

func TestSearchVideosSignsAndCachesGuestCookie(t *testing.T) {
	t.Parallel()
	var spiCalls, searchCalls int
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		spiCalls++
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Cookie"), "buvid3=guest-b3") {
			t.Errorf("nav cookie = %q", r.Header.Get("Cookie"))
		}
		io.WriteString(w, `{"code":-101,"data":{"wbi_img":{
			"img_url":"https://i0.hdslb.com/bfs/wbi/`+testImgKey+`.png",
			"sub_url":"https://i0.hdslb.com/bfs/wbi/`+testSubKey+`.png"}}}`)
	})
	mux.HandleFunc("/x/web-interface/search/type", func(w http.ResponseWriter, r *http.Request) {
		searchCalls++
		if r.Header.Get("Cookie") != "buvid3=guest-b3" {
			t.Errorf("search cookie = %q", r.Header.Get("Cookie"))
		}
		if r.Header.Get("User-Agent") != UserAgent {
			t.Errorf("user-agent = %q", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Referer") != Referer {
			t.Errorf("referer = %q", r.Header.Get("Referer"))
		}
		q := r.URL.Query()
		keyword := q.Get("keyword")
		if keyword != "daft punk" && keyword != "lofi" {
			t.Errorf("keyword = %q", keyword)
		}
		if q.Get("search_type") != "video" {
			t.Errorf("query = %v", q)
		}
		if q.Get("page_size") != "5" || q.Get("order") != "totalrank" {
			t.Errorf("paging/order = %v", q)
		}
		if q.Get("wts") == "" {
			t.Error("signed request is missing wts")
		}
		want := md5.Sum([]byte(signedQueryWithoutRid(q) + testMixin))
		if got := hex.EncodeToString(want[:]); q.Get("w_rid") != got {
			t.Errorf("w_rid = %q, want %q", q.Get("w_rid"), got)
		}
		io.WriteString(w, `{"code":0,"data":{"result":[
			{"bvid":"BV1VP41187bY","title":"Daft Punk mix","author":"A","duration":"54:2"},
			{"bvid":"BV1Ly4y1J7JK","title":"Random Access Memories","author":"B","duration":"74:51"}
		]}}`)
	})
	c := newTestClient(t, mux)

	hits, err := c.SearchVideos("daft punk", 5)
	if err != nil {
		t.Fatalf("SearchVideos: %v", err)
	}
	if len(hits) != 2 || hits[0].BVID != "BV1VP41187bY" || hits[0].Author != "A" {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].Duration != "54:2" || hits[1].Duration != "74:51" {
		t.Fatalf("durations = %q, %q", hits[0].Duration, hits[1].Duration)
	}

	if _, err := c.SearchVideos("lofi", 5); err != nil {
		t.Fatalf("second SearchVideos: %v", err)
	}
	if spiCalls != 1 {
		t.Fatalf("spi called %d times, want the guest cookie fetched once", spiCalls)
	}
	if searchCalls != 2 {
		t.Fatalf("search called %d times, want 2", searchCalls)
	}
}

func signedQueryWithoutRid(q url.Values) string {
	copied := url.Values{}
	for k, v := range q {
		if k != "w_rid" {
			copied[k] = v
		}
	}
	return copied.Encode()
}

func TestVideoAndAudioURL(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bvid") != "BV1tk4y1m7oR" {
			t.Errorf("view query = %v", r.URL.Query())
		}
		if !strings.Contains(r.Header.Get("Cookie"), "buvid3=guest-b3") {
			t.Errorf("view cookie = %q", r.Header.Get("Cookie"))
		}
		io.WriteString(w, `{"code":0,"data":{
			"bvid":"BV1tk4y1m7oR","aid":754037068,"cid":219563057,
			"title":"【Daft Punk】Get lucky 1080p",
			"pic":"http://i0.hdslb.com/cover.jpg","duration":365,
			"owner":{"name":"Davis猫猫"},
			"pages":[{"cid":219563057,"page":1,"part":"main","duration":365}]
		}}`)
	})
	mux.HandleFunc("/x/player/playurl", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("bvid") != "BV1tk4y1m7oR" || q.Get("cid") != "219563057" {
			t.Errorf("playurl query = %v", q)
		}
		if q.Get("fnval") != "16" {
			t.Errorf("fnval = %q, want DASH", q.Get("fnval"))
		}
		io.WriteString(w, `{"code":0,"data":{"dash":{"audio":[
			{"id":30216,"baseUrl":"https://upos.example.bilivideo.com/16.m4s","bandwidth":48000},
			{"id":30232,"baseUrl":"https://upos.example.bilivideo.com/32.m4s","bandwidth":97000},
			{"id":30280,
			 "baseUrl":"https://upos-hz-mirrorakam.akamaized.net/80.m4s",
			 "backupUrl":["https://upos-sz-mirrorcosov.bilivideo.com/80.m4s"],
			 "bandwidth":97000}
		]}}}`)
	})
	c := newTestClient(t, mux)

	info, err := c.Video(VideoRef{BVID: "BV1tk4y1m7oR"})
	if err != nil {
		t.Fatalf("Video: %v", err)
	}
	if info.Title != "【Daft Punk】Get lucky 1080p" || info.Owner.Name != "Davis猫猫" {
		t.Fatalf("info = %+v", info)
	}
	if info.Pic != "http://i0.hdslb.com/cover.jpg" {
		t.Fatalf("pic = %q", info.Pic)
	}
	if len(info.Pages) != 1 || info.Pages[0].CID != 219563057 {
		t.Fatalf("pages = %+v", info.Pages)
	}

	audioURL, err := c.AudioURL(info.BVID, info.Pages[0].CID)
	if err != nil {
		t.Fatalf("AudioURL: %v", err)
	}
	if audioURL != "https://upos-sz-mirrorcosov.bilivideo.com/80.m4s" {
		t.Fatalf("audio url = %q, want the highest id on the bilivideo CDN", audioURL)
	}
}

func TestPreferredAudioURLFallsBackToBase(t *testing.T) {
	t.Parallel()
	stream := AudioStream{BaseURL: "https://upos.example.com/a.m4s"}
	if got := preferredAudioURL(stream); got != stream.BaseURL {
		t.Fatalf("url = %q, want the base URL when no bilivideo host exists", got)
	}
}

func TestAudioURLRejectsStreamWithOnlyEmptyURLs(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/player/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"dash":{"audio":[
			{"id":30280,"baseUrl":"","backupUrl":[]}
		]}}}`)
	})
	c := newTestClient(t, mux)
	if _, err := c.AudioURL("BV1x", 1); err == nil ||
		!strings.Contains(err.Error(), "no audio stream") {
		t.Fatalf("err = %v, want no audio stream", err)
	}
}

func TestAPIErrors(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"b_3":"guest-b3"}}`)
	})
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":-404,"message":"啥都木有"}`)
	})
	mux.HandleFunc("/x/player/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"dash":{"audio":[]}}}`)
	})
	mux.HandleFunc("/broken", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusBadGateway)
	})
	c := newTestClient(t, mux)

	if _, err := c.Video(VideoRef{BVID: "BV1bad"}); err == nil ||
		!strings.Contains(err.Error(), "-404") {
		t.Fatalf("Video error = %v, want the API code", err)
	}
	if _, err := c.AudioURL("BV1x", 1); err == nil ||
		!strings.Contains(err.Error(), "no audio stream") {
		t.Fatalf("AudioURL error = %v, want no audio stream", err)
	}
	if err := c.getJSON("/broken", nil, "", &struct{}{}); err == nil ||
		!strings.Contains(err.Error(), "502") {
		t.Fatalf("getJSON error = %v, want status", err)
	}
}

func TestImageURL(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":                              "",
		"//i0.hdslb.com/a.jpg":          "https://i0.hdslb.com/a.jpg",
		"http://i0.hdslb.com/a.jpg":     "https://i0.hdslb.com/a.jpg",
		"https://i0.hdslb.com/a.jpg":    "https://i0.hdslb.com/a.jpg",
		" https://i0.hdslb.com/a.jpg  ": "https://i0.hdslb.com/a.jpg",
	}
	for raw, want := range cases {
		if got := ImageURL(raw); got != want {
			t.Errorf("ImageURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestSearchVideosRejectsEmptyKeyword(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, http.NewServeMux())
	if _, err := c.SearchVideos("   ", 5); err == nil {
		t.Fatal("empty keyword must be refused without a request")
	}
}

func TestAudioURLRequiresIDs(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, http.NewServeMux())
	if _, err := c.AudioURL("", 1); err == nil {
		t.Fatal("empty bvid must be refused")
	}
	if _, err := c.AudioURL("BV1x", 0); err == nil {
		t.Fatal("zero cid must be refused")
	}
}
