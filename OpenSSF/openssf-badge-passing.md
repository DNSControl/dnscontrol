# Filling Out the OpenSSF Best Practices Badge (Passing)

This is a copy-paste companion for working through the badge form at
`https://www.bestpractices.dev/projects/NNNNN` (swap in the real project
number once DNSControl is registered; see the [README](README.md)). Once
passing is in the bag, [the silver-tier companion](openssf-badge-silver.md)
covers the next level.

The goal here is the classic **passing** badge. The project page also shows
"Baseline Level 1/2/3" meters. That's a separate, newer OpenSSF Baseline
initiative and out of scope for this document.

DNSControl already does most of what passing asks for: CodeQL, fuzzing,
signed releases with SLSA provenance, and a decade of public history. The
answers are mostly paperwork. There are three real gaps, listed in
[Fix these before you submit](#fix-these-before-you-submit). Handle those
first, or you'll be clicking **Unmet** on a MUST.

## How the form works

- Log in at <https://www.bestpractices.dev/> using a GitHub account with
  admin rights on `DNSControl/dnscontrol`, open the project page, and click
  **Edit**.
- The passing tier has 67 criteria in six sections: Basics (13), Change
  Control (9), Reporting (8), Quality (13), Security (16), Analysis (8).
  The section counters (`0/13`, etc.) tell you what's left.
- Each criterion takes one of four answers: **Met**, **Unmet**, **N/A**
  (where offered), or **Future**. To earn the passing badge, every MUST and
  MUST NOT criterion has to be Met. Every SHOULD has to be Met, *or* Unmet
  with a justification. Every SUGGESTED criterion has to be answered (Met,
  Unmet, or Future).
- Criteria tagged **(URL)** below require a URL *inside the justification
  text*. The form won't accept a Met answer for those without one. The
  paste-ready justifications already include the full URL, so paste the
  whole thing.
- The Evidence URL column uses `blob/main/...` as shorthand for
  `https://github.com/DNSControl/dnscontrol/blob/main/...`. Stick with
  `blob/main/...` links so they keep working as the code moves.
- Save after each section. The form is long, and its session timeout is
  not something you want to discover the hard way.
- If a justification is a general comment rather than a rationale, start
  it with `//` and a space.

## Fix these before you submit

Three repo gaps touch MUST criteria. Each is a small, separate PR.

- **SECURITY.md sends reporters to a public issue (criterion 29).** The
  "Reporting a Vulnerability" section says to open a GitHub issue, which is
  the opposite of private. GitHub's private vulnerability reporting is
  *already enabled* on the repo, but SECURITY.md never mentions it. Rewrite
  that section to point at
  <https://github.com/DNSControl/dnscontrol/security/advisories/new> for
  anything security-sensitive, and keep regular issues for regular bugs.
  Stating a response goal (for example, "initial response within 14 days")
  helps with criterion 30 and with silver.
- **No written test policy (criterion 38).** The new-record-type guide asks
  for parse tests and the provider guide asks for integration tests, but
  nothing states the general rule. Add a short section to CONTRIBUTING.md,
  something like:

  ```markdown
  ## Tests

  Pull requests that add major new functionality must include automated
  tests for it. Bug fixes should include a test that fails without the
  fix. New record types need parse tests (see
  documentation/advanced-features/adding-new-rtypes.md), and new providers
  need integration test coverage (see
  documentation/advanced-features/writing-providers.md). CI must pass
  before a pull request is merged.
  ```

- **Secret scanning push protection is off (criterion 59 hygiene).** Secret
  scanning is enabled, but push protection isn't, so a leaked token gets
  flagged only *after* it's public. Turning it on is one checkbox under
  Settings → Code security. It isn't strictly required for the badge.

One more thing to keep in mind: the **integration tests need provider
credentials**, so forks' PRs skip most providers. Don't claim on the form
that every PR runs the full integration suite. The tables above say
"nightly and on PRs" on purpose.

## Verify before you answer

These criteria make claims that only someone with admin access can
confirm. Spend five minutes on each before clicking the radio button. The
badge is self-certified, so honesty is the whole product:

- **22 `release_notes_vulns`**: N/A only holds if no *publicly known*
  vulnerability (a CVE, or a published GitHub advisory) was fixed in any
  release. Check the repository's
  [Security advisories](https://github.com/DNSControl/dnscontrol/security/advisories)
  tab. If a published advisory exists, answer Met and make sure the fixing
  release's notes mention it.
- **25 `report_responses` / 26 `enhancement_responses`**: scan the issue
  list for the last 2–12 months. Have most reports and requests gotten
  some reply, even if the reply was "no"? DNSControl leans on per-provider
  maintainers, so check a few providers that are listed as needing a
  maintainer (see the README's deprecation warnings) too.
- **30 `vulnerability_report_response`**: private reports *have* come in
  through GitHub's private vulnerability reporting within the last 6
  months, so N/A isn't available. Open each one under Security → Advisories
  and confirm the first maintainer response arrived within 14 days. If one
  didn't, this MUST is Unmet until the policy (and practice) catches up.
- **36 `test_most`**: run
  `go test -coverprofile=cover.out ./...` followed by
  `go tool cover -func=cover.out | tail -1`
  if you want a real number. Silver needs it anyway (see the silver
  guide's coverage section).
- **57 `vulnerabilities_fixed_60_days`**: Scorecard's Vulnerabilities check
  currently flags several OSV advisories in dependencies. Run
  `govulncheck ./...` with a current build of govulncheck. Anything it
  reports as *reachable* that has been public for more than 60 days makes
  this Unmet until the dependency gets bumped. Unreachable findings are
  fine, but say so in the justification.
- **62 `static_analysis_fixed`**: as of this writing there are zero open
  CodeQL alerts. The ~45 open code scanning alerts are all Scorecard
  supply-chain posture items (mostly unpinned actions), not code
  vulnerabilities. Confirm that still holds on the
  [code scanning page](https://github.com/DNSControl/dnscontrol/security/code-scanning).

## Quick facts for the General section

These are the short-answer fields at the top of the Basics section, before
the scored criteria.

| Field | Answer |
| --- | --- |
| Human-readable name | `DNSControl` |
| Brief description | `Infrastructure as Code for DNS: a JavaScript-compatible configuration language plus plug-ins that push the same DNS records to 79+ DNS providers and registrars.` |
| Project URL | `https://dnscontrol.org/` |
| VCS repository URL | `https://github.com/DNSControl/dnscontrol` |
| License | `MIT` (pick it from the SPDX dropdown) |
| Implementation languages | `Go, JavaScript` (JavaScript is the embedded DSL in `pkg/js/helpers.js`) |
| CPE name | Leave blank unless NVD has assigned one |

## Basics (13 criteria)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 1 | `description_good` (MUST) | Met | The README opens by explaining what DNSControl is (Infrastructure as Code for DNS), what problem it solves, and shows a worked example of the configuration language. | `blob/main/README.md` |
| 2 | `interact` (MUST) | Met | The README links to installation instructions, the getting-started guide, the documentation site, the issue tracker and the discussion group (feedback), and CONTRIBUTING.md (contributing). | `blob/main/README.md` |
| 3 | `contribution` (MUST) (URL) | Met | Contributions go through GitHub pull requests and the issue tracker. The process is documented at https://github.com/DNSControl/dnscontrol/blob/main/CONTRIBUTING.md | `blob/main/CONTRIBUTING.md` |
| 4 | `contribution_requirements` (SHOULD) (URL) | Met | The requirements for acceptable contributions are in https://github.com/DNSControl/dnscontrol/blob/main/CONTRIBUTING.md (run bin/generate-all.sh, pass tests and golangci-lint, Conventional Commits PR titles enforced by commitlint). The coding standard is at https://github.com/DNSControl/dnscontrol/blob/main/documentation/advanced-features/styleguide-code.md | `blob/main/CONTRIBUTING.md` |
| 5 | `floss_license` (MUST) | Met | Released under the MIT License, which is OSI-approved and FSF-free. | `blob/main/LICENSE` |
| 6 | `floss_license_osi` (SUGGESTED) | Met | The MIT License is approved by the Open Source Initiative. | `blob/main/LICENSE` |
| 7 | `license_location` (MUST) (URL) | Met | The license is in the standard top-level LICENSE file: https://github.com/DNSControl/dnscontrol/blob/main/LICENSE | `blob/main/LICENSE` |
| 8 | `documentation_basics` (MUST) | Met | docs.dnscontrol.org covers installation, getting started, migrating existing zones, the full language reference, every command, and per-provider setup. SECURITY.md covers secure use, including verifying release signatures. | `https://docs.dnscontrol.org/` |
| 9 | `documentation_interface` (MUST) | Met | The external interfaces are the CLI and the dnsconfig.js language. Both are documented in full: every command at docs.dnscontrol.org/commands and every DSL function at docs.dnscontrol.org/language-reference. The language reference is generated from the same source tree as the code. | `https://docs.dnscontrol.org/language-reference/js` |
| 10 | `sites_https` (MUST) | Met | The project website (dnscontrol.org), documentation (docs.dnscontrol.org), repository, release downloads, and container images (ghcr.io) are all served over HTTPS. | `https://dnscontrol.org/` |
| 11 | `discussion` (MUST) | Met | Discussion happens in GitHub issues, pull requests, and GitHub Discussions, plus the dnscontrol-discuss Google Group. All are searchable, URL-addressable, and open to new participants without proprietary software. | `https://github.com/DNSControl/dnscontrol/discussions` |
| 12 | `english` (SHOULD) | Met | All documentation, code comments, and issue discussions are in English. | `blob/main/README.md` |
| 13 | `maintained` (MUST) | Met | Actively maintained: 900+ non-merge commits in the past year from many contributors, frequent releases (v5.11.0 shipped 2026-11-29), and issues and PRs are triaged continuously. | `https://github.com/DNSControl/dnscontrol/releases` |

## Change Control (9 criteria)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 14 | `repo_public` (MUST) | Met | The source repository is publicly readable on GitHub. | `https://github.com/DNSControl/dnscontrol` |
| 15 | `repo_track` (MUST) | Met | Git records what changed, who changed it, and when for every commit. | `https://github.com/DNSControl/dnscontrol/commits/main/` |
| 16 | `repo_interim` (MUST) | Met | All work happens in public pull requests that are squash-merged to main. Every interim version between releases is public, and release candidates are tagged publicly too. | `https://github.com/DNSControl/dnscontrol/commits/main/` |
| 17 | `repo_distributed` (SUGGESTED) | Met | The project uses git. | `https://github.com/DNSControl/dnscontrol` |
| 18 | `version_unique` (MUST) | Met | Every release has a unique version identifier and a matching git tag (about 190 tags to date). | `https://github.com/DNSControl/dnscontrol/tags` |
| 19 | `version_semver` (SUGGESTED) | Met | Releases use Semantic Versioning (`vMAJOR.MINOR.PATCH`, with `-rcN` pre-releases), and the release workflow only triggers on semver-shaped tags. | `blob/main/.github/workflows/release_draft.yml` |
| 20 | `version_tags` (SUGGESTED) | Met | Every release is identified by a git tag, and pushing that tag is what triggers the release workflow. | `https://github.com/DNSControl/dnscontrol/tags` |
| 21 | `release_notes` (MUST) (URL) | Met | Every release has human-readable release notes on the GitHub releases page (https://github.com/DNSControl/dnscontrol/releases), generated by GoReleaser from Conventional Commits PR titles and grouped into features, fixes, per-provider changes, and documentation. | `https://github.com/DNSControl/dnscontrol/releases` |
| 22 | `release_notes_vulns` (MUST, N/A) | N/A *(verify first)* | No publicly known vulnerabilities (no CVE-assigned or published GitHub advisories) have been fixed in a release. | `https://github.com/DNSControl/dnscontrol/security/advisories` |

## Reporting (8 criteria)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 23 | `report_process` (MUST) (URL) | Met | Bug reports go through the GitHub issue tracker, with templates for bugs and feature requests: https://github.com/DNSControl/dnscontrol/issues/new/choose | `https://github.com/DNSControl/dnscontrol/issues` |
| 24 | `report_tracker` (SHOULD) | Met | The GitHub issue tracker is used for individual issues. | `https://github.com/DNSControl/dnscontrol/issues` |
| 25 | `report_responses` (MUST) | Met *(verify first)* | Maintainers and provider maintainers (listed in CODEOWNERS) acknowledge and triage the majority of bug reports. The triage process is documented in bug-triage.md. | `blob/main/documentation/advanced-features/bug-triage.md` |
| 26 | `enhancement_responses` (SHOULD) | Met *(verify first)* | Maintainers respond to most enhancement requests, including ones that get declined with a rationale. New-provider requests have their own documented process (provider-request.md). | `blob/main/documentation/developer-info/provider-request.md` |
| 27 | `report_archive` (MUST) (URL) | Met | Issues and pull requests are publicly archived and searchable at https://github.com/DNSControl/dnscontrol/issues?q= | `https://github.com/DNSControl/dnscontrol/issues?q=` |
| 28 | `vulnerability_report_process` (MUST) (URL) | Met | The vulnerability reporting process is published in https://github.com/DNSControl/dnscontrol/blob/main/SECURITY.md | `blob/main/SECURITY.md` |
| 29 | `vulnerability_report_private` (MUST) (URL) | **TODO** (Met after the SECURITY.md fix) | Private vulnerability reports go through GitHub private vulnerability reporting at https://github.com/DNSControl/dnscontrol/security/advisories/new, as documented in https://github.com/DNSControl/dnscontrol/blob/main/SECURITY.md | `blob/main/SECURITY.md` |
| 30 | `vulnerability_report_response` (MUST) | **Verify, then Met** | Every vulnerability report received in the last 6 months got an initial response within 14 days. | `https://github.com/DNSControl/dnscontrol/security/advisories` |

## Quality (13 criteria)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 31 | `build` (MUST) | Met | `go build` rebuilds the binary from source, as documented in CONTRIBUTING.md. `just build` wraps it. | `blob/main/CONTRIBUTING.md` |
| 32 | `build_common_tools` (SUGGESTED) | Met | Built with the standard Go toolchain. Releases use GoReleaser, and task automation uses `just`, both widely used FLOSS tools. | `blob/main/justfile` |
| 33 | `build_floss_tools` (SHOULD) | Met | The entire build toolchain (the Go compiler, just, GoReleaser, prettier) is FLOSS. | `blob/main/go.mod` |
| 34 | `test` (MUST) | Met | More than 900 unit test functions plus golden-file and parse tests run with the standard `go test ./...`, as documented in CONTRIBUTING.md. A separate integration suite runs against real provider APIs. | `blob/main/CONTRIBUTING.md` |
| 35 | `test_invocation` (SHOULD) | Met | Standard Go invocation: `go test ./...` (wrapped as `just test`). | `blob/main/CONTRIBUTING.md` |
| 36 | `test_most` (SUGGESTED) | Met *(check the number)* | Unit tests cover the DSL interpreter, normalization and validation, the diff engine, zone-file generation, and provider-specific logic. The integration suite exercises every provider with credentials in CI against real zones, nightly and on PRs. | `blob/main/.github/workflows/pr_integration_tests.yml` |
| 37 | `test_continuous_integration` (SUGGESTED) | Met | CI runs the unit tests and linters on every pull request. Since main only changes via squash-merged PRs, every change to main has been tested. Integration tests run on PRs and nightly. | `blob/main/.github/workflows/pr_build.yml` |
| 38 | `test_policy` (MUST) | **TODO** (Met after the CONTRIBUTING.md fix) | CONTRIBUTING.md requires that major new functionality comes with automated tests: unit tests for core changes, parse tests for new record types, and integration tests for new providers. | `blob/main/CONTRIBUTING.md` |
| 39 | `tests_are_added` (MUST) | Met | Recent major features shipped with tests, e.g. the Constellix provider (#5029), the IONOS provider (#5064), the NameOcean provider (#5129), and the MIGADU_BUILDER helper (#5071). | `https://github.com/DNSControl/dnscontrol/pull/5029` |
| 40 | `tests_documented_added` (SUGGESTED) | Met *(after the CONTRIBUTING.md fix)* | The testing policy is written down in CONTRIBUTING.md, and the new-record-type and new-provider guides spell out exactly which tests to add. | `blob/main/documentation/advanced-features/adding-new-rtypes.md` |
| 41 | `warnings` (MUST) | Met | golangci-lint runs on every PR (pr_lint.yml) with the project's .golangci.yml. `go vet` runs as part of `go test`, and the Go compiler rejects unused variables and imports outright. | `blob/main/.golangci.yml` |
| 42 | `warnings_fixed` (MUST) | Met | Lint failures fail the PR check and get fixed before merge. bin/generate-all.sh also runs golangci-lint and staticcheck locally before commit. | `blob/main/.github/workflows/pr_lint.yml` |
| 43 | `warnings_strict` (SUGGESTED) | Met | Go's compiler is strict by default, and on top of that come golangci-lint's linter set, staticcheck (configured in staticcheck.conf), and `go vet` on every test run. | `blob/main/staticcheck.conf` |

## Security (16 criteria)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 44 | `know_secure_design` (MUST) | Met | The project lead is a long-time system administration and operations author and practitioner, and the maintainers apply secure design throughout: credentials are kept out of dnsconfig.js in a separate creds.json that supports environment variables and external secret commands, release artifacts are signed, and CI runners are hardened. | `blob/main/documentation/advanced-features/opinions.md` |
| 45 | `know_common_errors` (MUST) | Met | Maintainers address the common error classes for this kind of tool: credential leakage (secrets kept out of configs and logs, GitHub secret scanning), injection through generated configuration, and unsafe parsing of untrusted input (fuzzed in CI). CodeQL flags the CWE-mapped classes on every PR. | `blob/main/.github/workflows/codeql.yml` |
| 46 | `crypto_published` (MUST) | Met | All cryptography uses published, standard algorithms from the Go standard library (TLS, HMAC-SHA*) and Sigstore (keyless signing). There's no homegrown crypto. | `blob/main/go.mod` |
| 47 | `crypto_call` (MUST) | Met | Crypto comes from well-maintained FLOSS implementations: Go's crypto/* packages for TLS, hashing, and HMAC (including DNS TSIG), and cosign/Sigstore for release signing. | `blob/main/go.mod` |
| 48 | `crypto_floss` (MUST) | Met | Every cryptographic implementation used (the Go standard library, the miekg/dns TSIG support, Sigstore/cosign) is FLOSS. | `blob/main/go.mod` |
| 49 | `crypto_keylength` (MUST, N/A) | N/A | DNSControl doesn't generate cryptographic keys. TSIG keys and API tokens are supplied by the user, and release signing uses Sigstore keyless ECDSA P-256. | (none) |
| 50 | `crypto_working` (MUST, N/A) | Met | DNSControl depends on TLS for every provider API call and would be non-functional if its crypto didn't work. Release signatures verify following the documented steps. | `blob/main/SECURITY.md` |
| 51 | `crypto_weaknesses` (MUST, N/A) | Met | Default security mechanisms don't depend on broken algorithms. Provider APIs use TLS 1.2+ via Go's crypto/tls. Legacy algorithms (HMAC-MD5 TSIG, SHA-1 HMAC) are used only when a user explicitly selects them or a third-party provider's API mandates them. | `blob/main/providers/axfrddns/axfrddnsProvider.go` |
| 52 | `crypto_pfs` (MUST, N/A) | Met | All TLS connections use Go's crypto/tls, which negotiates ephemeral (ECDHE) key exchange, providing perfect forward secrecy. | `blob/main/go.mod` |
| 53 | `crypto_password_storage` (MUST, N/A) | N/A | DNSControl doesn't authenticate users or store passwords. Provider credentials live in the user's own creds.json or environment, which DNSControl reads at runtime. | `https://docs.dnscontrol.org/commands/creds-json` |
| 54 | `crypto_random` (MUST, N/A) | N/A | DNSControl doesn't generate keys or nonces itself. Any randomness in TLS comes from Go's crypto/rand inside the standard library. | (none) |
| 55 | `delivery_mitm` (MUST) | Met | Software is delivered over HTTPS (GitHub releases, ghcr.io, Go module proxy with checksum database). Release artifacts are also cosign-signed and carry SLSA Level 3 provenance and GitHub build attestations. | `blob/main/SECURITY.md` |
| 56 | `delivery_unsigned` (MUST NOT) | Met | Hashes and signatures are only distributed over HTTPS on the GitHub releases page, and checksums.txt is itself cosign-signed. Verification steps are in SECURITY.md and every release's notes. | `blob/main/SECURITY.md` |
| 57 | `vulnerabilities_fixed_60_days` (MUST) | **Verify, then Met** | There are no unpatched vulnerabilities of medium or higher severity that have been publicly known for more than 60 days. Dependency advisories are tracked via Dependabot and Scorecard and fixed through the regular dependency updates. | `https://github.com/DNSControl/dnscontrol/security` |
| 58 | `vulnerabilities_critical_fixed` (SHOULD) | Met | Critical vulnerabilities are fixed rapidly. Only the latest release is supported, so fixes ship in the next release (see SECURITY.md). | `blob/main/SECURITY.md` |
| 59 | `no_leaked_credentials` (MUST NOT) | Met | No valid private credentials are in the repository. Integration-test credentials live in GitHub Actions secrets, and GitHub secret scanning is enabled on the repository. | `blob/main/documentation/advanced-features/byo-secrets.md` |

## Analysis (8 criteria)

| # | Criterion (level) | Answer | Paste-ready justification | Evidence URL |
| --- | --- | --- | --- | --- |
| 60 | `static_analysis` (MUST) | Met | CodeQL analyzes the Go code on every push to main, every pull request, and weekly. golangci-lint runs on every PR, and OpenSSF Scorecard runs weekly. | `blob/main/.github/workflows/codeql.yml` |
| 61 | `static_analysis_common_vulnerabilities` (SUGGESTED) | Met | CodeQL's Go security queries check for common CWE-mapped vulnerability classes, and the results land in GitHub code scanning. | `blob/main/.github/workflows/codeql.yml` |
| 62 | `static_analysis_fixed` (MUST) | Met *(verify first)* | CodeQL findings are triaged in GitHub code scanning. No medium or higher exploitable CodeQL findings are open. | `https://github.com/DNSControl/dnscontrol/security/code-scanning` |
| 63 | `static_analysis_often` (SUGGESTED) | Met | Static analysis runs on every pull request and push to main, plus a weekly scheduled run. | `blob/main/.github/workflows/codeql.yml` |
| 64 | `dynamic_analysis` (SUGGESTED) | Met | Native Go fuzz targets (FuzzConfigJSON for the configuration pipeline, FuzzTXTQuoted for TXT parsing) run for 10 minutes each every week in CI. Seed corpora run as part of `go test`. The nightly integration suite exercises every provider against live APIs. | `blob/main/.github/workflows/fuzzing.yml` |
| 65 | `dynamic_analysis_unsafe` (SUGGESTED, N/A) | N/A | DNSControl is written in Go and JavaScript (interpreted by a pure-Go engine), both memory-safe. There's no C or C++ in the project. | `blob/main/go.mod` |
| 66 | `dynamic_analysis_enable_assertions` (SUGGESTED) | Met | Go test and fuzz builds keep all runtime checks enabled (bounds checks, nil-dereference and type-assertion panics), and the fuzz targets hammer the config pipeline with mutated inputs. | `blob/main/fuzz/fuzz.go` |
| 67 | `dynamic_analysis_fixed` (MUST, N/A) | Met | Crashers found by the weekly fuzz run are uploaded as workflow artifacts and fixed. The crashing inputs then become permanent seed-corpus regression tests in fuzz/testdata. | `blob/main/.github/workflows/fuzzing.yml` |

## After you submit

- All six section counters should read full, and the project page should
  flip to "in_progress" or "passing" depending on how the SHOULD and
  SUGGESTED items came out.
- Add the badge to the README next to the Scorecard badge, using the
  snippet the project page gives you:
  `[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/NNNNN/badge)](https://www.bestpractices.dev/projects/NNNNN)`
  (silver's `documentation_achievements` criterion wants this anyway).
- The badge is a snapshot, not a one-time event. Revisit the form when
  things change: most importantly, when a vulnerability is published with
  a CVE (criterion 22 flips from N/A), or when SECURITY.md's process
  changes.
