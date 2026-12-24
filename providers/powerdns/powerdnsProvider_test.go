package powerdns

import (
	"encoding/json"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitializeDefaultNS(t *testing.T) {
	creds := map[string]string{"apiKey": "secret", "apiUrl": "http://127.0.0.1", "serverName": "localhost"}

	dsp := &powerdnsProvider{}
	require.NoError(t, dsp.Initialize(creds, json.RawMessage(`{"default_ns":["ns1.example.com."]}`), nil))
	assert.Equal(t, []string{"ns1.example.com"}, models.NameserversToStrings(dsp.nameservers))

	for _, metadata := range []string{`{"default_ns":["ns1.example.com"]}`, `{"default_ns":[""]}`} {
		err := (&powerdnsProvider{}).Initialize(creds, json.RawMessage(metadata), nil)
		assert.ErrorContains(t, err, "must end with a (.)", metadata)
	}
}
