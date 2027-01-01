# Refactoring

Useful refactoring projects. Please feel free to pick up any of these.


## Documentation updates

* Improved "how to write a provider" docs. The process for creating a DNS or Registrar provider could be improved. We should provide templates to copy instead of asking people to find a similar provider.  The doc should start by creating a generic provider, then add features and options over time.  The first thing should test credentials and nothing else.  Then add a registrar (if needed) and then the "preview" functionality, then "push".

## Rewrites needed

* Rework how metadata is passed to providers and how provider state is owned.
  Consider an explicit split between state specific to a `credEntry` (such as
  account-wide caches and rate limiters) and state specific to a
  `(domain, credEntry)` (such as domain-specific configuration). Revisit client
  initialization and reuse as part of that design. Also consider a tiered
  metadata system with explicit inheritance and precedence rules, or providers
  implemented as external binaries that maintain their own state. Keep this as
  a separate future project with appropriate provider testing, rather than
  expanding the current configuration-syntax rollout.

* Future provider concurrency change: default to allowing concurrency and replace
  authored `CanConcur` declarations with `ConcurBroken: true` only for providers
  that cannot run concurrently. Derive the compatibility `CanConcur` capability
  as `!ConcurBroken`, and audit existing `Cannot`/`Unimplemented` notes to
  distinguish known limitations from untested providers. Implement in a separate PR.

* SPF Optimizer: The parser sucks.  Rewrite using a customer parser or use
  https://github.com/wttw/spf or other library. A big change might be to make a
  shared module that does all the heavy lifting. An external command and
  DNSControl would both leverage the shared module.

* PopulateNamesFromRaw() and MakeDomainNameVarieties() seem like a silly design.  Maybe move them to pkg/nameutil, or maybe models (since that's where makeLabelNameUnicode() is)

* All the LOC() builders should be in Go, not helpers.js.

* Convert dnsconfig.js values without panics. The `pkg/mustbe` functions
  panic with a `*mustbe.ConversionError` when a value from dnsconfig.js cannot
  be converted, so code that handles user input must `recover()`:
  `runBuilder()` (models/builders.go), `newRecordConfigFromDnsconfigjs()`
  (models/record_factory.go), and `spfOption()` (models/b_spf.go), which adds
  the option's name to the error. Yet almost every caller can already return
  an error: makers return `(RDATA, error)` and builders return
  `(Records, error)`. The plan:
  * Write each conversion once, returning an error, in a new package (say
    `pkg/conv`, since the name `mustbe` promises a panic):
    `func Uint16(a any) (uint16, error)`. The `mustbe` functions become
    wrappers that panic on the error (the `regexp.Compile` /
    `regexp.MustCompile` pattern), so nothing breaks and callers move over one
    at a time.
  * Add a converter that keeps the first error, like `bufio.Scanner`, so that
    call sites stay as short as they are today and each error names the value
    that caused it:

    ```go
    c := conv.New("SPF_BUILDER: ")
    opts.ttl = c.TTL("ttl", raw["ttl"])
    opts.txtMaxSize = c.Uint16("txtMaxSize", raw["txtMaxSize"])
    opts.parts = c.Strings("parts", raw["parts"])
    if err := c.Err(); err != nil {
        return nil, err
    }
    ```

    After an error, later calls return zero values. Nothing may use the
    results until `Err()` has been checked.
  * Convert the Go builders first (`spfOption()` goes away), then the makers.
    `mustbe.RawString` alone has over 100 callers, so this is gradual work.
  * Once no maker panics on bad input, the `recover()` in
    `newRecordConfigFromDnsconfigjs()` remains only to report bugs.

* There are multiple ways that code strips the trailing dot from a domain name.  Benchmark a few and standardize on the fastest. In pkg/nameutil. Possibly have one that is extra fast but panics if there is no "." at the end.

* models/record.go FixPostion has an easy TODO.

* models/t_txt.go has an some easy FIXMEs.

## Bad decisions to reverse

* The preview/push code is incredibly complex and difficult to understand, therefore difficult
to debug. It could probably be reworked to be more simple and easier to debug.

* External providers: It should be possible to add a provider without updating the source code to "dnscontrol". Terraform does it, why can't we?

* models.SetLabel() should be removed (it's only used in a few places) or enhanced to also create the .NameUnicode/.NameFQDNUnicode fields. Then de-duplicate the code that does this for NewRecordConfig().

* deSEC: BUG: It mutates RecordConfigs, which will create problems if the same zone is sent to multiple providers.

* REV("1.2.3.4") returns "4.3.2.1.in-addr.arpa" with no trailing dot, leaving us guessing later on. It should add
the trailing dot when called in D(REV(foo)) but not in PTR(REV(foo)) (zone context vs. record context).  Then
downstream code could be simplified.

* NAMESERVER(), NAMESERVER_TTL() are confusing and should be reworked.
I wonder if it would be less confusing to have a feature called PARENT_NS() that takes
a single or list of nameservers and a TTL.
  * PARENT_NS() doesn't exist in a zone?  No changes should be done at the parent.
  * PARENT_NS() exists? Check the parent zone and make correction.
    * If the zone is a domain:
      * If there is a REGISTRAR() use it to fix things.  Else print a warning.
    * If the zone's parent is also in this config, inject NS records into it?  Warn if dups?
Or maybe a better design is:
  * REGISTRAR() should also take delegation info.
        REGISTRAR("foo", DELEGATE( "ns2", "ns2": { a: "1.2.3.4", aaaa: "1234::1", "ttl": "5m"} ))

## Actual new features:

* Handle "unknown types". dnsv2 has a way to managing unknown types. Investigate it and replace the half-written version (see rc.UnknownTypeName)

* pkg/diff2/analyze.go: Smarter diffs. Diffs could just show which fields changed. For example, if just the preference of an MX record changes, show "old -> new" just for the priority.


Projects for Dec 2026:
* Unknown types
* Fix all the issues listed in Github!
* Smarter diffs
* Glue record check
