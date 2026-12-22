// Package bilibili streams Bilibili videos natively through the public web
// API: view metadata, a DASH audio URL, then ffmpeg to Opus packets.
package bilibili

import (
	"errors"
	"fmt"
	"time"

	"github.com/keshon/melodix/pkg/music/bilibiliapi"
	"github.com/keshon/melodix/pkg/music/parsers"
	ffmpegparser "github.com/keshon/melodix/pkg/music/parsers/ffmpeg"
)

// Streamer opens Bilibili tracks by asking the public API for metadata and an
// audio stream URL. The zero value uses the shared API client and ffmpeg.
type Streamer struct {
	// api and open are test seams; nil uses the production choices.
	api  *bilibiliapi.Client
	open func(url string, seekSec float64, headers map[string]string) (parsers.Opened, error)
}

func (s *Streamer) Open(track parsers.Track, seekSec float64) (parsers.Opened, error) {
	api := s.api
	if api == nil {
		api = bilibiliapi.Default()
	}

	ref, err := api.ResolveVideo(track.URL)
	if err != nil {
		return parsers.Opened{}, fmt.Errorf("bilibili: resolve url: %w", err)
	}
	info, err := api.Video(ref)
	if err != nil {
		return parsers.Opened{}, fmt.Errorf("bilibili: video info: %w", err)
	}
	page, err := selectPage(info, ref.Page)
	if err != nil {
		return parsers.Opened{}, err
	}
	streamURL, err := api.AudioURL(info.BVID, page.CID)
	if err != nil {
		return parsers.Opened{}, fmt.Errorf("bilibili: audio url: %w", err)
	}

	opener := s.open
	if opener == nil {
		opener = openFFmpeg
	}
	opened, err := opener(streamURL, seekSec, map[string]string{
		"Referer": bilibiliapi.Referer,
	})
	if err != nil {
		return parsers.Opened{}, fmt.Errorf("bilibili: open stream: %w", err)
	}

	opened.Title = info.Title
	opened.Artist = info.Owner.Name
	opened.ThumbnailURL = bilibiliapi.ImageURL(info.Pic)
	opened.Duration = time.Duration(page.Duration) * time.Second
	if opened.Duration == 0 {
		opened.Duration = time.Duration(info.Duration) * time.Second
	}
	return opened, nil
}

func openFFmpeg(streamURL string, seekSec float64, headers map[string]string) (parsers.Opened, error) {
	cmd := ffmpegparser.NewPCMCommandHeaders(streamURL, seekSec, true,
		"bilibili-link", bilibiliapi.UserAgent, headers)
	r, cleanup, err := ffmpegparser.OpusReader(cmd, "bilibili")
	if err != nil {
		return parsers.Opened{}, err
	}
	return parsers.Opened{Reader: r, Cleanup: cleanup}, nil
}

func selectPage(info bilibiliapi.VideoInfo, requested int) (bilibiliapi.Page, error) {
	if requested < 1 {
		requested = 1
	}
	if len(info.Pages) == 0 {
		if requested != 1 || info.CID == 0 {
			return bilibiliapi.Page{}, fmt.Errorf("bilibili: page %d not found", requested)
		}
		return bilibiliapi.Page{
			CID:      info.CID,
			Page:     1,
			Duration: info.Duration,
		}, nil
	}

	for _, page := range info.Pages {
		if page.Page != requested {
			continue
		}
		if page.CID == 0 {
			return bilibiliapi.Page{}, errors.New("bilibili: page has no cid")
		}
		return page, nil
	}
	return bilibiliapi.Page{}, fmt.Errorf("bilibili: page %d not found", requested)
}
