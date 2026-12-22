package ffmpeg

import (
	"bytes"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/rs/zerolog"
)

// FFmpegPath is the ffmpeg binary invoked by all parsers; override for non-PATH
// installs.
var FFmpegPath = "ffmpeg"

var logPtr atomic.Pointer[zerolog.Logger]

// SetLogger sets the package logger used for ffmpeg stderr classification.
// Safe for concurrent use; call once at process startup.
func SetLogger(l zerolog.Logger) {
	logPtr.Store(&l)
}

func logger() zerolog.Logger {
	if l := logPtr.Load(); l != nil {
		return *l
	}
	return zerolog.Nop()
}

// NewPCMCommand builds the ffmpeg invocation shared by all parsers: decode
// input (a URL or "pipe:0") to raw PCM s16le 48kHz stereo on stdout. reconnect
// adds HTTP reconnect flags (URL inputs only). Stderr is classified and logged
// line-by-line under tag via the package logger; exec.Cmd owns the stderr copy
// and Wait synchronizes with it, so there is no StderrPipe-vs-Wait race.
func NewPCMCommand(input string, seekSec float64, reconnect bool, tag string) *exec.Cmd {
	return NewPCMCommandUA(input, seekSec, reconnect, tag, "")
}

// NewPCMCommandUA is NewPCMCommand with an HTTP User-Agent for URL inputs
// ("" keeps ffmpeg's default). Callers pass the UA of the client that obtained
// the stream URL so the fetch stays faithful to it; some CDNs do gate on it.
// googlevideo, measured, does not — what it gates on is the issuing InnerTube
// client (see kkdai.VisionOSClient), so don't treat this as a 403 remedy.
func NewPCMCommandUA(input string, seekSec float64, reconnect bool, tag, userAgent string) *exec.Cmd {
	return NewPCMCommandHeaders(input, seekSec, reconnect, tag, userAgent, nil)
}

// NewPCMCommandHeaders is NewPCMCommandUA with extra HTTP headers for URL
// inputs. Header names are sorted so the argument list is deterministic; the
// User-Agent stays in its own option because ffmpeg reads it separately.
func NewPCMCommandHeaders(input string, seekSec float64, reconnect bool, tag, userAgent string, headers map[string]string) *exec.Cmd {
	args := make([]string, 0, 21)
	if seekSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", seekSec))
	}
	if reconnect {
		args = append(args, "-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "5")
	}
	if userAgent != "" {
		args = append(args, "-user_agent", userAgent)
	}
	if len(headers) > 0 {
		names := make([]string, 0, len(headers))
		for name := range headers {
			names = append(names, name)
		}
		sort.Strings(names)

		var block strings.Builder
		for _, name := range names {
			block.WriteString(name)
			block.WriteString(": ")
			block.WriteString(headers[name])
			block.WriteString("\r\n")
		}
		args = append(args, "-headers", block.String())
	}
	args = append(args,
		"-i", input,
		"-f", "s16le",
		"-ar", fmt.Sprintf("%d", sampleRate),
		"-ac", fmt.Sprintf("%d", channels),
		"-loglevel", "warning",
		"pipe:1",
	)
	cmd := exec.Command(FFmpegPath, args...)
	cmd.Stderr = &stderrLineWriter{tag: tag}
	return cmd
}

// stderrLineWriter splits ffmpeg stderr into lines: likely-failure lines log at
// Warn, the rest at Debug to limit noise.
type stderrLineWriter struct {
	tag string
	buf []byte
}

func (w *stderrLineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.logLine(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
}

func (w *stderrLineWriter) logLine(line string) {
	if line == "" {
		return
	}
	low := strings.ToLower(line)
	important := strings.Contains(low, "403") ||
		strings.Contains(low, "forbidden") ||
		strings.Contains(low, "server returned 4") ||
		strings.Contains(low, "unable to") ||
		strings.Contains(low, "error while") ||
		strings.Contains(low, "conversion failed")
	l := logger()
	evt := l.Debug()
	if important {
		evt = l.Warn()
	}
	evt.Str("component", "ffmpeg").Str("parser", w.tag).Str("raw", line).Msg("ffmpeg_stderr")
}
