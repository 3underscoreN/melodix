package music

import (
	"errors"
	"regexp"
	"strings"
)

// maxBatchItems limits the URLs one request may queue, so a single command
// cannot hold a guild's lane for a hundred resolves.
const maxBatchItems = 15

// ErrTooManyItems is returned when the parsed URL count exceeds maxBatchItems.
var ErrTooManyItems = errors.New("too many items in one request")

var httpURLRe = regexp.MustCompile(`https?://[^\s]+`)

// urlTrimCutset strips punctuation that commonly trails a pasted URL, such as
// the Chinese brackets and full stops found in copied share messages.
const urlTrimCutset = ".,;:!?)]}>，。；：！？、）】》」』"

// InputKind is what a play request names.
type InputKind int

const (
	InputURLs InputKind = iota
	InputQuery
)

// Input is a parsed play request: one or more URLs found anywhere in the
// input, or a search query when no URL is present.
type Input struct {
	Kind InputKind
	URLs []string
	// Query is the full trimmed string for a single resolver call (search/title
	// or a lone URL token).
	Query string
}

// ParseInput extracts every http(s) URL from s, falling back to treating the
// whole input as a query only when there is no URL at all. Share-message text
// around a copied URL is ignored rather than becoming part of a search.
func ParseInput(s string) (Input, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return Input{}, errors.New("empty input")
	}

	urls := extractHTTPURLs(trimmed)
	if len(urls) > 0 {
		if len(urls) > maxBatchItems {
			return Input{}, ErrTooManyItems
		}
		return Input{Kind: InputURLs, URLs: urls}, nil
	}

	return Input{Kind: InputQuery, Query: trimmed}, nil
}

func extractHTTPURLs(s string) []string {
	matches := httpURLRe.FindAllString(s, -1)
	if len(matches) == 0 {
		return nil
	}
	urls := make([]string, 0, len(matches))
	for _, match := range matches {
		raw := strings.TrimRight(match, urlTrimCutset)
		if raw == "" {
			continue
		}
		urls = append(urls, raw)
	}
	return urls
}
