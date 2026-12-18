This is the provider for [DNS Kitchen](https://dns.kitchen/), a DNS hosting service that aims to make DNS more understandable and fun. It runs its own authoritative nameservers, signs zones with DNSSEC if desired, and has an API that this provider uses. It also has a resident Chef and far too many kitchen and cooking puns.

## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `DNSKITCHEN`
along with your DNS Kitchen API key.

Example:

{% code title="creds.json" %}
```json
{
  "dnskitchen": {
    "TYPE": "DNSKITCHEN",
    "api_token": "your-api-key"
  }
}
```
{% endcode %}

Optional: `api_base_url` overrides the API base URL (default `https://dns.kitchen`).

## Metadata

This provider does not recognize any special metadata fields unique to DNS Kitchen.

## Usage

An example configuration:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("dnskitchen"),
    A("@", "192.0.2.1"),
    A("www", "192.0.2.1"),
    AAAA("@", "2001:db8::1"),
    MX("@", 10, "mail.example.com."),
    TXT("@", "v=spf1 include:_spf.example.com ~all"),
    CAA("@", "issue", "letsencrypt.org"),
END);
```
{% endcode %}

## Activation

Generate an API key on the [Kitchen Counter](https://dns.kitchen/countertop). The key can change every zone on the account.

The provider does not create zones. Add a zone in DNS Kitchen before managing it with DNSControl.

## Caveats

- DNS Kitchen manages the SOA record and the NS records at the zone apex (`ns1.dns.kitchen`, `ns2.dns.kitchen`, and `ns3.dns.kitchen`). DNSControl ignores them, so `NAMESERVER()` and `NAMESERVER_TTL()` are not needed.
- DS records are supported for delegated subdomains only, and need NS records at the same name. The DS record for the zone itself belongs at your registrar. When DNSSEC is turned on, DNS Kitchen signs the zone.
- Records of types DNSControl can't manage here (such as HINFO and RP) are left unchanged, and DNSControl prints a warning about each one.
- TXT records cannot contain double quotes.

## Feature Summary

<!-- provider-features-start -->
- Support Level and Type
  - [Official Support](../provider/index.md#providers-with-official-support): ❌
  - DNS Provider: ✅
  - Registrar: ❌
- API-level Features
  - [Concurrent fetching](../advanced-features/concurrency-verified.md): ✅
  - [dual host](../advanced-features/dual-host.md): ❌
  - create-domains: ❌
  - [get-zones](../commands/get-zones.md): ✅
  - [AUTODNSSEC](../language-reference/domain-modifiers/AUTODNSSEC_ON.md): ❌
- Supported Record Types
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [CAA](../language-reference/domain-modifiers/CAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [DNAME](../language-reference/domain-modifiers/DNAME.md) [HTTPS](../language-reference/domain-modifiers/HTTPS.md) [LOC](../language-reference/domain-modifiers/LOC.md) [MX](../language-reference/domain-modifiers/MX.md) [NAPTR](../language-reference/domain-modifiers/NAPTR.md) [NS](../language-reference/domain-modifiers/NS.md) [PTR](../language-reference/domain-modifiers/PTR.md) [SMIMEA](../language-reference/domain-modifiers/SMIMEA.md) [SRV](../language-reference/domain-modifiers/SRV.md) [SSHFP](../language-reference/domain-modifiers/SSHFP.md) [SVCB](../language-reference/domain-modifiers/SVCB.md) [TLSA](../language-reference/domain-modifiers/TLSA.md) [TXT](../language-reference/domain-modifiers/TXT.md)
<!-- provider-features-end -->
