# OpenSSF Best Practices Badge Notes

This directory holds developer-only working notes for earning the
[OpenSSF Best Practices badge](https://www.bestpractices.dev/) for
DNSControl. Nothing in here gets published to
[docs.dnscontrol.org](https://docs.dnscontrol.org/) (that comes from
`documentation/`) or to [dnscontrol.org](https://dnscontrol.org/) (that
comes from `docs/`). It's scaffolding, not user documentation.

## What's here

- [openssf-badge-passing.md](openssf-badge-passing.md) is a copy-paste
  companion for the **passing** badge form, covering all 67 criteria.
- [openssf-badge-silver.md](openssf-badge-silver.md) does the same for the
  **silver** tier's 55 criteria, plus drafts of the artifacts silver needs
  that don't exist yet.

The format is borrowed from the same guides written for
[fini-net/gh-observer](https://github.com/fini-net/gh-observer), which made
it through the passing form in well under an hour. DNSControl is a much
bigger project with more history, so expect a few more "go check this
first" detours.

## Before you start

DNSControl isn't registered on bestpractices.dev yet. Somebody with admin
rights on the `DNSControl/dnscontrol` repository needs to:

1. Log in at <https://www.bestpractices.dev/> with GitHub.
2. Click **Get Your Badge Now!** and enter
   `https://github.com/DNSControl/dnscontrol`.
3. Note the project number it assigns. Both guides use `NNNNN` as a
   placeholder, so search and replace it once you have the real one.

The site auto-fills a surprising number of answers from the repository.
Check every auto-filled answer against these guides rather than trusting
the robot.

## Keeping these honest

The badge is self-certified, so these notes are only as good as the facts
behind them. Each guide has a "Verify before you answer" section for claims
that only a human with repository admin rights can confirm. When the repo
changes (a new workflow, a new security policy, a CVE), update the guide in
the same pull request.
