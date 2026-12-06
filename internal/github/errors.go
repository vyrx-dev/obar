package github

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// FailureKind is the class of a failed gh call. It is the only failure detail
// the bar ever shows or logs: response bodies, stderr and headers other than
// the status class are dropped on purpose.
type FailureKind uint8

const (
	KindOther FailureKind = iota
	KindUnavailable
	KindAuth
	KindScope
	KindRateLimit
	KindTimeout
	KindDecode
)

// Failure is a classified gh failure. Status is the HTTP status when the CLI
// printed one and zero otherwise.
type Failure struct {
	Kind   FailureKind
	Status int
	// Reset is the GitHub rate-limit reset from X-RateLimit-Reset when the
	// server supplied one. It is the only header value the bar keeps.
	Reset time.Time
}

func (f Failure) Error() string {
	switch f.Kind {
	case KindUnavailable:
		return "gh is not installed"
	case KindAuth:
		return "gh is not authenticated"
	case KindScope:
		return "gh token is missing the notifications scope"
	case KindRateLimit:
		if !f.Reset.IsZero() {
			return fmt.Sprintf("github rate limit reached until %s", f.Reset.Local().Format("15:04"))
		}
		return "github rate limit reached"
	case KindTimeout:
		return "github request timed out"
	case KindDecode:
		return "github returned an unexpected response"
	default:
		if f.Status != 0 {
			return "github request failed"
		}
		return "gh command failed"
	}
}

// KindOf returns the class of a failure; an unclassified error reads as
// KindOther.
func KindOf(err error) FailureKind {
	var failure Failure
	if errors.As(err, &failure) {
		return failure.Kind
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return KindTimeout
	case errors.Is(err, ErrNoCLI), errors.Is(err, exec.ErrNotFound):
		return KindUnavailable
	default:
		return KindOther
	}
}
