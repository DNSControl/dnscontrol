package models

import "net/netip"

// NameserverAddrs are the IP addresses of one nameserver, as a DNS
// provider reports them (see providers.ZoneSurvey).
type NameserverAddrs struct {
	IPv4 []netip.Addr // Each Is4().
	IPv6 []netip.Addr // Each Is6(), and not an IPv4-mapped IPv6 address.
}
