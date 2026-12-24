package azuredns

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	adns "github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/dns/armdns"
)

// forbiddenAfter serves the given number of empty pages and then refuses.
type forbiddenAfter struct{ pages int }

func (f *forbiddenAfter) Do(req *http.Request) (*http.Response, error) {
	status, body := http.StatusForbidden, `{"error":{"code":"AuthorizationFailed"}}`
	if f.pages > 0 {
		f.pages--
		status, body = http.StatusOK, `{"value":[],"nextLink":"https://management.azure.com/next"}`
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// A refused listing must not look like an empty or a smaller zone.
func TestFetchRecordSetsReturnsListErrors(t *testing.T) {
	for name, pages := range map[string]int{"first page": 0, "later page": 1} {
		t.Run(name, func(t *testing.T) {
			client, err := adns.NewRecordSetsClient("sub", &fake.TokenCredential{},
				&arm.ClientOptions{Transport: &forbiddenAfter{pages}})
			if err != nil {
				t.Fatal(err)
			}
			a := &azurednsProvider{recordsClient: client, resourceGroup: new("rg")}
			if _, err := a.fetchRecordSets("a.example"); err == nil {
				t.Fatal("want the listing error, got nil")
			}
		})
	}
}

// A failed NS listing must not drop the zone's extra apex nameservers.
func TestGetNameserversReturnsListErrors(t *testing.T) {
	client, err := adns.NewRecordSetsClient("sub", &fake.TokenCredential{},
		&arm.ClientOptions{Transport: &forbiddenAfter{}})
	if err != nil {
		t.Fatal(err)
	}
	a := &azurednsProvider{
		recordsClient: client,
		resourceGroup: new("rg"),
		zones:         map[string]*adns.Zone{"a.example": {Name: new("a.example"), Properties: &adns.ZoneProperties{}}},
	}
	if _, err := a.GetNameservers("a.example"); err == nil {
		t.Fatal("want the listing error, got nil")
	}
}
