# GitHub Actions

- [PR Checks Overview](#pr-checks-overview)
- [Check: git status](#check-git-status)
  - [Check: go fmt](#check-go-fmt)
  - [Check: prettier](#check-prettier)
  - [Check: fmtjson](#check-fmtjson)
  - [Check: go mod tidy](#check-go-mod-tidy)
  - [Check: go generate](#check-go-generate)
  - [Check: go fix](#check-go-fix)
- [Lint](#lint)
- [Build and Test](#build-and-test)
- [Commitlint](#commitlint)
- [Running all checks at once](#running-all-checks-at-once)

## PR Checks Overview

Every pull request runs the following GitHub Actions workflows. All checks must pass before a PR can be merged.

| Workflow | File | Description |
| --- | --- | --- |
| **Check git status** | `pr_check_git_status.yml` | Ensures all generated/formatted files are committed |
| **Lint** | `pr_lint.yml` | Runs `golangci-lint` |
| **Build & Test** | `pr_build.yml` | Runs unit tests and builds binaries via GoReleaser |
| **Commitlint** | `pr_commitlint.yml` | Checks that the pull request title follows Conventional Commits |

## Check: git status

The git status workflow runs formatting and code generation commands, then verifies no files were modified. If any command produces uncommitted changes, that specific check fails.

Each check runs as a **separate job**, so you can immediately see which one failed in the PR checks UI.

### Check: go fmt

**What it does:** Formats all Go source files using `go fmt`.

**How to fix locally:**

```bash
go fmt ./...
```

Commit the resulting changes.

### Check: prettier

**What it does:** Checks that `pkg/js/helpers.js` is formatted with [Prettier](https://prettier.io/), using the [Prettier Action](https://github.com/marketplace/actions/prettier-action) in check-only mode.

**How to fix locally:**

Install Prettier if you don't have it:

```bash
brew install prettier          # macOS
npm install --global prettier  # other platforms
```

Then run:

```bash
prettier --write pkg/js/helpers.js
```

Commit the resulting changes. Prettier configuration is in `.prettierrc`. CI runs a pinned version of Prettier (the `prettier_version` input in `.github/workflows/pr_check_git_status.yml`). If your local version differs, the output may differ slightly.

### Check: fmtjson

**What it does:** Formats all JSON files in the repository using `bin/fmtjson`.

**How to fix locally:**

```bash
bin/fmtjson $(find . -path ./.vscode -prune -o -type f -name "*.json" -print)
```

Commit the resulting changes.

### Check: go mod tidy

**What it does:** Cleans up `go.mod` and `go.sum` by removing unused dependencies and adding missing ones.

**How to fix locally:**

```bash
go mod tidy
```

Commit the resulting changes to `go.mod` and `go.sum`.

### Check: go generate

**What it does:** Runs all `//go:generate` directives in the codebase. This generates TypeScript type definitions, the feature matrix, and the OWNERS file. Requires `stringer` to be installed.

**How to fix locally:**

```bash
go install golang.org/x/tools/cmd/stringer@latest
go generate ./...
```

Commit the resulting changes.

### Check: go fix

**What it does:** Runs `go fix` to update packages to use newer APIs when Go introduces changes.

**How to fix locally:**

```bash
go fix ./...
```

Commit the resulting changes.

## Lint

Runs [`golangci-lint`](https://golangci-lint.run/) with the configuration in `.golangci.yml`.

**How to fix locally:**

```bash
golangci-lint run ./...
```

See `.golangci.yml` for the list of enabled linters and their settings.

## Build and Test

Runs all unit tests with `gotestsum` and builds binaries for all platforms using GoReleaser.

**How to run locally:**

```bash
go test ./...
go build .
```

## Commitlint

Checks the pull request title against the Conventional Commits rules in `build/commitlint/lint.go`. Only the title is checked, not the commits inside the pull request, because DNSControl squash-merges pull requests and the title becomes the commit message on `main`. Editing the title re-runs the check. See [Pull request titles](https://github.com/DNSControl/dnscontrol/blob/main/CONTRIBUTING.md#pull-request-titles) for the rules.

**How to check locally:**

```bash
go run ./build/commitlint "fix(p/ROUTE53): correct TTL rounding"
```

## Running all checks at once

The `bin/generate-all.sh` script runs most of the above checks in sequence:

```bash
bin/generate-all.sh
```

This is useful before committing to catch all formatting and generation issues at once.
