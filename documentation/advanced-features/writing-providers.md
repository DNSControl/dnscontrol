# Writing new DNS providers

- [Overview](#overview)
- [Step 1: General advice](#step-1-general-advice)
- [Step 2: Pick a base provider](#step-2-pick-a-base-provider)
- [Step 3: Create the driver skeleton](#step-3-create-the-driver-skeleton)
- [Step 4: Activate the driver](#step-4-activate-the-driver)
- [Step 5: Onboarding metadata for `dnscontrol init` (optional)](#step-5-onboarding-metadata-for-dnscontrol-init-optional)
- [Step 6: Implement the provider](#step-6-implement-the-provider)
- [Step 7: Create `auditrecords.go`](#step-7-create-auditrecords.go)
- [Step 8: Unit Test](#step-8-unit-test)
- [Step 9: Integration Test](#step-9-integration-test)
- [Step 10: Verify TXT records](#step-10-verify-txt-records)
- [Step 10b: Golden Files](#step-10b-golden-files)
- [Step 11: Update docs, CICD and other files](#step-11-update-docs-cicd-and-other-files)
- [Step 12: Capabilities](#step-12-capabilities)
  - [Record identity for providers with per-line records](#record-identity-for-providers-with-per-line-records)
- [Step 13: Automated code tests](#step-13-automated-code-tests)
- [Step 14: Dependencies](#step-14-dependencies)
- [Step 15: Update `pr_integration_tests.yml`](#step-15-update-pr_integration_tests.yml)
- [Step 16: Check your work](#step-16-check-your-work)
- [Step 17: Submit a PR](#step-17-submit-a-pr)
- [Step 17b: Register yourself](#step-17b-register-yourself)
- [Step 18: After the PR is merged](#step-18-after-the-pr-is-merged)

Writing a new DNS provider is a relatively straightforward process. You essentially need to implement the [providers.DNSServiceProvider interface](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/providers#DNSServiceProvider) and `providers.InitializableProvider`, and the system takes care of the rest.

Please do note that if you submit a new provider you will be assigned bugs related to the provider in the future (unless you designate someone else as the maintainer). [More details here](../provider/index.md).

Writing tips:
* [DNSControl Code Style Guide](styleguide-code.md): Coding standards
* [DNSControl Documentation Style Guide](styleguide-doc.md): Doc standards
* [DNSControl Cookbook](../developer-info/cookbook.md) How to code common tasks

An important concept you'll need to understand is "existing vs. desired". "Existing" is when you've gathered data that describes how things are now: i.e. a list of DNS records
we've downloaded via the API, that represents the current state of the zone. "Desired" describes how we want the world to be: i.e. the zone as described in `dnsconfig.js`.
So, for example, you'll frequently see code with two variables: `var existing, desired []*models.RecordConfig`, or variables with names that begin with `e` or `d`, such as `var ex, dx int`. A mnemonic is "D, desired, comes from dnsconfig.js".

## Overview

I'll ignore all the small stuff and get to the point.

A typical DNS provider implements 5 methods and DNSControl takes care of the rest:

- Initialize() -- Initialize a fresh provider instance from credentials and metadata.
- GetZoneRecords() -- Download the list of DNS records.
- GetZoneRecordsCorrections() -- Generate a list of corrections.
- GetNameservers() -- Return the nameservers this provider adds to the zone's delegation (see [Nameservers and surveying zones](#nameservers-and-surveying-zones)).
- AuditRecords() -- Validate records without credentials or initialization.

These methods cover initialization, validation, and the operations needed for `dnscontrol preview` and `dnscontrol push`.

The goal of `GetZoneRecords()` is to download all the DNS records for that zone, convert them to `models.RecordConfig` format, and return them as one big list (`models.Records`).

The goal of `GetZoneRecordsCorrections()` is to return a list of corrections. Each correction is a text string describing the change ("Delete CNAME record foo") and a function that, if called, will make the change (i.e. call the API and delete record foo).  `dnscontrol preview` simply prints the text strings.  `dnscontrol push` prints the strings and calls the functions. Because of how Go's functions work, the function will have everything it needs to make the change. Pretty cool, eh?

Calculating the difference between existing and desired is difficult. Luckily the work is done for you by `pkg/diff2`.  `GetZoneRecordsCorrections()` calls a a function in the `pkg/diff2` module that generates a list of changes (usually an ADD, CHANGE, or DELETE) that can easily be turned into the API calls mentioned previously.

So, what does all this mean?

It basically means that writing a provider is as simple as writing code that (1) downloads the existing records, (2) converts each records into `models.RecordConfig`, (3) write functions that perform adds, changes, and deletions.

If you are new to Go, there are plenty of providers you can copy from. In fact, many non-Go programmers [have learned Go by contributing to DNSControl](https://everythingsysadmin.com/2017/08/go-get-up-to-speed.html).

Now that you understand the general process, here are the details.

## Step 1: General advice

A provider can be a DnsProvider, a Registrar, or both. We recommend you write the DnsProvider first, release it, and then write the Registrar if needed.

If you have any questions, please discuss them in the GitHub issue related to the request for this provider.

This document is constantly being updated.  Please let us know what was confusing so we can update this document with advice for future authors (or even better send a PR! We love PRs!).

## Step 2: Pick a base provider

It's a good idea to start by copying a similar provider.

How can you tell a provider is similar?

Each DNS provider's API falls into one of 4 category. Some update one DNS record at a time. Others, the only change they permit is to upload the entire zone even if only one record changed! Others are somewhere in between: all records at a label must be updated at once, or all records in a RecordSet (the label + rType).

In summary, provider APIs basically fall into four general categories:

- Updates are done one record at a time (ByRecord)
- Updates are done one label at a time (ByLabel)
- Updates are done one label+type at a time (ByRecordSet)
- Updates require the entire zone to be uploaded (ByZone).

DNSControl provides 4 helper functions that do all the hard work for you.  As input, they take the existing zone (what was downloaded via the API) and the desired zone (what is in `dnsconfig.js`).  They return a list of instructions. Implement handlers for the instructions and DNSControl is able to perform `dnscontrol push`.

The functions are:

- [diff2.ByRecord()](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/diff2#ByRecord) -- Updates are done one DNS record at a time. New records are added. Changes and deletes refer to an ID assigned to the record by the provider.
- [diff2.ByLabel()](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/diff2#ByLabel) -- Updates are done for an entire label. Adds and changes are done by sending one or more records that will appear at that label (i.e. `www.example.com`). Deletes delete all records at that label.
- [diff2.ByRecordSet()](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/diff2#ByRecordSet) -- Similar to ByLabel() but updates are done on the label+type level. If `www.example.com` has 2 A records and 2 MX records, updates must replace all the A records, or all the MX records, or add records of a different type.
- [diff2.ByZone()](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/diff2#ByZone) -- Updates are done by uploading the entire zone every time.

To determine your provider's category, review your API documentation.

To find a similar provider to copy, look at which `diff2.By*()` function is used: `grep diff2.By providers/*.go`

The file [`pkg/diff2/diff2.go`](https://github.com/DNSControl/dnscontrol/blob/main/pkg/diff2/diff2.go) has instructions about how to use the diff2 system.

FYI: We are in the middle of converting to a new way to create `models.RecordConfig` structs. So far, BIND and CLOUDFLAREAPI are two providers that do things the new way. Old code creates RecordConfigs directly: `rc = &models.RecordConfig`. New code uses factories: `NewRecordConfig()` or `NewRecordConfigParse()`. Any new providers should use the new methods.

## Step 3: Create the driver skeleton

Create a directory for the provider called `providers/name` where `name` is all lowercase and represents the commonly-used name for the service.

The main driver should be called `providers/name/nameProvider.go`. The API abstraction is usually in a separate file (often called `api.go`).

Directory names should be consistent.  It should be all lowercase and match the ALLCAPS provider name. Avoid `_`s.

## Step 4: Activate the driver

Edit [providers/\_all/all.go](https://github.com/DNSControl/dnscontrol/blob/main/pkg/providers/_all/all.go). Add the provider list so DNSControl knows it exists.

Register the provider once in its Go `init()` function using
`providers.Register[*myProvider]("MYPROVIDER", providers.Definition{...})`.
Some fields are required, such as `FriendlyName`. Some fields are
optional.  Some fields are generated for you based on things like whether
or not Go interfaces for DNS and registrar are implemented.

## Step 5: Onboarding metadata for `dnscontrol init` (optional)

This step allows users of your provider to use the interactive [`dnscontrol init`](../commands/init.md) wizard.

Add the optional onboarding fields to the `providers.Definition` used by
`providers.Register` in `init()`. A simple provider reduces to a few lines:

```go
providers.Register[*myProvider]("MYPROVIDER", providers.Definition{
    FriendlyName:    "My Provider",
    Maintainer:      "@yourhandle",
    VendorAPIDocURL: "https://developer.example.com/api/",
    PortalURL:       "https://portal.example.com/api-tokens",
    CredFields: []providers.CredsField{
        {Key: "apitoken", Label: "API Token", Required: true, Secret: true},
    },
})
```

The CredFields lists what parameters can appear in `creds.json` and it used as the source
of truth for the questions that `dnscontrol init` asks, as well as what parameters
appear in the `.github/workflows/pr_integration_tests.yml` file.

`dnscontrol init`: The init wizard appends the `creds.json` key and `(required)` or `(optional)` to the `Label` itself, so leave those out of the label text.

A field can carry any of the following flags. Only set them if you need non-default values:

| Flag | Effect |
| ---- | ---- |
| `Required` | Empty answers are rejected. |
| `Secret` | Input is masked. |
| `Multiline` | Opens `$EDITOR` so PEM blocks and other multi line values can be entered intact. |
| `Choices` | Input is restricted to a fixed list. |
| `ConfirmValue` | Asks a yes/no question instead of free text. Yes writes this value to `creds.json`, no leaves the key out. Use it for on/off settings such as a sandbox flag. |
| `EnvVar` | When the environment variable is set, its value becomes the default. |
| `Internal` | Marks a selector whose answer only drives `ShowIf` logic. The value is not written to `creds.json`. |
| `HideFromInit` | A real provider parameter that the wizard does not prompt for. Keep it in `CredFields` so integration profile generation can validate and use it. |
| `ShowIf` | Only ask this field when earlier field answers match the given key/value map. Used to branch between auth methods. |
| `Default` | Suggested value shown in the prompt. |
| `Validator` | Custom function that rejects invalid values with an error message. |

The optional `PostWrite` hook on `providers.Definition` lets the provider
prepare local resources after the wizard writes `creds.json` (BIND uses
this to create the zone files directory).

The BIND and TransIP registrations in this repository are worked examples maintainers can copy from:

- [`providers/bind/bindProvider.go`][bind-source]: the simple shape, plus a `PostWrite` hook that creates the zone files directory.
- [`providers/transip/transipProvider.go`][transip-source]: an auth method selector (`Internal` plus `ShowIf`) that branches between a short lived access token and an account name paired with a PEM private key.

[bind-source]: https://github.com/DNSControl/dnscontrol/blob/main/providers/bind/bindProvider.go
[transip-source]: https://github.com/DNSControl/dnscontrol/blob/main/providers/transip/transipProvider.go

Providers without onboarding fields still work; users can create the
`creds.json` entry manually, using the help of the provider's documentation page.

## Step 6: Implement the provider

Both DNS providers and registrars implement `providers.InitializableProvider`:
`Initialize(map[string]string, json.RawMessage, *providers.CreateOptions) error`.
This method populates a fresh receiver; DNSControl allocates a separate instance
for each credential entry and role. `CreateOptions.RequestedRole` identifies
whether the instance is being created for DNS or registrar operations.

**If you are implementing a DNS Registrar:**

Implement all the calls in the [providers.Registrar interface](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/providers#Registrar).

The function `GetRegistrarCorrections()` returns a list of corrections to be made. These are in the form of functions that DNSControl can call to actually make the corrections.

**If you are implementing a DNS Service Provider:**

Implement all the calls in the [providers.DNSServiceProvider interface](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/providers#DNSServiceProvider), which embeds `models.DNSProvider`.

- The function that converts the API's native records to `models.RecordConfig` structs should be called toRC().
- There are helper functions (factories) for creating `models.RecordConfig`'s. See [The Cookbook](developer-info/cookbook.md) "Create a `models.RecordConfig`" for details.

The function `GetZoneRecordsCorrections()` is a bit interesting. It returns a list of corrections to be made. These are in the form of functions that DNSControl can call to actually make the corrections.

- The "create" function will probably need to convert an `models.RecordConfig` to the native API struct. Please name this function toNative()
- To access or change the RDATA in a field, use `rd := rc.GetRDATA()` and `rc.SetRDATA(rd)`. Full details are in [The Cookbook](developer-info/cookbook.md) "Getters/Setters for RDATA in `models.RecordConfig`".
- Of course, if you need to create a `models.RecordConfig` please use the factories listed above.

The remaining steps assume you're creating a DNS Service Provider.

### Nameservers and surveying zones

`GetNameservers()` returns the nameservers this provider adds to the zone's
delegation at the registrar, without trailing dots. It might query the API,
or return a fixed list.

- An empty list means there are none to add. A provider with no delegation
  information for a zone (private or internal DNS, for example) returns an
  empty list.
- Some registrars require the delegation to be updated without the DNS
  provider's default nameservers. A provider whose defaults must be left out
  does not return them, so that they are not sent when the delegation is
  corrected.
- If the nameservers can not be determined, return an error, not an empty
  list.

`dnscontrol newpreview` and `newpush` start by surveying the zones: which
exist at the provider (and so need not be created), the provider's ID for
each, and their nameservers. If the provider implements
[`providers.ZoneSurveyor`](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5/pkg/providers#ZoneSurveyor),
its `SurveyZones()` is called once with all the zones of a credentials entry
(one call per distinct `SERVICE()` metadata). Otherwise DNSControl calls
`ListZones()` (if implemented) and then `GetNameservers()` for each zone,
which is slower and can not tell split horizon zones apart.

`SurveyZones(zones []*providers.ZoneSurvey) error` fills in, for each zone:

- `Exists`: the zone exists at the provider.
- `ID`: the ID the provider's API uses for the zone: the zone name, or an
  opaque string. It must be set if the zone exists, and `""` if not.
- `Nameservers` and `NameserversKnown`: as `GetNameservers()` would return
  them. Leave `NameserversKnown` false if the provider can not tell. You may
  skip gathering them when `WantNameservers` is false (the zone's delegation
  will not be checked).
- `NameserverAddrs`: the IPv4 and IPv6 addresses of the nameservers, if the
  API reports them, keyed by the nameserver's name.
- `Err`: set this if one zone could not be checked. Returning an error
  instead makes every zone unknown.

Use as few API calls as possible: typically one call that lists every zone
with its ID and nameservers. Each `ZoneSurvey` includes the zone's `Tag`;
use it if the API names split horizon zones by tag.

## Step 7: Create `auditrecords.go`

The `auditrecords.go` file lists special cases that a provider doesn't support.

Implement `AuditRecords(models.Records) []error` as a method on the provider.
It is required by `models.DNSProvider` and runs on an uninitialized instance,
so it must not depend on credentials or read or mutate receiver state.

For example, the `AXFRDDNS` provider doesn't support empty TXT records.  `providers/axfrddns/auditrecords.go` records that fact. The integration test system will skip any tests with empty TXT records.

Use an empty list for now (copy `providers/bind/auditrecords.go`). When integration testing, you'll add to it.

Do not use auditrecords.go to produce errors on unsupported record types. Audit
will only be called on types listed in SupportedTypes when the provider was registered.

## Step 8: Unit Test

ProTip: Unit tests tests functions in isolation ("just the function").

Add unit tests for any complex algorithms in the new code. Good examples include: custom parsers, complex string manipulation functions, the toRC() function (if it is complex).

Run the unit tests with this command:

```shell
    go test ./...
```

## Step 9: Integration Test

ProTip: Integration tests are tests that verify the parts of the system are working together as expected.

Integration testing is the most important kind of testing when adding a new provider. Integration tests run add/change/delete operations on a real domain. You'll need to set up an account and add a domain (technically a "zone") to the account.

{% hint style="danger" %}
All records will be deleted from the test domain!  Use a OTE domain or a real domain that isn't otherwise in use and can be destroyed.
{% endhint %}

- List every provider configuration key in `CredFields`, including keys that
  `dnscontrol init` should not prompt for (`HideFromInit: true`).
- Run `go run ./build/integrationprofiles -add PROVIDER` from the repository
  root, replacing `PROVIDER` with the registered provider name. This creates
  the integration profile from `CredFields` and updates the workflow variables.
- Review the new entry in [integrationTest/profiles.json](https://github.com/DNSControl/dnscontrol/blob/main/integrationTest/profiles.json).
  Adjust environment variable names or literal values if the provider needs
  them. Profile names must start with A-Z and contain only A-Z, 0-9, or `_`.
  Run `go generate ./` afterward to refresh the workflow.

Now you can run the integration tests.

For example, test BIND:

```shell
cd integrationTest
export BIND_DOMAIN='example.com'
go test -v -args -verbose -profile BIND
```

(BIND is a good place to start since it doesn't require API keys.)

This will run the tests on Amazon AWS Route53:

```shell
export R53_DOMAIN='dnscontroltest-r53.com'    # Use a test domain.
export R53_KEY_ID='REDACTED_ID'
export R53_KEY='REDACTED_KEY'
cd integrationTest
go test -v -args -verbose -profile ROUTE53
```

Some useful `go test` tips:

- Flags before `-args` go to the `go test` program. Flags after `-args` go to DNSControl.
- Run only certain tests using the `-start` and `-end` flags.
  - Rather than running all the tests, run just the tests you want.
  - These flags must be *after* the `-args` flag.
  - Example: `go test -v -args -verbose -profile ROUTE53 -start 10 -end 20` run tests 10-20 inclusive.
  - Example: `go test -v -args -verbose -profile ROUTE53 -start 5 -end 5` runs only test 5.
  - Example: `go test -v -args -verbose -profile ROUTE53 -start 20` skip the first 19 tests.
  - Example: `go test -v -args -verbose -profile ROUTE53 -end 20` only run the first 20 tests.
- Slow tests? Add `-timeout n` to increase the timeout for tests
  - `go test` kills the tests after 10 minutes by default.  Some providers need more time.
  - This flag must be *before* the `-args` flag.
  - Example:  `go test -timeout 20m -v -args -verbose -profile CLOUDFLAREAPI`

You can opt out of tests if they will always fail for that provider. For example, if it doesn't support a particular feature. Look at `func makeTests()` in [integrationTest/integration_test.go](https://github.com/DNSControl/dnscontrol/blob/2f65533e1b92c2967229a92a304fff7c14f7f4b6/integrationTest/integration_test.go#L675) for more details.

You can also opt-out of special edge cases (like not supporting a "null MX") by adding to the `auditrecoreds.go` file.

The [Integration Testing](../developer-info/integration-tests) page has more tips.

## Step 10b: Golden Files

Now that integration tests work, we can record the inputs/outputs of the integration tests
so that they can be run off-line.  These recordings are called "golden files".
They don't replace the need for integration tests, but helps prevent suprises.

Follow these instructions: [How to: Add golden tests to a provider](developer-info/goldenfiles.md#how-to-add-golden-tests-to-a-provider)

## Step 10: Verify TXT records

There is a potential bug in how TXT records are handled. Sadly we haven't found an automated way to test for this bug.  The manual steps are here in [documentation/testing-txt-records.md](testing-txt-records.md)

## Step 11: Update docs, CICD and other files

- Edit `documentation/providers.md`:
  - Remove the provider from the `Requested providers` list (near the end of the doc) (if needed).
  - Add the new provider to the [Providers with "contributor support"](../provider/index.md#providers-with-contributor-support) section.
- Edit `documentation/SUMMARY.md`:
  - Add the provider to the "Providers" list.
- Create `documentation/provider/PROVIDERNAME.md`:
  - Use one of the other files in that directory as a base.

{% hint style="success" %}
**Need feedback?** Submit a draft PR!  It's a great way to get early feedback, ask about fixing
a particular integration test, or request feedback.
{% endhint %}

## Step 12: Capabilities

Some DNS providers have features that others do not.  For example some support the SRV record.  A provider announces what it can do using the capabilities system.

If a provider doesn't advertise a particular capability, the integration test system skips the appropriate tests.  Therefore you might want to initially develop the provider with no particular capabilities advertised and code until all the integration tests work.  Then enable capabilities one at a time to finish off the project.

Don't feel obligated to implement everything at once. In fact, we'd prefer a few small PRs than one big one. Focus on getting the basic provider working well before adding these extras.

Operational features such as `CanConcur` and `CanAutoDNSSEC` are named fields in
`providers.Definition`. Record support is declared in `SupportedTypes` and also
exposed through the compatibility capabilities in `pkg/providers/capabilities.go`.

Capabilities are processed early by DNSControl.  For example if a provider doesn't support SRV records, DNSControl will error out when parsing `dnscontrol.js` rather than waiting until the API fails at the very end.

Enable optional capabilities in the `nameProvider.go` file and run the integration tests to see what works and what doesn't.  Fix any bugs and repeat, repeat, repeat until you have all the capabilities you want to implement.

Declare supported record types in `providers.Definition.SupportedTypes`, with
each string item on its own line to keep future diffs small:

```go
SupportedTypes: []string{
    "Basic8",
    "PTR",
},
```

This list is exhaustive:
`Basic8` contains `A`, `AAAA`, `CAA`, `CNAME`, `MX`, `NS`, `SRV`, and `TXT`.
Its membership is fixed at these eight types; verify each
provider's implementation and declare exceptions such as `NS:Cannot` explicitly.
Specialized providers can supply their own complete list. `RFC` includes all ordinary
types in DNSControl's record catalog; `*` also includes pseudo-types. Patterns
such as `BUNNY_*` match whole type names, with `*` matching zero or more characters.
Unknown concrete type names are errors.

`IMPORT_TRANSFORM` is a deferred configuration command, not a record type or
pseudo-type. It works with every provider and must not appear in `SupportedTypes`.
Normalization executes it before providers see records, then checks the copied
records against each provider's declaration. Custom pseudo-types need a parser
registered with `privatetypes.Register` and an entry
in `SupportedTypes`. Multiple providers can support the same pseudo-type.

An entry without a suffix means supported. Use `:Can`, `:Cannot`, or
`:Unimplemented` on concrete names or patterns, for example
`[]string{"RFC", "CAA:Cannot"}`. Both negative statuses reject records;
`Unimplemented` retains a distinct documentation status. `Basic8` and `RFC`
do not take suffixes. Type names are case-insensitive; status suffixes use the
spellings shown here. Add `:reason` after a status to record an explanatory
comment, for example `"SOA:Cannot:Vendor promises this in 2027"`. The reason
must be nonempty and may contain colons. To include a link, end the reason
with `: https://...` (or `: http://...`), for example
`"ALIAS:Can:Needs enabling: https://example.com/docs"`. The separator space
must be the last space in the string. The preceding text becomes the
`DocumentationNote.Comment` and the URL becomes its `Link`; the generated
record types lists render annotated statuses with their comment and link.

Precedence is: exact entries, patterns with status suffixes, then unsuffixed
patterns/categories. Conflicting statuses at the winning
priority are errors, regardless of order. An exact entry can resolve conflicting
patterns. Nil `SupportedTypes` means `Basic8`; a non-nil empty slice declares
no record support. Built-in providers all declare `SupportedTypes`
explicitly; registrar-only providers use `[]string{}`. General `DS` support includes child DS records; `CanUseDSForChildren`
can independently allow child DS records even with `DS:Cannot`.

Registration retains selectors until the complete catalog is available.
Importing `pkg/providers/_all` finalizes the registry; definition accessors also
ensure finalization for programs importing individual providers. Register all
providers and record types before concurrent reads. Tests registering additional
types or providers can call `providers.Finalize()` again to rebuild derived data.

Named operational fields can be set directly on the definition. `CanConcur`
and `CanDualHost` default to `Can()`; use `Cannot()` to opt out. `CanConcur`
does not accept `Unimplemented()`. `CanAutoDNSSEC` defaults to `Cannot()`;
declare `Can()` or `Unimplemented()` when appropriate. Some fields are derived automatically for
you, such as `CanGetZones` and `DocCreateDomains`
(set based on the existence or absence of `providers.ZoneLister` and `providers.ZoneCreator`, respectively.)
Use `CanGetZonesReason` and `CreateDomainsReason` to explain those derived results.

FYI: If a provider's capabilities changes, run `go generate` to update the documentation.

### Record identity for providers with per-line records

Some providers store the same name and type several times, splitting the answers by record line, region or routing policy. DNSPod lines, Huawei Cloud lines, Gcore GeoDNS and ClouDNS geodns work that way. Those records share a label, type and RDATA, so validation would report them as duplicates.

Such a provider can declare `RecordIdentity` in its `providers.Definition`:

{% code title="nameProvider.go" %}
```go
providers.Register[*myProvider]("MYPROVIDER", providers.Definition{
    FriendlyName:   "My Provider",
    RecordIdentity: recordIdentity,
})
```
{% endcode %}

`recordIdentity` takes one `models.RecordConfig` and returns the text that makes the record distinct, for example `"line_id=10=1"`. Validation appends that text to the key it uses for duplicate detection. A provider that does not declare it keeps the default rules.

The function runs during validation, before the provider has read the zone, so it must depend only on the record it is given. Anything that needs the live zone belongs in the comparable function that the provider passes to `diff2.ByRecord`, not here. Turning a configured line name into a line ID is an example: only the zone knows the mapping.

When a domain has several providers, the first one that declares an identity function is used. The exception applies to the whole domain, so a second provider on the same domain inherits it; two providers that both store per-line records should declare the same rule.

`dnscontrol check` does not read `creds.json`, so a provider declared as `NewDnsProvider("name")` has no type at that point and its identity function does not run. Use the two-argument form when `check` should see it.

## Step 13: Automated code tests

We use a number of automated code-checking systems. Please run your code through all of them and fix all warnings and errors.  Some of the automated fixes may not alway sbe perfect. Therefore, it is best to commit your code before running these and verify that you agree with the changes.

Modernize your code:

```shell
go run golang.org/x/tools/go/analysis/passes/modernize/cmd/modernize@latest -fix ./...
```

Vet the code:

```shell
go vet ./...
```

Use golangci-lint: (install [golangci-lint](https://golangci-lint.run/docs/welcome/install/local/))

```shell
golangci-lint run ./...
staticcheck ./...
```

Use staticcheck:

```shell
go install honnef.co/go/tools/cmd/staticcheck@latest
staticcheck ./...
```

Commit any changes.

## Step 14: Dependencies

See [documentation/release-engineering.md](../release/release-engineering.md) for tips about managing modules and checking for outdated dependencies.

## Step 15: Update `pr_integration_tests.yml`

Run `go generate ./` from the repository root. The generator validates every
credential key in `integrationTest/profiles.json` against the provider's
`CredFields`, then updates the domain and credential environment variable lists
in `.github/workflows/pr_integration_tests.yml`. Domains use GitHub Actions
Variables. Provider parameters use Secrets. Providers marked `UnableToGHA` in
their definition keep a local profile but are omitted from the workflow. Run
`go run ./build/integrationprofiles -check` to verify that the workflow is current.

## Step 16: Check your work

You're almost done!

These are the things we'll be checking when you submit the PR.  Please try to complete all or as many of these as possible.

1. Run `go generate ./...` to make sure all generated files are fresh.
2. Make sure the following files were created and/or updated:

- `.github/CODEOWNERS`
- `.github/workflows/pr_integration_tests.yml` (env variables for your provider)
- `documentation/SUMMARY.md`
- `documentation/provider/index.md` (the autogenerated table + the second one; make sure it is removed from the `requested` list)
- `documentation/provider/`PROVIDERNAME`.md`
- `integrationTest/profiles.json`
- `pkg/providers/_all/all.go`

3. Review the code for style issues, remove debug statements, make sure all exported functions have a comment, and generally tighten up the code.
4. Verify you're using the most recent version of anything you import.  (See [Step 14](#step-14-dependencies))
5. Post the results of an [integration test](#step-9-integration-test) as a comment to the PR.
6. Re-read the [maintainer's responsibilities](../provider/index.md#providers-with-contributor-support) bullet list.  By submitting a provider you agree to maintain it, respond to bugs, periodically re-run the integration test to verify nothing has broken, and if we don't hear from you for 2 months we may disable the provider.

## Step 17: Submit a PR

BEFORE YOU SUBMIT YOUR PR, please fill out this form: [DNSControl Maintainer Onboarding](https://docs.google.com/forms/d/e/1FAIpQLScRnKJsseaRagP1d4jjRRN7DYMzNI1xnoXCBpHw6f4I2lEnWg/viewform)

THe form asks for contact info such as your email address.

All new providers must fill out that form. This information goes to
Faisal Misle (f at faisal.fm), our "liaison to maintainers". We only use the information to contact
you if we haven't heard from you for a while, or if there is a problem reaching you otherwise.

At this point you can submit a PR.

* The title should be: `feat: add PROVIDERNAME (NEW PROVIDER)`
* The PR should include the sentence: "Please create the GitHub label 'provider-PROVIDERNAME'" (change `PROVIDERNAME` to the name of your provider.)

Feel free to submit the PR earlier if you just want feedback, or have questions.

## Step 18: Donate a test account (optional)

Would you like your provider to be tested automatically as part of every PR?  Sure you would!

Most providers are automatically tested before each release. This requires the project
to have access to a test account with a test domain. Without this, the provider may break
and we won't know until someone complains.

To set this up, follow the instructions in [Bring-Your-Own-Secrets for automated testing](byo-secrets.md)
