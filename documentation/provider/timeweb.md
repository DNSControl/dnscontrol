## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `TIMEWEB`
along with a Timeweb Cloud API token.

{% code title="creds.json" %}
```json
{
  "timeweb": {
    "TYPE": "TIMEWEB",
    "api_token": "your-timeweb-cloud-api-token"
  }
}
```
{% endcode %}

## Metadata
This provider does not recognize any special metadata fields unique to Timeweb Cloud.

## Usage
An example configuration:

{% code title="dnsconfig.js" %}
```javascript
var REG_NONE = NewRegistrar("none");
var DSP_TIMEWEB = NewDnsProvider("timeweb");

D("example.ru", REG_NONE, DnsProvider(DSP_TIMEWEB),
    A("@", "192.0.2.1"),
    A("app", "192.0.2.2"),
    TXT("_dmarc", "v=DMARC1; p=reject"),
);
```
{% endcode %}

## Activation
Create an API token in the Timeweb Cloud panel. The token can be limited to
"Domains and SSL" with the "Manage" permission and no access to anything else;
that is all this provider needs.

`dnscontrol push` adds a domain that is not in the account yet. Timeweb then
creates its own SPF, DMARC and MX records on it, which the same push deletes
unless `dnsconfig.js` has them.

## Caveats

- Record types: A, AAAA, CNAME, MX, SRV and TXT. Timeweb has no CAA or NS
  records, and serves its own four name servers at the apex.
- TXT values cannot contain double quotes, single quotes, backticks or
  backslashes, nor end with a space (Timeweb drops it). SRV records have no weight; it must be 0. A CNAME target cannot
  start with `www.` (`a.www.example.com` is accepted).
- Internationalized names (`xn--…`) are refused, as labels and as CNAME, MX
  or SRV targets: Timeweb stores them in Unicode and fails on records created
  there.
- Timeweb lists the records of a subdomain only when the subdomain exists as a
  subdomain object; records written on a name without one are listed nowhere.
  The provider creates the subdomain object before it writes the first record
  on a name, and deletes it once a push has deleted every record on it
  (deleting the object deletes its records, so a name with `IGNORE()`d records
  keeps its object). Names with `_` cannot be
  subdomain objects, so the provider accepts only TXT records on them (Timeweb
  lists every TXT record under the domain). `www` and `*` are always looked up.
- Records that were written on a name without a subdomain object (for example
  by hand in the panel) are found only while that name is in `dnsconfig.js`.
  The provider prints a warning for them.
- Timeweb fills in records of its own for types a name does not have, and the
  API does not list them, so neither `preview` nor `get-zones` shows them: with
  no MX in the zone the apex answers with `mx1/mx2.timeweb.ru` (a null MX,
  `0 .`, is refused), and a name that has records but no TXT answers with
  `v=spf1 include:_spf.timeweb.ru ~all`. Give such names a TXT of their own
  (for example `v=spf1 -all`) when Timeweb's mail servers must not send as
  them. `www` answers with the apex records unless it has records of its own.
- A domain added to Timeweb is served by its name servers only after a delay
  (about 40 minutes was observed).

## Feature Summary

<!-- provider-features-start -->
- Support Level and Type
  - [Official Support](../provider/index.md#providers-with-official-support): ❌
  - DNS Provider: ✅
  - Registrar: ❌
- API-level Features
  - [Concurrent fetching](../advanced-features/concurrency-verified.md): ❌
  - [dual host](../advanced-features/dual-host.md): ❌
  - create-domains: ✅
  - [get-zones](../commands/get-zones.md): ✅
  - [AUTODNSSEC](../language-reference/domain-modifiers/AUTODNSSEC_ON.md): ❌
- Supported Record Types
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [MX](../language-reference/domain-modifiers/MX.md) [SRV](../language-reference/domain-modifiers/SRV.md) [TXT](../language-reference/domain-modifiers/TXT.md)
<!-- provider-features-end -->
