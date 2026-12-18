---
name: URL
parameters:
  - name
  - target
  - modifiers...
parameter_types:
  name: string
  target: string
  "modifiers...": RecordModifier[]
---

{% hint style="info" %}
This is provider specific type of record and not a DNS standard. It may behave differently for each provider that handles it.
{% endhint %}

### Domainnameshop

This creates an HTTP forward (redirect) for the name to the target URL, using
Domainnameshop's forwarding service. The target must include the scheme
(e.g. `https://`). A forward cannot share a name with an `A`, `AAAA`, `ALIAS`
or `CNAME` record.

Example:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("domainnameshop"),
    URL("@", "https://www.example.com"),
);
```
{% endcode %}

### Namecheap

This is a URL Redirect record with a type of "Unmasked", it creates a 302 redirect to the target.

You can read more at the [Namecheap documentation](https://www.namecheap.com/support/knowledgebase/article.aspx/385/2237/how-to-set-up-a-url-redirect-for-a-domain/)

### Porkbun

This creates a temporary (HTTP 302) redirect to the target URL. By default, it includes wildcard subdomains but does not include the URI path in redirection.

Example:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR("porkbun"), SERVICE("porkbun"),
    URL("redirect", "https://example.org"),
);
```
{% endcode %}
