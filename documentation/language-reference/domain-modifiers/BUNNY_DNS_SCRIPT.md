---
name: BUNNY_DNS_SCRIPT
parameters:
  - name
  - target
  - modifiers...
parameter_types:
  name: string
  target: string
  "modifiers...": RecordModifier[]
provider: BUNNY_DNS
---

`BUNNY_DNS_SCRIPT` creates a Bunny.net DNS **Script** record, which serves the record's name from an Edge Script deployed to Bunny's compute platform. The script runs on every request for that name, so it can generate responses dynamically.

This record type is specific to the [Bunny DNS provider](../../provider/bunnydns.md); it cannot be used with any other DNS provider.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("my_registrar"), SERVICE("bunny_dns"),
    BUNNY_DNS_SCRIPT("cdn", "export default { async fetch() { return new Response('hello'); } };"),
);
```
{% endcode %}

The `target` parameter is the script code. DNSControl deploys it as a script named `dnscontrol-<record FQDN>` (for example `dnscontrol-cdn.example.com`) and updates that script in place when the code changes. Deleting the record deletes the script. Scripts that DNSControl did not create are never modified or deleted.

To avoid deleting existing script records by mistake, DNSControl will fail if any script is named differently than what DNSControl would name it. If such a script should be left alone instead, cover its record with `IGNORE()`.

Bunny DNS offers other custom record types (such as Flatten) that DNSControl does not manage; DNSControl leaves them as-is.
