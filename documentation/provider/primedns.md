## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `PRIMEDNS`
along with a PrimeDNS API key.

Example:

{% code title="creds.json" %}
```json
{
  "primedns": {
    "TYPE": "PRIMEDNS",
    "api_key": "pdns_your-api-key-here"
  }
}
```
{% endcode %}

The key needs the scopes `dns:read` and `dns:write`. `dnscontrol create-zones` also needs `zones:create`, and
`dnscontrol get-zones ... all` needs `domains:read` (it lists the zones of the account).
A key can be limited to some zones (`allowed_zones`) when you create it; that is enough for normal use.

Optional: `api_url` overrides the API base URL (default `https://api.primedns.net/v1`).

## Metadata

This provider does not recognize any special metadata fields unique to PrimeDNS.

## Usage

An example configuration:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("primedns"),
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

Create an API key in the PrimeDNS panel (Account, API Keys) at <https://primedns.net>.

## Supported record types

PrimeDNS supports A, AAAA, ALIAS, CAA, CNAME, DNAME, DS, HTTPS, LOC, MX, NAPTR, NS, OPENPGPKEY, PTR, SRV, SSHFP, SVCB, TLSA and TXT.
The records PrimeDNS manages itself (the SOA record and the apex NS records that point to its own name servers) are not shown or changed by DNSControl.
CDS, CDNSKEY and URI records of a zone exist at PrimeDNS but DNSControl has no such types, so they are left alone.

## Nameservers

PrimeDNS assigns its name servers when a zone is added, so `GetNameservers` returns an empty list. To let DNSControl update the
delegation at a registrar, declare them in the domain:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("namecheap"), SERVICE("primedns"),
    NAMESERVER("ns1.primedns.net"),
    NAMESERVER("ns2.primedns.net"),
    // ...
);
```
{% endcode %}

## NS records at the apex

PrimeDNS keeps all records of one name and type on one TTL (RFC 2181 section 5.2). Its own NS records at the apex are not shown
by DNSControl, but they share the RRset with the NS records you add at the apex (for example a second provider). The TTL you
give those records is therefore the TTL of the whole apex NS RRset, PrimeDNS's own records included.

## Rate limit

The API limits requests per minute (300 to 1000, depending on the plan of the key's owner). When it answers 429 or a temporary
5xx error, the provider waits (honoring `Retry-After`) and retries.

## RRsets

The provider changes a whole RRset (all records of one type at one name) with one `PUT` request and removes it with one `DELETE`,
so a change of an RRset is atomic: the zone never serves half of it, and a value the API refuses leaves the whole RRset as it was.
The API key needs the scopes `dns:read` and `dns:write`.
PrimeDNS keeps its own NS records at the apex; the provider leaves them in place when it changes the apex NS RRset.

Changes to different RRsets are separate requests, so a push is not atomic across them. If the API refuses one RRset, DNSControl
reports the error, still applies the others, and finishes with an error. Fix the cause and run `dnscontrol push` again: it changes
only what is still different.

## TXT records

PrimeDNS stores TXT content as typed. A value that starts with a double quote is read as zone file notation, so the quotes around the
text are not part of it. DNSControl handles this: a TXT value with literal double quotes is sent in escaped form and comes back unchanged.

## Feature Summary

<!-- provider-features-start -->
- Support Level and Type
  - [Official Support](../provider/index.md#providers-with-official-support): ❌
  - DNS Provider: ✅
  - Registrar: ❌
- API-level Features
  - [Concurrent fetching](../advanced-features/concurrency-verified.md): ❌
  - [dual host](../advanced-features/dual-host.md): ✅
  - create-domains: ✅
  - [get-zones](../commands/get-zones.md): ✅
  - [AUTODNSSEC](../language-reference/domain-modifiers/AUTODNSSEC_ON.md): ❌
- Supported Record Types
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [ALIAS](../language-reference/domain-modifiers/ALIAS.md) [CAA](../language-reference/domain-modifiers/CAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [DNAME](../language-reference/domain-modifiers/DNAME.md) [DS](../language-reference/domain-modifiers/DS.md) [HTTPS](../language-reference/domain-modifiers/HTTPS.md) [LOC](../language-reference/domain-modifiers/LOC.md) [MX](../language-reference/domain-modifiers/MX.md) [NAPTR](../language-reference/domain-modifiers/NAPTR.md) [NS](../language-reference/domain-modifiers/NS.md) [OPENPGPKEY](../language-reference/domain-modifiers/OPENPGPKEY.md) [PTR](../language-reference/domain-modifiers/PTR.md) [SRV](../language-reference/domain-modifiers/SRV.md) [SSHFP](../language-reference/domain-modifiers/SSHFP.md) [SVCB](../language-reference/domain-modifiers/SVCB.md) [TLSA](../language-reference/domain-modifiers/TLSA.md) [TXT](../language-reference/domain-modifiers/TXT.md)
<!-- provider-features-end -->
