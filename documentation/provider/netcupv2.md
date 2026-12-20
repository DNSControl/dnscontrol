## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `NETCUP_V2`
along with your [netcup CloudDNS API key](https://www.netcup.com/en/helpcenter/documentation/general/netcup-api).

This provider is for domains migrated to **netcup CloudDNS** (`api.netcup.com`).
For domains still on netcup's legacy CCP DNS backend, use the [NETCUP](netcup.md) provider instead.

Example:

{% code title="creds.json" %}
```json
{
  "netcup_v2": {
    "TYPE": "NETCUP_V2",
    "api-key": "your-api-key"
  }
}
```
{% endcode %}

## Metadata

This provider does not recognize any special metadata fields unique to netcup CloudDNS.

## Usage

An example configuration:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("netcup_v2"),
    A("test", "1.2.3.4"),
);
```
{% endcode %}

## Activation

Create a new API Key in the [netcup Customer Control Panel (CCP)](https://www.customercontrolpanel.de) under **Master Data -> API**.

## Caveats

### CloudDNS Migration

Only domains that have been migrated to CloudDNS (`isDnsManaged: true`) can be managed with `NETCUP_V2`. Domains still using the legacy DNS backend must continue using `NETCUP` until migrated.

### Apex NS and SOA

Apex `NS` and `SOA` records are immutable in netcup CloudDNS and cannot be modified or deleted via the API.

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
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [CAA](../language-reference/domain-modifiers/CAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [MX](../language-reference/domain-modifiers/MX.md) [NS](../language-reference/domain-modifiers/NS.md) [OPENPGPKEY](../language-reference/domain-modifiers/OPENPGPKEY.md) [SMIMEA](../language-reference/domain-modifiers/SMIMEA.md) [SRV](../language-reference/domain-modifiers/SRV.md) [SSHFP](../language-reference/domain-modifiers/SSHFP.md) [TLSA](../language-reference/domain-modifiers/TLSA.md) [TXT](../language-reference/domain-modifiers/TXT.md)
<!-- provider-features-end -->
