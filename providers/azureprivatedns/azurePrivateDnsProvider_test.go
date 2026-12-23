package azureprivatedns

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	adns "github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/privatedns/armprivatedns/v2"
	"github.com/DNSControl/dnscontrol/v5/models"
)

type noRecordSets struct{}

func (noRecordSets) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(`{"value":[]}`)),
		Request:    req,
	}, nil
}

// preview and push gather zones concurrently from one provider instance. The
// loop lets the runtime catch concurrent map writes even without -race.
func TestGetZoneRecordsConcurrently(t *testing.T) {
	client, err := adns.NewRecordSetsClient("sub", &fake.TokenCredential{},
		&arm.ClientOptions{Transport: noRecordSets{}})
	if err != nil {
		t.Fatal(err)
	}
	a := &azurednsProvider{
		recordsClient: client,
		resourceGroup: new("rg"),
		zones:         map[string]*adns.PrivateZone{},
	}
	names := []string{"a.example", "b.example", "c.example", "d.example"}
	for _, name := range names {
		a.zones[name] = &adns.PrivateZone{Name: new(name)}
	}

	var wg sync.WaitGroup
	for _, name := range names {
		dc := models.MustNewDomainConfig(name)
		wg.Go(func() {
			for range 1000 {
				if _, err := a.GetZoneRecords(dc); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestRetryableRecordSetMutation(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "rate limit",
			err:  &azcore.ResponseError{StatusCode: http.StatusTooManyRequests, ErrorCode: "TooManyRequests"},
			want: "rate-limit",
		},
		{
			name: "pending operation conflict",
			err:  newAzureResponseError(http.StatusConflict, "Conflict", azurePendingOperationConflictMessage),
			want: "pending operation",
		},
		{
			name: "wrapped pending operation conflict",
			err:  fmt.Errorf("wrapped: %w", newAzureResponseError(http.StatusConflict, "Conflict", azurePendingOperationConflictMessage)),
			want: "pending operation",
		},
		{
			name: "other conflict",
			err:  newAzureResponseError(http.StatusConflict, "Conflict", "The record set already exists."),
			want: "",
		},
		{
			name: "wrong conflict code",
			err:  newAzureResponseError(http.StatusConflict, "PreconditionFailed", azurePendingOperationConflictMessage),
			want: "",
		},
		{
			name: "non Azure error",
			err:  fmt.Errorf("plain error"),
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := retryableRecordSetMutation(tt.err); got != tt.want {
				t.Fatalf("retryableRecordSetMutation() = %q, want %q", got, tt.want)
			}
		})
	}
}

func newAzureResponseError(statusCode int, code string, message string) *azcore.ResponseError {
	body := fmt.Sprintf(`{"error":{"code":%q,"message":%q}}`, code, message)
	return &azcore.ResponseError{
		ErrorCode:  code,
		StatusCode: statusCode,
		RawResponse: &http.Response{
			StatusCode: statusCode,
			Status:     fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
			Body:       io.NopCloser(strings.NewReader(body)),
		},
	}
}
