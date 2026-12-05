# Filling Out the OpenSSF Best Practices Silver Badge

This is the silver-tier companion to
[the passing-badge guide](openssf-badge-passing.md). It uses the same
copy-paste format and targets `https://www.bestpractices.dev/projects/NNNNN`.
Silver's first criterion, `achieve_passing`, means none of this matters
until passing is done, so finish that first.

Silver shows **55 criteria**. Eight of them repeat passing-tier criteria or
are satisfied by passing itself, and the form carries them over:
`achieve_passing`, `contribution_requirements`, `report_tracker`,
`tests_documented_added`, `warnings_strict`, `crypto_weaknesses`,
`static_analysis_common_vulnerabilities`, `dynamic_analysis_unsafe`. **Don't
re-enter those.** This doc covers the remaining 47.

Where passing was mostly "paste evidence for what the repo already does,"
silver has teeth. For DNSControl the honest picture is:

- Several documents silver requires don't exist yet (governance, code of
  conduct, roadmap, architecture, security expectations). Drafts are below.
- **Two MUSTs fail today on substance, not paperwork:** statement coverage
  is about 37% against a required 80%, and release builds aren't
  bit-for-bit repeatable. The first is a long project, the second a small
  GoReleaser change.
- Everything else is honest Met or N/A with evidence that already exists.

Work top to bottom: the artifacts first (the form needs URLs pointing at
real files), then the coverage gate and the pre-checks, then the
per-criterion tables.

## How the silver form is organized

The form inherits the passing-tier answers, so you'll see the same six
sections with bigger denominators: Basics (17), Change Control (1),
Reporting (3), Quality (19), Security (13), Analysis (2). The answer
semantics are the same as passing: every MUST Met, every SHOULD Met or
Unmet with a justification, every SUGGESTED answered. Save after each
section.

Same rule as before: **(URL)** criteria need a full URL *inside the
justification text*, and the paste-ready text below includes it.
`blob/main/...` in the Evidence column is shorthand for
`https://github.com/DNSControl/dnscontrol/blob/main/...`.

Many silver criteria are **conditional MUSTs** ("MUST, if X") that offer
N/A when X doesn't apply. For a CLI that stores no passwords and has no
GUI, N/A is the honest answer more often than you'd expect. N/A is a
scored answer, not a dodge.

## Create these artifacts first

The form requires URLs for real, public files. These six items are
prerequisites, and the tables below assume they exist at the paths shown.
Each one is a small, separate PR, and since they change project policy,
Tom should sign off on the wording.

### 1. `GOVERNANCE.md` (covers `governance` + `roles_responsibilities`)

The form explicitly allows governance and roles in one document, and the
criterion details say maintainer-led is fine. Draft for the repo root:

```markdown
# Project Governance

DNSControl is a maintainer-led project. The project lead (@TomOnTime)
makes final decisions on direction, scope, and releases. Day to day, the
project runs on rough consensus: anyone may propose a change through a
pull request, and proposals are discussed openly in the pull request,
issues, and GitHub Discussions before a maintainer accepts or declines
them.

## Roles

- **Project lead** (@TomOnTime): sets direction and scope, has final say
  on disputes, and cuts releases.
- **Core maintainers** (GitHub organization owners): review and merge
  pull requests across the codebase, triage issues and security reports,
  and administer the repository and release infrastructure.
- **Provider maintainers** (listed per provider in
  [.github/CODEOWNERS](.github/CODEOWNERS)): review changes to their
  provider, respond to its bug reports, and keep it working as the
  provider's API changes. Providers without a maintainer are flagged in
  the README.
- **Contributors**: anyone opening issues, discussions, or pull requests,
  following [CONTRIBUTING.md](CONTRIBUTING.md).

## Succession

The repository belongs to the DNSControl GitHub organization, which has
more than one organization owner. If the project lead is unavailable,
another owner can administer the repository: manage issues, merge pull
requests, and publish releases. Releases are fully automated by
`.github/workflows/release_draft.yml` and signed keylessly with Sigstore,
so no private signing keys need to be handed over.

## Disputes

Disagreements are resolved by discussion in the relevant issue or pull
request. If that doesn't produce agreement, the project lead decides.
```

### 2. `CODE_OF_CONDUCT.md` (covers `code_of_conduct`)

Adopt the [Contributor Covenant](https://www.contributor-covenant.org/)
v2.1 verbatim at the repo root. GitHub's "Add file → Code of conduct"
template does this in one click. Fill in the enforcement contact; a
maintainer email works, and so does pointing at the private security
advisory form if nobody wants their inbox on it.

### 3. `documentation/developer-info/roadmap.md` (covers `documentation_roadmap`)

"Need not be detailed," per the criterion details. Putting it under
`documentation/` publishes it on docs.dnscontrol.org, which is where users
would look. Draft starting point (Tom should own the actual content):

```markdown
# Roadmap

This is a best-effort statement of direction for the next year, not a
commitment. Items may land out of order or get dropped.

## In scope

- Finish the v5 transition and the REV() switch from RFC 2317 to RFC 4183
  (see the README's deprecation warnings)
- Continue modernizing providers onto the diff2 engine and current
  provider APIs
- Find maintainers for unmaintained providers, and retire providers that
  stay unmaintained
- Grow unit test coverage, especially in provider code
- Keep pace with new record types as providers add support

## Out of scope

- A GUI or hosted service; DNSControl is a CLI and a library
- Managing non-DNS resources

## Maintenance

Security fixes and dependency updates continue regardless of the feature
roadmap.
```

Add it to `documentation/SUMMARY.md` so it actually shows up on the site.

### 4. `documentation/developer-info/architecture.md` (covers `documentation_architecture`)

There's no published architecture doc today. The best existing summary is
the Architecture Overview in `.claude/CLAUDE.md`, which is aimed at AI
agents and isn't published. Promote it into a real page covering:

- The compilation pipeline: dnsconfig.js → Otto JS interpreter
  (`pkg/js/helpers.js`) → JSON IR → `pkg/normalize` validation → diff
  engine (`pkg/diff2`) → provider plug-ins → provider APIs
- `models/` (DomainConfig, RecordConfig), `commands/`, `providers/`, and
  the capabilities system
- Where credentials enter (creds.json) and which components talk to the
  network (only providers and registrars)

Add it to `documentation/SUMMARY.md` too.

### 5. A security-expectations section in SECURITY.md (covers `documentation_security`)

The current SECURITY.md covers supported versions, reporting, and artifact
verification, but not *what users can and can't expect*. Add something
like:

```markdown
## What to expect

DNSControl runs with your privileges, on your machine or CI runner, and
does what your dnsconfig.js tells it to.

- **dnsconfig.js is trusted code.** It is executed by an embedded
  JavaScript interpreter. Only run configurations you trust, the same as
  any build script.
- **creds.json holds secrets.** DNSControl reads credentials from
  creds.json, environment variables, or commands you specify. It never
  writes credentials, and it doesn't log them. Protect creds.json like
  any other secret.
- **Network traffic** goes only to the DNS providers and registrars you
  configure, over TLS with certificate verification on by default. A few
  on-premises providers (Infoblox, UniFi, FortiGate) let you disable
  verification for self-signed appliances; that's an explicit opt-in.
- **Provider responses are validated** before use, but DNSControl can't
  protect you from a provider that returns wrong data or from a
  compromised provider account.
```

### 6. Threat model and assurance case (covers `implement_secure_design` + `assurance_case`)

`assurance_case` is the heaviest silver criterion. It needs a threat
model, identified trust boundaries, an argument that secure design
principles were applied, and an argument that common implementation
weaknesses are countered. DNSControl has none of this written down. Create
`documentation/developer-info/threat-model.md` with:

- **Trust boundaries**: user config (dnsconfig.js, trusted) → DNSControl;
  creds.json and environment variables → DNSControl; DNSControl → provider
  APIs over TLS; provider responses (untrusted) → DNSControl; generated
  output (BIND zone files, `get-zones` output) → filesystem.
- **STRIDE per boundary**: credential disclosure, tampering with provider
  responses, path traversal in file-writing providers, injection into
  generated configuration.
- **Secure design principles**: least privilege (only the API scopes a
  provider needs; documented per provider), fail-safe defaults (preview
  before push; TLS verification on by default), complete mediation (every
  record goes through `pkg/normalize` before any provider sees it), and
  economy of mechanism (single static binary, no listeners, no plugins
  loaded at runtime).
- **Common weaknesses and countermeasures**: map each to CodeQL, fuzzing,
  and the specific code paths that validate it.

A useful sanity check while writing this: the past private security
reports in the repository's Security → Advisories tab are exactly the
weakness classes the threat model should name. Don't cite unpublished
advisories in a public doc, but do make sure the model covers their
classes.

## The coverage gate (read before answering Quality)

`test_statement_coverage80` is a MUST with no N/A for a Go project, since
Go ships FLOSS coverage tooling. Measured on 2026-12-04 with
`go test -coverprofile=cover.out ./...` and `go tool cover -func=cover.out`:

| Scope | Statements | Coverage |
| --- | --- | --- |
| Whole project | ~28,100 | **37.4%** |
| Core (everything outside `providers/`) | ~7,600 | 57.1% |
| `providers/` | ~20,600 | 30.2% |

A few core packages are already in good shape: `pkg/diff2` 90.5%, `pkg/js`
85.6%, `pkg/prettyzone` 80.8%. Others aren't: `pkg/normalize` 74.6%,
`models` 55.4%, `commands` 50.9%.

The gap is structural. Provider code is about three quarters of all
statements, and it's mostly HTTP client plumbing that the integration
suite exercises against live APIs. The 80% criterion counts unit-test
statement coverage, and integration runs don't feed into this number.
Getting there means either httptest-backed unit tests across 79 providers
or merging integration-run coverage profiles (`go test -coverprofile` in
`pr_integration_tests.yml`, then combining) into the reported number. The
second is cheaper and still honest, since it *is* automated test coverage.

**Answer Unmet until the number honestly clears 80%.** This one blocks
silver.

## Pre-checks only you can do

- **5 `access_continuity`**: as of this writing the DNSControl
  organization has three admins. Confirm with:

  ```bash
  gh api 'orgs/DNSControl/members?role=admin' --jq '.[].login'
  ```

  Then confirm at least one non-lead admin could actually cut a release:
  they'd need access to the release workflow's secrets (Docker Hub,
  Homebrew tap token) and nothing else. If that's true, Met.
- **6 `bus_factor`**: Tom authored roughly three quarters of the non-bot,
  non-merge commits in the last year. "Bus factor ≥ 2" is defensible
  because of the other active admins and the provider maintainers, but
  it's a judgment call. If the maintainers don't buy it, answer Unmet with
  a justification (it's a SHOULD, so that doesn't block silver).
- **11 `documentation_current`**: do one read-through of the
  getting-started guide and the creds.json page for drift before
  answering.
- **17 `vulnerability_report_credit`**: check whether any report under
  Security → Advisories was *resolved* in the last 12 months. If so, make
  sure the reporter was credited (or declined credit), or this MUST is
  Unmet.
- **24 `build_repeatable`**: the fix is probably two lines in
  `.goreleaser.yml`: add `-trimpath` to `flags` and set
  `mod_timestamp: "{{ .CommitTimestamp }}"`. Then build the same tag twice
  and `sha256sum` the binaries to prove it. Once they match, this flips
  to Met.
- **34 `test_statement_coverage80`**: re-measure before answering. The
  number above is a snapshot.

## Per-criterion answers

Same conventions as the passing guide. Skip anything listed as carried
over at the top of this doc.

### Basics (15 remaining)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 1 | `dco` (SHOULD) (URL) | **Unmet, with justification** | DNSControl doesn't require a DCO or CLA. Contributions are accepted under the project's MIT license through public pull requests, as described in https://github.com/DNSControl/dnscontrol/blob/main/CONTRIBUTING.md. Adding a DCO requirement is a maintainer decision for the future. | `blob/main/CONTRIBUTING.md` |
| 2 | `governance` (MUST) (URL) | Met *(after artifact 1)* | Governance is documented in https://github.com/DNSControl/dnscontrol/blob/main/GOVERNANCE.md: a maintainer-led model with open discussion in PRs and issues and the project lead as final decider. | `blob/main/GOVERNANCE.md` |
| 3 | `code_of_conduct` (MUST) (URL) | Met *(after artifact 2)* | The project adopts the Contributor Covenant, posted at https://github.com/DNSControl/dnscontrol/blob/main/CODE_OF_CONDUCT.md | `blob/main/CODE_OF_CONDUCT.md` |
| 4 | `roles_responsibilities` (MUST) (URL) | Met *(after artifact 1)* | Roles and responsibilities (project lead, core maintainers, per-provider maintainers, contributors) are documented in https://github.com/DNSControl/dnscontrol/blob/main/GOVERNANCE.md. Per-provider maintainers are listed in https://github.com/DNSControl/dnscontrol/blob/main/.github/CODEOWNERS | `blob/main/GOVERNANCE.md` |
| 5 | `access_continuity` (MUST) (URL) | Met *(verify first)* | The DNSControl GitHub organization has multiple owners, so another owner can manage issues, merge changes, and publish releases within a week if the lead becomes unavailable. Releases are fully automated and signed keylessly with Sigstore, so no private keys need to be transferred. See the succession section of https://github.com/DNSControl/dnscontrol/blob/main/GOVERNANCE.md | `blob/main/GOVERNANCE.md` |
| 6 | `bus_factor` (SHOULD) (URL) | Met *(judgment call, see pre-checks)* | The bus factor is at least 2. Multiple organization owners can review, merge, and release, and dozens of per-provider maintainers listed in https://github.com/DNSControl/dnscontrol/blob/main/.github/CODEOWNERS maintain their providers independently. | `blob/main/.github/CODEOWNERS` |
| 7 | `documentation_roadmap` (MUST) (URL) | Met *(after artifact 3)* | The roadmap for the next year is at https://github.com/DNSControl/dnscontrol/blob/main/documentation/developer-info/roadmap.md | `blob/main/documentation/developer-info/roadmap.md` |
| 8 | `documentation_architecture` (MUST) (URL) | Met *(after artifact 4)* | The architecture (compilation pipeline, major components, provider plug-in model, data flows) is documented at https://github.com/DNSControl/dnscontrol/blob/main/documentation/developer-info/architecture.md | `blob/main/documentation/developer-info/architecture.md` |
| 9 | `documentation_security` (MUST) (URL) | Met *(after artifact 5)* | What users can and can't expect from DNSControl's security (trusted config, credential handling, TLS, provider trust) is documented in https://github.com/DNSControl/dnscontrol/blob/main/SECURITY.md | `blob/main/SECURITY.md` |
| 10 | `documentation_quick_start` (MUST) (URL) | Met | The getting-started guide (https://docs.dnscontrol.org/getting-started/getting-started) and the interactive `dnscontrol init` wizard get a new user from install to a working preview quickly. The README also shows a one-line Docker invocation. | `blob/main/documentation/getting-started/getting-started.md` |
| 11 | `documentation_current` (MUST) | Met *(verify first)* | Documentation lives in the same repository and is updated in the same PRs as code. The provider feature matrix and the README's provider table are generated from code by `go generate`, and CI fails if the generated docs are stale. | `blob/main/.github/workflows/pr_check_git_status.yml` |
| 12 | `documentation_achievements` (MUST) (URL) | Met *(after adding the badge)* | The README front page shows the OpenSSF Scorecard badge and the OpenSSF Best Practices badge, both linked to their project pages: https://github.com/DNSControl/dnscontrol/blob/main/README.md | `blob/main/README.md` |
| 13 | `accessibility_best_practices` (SHOULD) | Met | DNSControl is a CLI that produces plain-text output that works with screen readers. Color is supplementary and can be turned off with `--no-colors`. The documentation site is standard GitBook HTML. | `blob/main/commands/commands.go` |
| 14 | `internationalization` (SHOULD) | **Unmet, with justification** | Output and documentation are English-only, and no i18n framework is in place. The audience is DNS and infrastructure engineers, the user-facing string surface is mostly technical (record types, provider names), and localization isn't on the roadmap. | (none) |
| 15 | `sites_password_security` (MUST) | N/A | The project's sites are hosted on GitHub, GitHub Pages, and GitBook, which handle any authentication. The project itself stores no passwords for external users. | (none) |

### Change Control (1 remaining)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 16 | `maintenance_or_update` (MUST) | Met | SECURITY.md defines the support policy: the latest release is supported, and the previous major version gets 6 months of support after a new major release. Upgrades are a single command (`brew upgrade`, a new container tag, or `go install @latest`), and breaking changes are announced in advance in the README's deprecation warnings. | `blob/main/SECURITY.md` |

### Reporting (2 remaining)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 17 | `vulnerability_report_credit` (MUST) (URL) | **Verify first** | If any vulnerability report was resolved in the last 12 months, credit the reporter (unless they declined) in the published advisory or release notes, and cite it: https://github.com/DNSControl/dnscontrol/security/advisories. Otherwise answer N/A: "No vulnerability reports were resolved in the last 12 months." | `https://github.com/DNSControl/dnscontrol/security/advisories` |
| 18 | `vulnerability_response_process` (MUST) (URL) | Met *(after the passing-tier SECURITY.md fix)* | The vulnerability response process (private reporting through GitHub security advisories, response goal, fix in the next release, publication) is documented in https://github.com/DNSControl/dnscontrol/blob/main/SECURITY.md | `blob/main/SECURITY.md` |

### Quality (17 remaining)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 19 | `coding_standards` (MUST) (URL) | Met | The coding standard is the Google Go Style Guide plus project-specific rules, documented at https://github.com/DNSControl/dnscontrol/blob/main/documentation/advanced-features/styleguide-code.md. Documentation has its own style guide at https://github.com/DNSControl/dnscontrol/blob/main/documentation/advanced-features/styleguide-doc.md | `blob/main/documentation/advanced-features/styleguide-code.md` |
| 20 | `coding_standards_enforced` (MUST) | Met | Enforcement is automatic. golangci-lint runs on every PR. pr_check_git_status.yml fails the PR if `go fmt`, `go fix`, `go generate`, `go mod tidy`, JSON formatting, or prettier would change anything. Commitlint enforces PR title format. | `blob/main/.github/workflows/pr_check_git_status.yml` |
| 21 | `build_standard_variables` (MUST) | N/A | The Go toolchain (`go build`, GoReleaser on top of it) handles its standard environment variables (GOOS, GOARCH, GOFLAGS, CGO_ENABLED) natively, and the project adds no build layer that would drop or override them. There's no C compilation, so CC/CFLAGS don't apply. | `blob/main/.goreleaser.yml` |
| 22 | `build_preserve_debug` (SHOULD) | **Unmet, with justification** | Release binaries are built with `-s -w` to strip symbol tables and DWARF data, cutting download size substantially. Anyone needing debug information can build from source with plain `go build`, which keeps it; debugging-with-dlv.md documents that workflow. | `blob/main/.goreleaser.yml` |
| 23 | `build_non_recursive` (MUST NOT) | Met | The Go build system is package-based with accurate, compiler-verified dependency information. There's no recursive make. | `blob/main/go.mod` |
| 24 | `build_repeatable` (MUST) | **Unmet (fixable)** | Release builds aren't yet bit-for-bit repeatable: GoReleaser builds without `-trimpath` and without a fixed `mod_timestamp`, so local paths and file timestamps differ between builds. SLSA L3 provenance gives an audit trail for official builds in the meantime. | `blob/main/.goreleaser.yml` |
| 25 | `installation_common` (MUST) | Met | Installation uses each platform's usual conventions: Homebrew on macOS, .deb/.rpm/.apk packages via nfpm on Linux, container images on ghcr.io and Docker Hub, `go install`, and precompiled binaries. | `blob/main/.goreleaser.yml` |
| 26 | `installation_standard_variables` (MUST) | N/A | Installation goes through package managers (Homebrew, deb/rpm/apk) or `go install`, which honor their own standard install locations and GOBIN/GOPATH. The project performs no custom installation that would need DESTDIR. | (none) |
| 27 | `installation_development_quick` (MUST) | Met | A developer is up and running with `git clone`, `go build .`, and `go test ./...`, as documented in CONTRIBUTING.md. `just setup` installs the optional helper tools. | `blob/main/CONTRIBUTING.md` |
| 28 | `external_dependencies` (MUST) (URL) | Met | External dependencies are listed in machine-readable form in https://github.com/DNSControl/dnscontrol/blob/main/go.mod and go.sum, the standard for Go. npm tooling is in package.json. | `blob/main/go.mod` |
| 29 | `dependency_monitoring` (MUST) | Met | Dependabot monitors Go modules, GitHub Actions, Docker base images, and npm. OpenSSF Scorecard checks dependencies against OSV weekly, and maintainers batch dependency updates regularly. | `blob/main/.github/dependabot.yml` |
| 30 | `updateable_reused_components` (MUST) | Met | All reused components come in as Go modules declared in go.mod and are updated through the standard `go get -u` / Dependabot mechanism. There's no vendor/ directory and no copied-in third-party code. | `blob/main/go.mod` |
| 31 | `interfaces_current` (SHOULD) | Met | Dependabot keeps dependencies current. CI runs `go fix` and fails if it would change anything, so deprecated APIs get modernized as the Go toolchain moves. Deprecations surface through golangci-lint and staticcheck. | `blob/main/.github/workflows/pr_check_git_status.yml` |
| 32 | `automated_integration_testing` (MUST) | Met | Every pull request runs the full unit test suite in CI (pr_build.yml), and main only changes via squash-merged PRs. The integration suite runs on PRs, nightly, and as a release gate. | `blob/main/.github/workflows/pr_build.yml` |
| 33 | `regression_tests_added50` (MUST) | Met | At least 50% of bugs fixed in the last six months came with regression tests. A git log audit (2026-06-04 to 2026-12-04) found 42 of 54 fix commits (78%) touching test files, test data, parse tests, or integration tests. | `https://github.com/DNSControl/dnscontrol/commits/main/` |
| 34 | `test_statement_coverage80` (MUST) | **Unmet** | Whole-project statement coverage is 37.4% (core packages 57%, providers 30%). See "The coverage gate" above. | (none) |
| 35 | `test_policy_mandated` (MUST) | Met *(after the passing-tier CONTRIBUTING.md fix)* | CONTRIBUTING.md has a formal written policy requiring tests for major new functionality and for bug fixes, and CI must pass before merge. | `blob/main/CONTRIBUTING.md` |

### Security (12 remaining)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 36 | `implement_secure_design` (MUST) | Met *(after artifact 6)* | The threat model's secure design section maps each principle to the implementation: least privilege, fail-safe defaults (preview before push, TLS verification on by default), complete mediation (all records pass through pkg/normalize), and economy of mechanism (single static binary, no listeners). | `blob/main/documentation/developer-info/threat-model.md` |
| 37 | `crypto_algorithm_agility` (SHOULD) | Met | Where DNSControl performs crypto on the user's behalf (DNS TSIG in the AXFRDDNS provider), the algorithm is user-selectable (HMAC-SHA1 through HMAC-SHA512, plus legacy MD5 only when chosen). Transport TLS is negotiated by Go's crypto/tls. | `blob/main/providers/axfrddns/axfrddnsProvider.go` |
| 38 | `crypto_credential_agility` (MUST) | Met | Credentials are never embedded in code. They come from creds.json, environment variables, or an external command at runtime (see creds-json.md), so users can rotate them without rebuilding anything. | `blob/main/documentation/commands/creds-json.md` |
| 39 | `crypto_used_network` (SHOULD) | Met | All provider and registrar API traffic uses HTTPS. The protocols that carry no transport encryption (DNS AXFR and dynamic updates in AXFRDDNS) support TSIG authentication. | `blob/main/documentation/provider/axfrddns.md` |
| 40 | `crypto_tls12` (SHOULD) | Met | Go's crypto/tls client defaults to TLS 1.2 as the minimum and prefers TLS 1.3. Provider clients that set an explicit config (e.g. Infoblox) also pin a TLS 1.2 minimum. | `blob/main/providers/infoblox/api.go` |
| 41 | `crypto_certificate_verification` (MUST) | Met | TLS certificate verification is on by default for every provider. Only three on-premises providers (Infoblox, UniFi, FortiGate) offer an explicit, documented opt-in to skip verification for self-signed appliance certificates. | `blob/main/providers/infoblox/api.go` |
| 42 | `crypto_verification_private` (MUST) | Met | Go's HTTP client completes the TLS handshake, including certificate verification, before sending any request headers, so API tokens in Authorization headers never go to an unverified peer (except under the explicit opt-in above). | `blob/main/go.mod` |
| 43 | `signed_releases` (MUST) | Met | Every release is cryptographically signed: checksums.txt carries a keyless cosign Sigstore signature covering every artifact, plus SLSA Level 3 provenance and GitHub build attestations. SECURITY.md and every release's notes explain how to verify. No private signing keys exist on distribution sites. | `blob/main/SECURITY.md` |
| 44 | `version_tags_signed` (SUGGESTED) | **Future** | Release tags are annotated but not signed. Release artifacts are signed three ways (see signed_releases). Signing tags with Sigstore gitsign or SSH keys is a reasonable future step. | (none) |
| 45 | `input_validation` (MUST) | Met | All input passes allowlist validation before use: every record from dnsconfig.js goes through pkg/normalize (type, name, and target validation and per-provider capability checks) before any provider sees it, and provider API responses are decoded into typed structs. Fuzz targets exercise the config pipeline and TXT parsing with arbitrary input. | `blob/main/pkg/normalize/` |
| 46 | `hardening` (SHOULD) | Met | Hardening measures: Go's memory-safe runtime; validation of all records before use; no network listeners and no runtime plugin loading; TLS verification on by default; minimal-permission CI workflows, step-security/harden-runner on the scheduled workflows, and SHA-pinned actions in security-sensitive workflows. | `blob/main/.github/workflows/fuzzing.yml` |
| 47 | `assurance_case` (MUST) (URL) | Met *(after artifact 6)* | The assurance case is https://github.com/DNSControl/dnscontrol/blob/main/documentation/developer-info/threat-model.md. It covers the threat model (STRIDE per trust boundary), the trust boundaries (config, credentials, provider APIs, provider responses, generated output), the argument that secure design principles are applied, and the argument that common implementation weaknesses are countered. | `blob/main/documentation/developer-info/threat-model.md` |

### Analysis (0 remaining)

Complete. Both criteria carry over as Met from passing.

## After you submit

- Section counters should read full. The project page flips from
  "passing" to "silver" once every MUST is Met, which realistically means
  after the coverage project and the reproducible-build fix.
- The badge image updates on its own to show the level; the README snippet
  doesn't change.
- Revisit triggers specific to silver: a resolved vulnerability report
  needs reporter credit (17), coverage sliding below 80% makes the claim
  stale (34), and an org admin leaving means re-confirming
  `access_continuity` (5).
- Gold exists, but one thing at a time. Gold adds two-person review on
  most changes and signed tags, among other things.
