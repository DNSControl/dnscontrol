---
name: NS
parameters:
  - name
  - target
  - modifiers...
parameter_types:
  name: string
  target: string
  "modifiers...": RecordModifier[]
---

`NS` adds a [Name server record](https://www.rfc-editor.org/rfc/rfc1035) to the domain. The name should be the relative label for the domain.

The name may not be `@` (the bare domain), as that is controlled via [`NAMESERVER()`](NAMESERVER.md).
The difference between `NS()` and [`NAMESERVER()`](NAMESERVER.md) is explained in the [`NAMESERVER()` description](NAMESERVER.md).


Target should be a string representing the NS target. If it is a single label we will assume it is a relative name on the current domain. If it contains *any* dots, it should be a fully qualified domain name, ending with a `.`.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("my_registrar"), SERVICE("my_dns_provider"),
  NS("foo", "ns1.example2.com."), // Delegate ".foo.example.com" zone to another server.
  NS("foo", "ns2.example2.com."), // Delegate ".foo.example.com" zone to another server.
);
```
{% endcode %}

If a nameserver's name is inside its own zone, the zone must also hold its
address (A and/or AAAA records). These are called glue records. Without
them, a resolver can't find the nameserver without first asking that same
nameserver. DNSControl warns if a nameserver inside the zone has no A or
AAAA record. Wildcards don't count. If an [`IGNORE()`](IGNORE.md) could
cover the missing record, the message is informational instead.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("my_registrar"),
  SERVICE("my_dns_provider"),
  NS("bar", "ns1.bar.example.com."), // Delegate ".bar.example.com" to a server inside it.
  NS("bar", "ns2.bar.example.com."),
  A("ns1.bar", "10.10.10.10"), // Glue records
  A("ns2.bar", "10.10.10.20"), // Glue records
);
```
{% endcode %}
