---
name: R53_GEO
parameters:
  - location
  - set_identifier
parameter_types:
  location: "{ continent: string } | { country: string; subdivision?: string }"
  set_identifier: string
ts_return: RecordModifier
provider: ROUTE53
---

`R53_GEO` configures [Route 53 geolocation routing](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/routing-policy-geo.html) for a record. It routes traffic to resources based on the geographic location of your users.

`location` is an object specifying the geographic scope using one of the following forms:

- `{ continent: "EU" }`: A two-letter uppercase Route 53 continent code (`AF`, `AN`, `AS`, `EU`, `NA`, `OC`, `SA`).
- `{ country: "DE" }` or `{ country: "*" }`: A two-letter uppercase ISO 3166-1 country code, or `"*"` for the default fallback location when no more specific location matches.
- `{ country: "US", subdivision: "CA" }`: A two-letter uppercase US state code. `subdivision` requires `country: "US"`.

`continent` cannot be combined with `country` or `subdivision`. Codes must be uppercase and supported by Route 53.

DNSControl requires `set_identifier` to be a string of 1–128 UTF-8 bytes. Use a different identifier for each location at the same name and type. To return multiple values for one location, repeat the identifier, location, TTL and health check on each value. CNAME and alias sets accept only one target.

AWS recommends a default record (`{ country: "*" }`). Without it, Route 53 returns no answer for unmatched locations and IP addresses it cannot locate.

`R53_GEO()` is mutually exclusive with [`R53_WEIGHT()`](R53_WEIGHT.md). With [`R53_HEALTH_CHECK_ID()`](R53_HEALTH_CHECK_ID.md), Route 53 tries progressively broader locations when a target is unhealthy, for example California, United States, North America, then default. If all applicable targets are unhealthy, Route 53 returns the most specific match.

`R53_GEO()` is Route 53-specific and intended for Route 53-only domains. If a domain also uses a non-Route 53 provider, that provider ignores `r53_*` metadata and receives the records as plain records, which can fail on multiple `CNAME`s or differing TTLs.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("my_registrar"), SERVICE("ROUTE53"),
  // Geolocation A records
  A("www", "192.0.2.1", R53_GEO({ country: "DE" }, "web-de")),
  A("www", "192.0.2.2", R53_GEO({ continent: "EU" }, "web-eu")),
  A("www", "192.0.2.3", R53_GEO({ country: "US", subdivision: "CA" }, "web-us-ca")),
  A("www", "192.0.2.4", R53_GEO({ country: "*" }, "web-default")),

  // Geolocation CNAME records
  CNAME("cdn", "eu.cdn.example.com.", R53_GEO({ continent: "EU" }, "cdn-eu")),
  CNAME("cdn", "default.cdn.example.com.", R53_GEO({ country: "*" }, "cdn-default")),

  // Geolocation R53_ALIAS records
  R53_ALIAS("api", "A", "alb-eu.eu-central-1.elb.amazonaws.com.", R53_ZONE("Z215JYRZR1TBD5"), R53_GEO({ continent: "EU" }, "api-eu")),
  R53_ALIAS("api", "A", "alb-us.us-east-1.elb.amazonaws.com.", R53_ZONE("Z35SXDOTRQ7X7K"), R53_GEO({ country: "*" }, "api-default")),

  // With health checks
  A("app", "198.51.100.1", R53_GEO({ continent: "EU" }, "app-eu"), R53_HEALTH_CHECK_ID("12345678-1234-1234-1234-123456789012")),
  A("app", "198.51.100.2", R53_GEO({ country: "*" }, "app-default"), R53_HEALTH_CHECK_ID("87654321-4321-4321-4321-210987654321")),
);
```
{% endcode %}
