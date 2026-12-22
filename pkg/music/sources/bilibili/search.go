package bilibili

import (
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/keshon/melodix/pkg/music/bilibiliapi"
	source "github.com/keshon/melodix/pkg/music/sources"
)

// ErrNoVideoMatch means search returned no usable video.
var ErrNoVideoMatch = errors.New("bilibili: no video found for the given query")

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// Searcher turns a text query into Bilibili video results.
type Searcher struct {
	api *bilibiliapi.Client
}

// NewSearcher creates a Searcher backed by the shared API client.
func NewSearcher() *Searcher {
	return &Searcher{api: bilibiliapi.Default()}
}

// VideoURL returns the canonical watch URL for a Bilibili video id.
func VideoURL(bvid string) string {
	return "https://www.bilibili.com/video/" + bvid
}

// Search returns up to limit results for query in Bilibili's own ranking.
func (r *Searcher) Search(query string, limit int) ([]source.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("bilibili: empty search query")
	}
	if limit <= 0 {
		limit = 1
	}

	videos, err := r.api.SearchVideos(query, limit)
	if err != nil {
		return nil, err
	}

	out := make([]source.SearchResult, 0, limit)
	for _, v := range videos {
		if v.BVID == "" {
			continue
		}
		out = append(out, source.SearchResult{
			ID:           v.BVID,
			URL:          VideoURL(v.BVID),
			Title:        cleanTitle(v.Title),
			ThumbnailURL: bilibiliapi.ImageURL(v.Pic),
			Author:       v.Author,
			Duration:     parseClockDuration(v.Duration),
		})
		if len(out) >= limit {
			return out, nil
		}
	}
	if len(out) == 0 {
		return nil, ErrNoVideoMatch
	}
	return out, nil
}

// cleanTitle strips search highlight tags and decodes HTML entities.
func cleanTitle(s string) string {
	s = htmlTagRe.ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(s))
}

// parseClockDuration reads Bilibili's "4:02", "54:2" or "1:00:02" length
// text. An unparsable value yields 0, which callers treat as unknown.
func parseClockDuration(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0
	}
	var total int
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return time.Duration(total) * time.Second
}
