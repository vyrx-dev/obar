package artwork

// RequestKey identifies one artwork presentation request: track generation,
// canonical URI and physical thumbnail size. Callers keep their own request or
// session tokens across close/reopen and A→B→A; the loader cache itself stays
// keyed by URI plus physical size.
type RequestKey struct {
	TrackGeneration uint64
	URI             string
	Size            int
}

// NormalizeSize computes the clamped physical thumbnail size for a logical
// pixel size and output scale.
func NormalizeSize(logicalSize, scale int) int {
	if scale < 1 {
		scale = 1
	}
	return normalizeSize(logicalSize * scale)
}

// NewRequestKey normalizes scale and physical size then canonicalizes rawURI.
// An unsupported URI becomes an empty URI in the returned key.
func NewRequestKey(trackGeneration uint64, rawURI string, logicalSize, scale int) RequestKey {
	size := NormalizeSize(logicalSize, scale)
	normalized, ok := NormalizeURI(rawURI)
	if !ok {
		normalized = ""
	}
	return RequestKey{TrackGeneration: trackGeneration, URI: normalized, Size: size}
}

// Valid reports whether the key carries a supported canonical URI.
func (k RequestKey) Valid() bool { return k.URI != "" }

// Remote reports whether the key requests a guarded public HTTPS fetch.
func (k RequestKey) Remote() bool { return isRemoteURI(k.URI) }

// SameRemote reports whether two keys share one remote URI and physical size,
// independent of track generation.
func (k RequestKey) SameRemote(other RequestKey) bool {
	return k.URI != "" && k.URI == other.URI && k.Size == other.Size && isRemoteURI(k.URI)
}
