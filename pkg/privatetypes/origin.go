package privatetypes

import (
	"strings"

	"github.com/DNSControl/dnscontrol/v5/pkg/nrc"
)

// parseOrigin converts the origin that dnsv2's parser hands to Parse() into the
// form that mustbe.TargetHost() expects. dnsv2 passes it with a trailing dot
// ("example.com."), or "." when NewRecordConfigParse() was called with
// nrc.Flags{TargetIsFqdnNoDot: true}: then a target without a dot is a FQDN.
func parseOrigin(origin string) (string, nrc.Flags) {
	if origin == "." {
		return ".", nrc.Flags{TargetIsFqdnNoDot: true}
	}
	return strings.TrimSuffix(origin, "."), nrc.Flags{}
}
