// Package bilibiliapi is a minimal client for Bilibili's public web API. It
// manages a guest cookie, signs search requests with WBI, and exposes video
// metadata, search results and DASH audio stream URLs. Plain net/http and
// encoding/json.
package bilibiliapi

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UserAgent and Referer are the headers the public API and its CDNs expect.
const (
	UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	Referer = "https://www.bilibili.com/"
)

// Client talks to the public Bilibili web API. Use Default() to share one
// guest cookie process-wide, or New() for an isolated instance.
type Client struct {
	// HTTP and APIBase are overridable for tests.
	HTTP    *http.Client
	APIBase string

	mu     sync.Mutex // guards buvid3
	buvid3 string
}

// New creates a Client with production defaults.
func New() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		APIBase: "https://api.bilibili.com",
	}
}

var defaultClient = sync.OnceValue(New)

// Default returns the process-wide shared client, so the source searcher and
// the native parser reuse one guest cookie.
func Default() *Client { return defaultClient() }

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// guestCookie returns the cached buvid3 cookie, fetching one from the SPI
// endpoint on first use. A guest cookie is required by endpoints that answer
// 412 to cookie-less requests.
func (c *Client) guestCookie() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buvid3 != "" {
		return "buvid3=" + c.buvid3, nil
	}

	var resp struct {
		Data struct {
			B3 string `json:"b_3"`
		} `json:"data"`
	}
	err := c.getJSON("/x/frontend/finger/spi", nil, "", &resp)
	if err != nil {
		return "", err
	}
	if resp.Data.B3 == "" {
		return "", errors.New("bilibiliapi: spi response has no buvid3")
	}
	c.buvid3 = resp.Data.B3
	return "buvid3=" + c.buvid3, nil
}

// getJSON performs an unauthenticated GET. The envelope code is the caller's
// concern because nav returns a non-zero code while still carrying its data.
func (c *Client) getJSON(path string, query url.Values, cookie string, v any) error {
	endpoint := c.APIBase + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("bilibiliapi: build request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", Referer)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("bilibiliapi: request %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("bilibiliapi: %s: %s: %s", path, resp.Status,
			strings.Join(strings.Fields(string(snippet)), " "))
	}
	err = json.NewDecoder(resp.Body).Decode(v)
	if err != nil {
		return fmt.Errorf("bilibiliapi: decode %s: %w", path, err)
	}
	return nil
}

func (c *Client) getAPI(path string, query url.Values, v any) error {
	cookie, err := c.guestCookie()
	if err != nil {
		return err
	}

	var env envelope
	err = c.getJSON(path, query, cookie, &env)
	if err != nil {
		return err
	}
	if env.Code != 0 {
		return fmt.Errorf("bilibiliapi: %s: code %d: %s", path, env.Code, env.Message)
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	err = json.Unmarshal(env.Data, v)
	if err != nil {
		return fmt.Errorf("bilibiliapi: decode %s data: %w", path, err)
	}
	return nil
}

// VideoRef identifies one video page. BVID is preferred; AID is used when the
// input link only carries an av id. Page is 1-based.
type VideoRef struct {
	BVID string
	AID  int64
	Page int
}

// Page is one part of a multi-part video.
type Page struct {
	CID      int64  `json:"cid"`
	Page     int    `json:"page"`
	Part     string `json:"part"`
	Duration int64  `json:"duration"`
}

// Owner is a video uploader.
type Owner struct {
	Name string `json:"name"`
}

// VideoInfo is the metadata returned by the view endpoint.
type VideoInfo struct {
	BVID     string `json:"bvid"`
	AID      int64  `json:"aid"`
	CID      int64  `json:"cid"`
	Title    string `json:"title"`
	Pic      string `json:"pic"`
	Duration int64  `json:"duration"`
	Owner    Owner  `json:"owner"`
	Pages    []Page `json:"pages"`
}

// SearchVideo is one raw hit from video search. Title may carry highlight tags.
type SearchVideo struct {
	BVID     string `json:"bvid"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Duration string `json:"duration"`
	Pic      string `json:"pic"`
}

// Video fetches metadata for the referenced video.
func (c *Client) Video(ref VideoRef) (VideoInfo, error) {
	query := url.Values{}
	switch {
	case ref.BVID != "":
		query.Set("bvid", ref.BVID)
	case ref.AID > 0:
		query.Set("aid", strconv.FormatInt(ref.AID, 10))
	default:
		return VideoInfo{}, errors.New("bilibiliapi: video reference has no id")
	}

	var info VideoInfo
	err := c.getAPI("/x/web-interface/view", query, &info)
	if err != nil {
		return VideoInfo{}, err
	}
	return info, nil
}

// SearchVideos returns up to limit video hits in Bilibili's own ranking.
func (c *Client) SearchVideos(keyword string, limit int) ([]SearchVideo, error) {
	if limit <= 0 {
		limit = 1
	}
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("bilibiliapi: empty search keyword")
	}

	mixinKey, err := c.wbiKey()
	if err != nil {
		return nil, err
	}
	cookie, err := c.guestCookie()
	if err != nil {
		return nil, err
	}

	params := signParams(map[string]string{
		"search_type": "video",
		"keyword":     keyword,
		"page":        "1",
		"page_size":   strconv.Itoa(limit),
		"order":       "totalrank",
	}, mixinKey, time.Now())

	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Result []SearchVideo `json:"result"`
		} `json:"data"`
	}
	err = c.getJSON("/x/web-interface/search/type", params, cookie, &resp)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("bilibiliapi: search: code %d: %s", resp.Code, resp.Message)
	}
	return resp.Data.Result, nil
}

// AudioStream is one DASH audio rendition.
type AudioStream struct {
	ID        int      `json:"id"`
	BaseURL   string   `json:"baseUrl"`
	BackupURL []string `json:"backupUrl"`
	Bandwidth int64    `json:"bandwidth"`
	MimeType  string   `json:"mimeType"`
	Codecs    string   `json:"codecs"`
}

// AudioURL resolves the best ordinary DASH audio stream URL for a video page.
// The URL expires and is only valid while fetched with Bilibili's Referer and
// User-Agent headers.
func (c *Client) AudioURL(bvid string, cid int64) (string, error) {
	if bvid == "" || cid == 0 {
		return "", errors.New("bilibiliapi: audio url needs bvid and cid")
	}

	query := url.Values{}
	query.Set("bvid", bvid)
	query.Set("cid", strconv.FormatInt(cid, 10))
	query.Set("fnval", "16")
	query.Set("fnver", "0")
	query.Set("fourk", "1")
	query.Set("qn", "0")

	var data struct {
		Dash struct {
			Audio []AudioStream `json:"audio"`
		} `json:"dash"`
	}
	err := c.getAPI("/x/player/playurl", query, &data)
	if err != nil {
		return "", err
	}

	best := pickAudio(data.Dash.Audio)
	if best.BaseURL == "" && len(best.BackupURL) == 0 {
		return "", errors.New("bilibiliapi: playurl response has no audio stream")
	}
	return preferredAudioURL(best), nil
}

// preferredAudioURL picks a Bilibili-owned CDN when the response offers one.
// The Akamai mirror in the same response answers 403 to every request from
// some networks, while a bilivideo host in backupUrl serves ranged requests.
func preferredAudioURL(stream AudioStream) string {
	candidates := make([]string, 0, 1+len(stream.BackupURL))
	if stream.BaseURL != "" {
		candidates = append(candidates, stream.BaseURL)
	}
	for _, raw := range stream.BackupURL {
		if raw != "" {
			candidates = append(candidates, raw)
		}
	}
	for _, raw := range candidates {
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		host := strings.ToLower(u.Hostname())
		if host == "bilivideo.com" || strings.HasSuffix(host, ".bilivideo.com") {
			return raw
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	return candidates[0]
}

// pickAudio chooses the highest-bandwidth audio rendition. Bilibili sometimes
// reports the same bandwidth for two quality ids, so the larger id breaks the
// tie.
func pickAudio(streams []AudioStream) AudioStream {
	var best AudioStream
	for _, s := range streams {
		if s.BaseURL == "" && len(s.BackupURL) == 0 {
			continue
		}
		if s.Bandwidth > best.Bandwidth ||
			(s.Bandwidth == best.Bandwidth && s.ID > best.ID) {
			best = s
		}
	}
	return best
}

// wbiMixinTab is the first half of Bilibili's WBI key permutation table.
var wbiMixinTab = [32]int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35,
	27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13,
}

// wbiKey fetches the nav response and derives the current WBI signing key.
func (c *Client) wbiKey() (string, error) {
	cookie, err := c.guestCookie()
	if err != nil {
		return "", err
	}

	var nav struct {
		Data struct {
			WBIImg struct {
				ImgURL string `json:"img_url"`
				SubURL string `json:"sub_url"`
			} `json:"wbi_img"`
		} `json:"data"`
	}
	err = c.getJSON("/x/web-interface/nav", nil, cookie, &nav)
	if err != nil {
		return "", err
	}

	raw := wbiKeyName(nav.Data.WBIImg.ImgURL) + wbiKeyName(nav.Data.WBIImg.SubURL)
	if len(raw) < 64 {
		return "", errors.New("bilibiliapi: nav response has no WBI keys")
	}
	key := make([]byte, 0, len(wbiMixinTab))
	for _, i := range wbiMixinTab {
		key = append(key, raw[i])
	}
	return string(key), nil
}

func wbiKeyName(rawURL string) string {
	name := rawURL
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	return name
}

// signParams adds wts and w_rid to params in the encoding Bilibili expects.
func signParams(params map[string]string, mixinKey string, now time.Time) url.Values {
	values := url.Values{}
	for k, v := range params {
		values.Set(k, strings.Map(func(r rune) rune {
			switch r {
			case '!', '\'', '(', ')', '*':
				return -1
			}
			return r
		}, v))
	}
	values.Set("wts", strconv.FormatInt(now.Unix(), 10))

	sum := md5.Sum([]byte(values.Encode() + mixinKey))
	values.Set("w_rid", hex.EncodeToString(sum[:]))
	return values
}

// ImageURL turns a Bilibili image value into a stable https URL.
func ImageURL(raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "":
		return ""
	case strings.HasPrefix(raw, "//"):
		return "https:" + raw
	case strings.HasPrefix(raw, "http://"):
		return "https://" + strings.TrimPrefix(raw, "http://")
	default:
		return raw
	}
}
