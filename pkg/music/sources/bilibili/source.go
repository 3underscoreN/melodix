package bilibili

import (
	"errors"
	"slices"
	"strings"

	"github.com/keshon/melodix/pkg/music/bilibiliapi"
	source "github.com/keshon/melodix/pkg/music/sources"
)

// Name is this source's identifier (equals sources.Bilibili).
const Name string = "bilibili"

// Source resolves Bilibili video URLs and search queries.
type Source struct {
	searcher *Searcher
}

// New creates the Bilibili source.
func New() *Source {
	return &Source{
		searcher: NewSearcher(),
	}
}

func (s *Source) Match(input string) bool {
	return bilibiliapi.IsVideoURL(input)
}

func (s *Source) Resolve(input string, selectedParser string) ([]source.TrackInfo, error) {
	parsers := s.AvailableParsers()
	if selectedParser == "" {
		if len(parsers) == 0 {
			return nil, errors.New(Name + " has no available parsers")
		}
		selectedParser = parsers[0]
	}
	if !slices.Contains(parsers, selectedParser) {
		return nil, errors.New(Name + " source does not support " + selectedParser + " parser")
	}

	input = strings.TrimSpace(input)
	preferred := source.PreferParser(parsers, selectedParser)

	if source.IsURL(input) {
		if !s.Match(input) {
			return nil, errors.New("bilibili: invalid URL format")
		}
		if ref, ok := bilibiliapi.ParseVideoURL(input); ok {
			input = ref.URL()
		}
		return []source.TrackInfo{
			{
				URL:              input,
				Title:            "",
				SourceName:       Name,
				AvailableParsers: preferred,
			},
		}, nil
	}

	hits, err := s.searcher.Search(input, 1)
	if err != nil || len(hits) == 0 {
		return nil, errors.New("bilibili: no video found for query")
	}
	return []source.TrackInfo{
		{
			URL:              hits[0].URL,
			Title:            hits[0].Title,
			SourceName:       Name,
			AvailableParsers: preferred,
		},
	}, nil
}

func (s *Source) SourceName() string {
	return Name
}

func (s *Source) AvailableParsers() []string {
	// yt-dlp pipe is primary; the native API path is independent of yt-dlp's
	// extractor and takes over when it fails.
	return []string{
		source.ParserYtdlpPipe,
		source.ParserBilibiliLink,
	}
}
