# diag

{% hint style="warning" %}
**EXPERIMENTAL**: `diag` is experimental. What it checks and what it
prints may change in incompatible ways.
{% endhint %}

`dnscontrol diag` checks that DNSControl can reach each DNS provider. It
reads `dnsconfig.js` and `creds.json` and works out which zones each
credentials entry serves, as `newpreview` does. Then, one credentials
entry at a time, it connects to the provider and surveys those zones:
which exist, the provider's ID for each, and their nameservers.

```shell
dnscontrol diag
```

For each credentials entry it prints how the zones were surveyed and
what it learned about each zone:

```text
===== bind (BIND): 2 zones
Method: ListZones and GetNameservers (the provider does not implement SurveyZones)
  example.com: exists, id "example.com", nameservers unknown
  missing.com: missing
```

An error in one credentials entry (for example, a missing API key) is
reported, and `diag` goes on to the next. It exits with an error if any
entry had one. `diag` does not change anything at the providers.

`diag` takes the same `--config`, `--creds`, `--zones`, `--providers`
and `--cmax` flags as `newpreview`.
