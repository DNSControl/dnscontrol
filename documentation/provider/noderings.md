## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `NODERINGS`
along with a NodeRings API token.

Example:

{% code title="creds.json" %}
```json
{
  "noderings": {
    "TYPE": "NODERINGS",
    "api_token": "your-api-token"
  }
}
```
{% endcode %}

The token is a NodeRings service account token that can manage DNS records.

Optional fields:

* `organization_id`: the organization to work in. Only needed when the token can reach more than one organization.
* `api_url`: overrides the API base URL (default `https://api.noderings.com/v1`).

## Metadata

This provider does not recognize any special metadata fields unique to NodeRings.

## Usage

An example configuration:

{% code title="dnsconfig.js" %}
```javascript
var REG_NONE = NewRegistrar("none");
var DSP_NODERINGS = NewDnsProvider("noderings");

D("example.com", REG_NONE, DnsProvider(DSP_NODERINGS),
    A("@", "192.0.2.1"),
    A("www", "192.0.2.1"),
    AAAA("@", "2001:db8::1"),
    CNAME("blog", "example.github.io."),
    MX("@", 10, "mail.example.com."),
    TXT("@", "v=spf1 include:_spf.google.com ~all"),
    CAA("@", "issue", "letsencrypt.org"),
);
```
{% endcode %}

## Activation

Sign up at <https://noderings.com>, then create a service account token with access to DNS. DNS hosting is free.

## Supported record types

The provider manages A, AAAA, ALIAS, CAA, CNAME, DNAME, DS (for delegated subdomains), HTTPS, LOC, MX, NAPTR, NS,
OPENPGPKEY, PTR, RP, SMIMEA, SRV, SSHFP, SVCB, TLSA and TXT records.

NodeRings manages the SOA record, the NS records at the apex and, with DNSSEC on, the DS record at the apex. DNSControl
does not show or change them. NS records for subdomains work as usual.

GeoDNS records made in the NodeRings dashboard are not visible to DNSControl and are left alone.

TTLs must be between 30 and 86400 seconds.

## Nameservers

NodeRings assigns name servers to each zone. `GetNameservers` returns them, so DNSControl can set the delegation at a
registrar it manages.

## New domains

If a domain does not exist in your NodeRings account, `dnscontrol push` creates it. It becomes active once the
domain is delegated to the name servers NodeRings assigned to it.

## How changes are made

The API replaces a whole record set (all records of one name and type) in one request. Deletions run before the other
changes, so a label can switch between a CNAME and other record types in one push.

API calls that hit the rate limit (HTTP 429) or a temporary error (502, 503, 504) are retried a few times.

## Feature Summary

<!-- provider-features-start -->
- Support Level and Type
  - [Official Support](../provider/index.md#providers-with-official-support): ❌
  - DNS Provider: ✅
  - Registrar: ❌
- API-level Features
  - [Concurrent fetching](../advanced-features/concurrency-verified.md): ✅
  - [dual host](../advanced-features/dual-host.md): ❌
  - create-domains: ✅
  - [get-zones](../commands/get-zones.md): ✅
  - [AUTODNSSEC](../language-reference/domain-modifiers/AUTODNSSEC_ON.md): ❌
- Supported Record Types
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [ALIAS](../language-reference/domain-modifiers/ALIAS.md) [CAA](../language-reference/domain-modifiers/CAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [DNAME](../language-reference/domain-modifiers/DNAME.md) [HTTPS](../language-reference/domain-modifiers/HTTPS.md) [LOC](../language-reference/domain-modifiers/LOC.md) [MX](../language-reference/domain-modifiers/MX.md) [NAPTR](../language-reference/domain-modifiers/NAPTR.md) [NS](../language-reference/domain-modifiers/NS.md) [OPENPGPKEY](../language-reference/domain-modifiers/OPENPGPKEY.md) [PTR](../language-reference/domain-modifiers/PTR.md) [RP](../language-reference/domain-modifiers/RP.md) [SMIMEA](../language-reference/domain-modifiers/SMIMEA.md) [SRV](../language-reference/domain-modifiers/SRV.md) [SSHFP](../language-reference/domain-modifiers/SSHFP.md) [SVCB](../language-reference/domain-modifiers/SVCB.md) [TLSA](../language-reference/domain-modifiers/TLSA.md) [TXT](../language-reference/domain-modifiers/TXT.md)
<!-- provider-features-end -->
