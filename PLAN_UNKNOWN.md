# Plan: support unknown DNS record types (RFC 3597)

## Goal

When `GetZoneRecords()` finds a record type that DNSControl doesn't know, it
should not fail. DNSControl should be able to show the record, write it to
`get-zones` output, and (where the provider allows) manage it from
`dnsconfig.js` with a new `UNKNOWN()` function.

## RFC 3597 in brief

- **Text format (§5):** an unknown type is written `TYPE<n>`, an unknown class
  `CLASS<n>`. The RDATA is written `\# <length> <hex>`. The hex may be split
  by spaces or wrapped in parentheses. `\# 0` is empty RDATA. The generic
  format may also be used for known types: `TYPE1 \# 4 0A000001` is an A
  record.
- **Opaque RDATA (§2, §4, §6, §7):** pass it through unchanged. Never compress
  or lowercase names inside it, and compare it byte for byte.
- **Limit:** RFC 3597 needs the type number and the raw bytes. Most REST APIs
  give a type name and display text instead, so those records need something
  else (kind B, below).

## Two kinds of unknown record

| Kind | Source | Representation |
|---|---|---|
| **A. Type number known, RDATA opaque** | AXFR/RFC 2136, BIND zone files, APIs that accept `TYPEnnn` | dnsv2's `rdata.RFC3597`, `Type="TYPEnnn"`, real `TypeNum` |
| **B. Provider type name, provider text** | Most REST providers | New private type `UNKNOWN{TypeName, Content}` |

Kind A needs no new private type: dnsv2's `rdata.RFC3597` with a real
`TypeNum` is already a complete record that works on the wire.

## Decisions

1. **Private-type collision:** fix it upstream, in the fork
   (`/Users/tlimoncelli/git/dns.TOMONTIME`), branch `tlim_rfc3597`.
2. **dnsconfig.js syntax:** `UNKNOWN(label, num, data)`, where the second
   argument may also be a string (see "UNKNOWN() in dnsconfig.js").
3. **Known type in generic format** (`TYPE1 \# 4 ...`, or `UNKNOWN("x", 1, ...)`):
   silently convert it to the real type.
4. **Phase 4** (REST providers): a separate PR for each provider.

## What works today

These are from probes against the fork, with dnscontrol at `ed10df70`.

| Probe | Result |
|---|---|
| `NewRecordConfigParse("x",300,"TYPE65400",`\# 4 0A000001`)` | ✅ `Type="TYPE65400"`, `TypeNum=65400`, `rdata.RFC3597` |
| Hex split by spaces or parentheses, multi-line, `\# 0` | ✅ |
| Wrong length, `\#4` without a space, length > 65535 | ✅ rejected |
| Wire unpack of TYPE65400, then `dnsrr.RRv2toRC` | ✅ |
| JSON round-trip | ✅ |
| `NewRecordConfig(..., "TYPE65400", ...)` | ❌ no maker registered |
| `validateSupportedRecordTypes` | ❌ `LookupRecordType("TYPE65400")` rejects it; `dnsv2.StringToType["TYPE65400"]` is 0 |
| `NewRecordConfigParse("A", `\# 4 0A000001`)` | ❌ `NewData` can't read the generic format for known types |
| `TYPE65280 \# ...` | ❌ read as `ADGUARDHOME_A_PASSTHROUGH` |
| Wire message containing TYPE65281 | ❌ whole `Msg.Unpack` fails: "no unpack defined" |

The last row means the Technitium TYPE65281 filter in
`providers/axfrddns/axfrddnsProvider.go:332` can never fire: unpacking fails
before the filter runs. This still needs confirming against a real AXFR.

## Phase 1: dnsv2 fork (upstream fixes)

The branch `tlim_rfc3597` is based on `upstream/main`. It has failing tests in
`rfc3597_test.go`. The issue and draft PR text are in
`ISSUE_dnsv2_rfc3597.md`.

1. Unpack falls back to `*RFC3597` when the registered type can't unpack.
   Parsing the generic format for such a code point does the same.
   **This is the collision fix.**
2. `NewData(knownType, "\# ...")` decodes into the known type.
3. `NewData` sets `RRType` on the `rdata.RFC3597` it returns.
4. Hex that isn't valid is rejected.
5. Parsed hex is lowercased, to match unpack.
6. `\# 0` is printed without a trailing space.

When these land in the fork, bump the `replace` in `go.mod`. DNSControl uses
the fork, so it needs no workarounds for 2–6.

## Phase 2: kind A in DNSControl

**`models/`**
- **`newRecordConfigHelper`:** if `rd` is an `rdata.RFC3597`, set
  `Type = "TYPE<n>"`. Never look the name up with `TypeToString`, so a real
  record at a private-use code point can't become a DNSControl private type.
  This needs a guard everywhere code assumes "TypeNum is a private type
  number, so the rdata is that private type", for example the `As*()`
  methods and `IsPrivateType`.
- **`normalizeRDATA`:** add a case for `rdata.RFC3597` that lowercases the hex.
  This is a safety net if parse normalization (Phase 1 item 5) is not
  accepted upstream.
- **`NewRecordConfig` and `newRecordConfigFromDnsconfigjs`:** when no maker
  exists and `dnsv2.TypeToRR[n]==nil`, fall back to a generic RFC3597 maker.
- **Remove legacy code:** `MakeUnknown` and `UnknownTypeName` have no callers.
  The `"UNKNOWN"` special cases in `commands/getZones.go` and
  `pkg/prettyzone/prettyzone.go` are replaced by Phase 3.

**Type catalog and checks**
- **`privatetypes.LookupRecordType`:** accept `TYPE<n>` when n is unknown.
  Still reject meta/query types (OPT 41, 128–255) and DNSControl's own private
  code points.
- **`pkg/normalize/checkrec_supported_types.go:19`:** derive the number with
  `dnsutilv2.StringToType`, or use `rec.TypeNum`, instead of the map lookup.
- **New capability `CanUseRFC3597`**, off by default. Turn it on for BIND and
  AXFRDDNS, and later for others that accept `TYPEnnn`, such as PowerDNS.

**Output**
- **`get-zones`:** write kind A records as `UNKNOWN("label", 65400, "\\# 4 0a000001")`.
- **`prettyzone` (BIND):** already writes `TYPE65400 \# 4 ...`, which is valid.

## Phase 3: UNKNOWN() in dnsconfig.js, and kind B

```js
UNKNOWN("label", 65400, "\\# 4 0a000001")   // kind A, by number
UNKNOWN("label", "TYPE65400", "\\# 4 0a000001") // same as above
UNKNOWN("label", 1, "\\# 4 0a000001")       // known type: becomes A 10.0.0.1
UNKNOWN("label", "HINFO", '"cpu" "os"')     // IANA type dnsv2 knows: becomes HINFO
UNKNOWN("label", "WR", "https://example.com") // provider-only name: kind B
```

How the second argument is read:

| Second argument | Result |
|---|---|
| Number, or `"TYPE<n>"` string, n unknown | Kind A: `rdata.RFC3597`, `Type="TYPEnnn"`; data must be `\#` format |
| Number or name of a type dnsv2 knows (IANA) | Silently converted to that type. Data may be `\#` format or normal presentation format. |
| Any other string | Kind B: `UNKNOWN{TypeName, Content}`. Data is the provider's text, opaque and compared exactly. |

**Kind B is better than a placeholder.** REST APIs take type name plus text,
so `UNKNOWN{TypeName, Content}` can be read and also written back by that
provider. That makes it round-trippable:
- **`GetZoneRecords`:** an unknown name becomes `UNKNOWN{TypeName, Content}`.
- **`get-zones`:** writes `UNKNOWN("label", "WR", "...")`.
- **Push:** the provider's `toNative` maps it back to its own type name and text.

**Implementation notes**
- `UNKNOWN` is registered as a private type with fields `TypeName` (stored in
  upper case) and `Content` (raw string).
- **`ImportRawRecords`:** handle `UNKNOWN` before looking up the type number.
  The final `Type`/`TypeNum` depend on the second argument, so the generic
  "type name, then maker" path doesn't work for it.
- **Capability `CanUseUNKNOWN`** (kind B), separate from `CanUseRFC3597`
  (kind A). A provider supports kind B only if its API can create records by
  name plus text.
- **Comparison:** `ComparableV3` is `"<TypeName> <Content>"`.

**Open questions for kind B**
- **Name matching a DNSControl private type** (for example a provider's
  `"ALIAS"` or `"URL"`): suggestion is to raise an error that says "use ALIAS()".
  Otherwise `UNKNOWN("x","ALIAS",...)` and `ALIAS(...)` would be two different
  records.
- **A domain with several DNS providers:** type names only mean something to
  one provider. The suggestion is to raise an error if the domain has more than
  one DNS provider that doesn't support `CanUseUNKNOWN`. Another option is a
  modifier that limits the record to one provider.
- **Case of `Content`:** compare it exactly, or let the provider normalize it?
  Suggestion: exact compare, and the provider may normalize in `GetZoneRecords`.

## Phase 4: providers (one PR each)

- Today these providers return an error from `toRC` for unknown types, which
  aborts get-zones and preview for the whole zone: spaceship, nameocean,
  unifi, timeweb, mikrotik, infoblox, constellix, adguardhome, and others.
- Add a shared helper for providers to call:
  - API gives `TYPEnnn` plus `\#` data: build a kind A record.
  - Otherwise: build `UNKNOWN{TypeName, Content}` (kind B).
- In each provider's PR: use the helper in `toRC`, map `UNKNOWN` in
  `toNative` if the API can create it, set the capabilities, and add tests.
- **AXFRDDNS:** once Phase 1 lands, check whether the 65281/65534 filter
  should keep these records as kind A instead of dropping them.

## Phase 5: tests

- **`models`:** case normalization, spacing and parentheses, invalid hex, wrong
  length, `\# 0`, a known type in generic form (converted), the private-range
  collision (stays `TYPEnnn`), and JSON round-trip for kinds A and B.
- **`pkg/js/parse_tests`:** each row of the `UNKNOWN()` table above.
- **`integrationTest`:** test groups enabled by `CanUseRFC3597` and
  `CanUseUNKNOWN`. Add a regression test for unpacking an AXFR that contains
  TYPE65281.
- **Docs:** `documentation/language-reference/domain-modifiers/UNKNOWN.md`,
  and the capability tables.
