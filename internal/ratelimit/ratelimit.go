// Package ratelimit translates data-layer rate-limit outcomes into HTTP 429
// semantics: a scope label, a human-readable message and a Retry-After hint
// in whole seconds.
package ratelimit

import (
	"errors"
	"math"

	"github.com/ety001/agent-context-share/internal/store"
)

// Scope labels of the 429 body, mirroring the API contract.
const (
	ScopeIPHourly    = "ip_hourly"
	ScopeDailyGlobal = "daily_global"
)

// minRetryAfterSeconds keeps the Retry-After hint positive even when the
// exhausted bucket resets within the current second.
const minRetryAfterSeconds = 1

// messages holds the human-readable 429 text per scope.
var messages = map[string]string{
	ScopeIPHourly:    "too many shares from this IP in the current hour, try again later",
	ScopeDailyGlobal: "global daily creation limit reached, try again later",
}

// Limited is the 429 semantics derived from a store rate-limit error.
type Limited struct {
	Scope      string // ip_hourly | daily_global
	RetryAfter int    // whole seconds until the exhausted bucket resets; >= 1
	Message    string
}

// FromError converts a store rate-limit error into 429 semantics; ok is false
// when err is not a rate-limit rejection.
func FromError(err error) (Limited, bool) {
	var rlErr *store.RateLimitError
	if !errors.As(err, &rlErr) {
		return Limited{}, false
	}

	scope := string(rlErr.Scope)
	seconds := int(math.Ceil(rlErr.RetryAfter.Seconds()))
	if seconds < minRetryAfterSeconds {
		seconds = minRetryAfterSeconds
	}
	message, ok := messages[scope]
	if !ok {
		message = "rate limit exceeded, try again later"
	}
	return Limited{Scope: scope, RetryAfter: seconds, Message: message}, true
}
