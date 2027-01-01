package gandiv5

import (
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
	"github.com/go-gandi/go-gandi/types"
)

// The Gandi API sometimes fails a request that works when it is sent
// again, usually with "500: The server has either erred or is incapable of
// performing the requested operation". go-gandi does not retry, so the
// provider does.
//
// Every request the provider makes can be repeated safely:
//
//   - GETs change nothing.
//   - Updates are PUTs that replace the record set.
//   - Creating a record set that already exists with the same values
//     succeeds (it is a conflict, 409, only if the values differ), so a
//     create that did its work before failing can be sent again.
//   - Deleting a record set that is already gone succeeds.

// Retry settings. Variables, so that tests can shorten the delays.
var (
	retryMaxAttempts = 5
	retryDelay       = 2 * time.Second  // Before the first retry; then doubled.
	retryMaxDelay    = 30 * time.Second // The longest wait between attempts.
	retryJitter      = 500 * time.Millisecond
)

// withRetry calls fn, and calls it again after a pause if it fails in a way
// that is worth retrying (see retryable). It returns the result of the last
// attempt. what describes the request, for the warning printed before each
// retry.
func withRetry[R any](what string, fn func() (R, error)) (R, error) {
	policy := retrypolicy.NewBuilder[R]().
		HandleIf(func(_ R, err error) bool { return retryable(err) }).
		WithMaxAttempts(retryMaxAttempts).
		WithBackoff(retryDelay, retryMaxDelay).
		WithJitter(retryJitter).
		// Return Gandi's error, not failsafe's "retries exceeded".
		ReturnLastFailure().
		OnRetryScheduled(func(e failsafe.ExecutionScheduledEvent[R]) {
			printer.Warnf("Gandi API: %s failed (attempt %d of %d), retrying in %s: %v\n",
				what, e.Attempts(), retryMaxAttempts, e.Delay.Round(100*time.Millisecond), e.LastError())
		}).
		Build()
	return failsafe.With(policy).Get(fn)
}

// withRetryErr is withRetry for a request that returns only an error.
func withRetryErr(what string, fn func() error) error {
	_, err := withRetry(what, func() (struct{}, error) { return struct{}{}, fn() })
	return err
}

// nonJSONStatusRe matches the error go-gandi returns when an error response
// is not JSON (for example, a 502 page from a proxy), which is not a
// *types.RequestError.
var nonJSONStatusRe = regexp.MustCompile(`^Response body is not json for status (\d+)$`)

// retryable reports whether err means the request might succeed if it is
// sent again: the server was overloaded (429) or failed (5xx).
func retryable(err error) bool {
	if err == nil {
		return false
	}
	if re, ok := errors.AsType[*types.RequestError](err); ok {
		return retryableStatus(re.StatusCode)
	}
	if m := nonJSONStatusRe.FindStringSubmatch(err.Error()); m != nil {
		code, _ := strconv.Atoi(m[1])
		return retryableStatus(code)
	}
	return false
}

// retryableStatus reports whether an HTTP status code is worth retrying.
func retryableStatus(code int) bool {
	switch code {
	case 429, // Too Many Requests
		500, // Internal Server Error: what Gandi returns when it is struggling.
		502, // Bad Gateway
		503, // Service Unavailable
		504: // Gateway Timeout
		return true
	}
	return false
}
