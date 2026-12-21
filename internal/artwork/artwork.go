// Package artwork turns an MPRIS mpris:artUrl into one square album cover for
// the media card and opill. It accepts local file:// paths, data: URIs and
// secure public HTTPS artwork (including legacy Spotify image URLs rewritten
// to the public CDN), decodes JPEG/PNG/GIF/WebP with the standard library and
// golang.org/x/image/webp, centre-crops and scales to the requested thumbnail
// size. One successful thumbnail is cached per loader; remote failure
// cooldowns are bounded and expiry is checked only on later requests.
package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// ThumbnailSize is the default logical edge of the cover in the card.
	ThumbnailSize = 96
	// A source image is capped at 2 MiB and 16 megapixels locally; remote
	// HTTPS sources use a tighter 4 megapixel and 4096 px dimension cap.
	maxSourceBytes     = 2 << 20
	maxSourcePixels    = 16 << 20
	maxRemotePixels    = 4 << 20
	maxRemoteDimension = 4096
	maxThumbnailSize   = 512
	maxFailureEntries  = 4
	// A base64 data URI never needs more encoded bytes than this for a source
	// under maxSourceBytes; the length is checked before decoding.
	maxEncodedDataBytes = (maxSourceBytes+2)/3*4 + 4
)

var (
	errUnsupported  = errors.New("artwork: unsupported URI")
	errTooLarge     = errors.New("artwork: image over the size cap")
	errInvalidImage = errors.New("artwork: invalid image")
)

type cacheKey struct {
	uri  string
	size int
}

type cacheEntry struct {
	key   cacheKey
	image *image.NRGBA
}

type failureEntry struct {
	key     cacheKey
	retryAt time.Time
}

type artRequest struct {
	key        cacheKey
	original   string
	generation uint64
	onDone     func(string, *image.NRGBA, bool)
}

// Loader caches one successful thumbnail and up to four remote HTTPS failure
// cooldowns. Request is asynchronous and coalesced: one worker and one
// pending slot, and a superseding request cancels the active fetch instead of
// spawning a goroutine per URL.
type Loader struct {
	mu                 sync.Mutex
	cache              *cacheEntry
	failures           []failureEntry
	networkCooldownEnd time.Time
	generation         uint64
	active             *artRequest
	activeCancel       context.CancelFunc
	pending            *artRequest
	running            bool
	fetch              func(context.Context, string) ([]byte, error)
	now                func() time.Time
}

func NewLoader() *Loader { return &Loader{} }

func (l *Loader) clock() time.Time {
	if l != nil && l.now != nil {
		return l.now()
	}
	return time.Now()
}

func (l *Loader) fetcher() func(context.Context, string) ([]byte, error) {
	if l != nil && l.fetch != nil {
		return l.fetch
	}
	return fetchHTTPS
}

func normalizeSize(size int) int {
	if size <= 0 {
		return ThumbnailSize
	}
	if size > maxThumbnailSize {
		return maxThumbnailSize
	}
	return size
}

// Release cancels active and pending work and discards every retained cache
// entry, failure cooldown and source reference.
func (l *Loader) Release() {
	l.mu.Lock()
	l.generation++
	if l.activeCancel != nil {
		l.activeCancel()
		l.activeCancel = nil
	}
	l.active = nil
	l.pending = nil
	l.cache = nil
	l.failures = nil
	l.networkCooldownEnd = time.Time{}
	l.mu.Unlock()
}

// Cancel invalidates active and pending requests immediately while preserving
// completed cache entries.
func (l *Loader) Cancel() {
	l.mu.Lock()
	l.generation++
	if l.activeCancel != nil {
		l.activeCancel()
		l.activeCancel = nil
	}
	l.active = nil
	l.pending = nil
	l.mu.Unlock()
}

func (l *Loader) pruneFailuresLocked(now time.Time) {
	keep := l.failures[:0]
	for _, entry := range l.failures {
		if entry.retryAt.After(now) {
			keep = append(keep, entry)
		}
	}
	for i := len(keep); i < len(l.failures); i++ {
		l.failures[i] = failureEntry{}
	}
	l.failures = keep
}

func (l *Loader) failureForLocked(key cacheKey) (time.Time, bool) {
	for i := range l.failures {
		if l.failures[i].key == key {
			return l.failures[i].retryAt, true
		}
	}
	return time.Time{}, false
}

func (l *Loader) addFailureLocked(key cacheKey, retryAt, now time.Time) {
	l.pruneFailuresLocked(now)
	for i := range l.failures {
		if l.failures[i].key == key {
			l.failures[i].retryAt = retryAt
			return
		}
	}
	if len(l.failures) >= maxFailureEntries {
		copy(l.failures, l.failures[len(l.failures)-maxFailureEntries+1:])
		l.failures[len(l.failures)-1] = failureEntry{key: key, retryAt: retryAt}
		return
	}
	l.failures = append(l.failures, failureEntry{key: key, retryAt: retryAt})
}

func (l *Loader) removeFailureLocked(key cacheKey) {
	keep := l.failures[:0]
	for _, entry := range l.failures {
		if entry.key != key {
			keep = append(keep, entry)
		}
	}
	for i := len(keep); i < len(l.failures); i++ {
		l.failures[i] = failureEntry{}
	}
	l.failures = keep
}

// RetryAt returns the failure cooldown deadline for a matching normalized key
// (or 0 when eligible). Expired entries are not retained and no timer is
// created.
func (l *Loader) RetryAt(uri string, size int) time.Time {
	normalized, ok := NormalizeURI(uri)
	if !ok {
		return time.Time{}
	}
	key := cacheKey{uri: normalized, size: normalizeSize(size)}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock()
	l.pruneFailuresLocked(now)
	var deadline time.Time
	if retryAt, found := l.failureForLocked(key); found && retryAt.After(now) {
		deadline = retryAt
	}
	if isRemoteURI(normalized) && l.networkCooldownEnd.After(now) && l.networkCooldownEnd.After(deadline) {
		deadline = l.networkCooldownEnd
	}
	return deadline
}

// cancelOutstandingLocked invalidates the active and pending loader work
// immediately so a cached result or superseding request cannot be overtaken by
// an older completion.
func (l *Loader) cancelOutstandingLocked() {
	l.generation++
	if l.activeCancel != nil {
		l.activeCancel()
		l.activeCancel = nil
	}
	l.active = nil
	l.pending = nil
}

// Request loads a square thumbnail asynchronously and calls onDone with the
// caller's original URI. Invalid or empty URIs cancel obsolete work and
// deliver a fallback synchronously. Cache hits also complete synchronously.
func (l *Loader) Request(uri string, size int, onDone func(uri string, cover *image.NRGBA, ok bool)) {
	size = normalizeSize(size)
	normalized, ok := NormalizeURI(uri)
	if !ok {
		l.mu.Lock()
		l.generation++
		if l.activeCancel != nil {
			l.activeCancel()
			l.activeCancel = nil
		}
		l.active = nil
		l.pending = nil
		l.mu.Unlock()
		if onDone != nil {
			onDone(uri, nil, false)
		}
		return
	}
	key := cacheKey{uri: normalized, size: size}
	now := l.clock()

	l.mu.Lock()
	if l.cache != nil && l.cache.key == key {
		// Resolve a positive cache hit before any failure or network cooldown,
		// and supersede any unrelated outstanding work.
		cover := l.cache.image
		if l.active != nil || l.pending != nil || l.running {
			l.cancelOutstandingLocked()
		}
		l.mu.Unlock()
		if onDone != nil {
			onDone(uri, cover, true)
		}
		return
	}
	l.pruneFailuresLocked(now)
	if isRemoteURI(normalized) {
		if retryAt, found := l.failureForLocked(key); found && now.Before(retryAt) {
			l.cancelOutstandingLocked()
			l.mu.Unlock()
			if onDone != nil {
				onDone(uri, nil, false)
			}
			return
		}
		if l.networkCooldownEnd.After(now) {
			l.cancelOutstandingLocked()
			l.mu.Unlock()
			if onDone != nil {
				onDone(uri, nil, false)
			}
			return
		}
	}
	if l.active != nil && l.active.key == key {
		l.generation++
		l.active.generation = l.generation
		l.active.original = uri
		l.active.onDone = onDone
		l.mu.Unlock()
		return
	}
	if l.pending != nil && l.pending.key == key {
		l.generation++
		l.pending.generation = l.generation
		l.pending.original = uri
		l.pending.onDone = onDone
		l.mu.Unlock()
		return
	}
	l.generation++
	generation := l.generation
	if l.activeCancel != nil {
		l.activeCancel()
		l.activeCancel = nil
	}
	l.active = nil
	request := &artRequest{
		key:        key,
		original:   uri,
		generation: generation,
		onDone:     onDone,
	}
	if l.running {
		l.pending = request
		l.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.active = request
	l.activeCancel = cancel
	l.running = true
	l.mu.Unlock()

	go l.runWorker(ctx, request)
}

func (l *Loader) runWorker(ctx context.Context, req *artRequest) {
	for {
		cover, err := l.loadWithContext(ctx, req.key.uri, req.key.size)
		now := l.clock()

		l.mu.Lock()
		current := l.active == req && req.generation == l.generation
		deliverURI := ""
		var deliver func(string, *image.NRGBA, bool)
		deliverCover := cover
		deliverOK := false
		if current {
			if err == nil && cover != nil {
				if l.cache == nil {
					l.cache = &cacheEntry{key: req.key, image: cover}
				} else {
					l.cache.key = req.key
					l.cache.image = cover
				}
				l.removeFailureLocked(req.key)
				deliverURI = req.original
				deliver = req.onDone
				deliverOK = true
			} else {
				if err == nil {
					err = errInvalidImage
				}
				if isRemoteURI(req.key.uri) && !isCancellation(err, ctx) {
					if cooldown, network := classifyArtFailure(err); cooldown > 0 {
						l.addFailureLocked(req.key, now.Add(cooldown), now)
						if network {
							until := now.Add(networkCooldown)
							if until.After(l.networkCooldownEnd) {
								l.networkCooldownEnd = until
							}
						}
					}
				}
				deliverURI = req.original
				deliver = req.onDone
				deliverOK = false
				deliverCover = nil
			}
		}
		next := l.pending
		l.pending = nil
		var nextCtx context.Context
		if next != nil {
			var cancel context.CancelFunc
			nextCtx, cancel = context.WithCancel(context.Background())
			l.active = next
			l.activeCancel = cancel
		} else {
			l.active = nil
			l.activeCancel = nil
			l.running = false
		}
		l.mu.Unlock()

		if current && deliver != nil {
			deliver(deliverURI, deliverCover, deliverOK)
		}
		if next == nil {
			return
		}
		ctx = nextCtx
		req = next
	}
}

func isCancellation(err error, ctx context.Context) bool {
	return errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled)
}

func classifyArtFailure(err error) (time.Duration, bool) {
	if err == nil || errors.Is(err, context.Canceled) {
		return 0, false
	}
	if errors.Is(err, errTooLarge) || errors.Is(err, errInvalidImage) ||
		errors.Is(err, errInvalidResponse) || errors.Is(err, errUnsupported) ||
		errors.Is(err, errBlockedDestination) {
		return 5 * time.Minute, false
	}
	var status *httpStatusError
	if errors.As(err, &status) {
		switch {
		case status.code == 429:
			if status.retryAfter > 0 {
				return status.retryAfter, false
			}
			return 60 * time.Second, false
		case status.code >= 500 && status.code <= 599:
			return 30 * time.Second, false
		default:
			return 5 * time.Minute, false
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return 30 * time.Second, true
	}
	if errors.Is(err, errNetworkFailure) {
		return 30 * time.Second, true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return 30 * time.Second, true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return 30 * time.Second, true
	}
	if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETDOWN) || errors.Is(err, syscall.EHOSTDOWN) ||
		errors.Is(err, syscall.ECONNREFUSED) {
		return 30 * time.Second, true
	}
	// Unknown fetch failures still cool down briefly; cancellation handled
	// separately and content/decode errors are wrapped above.
	return 30 * time.Second, false
}

func (l *Loader) loadWithContext(ctx context.Context, normalized string, size int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var data []byte
	var err error
	remote := isRemoteURI(normalized)
	if remote {
		data, err = l.fetcher()(ctx, normalized)
	} else {
		data, err = read(ctx, normalized)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return decodeThumbnail(ctx, data, size, remote)
}

func load(ctx context.Context, uri string, size int) (*image.NRGBA, error) {
	normalized, ok := NormalizeURI(uri)
	if !ok {
		return nil, errUnsupported
	}
	size = normalizeSize(size)
	var data []byte
	var err error
	remote := isRemoteURI(normalized)
	if remote {
		data, err = fetchHTTPS(ctx, normalized)
	} else {
		data, err = read(ctx, normalized)
	}
	if err != nil {
		return nil, err
	}
	return decodeThumbnail(ctx, data, size, remote)
}

// decodeThumbnail validates encoded bytes and dimensions before decoding,
// crops/scales to size×size, and retains only the output thumbnail. The
// optional remote flag applies the tighter remote pixel and dimension limits.
func decodeThumbnail(ctx context.Context, data []byte, size int, remote ...bool) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errInvalidImage
	}
	if len(data) > maxSourceBytes {
		return nil, errTooLarge
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, errInvalidImage
	}
	remoteLimits := len(remote) > 0 && remote[0]
	maxPixels := maxSourcePixels
	if remoteLimits {
		maxPixels = maxRemotePixels
		if config.Width > maxRemoteDimension || config.Height > maxRemoteDimension {
			return nil, errTooLarge
		}
	}
	if config.Width > maxPixels/config.Height {
		return nil, errTooLarge
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errInvalidImage
	}
	bounds := decoded.Bounds()
	if bounds.Dx() != config.Width || bounds.Dy() != config.Height {
		return nil, errInvalidImage
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return thumbnail(decoded, normalizeSize(size)), nil
}

func read(ctx context.Context, uri string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	normalized, ok := NormalizeURI(uri)
	if !ok || isRemoteURI(normalized) {
		return nil, errUnsupported
	}
	var data []byte
	var err error
	if len(normalized) >= 5 && normalized[:5] == "data:" {
		data, err = readDataURI(normalized)
	} else {
		data, err = readFileURI(ctx, normalized)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

func readFileURI(ctx context.Context, uri string) ([]byte, error) {
	parsed, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}
	if parsed.Host != "" && parsed.Host != "localhost" {
		return nil, errUnsupported
	}
	if err := ctx.Err(); err != nil {
		return nil, err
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
	comma := strings.IndexByte(uri, ',')
	if comma < 0 {
		return nil, errUnsupported
	}
	header := uri[len("data:"):comma]
	payload := uri[comma+1:]
	if len(header) >= len(";base64") && strings.EqualFold(header[len(header)-len(";base64"):], ";base64") {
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
