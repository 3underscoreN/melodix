package bilibiliapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// IsVideoURL reports whether raw looks like a Bilibili video page or a b23.tv
// short link. A short link is accepted without knowing what it points at; the
// redirect is resolved when the track is opened.
func IsVideoURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "b23.tv" {
		return strings.Trim(u.Path, "/") != ""
	}
	if !isBilibiliHost(host) {
		return false
	}
	_, ok := ParseVideoURL(raw)
	return ok
}

// ParseVideoURL extracts the video reference from a direct Bilibili video
// URL. Short links return false and need ResolveVideo.
func ParseVideoURL(raw string) (VideoRef, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !isBilibiliHost(strings.ToLower(u.Hostname())) {
		return VideoRef{}, false
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || !strings.EqualFold(parts[0], "video") {
		return VideoRef{}, false
	}
	token := parts[1]
	ref := VideoRef{Page: parsePage(u.Query().Get("p"))}

	if len(token) > 2 && strings.EqualFold(token[:2], "BV") {
		id := token[2:]
		if !isAlphanumeric(id) {
			return VideoRef{}, false
		}
		ref.BVID = "BV" + id
		return ref, true
	}
	if len(token) > 2 && strings.EqualFold(token[:2], "av") {
		aid, err := strconv.ParseInt(token[2:], 10, 64)
		if err != nil || aid <= 0 {
			return VideoRef{}, false
		}
		ref.AID = aid
		return ref, true
	}
	return VideoRef{}, false
}

// ResolveVideo parses a direct video URL or follows a b23.tv short link to
// the video it names.
func (c *Client) ResolveVideo(raw string) (VideoRef, error) {
	trimmed := strings.TrimSpace(raw)
	if ref, ok := ParseVideoURL(trimmed); ok {
		return ref, nil
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return VideoRef{}, fmt.Errorf("bilibiliapi: parse video url: %w", err)
	}
	if !strings.EqualFold(u.Hostname(), "b23.tv") {
		return VideoRef{}, errors.New("bilibiliapi: not a bilibili video url")
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, trimmed, nil)
	if err != nil {
		return VideoRef{}, fmt.Errorf("bilibiliapi: build short link request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", Referer)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return VideoRef{}, fmt.Errorf("bilibiliapi: resolve short link: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		return VideoRef{}, fmt.Errorf("bilibiliapi: short link: %s", resp.Status)
	}
	if resp.Request == nil || resp.Request.URL == nil {
		return VideoRef{}, errors.New("bilibiliapi: short link has no final url")
	}
	ref, ok := ParseVideoURL(resp.Request.URL.String())
	if !ok {
		return VideoRef{}, fmt.Errorf("bilibiliapi: short link resolved to non-video %s", resp.Request.URL)
	}
	return ref, nil
}

// URL returns the canonical page URL for the reference.
func (r VideoRef) URL() string {
	id := r.BVID
	if id == "" {
		id = "av" + strconv.FormatInt(r.AID, 10)
	}
	pageURL := "https://www.bilibili.com/video/" + id
	if r.Page > 1 {
		pageURL += "?p=" + strconv.Itoa(r.Page)
	}
	return pageURL
}

func isBilibiliHost(host string) bool {
	return host == "bilibili.com" || strings.HasSuffix(host, ".bilibili.com")
}

func parsePage(raw string) int {
	page, err := strconv.Atoi(raw)
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func isAlphanumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}
