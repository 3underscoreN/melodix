// Package resolve resolves URLs and search queries to track metadata using
// configurable sources (YouTube, SoundCloud, radio).
package resolve

import (
	"errors"

	"github.com/keshon/melodix/pkg/music/sources"
	"github.com/keshon/melodix/pkg/music/sources/bilibili"
	"github.com/keshon/melodix/pkg/music/sources/radio"
	"github.com/keshon/melodix/pkg/music/sources/soundcloud"
	"github.com/keshon/melodix/pkg/music/sources/youtube"
)

// Resolver routes input (URL or search query) to the matching Source.
type Resolver struct {
	Sources map[string]sources.Source
}

// New creates a Resolver with the built-in sources (YouTube, SoundCloud,
// radio).
func New() *Resolver {
	youtubeSource := youtube.New()
	soundcloudSource := soundcloud.New()
	bilibiliSource := bilibili.New()
	radioSource := radio.New()

	return &Resolver{
		Sources: map[string]sources.Source{
			youtubeSource.SourceName():    youtubeSource,
			soundcloudSource.SourceName(): soundcloudSource,
			bilibiliSource.SourceName():   bilibiliSource,
			radioSource.SourceName():      radioSource,
		},
	}
}

// Resolve turns input into track metadata. selectedSource/selectedParser are
// optional overrides ("" = auto-detect); see the precedence rules in the body.
func (r *Resolver) Resolve(input, selectedSource, selectedParser string) ([]sources.TrackInfo, error) {
	// Direct source selection
	if selectedSource != "" {
		src, ok := r.Sources[selectedSource]
		if !ok {
			return nil, errors.New("resolve: unknown source: " + selectedSource)
		}
		selectedParser, err := ensureParser(src, selectedParser)
		if err != nil {
			return nil, err
		}

		if !isURL(input) {
			if !titleSearchable(selectedSource) {
				return nil, errors.New("resolve: title search is only supported on " + sources.YouTube + ", " + sources.SoundCloud + " and " + sources.Bilibili)
			}
			return src.Resolve(input, selectedParser)
		}
		if !src.Match(input) {
			return nil, errors.New("resolve: input does not match selected source: " + selectedSource)
		}
		return src.Resolve(input, selectedParser)
	}

	// Automatic detection
	if !isURL(input) {
		yt, ok := r.Sources[sources.YouTube]
		if !ok {
			return nil, errors.New(youtube.Name + " source not available for title search")
		}
		selectedParser, err := ensureParser(yt, selectedParser)
		if err != nil {
			return nil, err
		}
		return yt.Resolve(input, selectedParser)
	}

	// Deterministic precedence for URL auto-detect (map iteration order is
	// random); radio stays the final fallback below. A new source must be added
	// here as well as in New().
	for _, typ := range []string{sources.YouTube, sources.SoundCloud, sources.Bilibili} {
		s, ok := r.Sources[typ]
		if !ok {
			continue
		}
		if s.Match(input) {
			selectedParser, err := ensureParser(s, selectedParser)
			if err != nil {
				return nil, err
			}
			return s.Resolve(input, selectedParser)
		}
	}

	if radioSrc, ok := r.Sources[sources.Radio]; ok {
		selectedParser, err := ensureParser(radioSrc, selectedParser)
		if err != nil {
			return nil, err
		}
		return radioSrc.Resolve(input, selectedParser)
	}

	return nil, errors.New("resolve: no matching source found")
}

func titleSearchable(source string) bool {
	switch source {
	case sources.YouTube, sources.SoundCloud, sources.Bilibili:
		return true
	default:
		return false
	}
}

func ensureParser(src sources.Source, selected string) (string, error) {
	if selected != "" {
		return selected, nil
	}
	parsers := src.AvailableParsers()
	if len(parsers) == 0 {
		return "", errors.New("resolve: no parsers available for " + src.SourceName())
	}
	return parsers[0], nil
}
