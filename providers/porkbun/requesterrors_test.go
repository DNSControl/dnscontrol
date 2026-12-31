package porkbun

import (
	"errors"
	"net/http"
	"testing"
)

var errNoResponse = errors.New("no response")

type offlineTransport struct{ requests int }

func (o *offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	o.requests++
	return nil, errNoResponse
}

func TestRequestErrorIsReturned(t *testing.T) {
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	offline := &offlineTransport{}
	http.DefaultTransport = offline

	c := &porkbunProvider{maxAttempts: 2}
	err := c.createRecord("example.com", requestParams{})
	if !errors.Is(err, errNoResponse) {
		t.Errorf("error = %v, want %v", err, errNoResponse)
	}
	if offline.requests != 1 {
		t.Errorf("requests = %d, want 1", offline.requests)
	}
}
