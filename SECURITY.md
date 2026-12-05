# Security Policy

- [Security Policy](#security-policy)
  - [Supported Versions](#supported-versions)
  - [Reporting a Vulnerability](#reporting-a-vulnerability)
  - [Verifying Release Artifacts](#verifying-release-artifacts)

DNSControl is a command-line tool and therefore has a different (limited) attack surface as compared to a web app or other system.

## Supported Versions

Only the most recent release is supported with security updates.

When a major version is incremented, we'll support the previous major version for 6 months. For example, when v4.0 is released, we will support the most recent v3.x release for 6 months.

## Reporting a Vulnerability

**Please do not report security vulnerabilities in public GitHub issues.**

Instead, report them privately through GitHub's private vulnerability
reporting:
[open a new security advisory](https://github.com/DNSControl/dnscontrol/security/advisories/new).
Only the maintainers can see the report. Please include the DNSControl
version, the affected command or provider, and steps to reproduce.

What happens next:

- We aim to acknowledge reports within 1 week, and always within 14 days.
- We'll work with you in the private advisory to confirm the issue and
  develop a fix.
- The fix ships in the next release. Once it's out, we publish the
  advisory and credit you as the reporter unless you'd rather stay
  anonymous.

Regular bugs that aren't security-sensitive should still go in
[GitHub issues](https://github.com/DNSControl/dnscontrol/issues/new/choose).

## Verifying Release Artifacts

Every release is signed by the release workflow itself using
[Sigstore](https://sigstore.dev) keyless signatures (no signing keys to
manage), and carries [SLSA Level 3 provenance](https://slsa.dev/). The
quickest check, using the [GitHub CLI](https://cli.github.com), needs
nothing but your download:

```shell
gh attestation verify dnscontrol_X.Y.Z_linux_amd64.tar.gz \
  --repo DNSControl/dnscontrol
```

The full checklist — the cosign signature over `checksums.txt`, the
`multiple.intoto.jsonl` SLSA provenance via `slsa-verifier`, and the
sha256 comparison — is documented in the "Verify downloads" section of
every release (see the footer of the
[latest release](https://github.com/DNSControl/dnscontrol/releases/latest))
and in
[release-engineering.md](documentation/release/release-engineering.md).

Releases cut before the `Generate build attestations` step was added to
the release workflow have no attestations registered; verify those with
the cosign bundle and `checksums.txt`, as described in their own release
notes.
