---
name: ENSURE_ABSENT_REC
parameters: []
ts_is_function: true
ts_return: RecordModifier
---

{% hint style="warning" %}
**WARNING**: This feature is NOT READY FOR PRODUCTION and should be used
only with adult supervision. It probably doesn't work at all with some DNS
providers. Please file bugs or comments.
{% endhint %}

`ENSURE_ABSENT_REC()` marks a record that must not exist. DNSControl does not
create the record, and deletes it if it is in the zone. This works even when the
domain uses [`NO_PURGE`](../domain-modifiers/NO_PURGE.md).

Use it to delete a record from a domain that has `NO_PURGE`. In such a domain,
removing a line from `dnsconfig.js` does not delete the record.

In this example the zone has three A records for `pool`: 192.0.2.1, 192.0.2.2
and 192.0.2.3. DNSControl deletes 192.0.2.2 and leaves the other two alone.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("my_registrar"), SERVICE("my_dns_provider"), NO_PURGE,
    A("pool", "192.0.2.2", ENSURE_ABSENT_REC()),
);
```
{% endcode %}

A record is deleted only if its label, type and target all match. The target is
all of the record's data, so for an [`MX`](../domain-modifiers/MX.md) record the
preference must match too. The TTL is not compared.

Without `NO_PURGE`, DNSControl already deletes every record that is not in
`dnsconfig.js`. A line with `ENSURE_ABSENT_REC()` then has the same effect as no
line at all.

Some things to keep in mind:

* [`IGNORE`](../domain-modifiers/IGNORE.md) wins. A record that matches an
  `IGNORE` pattern is never deleted.
* With `NO_PURGE`, DNSControl manages every label and type that appears in
  `dnsconfig.js`. If the file also has `A("pool", "192.0.2.4")`, the records for
  `pool` become exactly 192.0.2.4, so 192.0.2.1 and 192.0.2.3 are deleted too.
* If the same record is also listed without `ENSURE_ABSENT_REC()`, the record is
  kept.
