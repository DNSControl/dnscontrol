## Configuration

To use this provider, add an entry to `creds.json` with `TYPE` set to `ROUTE53` along with API credentials.

Example:

{% code title="creds.json" %}
```json
{
  "r53_main": {
    "TYPE": "ROUTE53",
    "DelegationSet": "optional-delegation-set-id",
    "Region": "optional-aws-region-id",
    "KeyId": "your-aws-key",
    "SecretKey": "your-aws-secret-key",
    "Token": "optional-sts-token"
  }
}
```
{% endcode %}

Alternatively you can also use environment variables.  This is discouraged unless your environment provides them already.

```shell
export AWS_ACCESS_KEY_ID=XXXXXXXXX
export AWS_SECRET_ACCESS_KEY=YYYYYYYYY
export AWS_SESSION_TOKEN=ZZZZZZZZ
```

{% code title="creds.json" %}
```json
{
  "r53_main": {
    "TYPE": "ROUTE53",
    "KeyId": "$AWS_ACCESS_KEY_ID",
    "SecretKey": "$AWS_SECRET_ACCESS_KEY"
  }
}
```
{% endcode %}

Alternatively, this provider supports [named profiles](https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-profiles.html). In that case export the following variable:

```shell
export AWS_PROFILE=ZZZZZZZZ
```

and provide a minimal entry in `creds.json`:

Example:

{% code title="creds.json" %}
```json
{
  "r53_main": {
    "TYPE": "ROUTE53"
  }
}
```
{% endcode %}

You can also select a named profile on a per-provider basis using the `Profile` field. This reads from `~/.aws/config` and supports AWS IAM Identity Center (SSO) profiles — run `aws sso login` first so a valid SSO session is cached. `Profile` is mutually exclusive with `KeyId`/`SecretKey` (setting both will return an error), but composes with `RoleArn`: the profile provides the source credentials and `RoleArn` is then assumed on top. This lets a single `dnscontrol push` target multiple AWS accounts in one run.

Example:

{% code title="creds.json" %}
```json
{
  "r53_main": {
    "TYPE": "ROUTE53",
    "Profile": "my-aws-profile"
  }
}
```
{% endcode %}

Alternatively, this provider also supports `RoleArn` with an optional `ExternalId`

Example:

{% code title="creds.json" %}
```json
{
  "r53_main": {
    "TYPE": "ROUTE53",
    "RoleArn": "arn:aws:iam::123456789012:role/ExampleRole",
    "ExternalId": "123456789012"
  }
}
```
{% endcode %}

You can find some other ways to authenticate to Route53 in the [go sdk configuration](https://docs.aws.amazon.com/sdk-for-go/v1/developer-guide/configuring-sdk.html).

## AWS European Sovereign Cloud (aws.eu)

You can use AWS European Sovereign Cloud API endpoints by setting the `Region` variable to `eusc-de-east-1` in `creds.json`. By default global AWS uses region "us-east-1" if not set explicitly.

Notice that AWS ESC doesn't support domain registration endpoints. Currently you'll need to use global AWS to register domains with Route 53.

## Metadata

This provider supports the following record-level metadata, typically set via the [`R53_WEIGHT()`](../language-reference/record-modifiers/R53_WEIGHT.md), [`R53_GEO()`](../language-reference/record-modifiers/R53_GEO.md), and [`R53_HEALTH_CHECK_ID()`](../language-reference/record-modifiers/R53_HEALTH_CHECK_ID.md) record modifiers:

- `r53_weight` (0-255): Route 53 weighted routing weight. Must be used with `r53_set_identifier`.
- `r53_geo_continent` (string): Two-letter uppercase Route 53 continent code (e.g., `"EU"`). Must be used with `r53_set_identifier`. Mutually exclusive with `r53_geo_country` and `r53_geo_subdivision`.
- `r53_geo_country` (string): Two-letter uppercase ISO 3166-1 country code (e.g., `"DE"`) or `"*"` for the default fallback location. Must be used with `r53_set_identifier`.
- `r53_geo_subdivision` (string): Two-letter uppercase US state code (e.g., `"CA"`). Requires `r53_geo_country: "US"` and `r53_set_identifier`.
- `r53_set_identifier` (string, 1–128 bytes): Unique identifier for a weighted or geolocation routing record set. Required when using `r53_weight` or `r53_geo_*`.
- `r53_health_check_id` (string): Route 53 health check ID to associate with the record.

## Usage
An example configuration:

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("r53_main"),
    A("test", "1.2.3.4"),
);
```
{% endcode %}

## Split horizon

This provider supports split horizons using the [`R53_ZONE()`](../language-reference/record-modifiers/R53_ZONE.md) domain function.

In this example the domain `testzone.net` appears in the same account twice, each with different zone IDs specified using [`R53_ZONE()`](../language-reference/record-modifiers/R53_ZONE.md).

{% code title="dnsconfig.js" %}
```javascript
D("testzone.net!private", REGISTRAR(),
    SERVICE("r53_main"),
    R53_ZONE("Z111111111JCCCP1V7UW"),
    TXT("me", "private testzone.net"),
);

D("testzone.net!public", REGISTRAR(),
    SERVICE("r53_main"),
    R53_ZONE("Z222222222INNG98SHJQ2"),
    TXT("me", "public testzone.net"),
);
```
{% endcode %}

## Weighted routing

Route 53 [weighted routing](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/routing-policy-weighted.html) distributes traffic across multiple endpoints based on weights you assign. Use the [`R53_WEIGHT()`](../language-reference/record-modifiers/R53_WEIGHT.md) record modifier to configure weighted routing.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("r53_main"),
  A("www", "1.2.3.4", R53_WEIGHT(70, "web-east")),
  A("www", "5.6.7.8", R53_WEIGHT(30, "web-west")),
);
```
{% endcode %}

## Geolocation routing

Route 53 [geolocation routing](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/routing-policy-geo.html) routes traffic based on the geographic location of your users. Use the [`R53_GEO()`](../language-reference/record-modifiers/R53_GEO.md) record modifier to configure geolocation routing with a unique `set_identifier` and a location object:

- `{ continent: "EU" }`: Two-letter uppercase Route 53 continent code (`AF`, `AN`, `AS`, `EU`, `NA`, `OC`, `SA`).
- `{ country: "DE" }` or `{ country: "*" }`: Two-letter uppercase ISO 3166-1 country code, or `"*"` for the default fallback location.
- `{ country: "US", subdivision: "CA" }`: Two-letter uppercase US state code (requires `country: "US"`).

Geolocation routing is supported on `A`, `AAAA`, `CAA`, `CNAME`, `HTTPS`, `MX`, `PTR`, `SRV`, `SSHFP`, `SVCB`, `TLSA`, `TXT`, and [`R53_ALIAS()`](../language-reference/domain-modifiers/R53_ALIAS.md) (for any AWS-supported geolocation type including `NAPTR` and `SPF`; excluding `NS`, `SOA`, and `DS`). At the zone apex (`@`), Route 53 prohibits both `CNAME` and `R53_ALIAS()` of type `CNAME`. You can optionally associate a health check with [`R53_HEALTH_CHECK_ID()`](../language-reference/record-modifiers/R53_HEALTH_CHECK_ID.md).

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("r53_main"),
  CNAME("www", "de.example.net.", R53_GEO({ country: "DE" }, "germany")),
  CNAME("www", "default.example.net.", R53_GEO({ country: "*" }, "default")),
  A("service", "192.0.2.1", R53_GEO({ continent: "EU" }, "europe")),
  A("service", "192.0.2.2", R53_GEO({ country: "US", subdivision: "CA" }, "california")),
  A("service", "192.0.2.3", R53_GEO({ country: "*" }, "default")),
);
```
{% endcode %}

AWS recommends a default record (`{ country: "*" }`). Without it, unmatched locations and IP addresses that Route 53 cannot locate receive no answer. With [health checks](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/resource-record-sets-values-geo.html), Route 53 tries broader matching locations in order. If all applicable targets are unhealthy, it returns the most specific match.

All sets at the same name and DNS type must use the same routing policy. DNSControl applies switches between geolocation and simple or weighted routing, location changes and swaps, identifier renames, and alias conversions as a single Route 53 change batch per name and type. These replacements delete sets, so DNSControl refuses them under `NO_PURGE` or when an `IGNORE*()` rule protects a record in the group. You can add an independent location alongside a protected set with a different identifier.

JavaScript output from `get-zones` includes `R53_GEO()` and associated health check IDs for geolocation records, including aliases.

Other AWS routing policies (such as latency, failover, multivalue answer, IP-based, non-US subdivisions, or records with a set identifier and an unmanaged policy) are not managed by DNSControl. If `dnsconfig.js` defines records at the same name and type as an existing record using one of these policies, DNSControl refuses to modify or overwrite it—remove the conflicting record from `dnsconfig.js` and add `IGNORE_NAME()`. Unmanaged records omitted from `dnsconfig.js` are purged normally unless `IGNORE_NAME()` or `NO_PURGE` is configured.

`R53_GEO()` is Route 53-specific and intended for Route 53-only domains. If a domain also uses a non-Route 53 provider, that provider ignores `r53_*` metadata and receives the records as plain records, which can fail on multiple `CNAME`s or differing TTLs.

## Health checks

Use the [`R53_HEALTH_CHECK_ID()`](../language-reference/record-modifiers/R53_HEALTH_CHECK_ID.md) record modifier to associate a [Route 53 health check](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/health-checks-creating.html) with a record. Health checks must be created separately (e.g. via the AWS Console, CLI, or Terraform). DNSControl only manages the association.

{% code title="dnsconfig.js" %}
```javascript
D("example.com", REGISTRAR(), SERVICE("r53_main"),
  A("api", "10.0.1.1", R53_WEIGHT(50, "api-primary"), R53_HEALTH_CHECK_ID("12345678-1234-1234-1234-123456789012")),
  A("api", "10.0.2.1", R53_WEIGHT(50, "api-secondary"), R53_HEALTH_CHECK_ID("87654321-4321-4321-4321-210987654321")),
);
```
{% endcode %}

## Activation
DNSControl depends on a standard [AWS access key](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_credentials_access-keys.html) with permission to list, create and update hosted zones. If you do not have the permissions required you will receive the following error message `Check your credentials, your not authorized to perform actions on Route 53 AWS Service`.

You can apply the `AmazonRoute53FullAccess` policy however this includes access to many other areas of AWS. The minimum permissions required are as follows:

```json
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Effect": "Allow",
            "Action": [
                "route53:CreateHostedZone",
                "route53:GetHostedZone",
                "route53:ListHostedZones",
                "route53:ChangeResourceRecordSets",
                "route53:ListResourceRecordSets",
                "route53:UpdateHostedZoneComment"
            ],
            "Resource": "*"
        }
    ]
}
```

If Route53 is also your registrar, you will need `route53domains:UpdateDomainNameservers` and `route53domains:GetDomainDetail` as well and possibly others.

## New domains
If a domain does not exist in your Route53 account, DNSControl will *not* automatically add it with the `push` command. You can do that either manually via the control panel, or via the command `dnscontrol create-domains` command.

## Delegation Sets
Creation of new delegation sets are not supported by this code. However, if you have a delegation set already created, ala:

```shell
aws route53 create-reusable-delegation-set --caller-reference "foo"
{
    "Location": "https://route53.amazonaws.com/2013-04-01/delegationset/12312312123",
    "DelegationSet": {
        "Id": "/delegationset/12312312123",
        "CallerReference": "foo",
        "NameServers": [
            "ns-1056.awsdns-04.org",
            "ns-215.awsdns-26.com",
            "ns-1686.awsdns-18.co.uk",
            "ns-970.awsdns-57.net"
        ]
    }
}
```

You can then reference the DelegationSet.Id in your `r53_main` block (with your other credentials) to have all created domains placed in that delegation set.  Note that you you only want the portion of the `Id` after the `/delegationset/` (the `12312312123` in the example above).

> Delegation sets only apply during `create-domains` at the moment. Further work needs to be done to have them apply during `push`.

## Caveats

### Route53 errors if it is not the DnsProvider

This code may not function properly if a domain has R53 as a Registrar but not as a DnsProvider.  The situation is described in [PR#155](https://github.com/DNSControl/dnscontrol/pull/155).

In this situation you will see a message like: (This output assumes the `--full` flag)

```text
----- Registrar: r53_main
Error getting corrections: AccessDeniedException: User: arn:aws:iam::868399730840:user/dnscontrol is not authorized to perform: route53domains:GetDomainDetail
  status code: 400, request id: 48b534a1-7902-11e7-afa6-a3fffd2ce139
Done. 1 corrections.
```

If this happens to you, we'd appreciate it if you could help us fix the code. In the meanwhile, you can give the account additional IAM permissions so that it can do DNS-related actions, or use `REGISTRAR()` for now.

### Bug when converting new zones

You will see some weirdness if:

1.  A CNAME was created using the web UI
2.  The CNAME's target does NOT end with a dot.

What you will see: When DNSControl tries to update such records, R53 only updates the first one.  For example if DNSControl is updating 3 such records, you will need to run `dnscontrol push` three times for all three records to update.  Each time DNSControl is sending three modify requests but only the first is executed.  After all such records are modified by DNSControl, everything works as expected.

We believe this is a bug with R53.

This is only a problem for users converting old zones to DNSControl.

{% hint style="info" %}
**NOTE**: When converting zones that include such records, the `get-zones`
command will generate `CNAME()` records without the trailing dot. You
should manually add the dot.  Run `dnscontrol preview` as normal to
check your work. However when you run `dnscontrol push` you'll find
you have to run it multiple times, each time one of those corrections
executes and the others do not.  Once all such records are replaced
this problem disappears.
{% endhint %}

More info is available in [#891](https://github.com/DNSControl/dnscontrol/issues/891).

## Error messages

### Creds key mismatch

```shell
dnscontrol preview
Creating r53 dns provider: NoCredentialProviders: no valid providers in chain. Deprecated.
    For verbose messaging see aws.Config.CredentialsChainVerboseErrors
```

This means that the `creds.json` entry isn't found. Either there is no entry, or the entry name doesn't match the first parameter in the `SERVICE()` call. In the above example, note that the string `r53_main` is used in `SERVICE("r53_main")` and that is the exact key used in the creds file above.

### Invalid KeyId

```shell
dnscontrol preview
Creating r53_main dns provider: InvalidClientTokenId: The security token included in the request is invalid.
    status code: 403, request id: 8c006a24-e7df-11e7-9162-01963394e1df
```

This means the KeyId is unknown to AWS.

### Invalid SecretKey

```shell
dnscontrol preview
Creating r53_main dns provider: SignatureDoesNotMatch: The request signature we calculated does not match the signature you provided. Check your AWS Secret Access Key and signing method. Consult the service documentation for details.
    status code: 403, request id: 9171d89a-e7df-11e7-8586-cbea3ea4e710
```

This means the SecretKey is incorrect. It may be a quoting issue.

### Incomplete Signature

```shell
dnscontrol preview
IncompleteSignature: 'ABCDEFGHIJKLMNOPQRST/20200118/us-east-1/route53/aws4_request' not a valid key=value pair (missing equal-sign) in Authorization header: 'AWS4-HMAC-SHA256 Credential= ABCDEFGHIJKLMNOPQRST/20200118/us-east-1/route53/aws4_request, SignedHeaders=host;x-amz-date, Signature=571c0b13205669a338f0fb9f351dc03c7016c8737c738081bc885c68378ad877'.
        status code: 403, request id: 12a34b5c-d678-9e01-f2gh-3456i7jk89lm
```

This means a space is present in one or more of the credential values.

## Feature Summary

<!-- provider-features-start -->
- Support Level and Type
  - [Official Support](../provider/index.md#providers-with-official-support): ✅
  - DNS Provider: ✅
  - Registrar: ✅
- API-level Features
  - [Concurrent fetching](../advanced-features/concurrency-verified.md): ✅
  - [dual host](../advanced-features/dual-host.md): ✅
  - create-domains: ✅
  - [get-zones](../commands/get-zones.md): ✅
  - [AUTODNSSEC](../language-reference/domain-modifiers/AUTODNSSEC_ON.md): ❌
- Supported Record Types
  - [A](../language-reference/domain-modifiers/A.md) [AAAA](../language-reference/domain-modifiers/AAAA.md) [CAA](../language-reference/domain-modifiers/CAA.md) [CNAME](../language-reference/domain-modifiers/CNAME.md) [HTTPS](../language-reference/domain-modifiers/HTTPS.md) [MX](../language-reference/domain-modifiers/MX.md) [NS](../language-reference/domain-modifiers/NS.md) [PTR](../language-reference/domain-modifiers/PTR.md) [R53_ALIAS](../language-reference/domain-modifiers/R53_ALIAS.md) [SOA](../language-reference/domain-modifiers/SOA.md) [SRV](../language-reference/domain-modifiers/SRV.md) [SSHFP](../language-reference/domain-modifiers/SSHFP.md) [SVCB](../language-reference/domain-modifiers/SVCB.md) [TLSA](../language-reference/domain-modifiers/TLSA.md) [TXT](../language-reference/domain-modifiers/TXT.md)
    - Not supported: [ALIAS](../language-reference/domain-modifiers/ALIAS.md) (R53 does not provide a generic ALIAS functionality. Use R53_ALIAS instead.)
<!-- provider-features-end -->
