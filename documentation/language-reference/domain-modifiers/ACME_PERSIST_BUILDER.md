---
name: ACME_PERSIST_BUILDER
parameters:
  - label
  - opts
  - modifiers...
parameter_types:
  label: string
  opts: "{ issuer: string; accountdigest: string; wildcard?: boolean; persistUntil?: number | string | Date }"
  "modifiers...": RecordModifier[]
---

`ACME_PERSIST_BUILDER` creates the `_validation-persist` [`TXT`](TXT.md) record
of the ACME `dns-persist-01` challenge. The record stays in place and
authorizes one ACME account of one certificate authority (CA) to obtain
certificates for a name, so that no DNS change is needed for each issuance or
renewal.

{% hint style="warning" %}
`dns-persist-01` is not an RFC yet. This builder follows
[draft-ietf-acme-dns-persist-04](https://datatracker.ietf.org/doc/draft-ietf-acme-dns-persist/).
The record format changed in earlier revisions of the draft and may change
again. Check which revision your CA implements.
{% endhint %}

The first parameter is the label of the name to validate, usually `"@"`. The
record is created at `_validation-persist` below that label.

## Example

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REG_MY_PROVIDER, DnsProvider(DSP_MY_PROVIDER),
  ACME_PERSIST_BUILDER("@", {
      issuer: "authority.example",
      accountdigest: "sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw",
      wildcard: true,
      persistUntil: "2031-01-01T00:00:00Z",
  }),
);
```
{% endcode %}

This yields the following record:

```text
_validation-persist  IN  TXT  "authority.example; accountdigest=sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw; policy=wildcard; persistUntil=1924992000"
```

## Parameters

| Option | Required | Description |
|---|---|---|
| `issuer` | yes | The issuer domain name of the CA, as the CA documents it: `"authority.example"`. |
| `accountdigest` | yes | The digest that identifies your ACME account for this name: a hash name, a slash and the digest in base64url without padding. Your ACME client or CA reports it. |
| `wildcard` | no | `true` adds `policy=wildcard`, which also authorizes wildcard certificates (`*.example.com`) and certificates for names below this one (`www.example.com`). Without it only the name itself is authorized. |
| `persistUntil` | no | The time after which the CA no longer accepts the record: a UNIX timestamp (`1924992000`), a date and time in RFC 3339 format (`"2031-01-01T00:00:00Z"`) or a JavaScript `Date`. The record carries the UNIX timestamp. Without it the record does not expire. |

The CA compares `issuer` and `accountdigest` exactly, so both are published as
written, including upper and lower case.

The account digest is specific to the name being validated: the digest for
`example.com` does not work for `example.org`.

A `persistUntil` in the past is not an error. The record is published and the
CA ignores it.

## Wildcards

The record of a wildcard is the one of the name without `*.`. To authorize
`*.example.com`, create the record at `"@"` with `wildcard: true`. The builder
refuses a label that is or is below `*`.

## Several CAs or accounts

One call creates one record, which authorizes one account of one CA. Call the
builder once for each:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REG_MY_PROVIDER, DnsProvider(DSP_MY_PROVIDER),
  ACME_PERSIST_BUILDER("@", {
      issuer: "ca1.example",
      accountdigest: "sha-256/qGV7z_u4K-mcpnqe1n9rforNnuQWLcNZTidyrtOhWac",
      wildcard: true,
  }),
  ACME_PERSIST_BUILDER("@", {
      issuer: "ca2.example",
      accountdigest: "sha-256/FoiSuymBL2Pk3iIpv5oPODm9wrZGRzLXBohP1QHVc2Y",
  }),
);
```
{% endcode %}

To withdraw the authorization, remove the `ACME_PERSIST_BUILDER` call.

## accounturi

Early revisions of the draft identified the account with an `accounturi`
parameter. A CA that follows the current draft rejects a record that contains
it, so the builder does not accept an `accounturi` option. If your CA still
requires that format, use [`TXT`](TXT.md).

## See also

[`CAA_BUILDER`](CAA_BUILDER.md) restricts which CAs may issue certificates for a
name. A CA checks CAA records in addition to this record.
