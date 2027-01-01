package gandiv5

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/go-gandi/go-gandi/types"
)

// fastRetries shortens the delays between attempts for the duration of a test.
func fastRetries(t *testing.T) {
	t.Helper()
	d, md, j := retryDelay, retryMaxDelay, retryJitter
	retryDelay, retryMaxDelay, retryJitter = time.Millisecond, time.Millisecond, 0
	t.Cleanup(func() { retryDelay, retryMaxDelay, retryJitter = d, md, j })
}

func requestError(code int) error {
	return &types.RequestError{StatusCode: code, Err: fmt.Errorf("%d: some message", code)}
}

func TestRetryable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"429", requestError(429), true},
		{"500", requestError(500), true},
		{"502", requestError(502), true},
		{"503", requestError(503), true},
		{"504", requestError(504), true},
		{"400", requestError(400), false},
		{"401", requestError(401), false},
		{"404", requestError(404), false},
		{"409", requestError(409), false},
		{"wrapped 500", fmt.Errorf("ret=000: %w", requestError(500)), true},
		{"non-JSON 502", errors.New("Response body is not json for status 502"), true},
		{"non-JSON 409", errors.New("Response body is not json for status 409"), false},
		{"other error", errors.New("Fail to json.Marshal request params"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := retryable(tt.err); got != tt.want {
				t.Errorf("retryable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestWithRetry(t *testing.T) {
	fastRetries(t)
	tests := []struct {
		name         string
		errs         []error // Returned by successive attempts; then success.
		wantAttempts int
		wantErr      error
	}{
		{"succeeds at once", nil, 1, nil},
		{"succeeds after two 500s", []error{requestError(500), requestError(500)}, 3, nil},
		{"succeeds after a 429", []error{requestError(429)}, 2, nil},
		{"does not retry a 409", []error{requestError(409)}, 1, requestError(409)},
		{
			"gives up after the last attempt, returning Gandi's error",
			[]error{requestError(500), requestError(500), requestError(500), requestError(500), requestError(503)},
			5, requestError(503),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempts := 0
			got, err := withRetry("test", func() (string, error) {
				attempts++
				if attempts <= len(tt.errs) {
					return "", tt.errs[attempts-1]
				}
				return "ok", nil
			})
			if attempts != tt.wantAttempts {
				t.Errorf("attempts = %d, want %d", attempts, tt.wantAttempts)
			}
			if tt.wantErr == nil {
				if err != nil || got != "ok" {
					t.Errorf("got (%q, %v), want (\"ok\", nil)", got, err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr.Error() {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestWithRetryErr(t *testing.T) {
	fastRetries(t)
	attempts := 0
	err := withRetryErr("test", func() error {
		attempts++
		if attempts == 1 {
			return requestError(500)
		}
		return nil
	})
	if err != nil || attempts != 2 {
		t.Errorf("got err=%v after %d attempts, want nil after 2", err, attempts)
	}
}
