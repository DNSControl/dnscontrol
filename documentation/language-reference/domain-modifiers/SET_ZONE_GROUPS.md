---
name: SET_ZONE_GROUPS
parameters:
  - "groups..."
parameter_types:
  "groups...": string[]
---

{% hint style="warning" %}
**EXPERIMENTAL**: `SET_ZONE_GROUPS` is an experimental feature. It may
change in incompatible ways or be removed in a future release. Nothing
uses zone groups at this time.
{% endhint %}

`SET_ZONE_GROUPS` adds the zone to one or more groups. A group is a
label, such as `primary` or `eu`, that can be used later to select a
set of zones without listing each one.

A zone can be in any number of groups. Each call adds to the groups
already set; a group that is already set is ignored. The groups are
kept in the order they are first added. `SET_ZONE_GROUPS()` with no
arguments does nothing.

`SET_ZONE_GROUPS` can be used in [`D`](../top-level-functions/D.md),
[`D_EXTEND`](../top-level-functions/D_EXTEND.md) and
[`DEFAULTS`](../top-level-functions/DEFAULTS.md).

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("my_registrar"), SERVICE("my_dns_provider"),
  SET_ZONE_GROUPS("primary", "eu"),
  A("@", "192.0.2.1"),
);

D("example.org", REGISTRAR("my_registrar"), SERVICE("my_dns_provider"),
  SET_ZONE_GROUPS("secondary"),
);
D_EXTEND("example.org", SET_ZONE_GROUPS("eu"));
```
{% endcode %}

## Group names

Group names are case-sensitive: `eu` and `EU` are different groups.

A group name:

* must not be empty.
* must not contain a comma (`,`), `=`, `*`, `!` or whitespace.
* must not be `all` or `none` (in any case). These words are reserved.
