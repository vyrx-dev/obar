// Package artwork turns an MPRIS mpris:artUrl into one square album cover for
// the media card. It accepts local file:// paths and data: URIs, decodes with
// the standard library, crops the centre square and scales it to the requested
// thumbnail size. One cover is cached per URL and size, so an open card, a
// paused player and a reopened track cost no work. Remote http(s) art is
// deliberately deferred: linking the TLS/HTTP stack costs about 4.9 MB of binary
// for a thumbnail that most players on this host publish as a local temp file.
package artwork

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/image/draw"
)

const (
	// ThumbnailSize is the default logical edge of the cover in the card.
	ThumbnailSize = 96
	// A source image is capped at 2 MB and 16 megapixels, so a hostile or
	// accidental huge file cannot exhaust memory before it is scaled.
	maxSourceBytes  = 2 << 20
	maxSourcePixels = 16 << 20
	// A base64 data URI never needs more encoded bytes than this for a source
	// under maxSourceBytes; the length is checked before decoding.
	maxEncodedDataBytes = (maxSourceBytes+2)/3*4 + 4
)

var (
	errUnsupported = errors.New("artwork: unsupported URI")
	errTooLarge    = errors.New("artwork: image over the size cap")
)

// Loader caches one cover. Load is blocking and meant to run off the Wayland
// dispatch path; Release drops the cache when the card closes or the track
// changes. Request is the asynchronous, coalesced form the card uses: one
// worker and one pending slot, so a rapid track change never spawns one
// goroutine per URL.
type Loader struct {
	mu         sync.Mutex
	key        string
	image      *image.NRGBA
	ok         bool
	generation uint64
	// loadMu serialises decoding, so a fast-changing art URL cannot start
	// concurrent 16 MP decodes. A queued request whose generation was
	// superseded returns without decoding.
	loadMu sync.Mutex
	// pending is the one in-flight request waiting behind the running worker;
	// a newer Request overwrites it.
	pending *artRequest
	// running is true while the single worker goroutine is alive.
	running bool
}

// artRequest is one Request queued behind the running worker.
type artRequest struct {
	uri        string
	size       int
	generation uint64
	onDone     func(uri string, cover *image.NRGBA, ok bool)
}

func NewLoader() *Loader { return &Loader{} }

// Load returns a square thumbnail for uri. It reports false for an absent,
// unsupported, oversized or undecodable image, which the card draws as its
// neutral placeholder.
func (l *Loader) Load(uri string, size int) (*image.NRGBA, bool) {
	if strings.TrimSpace(uri) == "" {
		return nil, false
	}
	if size <= 0 {
		size = ThumbnailSize
	}
	key := uri + "@" + strconv.Itoa(size)

	l.mu.Lock()
	if l.key == key {
		image, ok := l.image, l.ok
		l.mu.Unlock()
		return image, ok
	}
	l.generation++
	generation := l.generation
	l.mu.Unlock()

	l.loadMu.Lock()
	defer l.loadMu.Unlock()

	// A newer URL or a Release may have arrived while this request waited.
	l.mu.Lock()
	if l.generation != generation {
		l.mu.Unlock()
		return nil, false
	}
	l.mu.Unlock()

	thumbnail, ok := load(uri, size)

	l.mu.Lock()
	if l.generation != generation {
		l.mu.Unlock()
		return nil, false
	}
	l.key, l.image, l.ok = key, thumbnail, ok
	l.mu.Unlock()
	return thumbnail, ok
}

// Release drops the cached cover and invalidates any load still in flight, so
// it cannot repopulate the slot afterwards.
func (l *Loader) Release() {
	l.mu.Lock()
	l.generation++
	l.key, l.image, l.ok = "", nil, false
	l.pending = nil
	l.mu.Unlock()
}

// Request loads a square thumbnail asynchronously and calls onDone with the
// result once it is ready. At most one worker goroutine and one pending request
// exist at a time: a burst of Requests overwrites the pending slot instead of
// spawning a goroutine per URL, so the last URL wins and the dropped ones never
// fire their callback. Release clears the pending slot and invalidates the
// running load.
func (l *Loader) Request(uri string, size int, onDone func(uri string, cover *image.NRGBA, ok bool)) {
	if strings.TrimSpace(uri) == "" {
		if onDone != nil {
			onDone(uri, nil, false)
		}
		return
	}
	if size <= 0 {
		size = ThumbnailSize
	}
	key := uri + "@" + strconv.Itoa(size)

	l.mu.Lock()
	if l.key == key {
		cover, ok := l.image, l.ok
		l.mu.Unlock()
		if onDone != nil {
			onDone(uri, cover, ok)
		}
		return
	}
	l.generation++
	generation := l.generation
	if l.running {
		l.pending = &artRequest{uri: uri, size: size, generation: generation, onDone: onDone}
		l.mu.Unlock()
		return
	}
	l.running = true
	l.mu.Unlock()

	go l.runWorker(uri, size, generation, onDone)
}

// runWorker decodes one request then drains the pending slot, one at a time,
// until nothing is waiting. It stores a result only while its generation is
// still current, so a Release or a newer Request cannot be overwritten by a
// stale decode.
func (l *Loader) runWorker(uri string, size int, generation uint64, onDone func(uri string, cover *image.NRGBA, ok bool)) {
	for {
		key := uri + "@" + strconv.Itoa(size)
		thumbnail, ok := load(uri, size)

		l.mu.Lock()
		if l.generation == generation {
			l.key, l.image, l.ok = key, thumbnail, ok
		}
		pending := l.pending
		l.pending = nil
		if pending == nil {
			l.running = false
		}
		l.mu.Unlock()

		if onDone != nil {
			onDone(uri, thumbnail, ok)
		}

		if pending == nil {
			return
		}
		uri, size, generation, onDone = pending.uri, pending.size, pending.generation, pending.onDone
	}
}

func load(uri string, size int) (*image.NRGBA, bool) {
	data, err := read(uri)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, false
	}
	if int64(config.Width)*int64(config.Height) > maxSourcePixels {
		return nil, false
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	return thumbnail(source, size), true
}

// read returns the raw bytes behind uri. Local files and data URIs are read
// directly; anything else, including an http(s) URL, is unsupported in v1.
func read(uri string) ([]byte, error) {
	lower := strings.ToLower(uri)
	switch {
	case strings.HasPrefix(lower, "data:"):
		return readDataURI(uri)
	case strings.HasPrefix(lower, "file:"):
		return readFileURI(uri)
	default:
		return nil, errUnsupported
	}
}

func readFileURI(uri string) ([]byte, error) {
	parsed, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}
	if parsed.Host != "" && parsed.Host != "localhost" {
		return nil, errUnsupported
	}
	// O_NONBLOCK keeps the open from blocking on a FIFO or device; O_CLOEXEC
	// keeps the descriptor from leaking to any child. The regular-file check
	// below rejects everything but a plain file, so a named pipe, device or
	// socket is never read.
	fd, err := syscall.Open(parsed.Path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), parsed.Path)
	if file == nil {
		syscall.Close(fd)
		return nil, os.ErrInvalid
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errUnsupported
	}
	return readLimited(file)
}

func readDataURI(uri string) ([]byte, error) {
	comma := strings.Index(uri, ",")
	if comma < 0 {
		return nil, errUnsupported
	}
	header := uri[len("data:"):comma]
	payload := uri[comma+1:]
	if strings.HasSuffix(strings.ToLower(header), ";base64") {
		if len(payload) > maxEncodedDataBytes {
			return nil, errTooLarge
		}
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(payload)
		}
		if err != nil {
			return nil, err
		}
		if len(decoded) > maxSourceBytes {
			return nil, errTooLarge
		}
		return decoded, nil
	}
	if len(payload) > maxSourceBytes {
		return nil, errTooLarge
	}
	decoded, err := url.PathUnescape(payload)
	if err != nil {
		return nil, err
	}
	if len(decoded) > maxSourceBytes {
		return nil, errTooLarge
	}
	return []byte(decoded), nil
}

func readLimited(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSourceBytes {
		return nil, errTooLarge
	}
	return data, nil
}

// thumbnail centre-crops source to a square and scales it to size×size.
func thumbnail(source image.Image, size int) *image.NRGBA {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	side := width
	if height < side {
		side = height
	}
	crop := image.Rect(
		bounds.Min.X+(width-side)/2,
		bounds.Min.Y+(height-side)/2,
		bounds.Min.X+(width-side)/2+side,
		bounds.Min.Y+(height-side)/2+side,
	)
	target := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(target, target.Bounds(), source, crop, draw.Src, nil)
	return target
}
