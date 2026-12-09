## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `QUESTELDOMAINS`, the base URL of the customer API and a customer API token with the scopes `dns:read` and `dns:write`.

Example:

{% code title="creds.json" %}
```json
{
  "questeldomains": {
    "TYPE": "QUESTELDOMAINS",
    "api_url": "https://api.example.com/v1",
    "api_token": "your-customer-api-token"
  }
}
```
{% endcode %}

Optional fields:

| Field | Default | Meaning |
| --- | --- | --- |
| `division_id` | all divisions of the token | Only read zones of this division. |
| `wait_for_approval` | `false` | `true`: `push` waits until a change that needs an approval is approved, then for the nameservers. |
| `approval_timeout` | `15m` | How long `push` waits for an approval (with `wait_for_approval`). |
| `job_timeout` | `10m` | How long `push` waits until the nameservers publish a change. |
| `withdraw_own_open` | `false` | `true`: your own open change request of a zone is withdrawn when `push` sends a different one. |

## Metadata
This provider does not recognize any special metadata fields.

## Usage
An example configuration:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REG_NONE, DnsProvider("questeldomains"),
    A("test", "192.0.2.1"),
);
```
{% endcode %}

## Activation
Create a customer API token in the portal (account management, API) with the scopes `dns:read` and `dns:write`. The token can only reach the divisions and zones its owner may change.

## Change requests and approvals

Every `push` sends the changes of a zone as **one change request**. The account's DNS approval policies apply exactly as in the portal:

- Without a matching policy the change goes to the nameservers at once; `push` waits until they publish it.
- With a matching policy the change waits for an approval in the portal. `push` reports the change request and **fails**, so a pipeline never shows a change as done that is not published. Run `push` again after the approval; it then finds nothing to change. With `wait_for_approval` set, `push` waits instead.
- An open change request of the zone (waiting for approval or for its planned time) is shown by `preview` and `push`. If it contains exactly the changes of the current run, it is not filed a second time. If it contains different changes, `push` stops for that zone, because two open changes would run in the order of their approvals. Approve, reject or withdraw it first, or set `withdraw_own_open` to replace your own.
- Before reading a zone, the provider waits for DNS jobs of that zone that are still queued or running.

The zone apex SOA and NS records are managed by the platform. Zones are created in the portal or with the customer API, not by `push`.

## Record types

The types listed below are available for most zones. Some zones are served by a nameserver backend that does not offer `HTTPS`, `SVCB`, `OPENPGPKEY`, `SMIMEA` and `PTR`; for those zones the API refuses such records with a validation error, and `push` reports it. The record editor in the portal shows which types a zone offers.

`ALIAS` records may also be used at the zone apex.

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
  - [AUTODNSSEC](../language-reference/domain-modifiers/AUTODNSSEC_ON.md): ❔
- Supported Record Types
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [ALIAS](../language-reference/domain-modifiers/ALIAS.md) [CAA](../language-reference/domain-modifiers/CAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [HTTPS](../language-reference/domain-modifiers/HTTPS.md) [LOC](../language-reference/domain-modifiers/LOC.md) [MX](../language-reference/domain-modifiers/MX.md) [NAPTR](../language-reference/domain-modifiers/NAPTR.md) [NS](../language-reference/domain-modifiers/NS.md) [OPENPGPKEY](../language-reference/domain-modifiers/OPENPGPKEY.md) [PTR](../language-reference/domain-modifiers/PTR.md) [SMIMEA](../language-reference/domain-modifiers/SMIMEA.md) [SRV](../language-reference/domain-modifiers/SRV.md) [SSHFP](../language-reference/domain-modifiers/SSHFP.md) [SVCB](../language-reference/domain-modifiers/SVCB.md) [TLSA](../language-reference/domain-modifiers/TLSA.md) [TXT](../language-reference/domain-modifiers/TXT.md)
    - Not supported: [DS](../language-reference/domain-modifiers/DS.md) (Only for subdomains (delegations); the zone's own DS belongs in the parent zone)
<!-- provider-features-end -->
