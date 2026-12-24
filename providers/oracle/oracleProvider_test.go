package oracle

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/dns"
)

var errNoResponse = errors.New("no response")

// offline signs requests and gets no response for them.
type offline struct{}

func (offline) Sign(*http.Request) error                 { return nil }
func (offline) Do(*http.Request) (*http.Response, error) { return nil, errNoResponse }

func TestEnsureZoneExistsRequestError(t *testing.T) {
	client := dns.DnsClient{BaseClient: common.DefaultBaseClientWithSigner(offline{})}
	client.HTTPClient = offline{}
	client.Host = "https://dns.example.com"
	noRetry := common.NoRetryPolicy()
	client.SetCustomClientConfiguration(common.CustomClientConfiguration{RetryPolicy: &noRetry})

	o := &oracleProvider{client: client}
	err := o.EnsureZoneExists(models.MustNewDomainConfig("example.com"))
	if err == nil || !strings.Contains(err.Error(), errNoResponse.Error()) {
		t.Errorf("error = %v, want %v", err, errNoResponse)
	}
}
