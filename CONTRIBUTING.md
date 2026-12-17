# Contributing

## Before Editing

1. Read [`AGENTS.md`](AGENTS.md) and the affected module's docs.
2. Run standalone `go test ./...` or a focused affected-package test.
3. Inspect direct consumers when changing a public contract.
4. Preserve unrelated work and generated/corpus provenance.

## Changes

Keep commits focused and conventional. Update every affected changelog with
the behavior and migration impact. Public API changes require compatibility
evidence and documentation. Specification behavior requires a decision record,
fixture coverage, and interoperability evidence.

New direct dependencies and dependency updates must follow the
[dependency governance policy](AGENTS.md#dependencies-and-supply-chain). Package-local
update bots are forbidden; the root policy owns every module and action update.

Specification-backed changes must follow the
[specification governance contract](AGENTS.md#design), update
the affected entries in the [specification decision register](docs/specification-decisions.md),
and complete the Specification Decisions section of the pull request template.
An unresolved interpretation or stale source pin is release-blocking; peer
behavior cannot silently select policy.

Mutation testing is optional and local, not a required PR status.

Do not add machine-specific paths, bypass flags, or aggregate quality metrics
that hide a failing package.

## Verification

Standalone `go test ./...` runs deterministic tests, fuzz seeds and saved corpus
regressions without sibling checkouts or an ecosystem goal ledger. Readers are
caller-serialized; focus parser verification on resource-limit, close/ownership,
format and normalization assertions and affected compatibility fixtures.

`scripts/check.sh` runs the same checks as CI: `go vet`, `go test -race`, the
glippy lint configured in `.glippy.toml`, govulncheck and gosec. Tool versions
are pinned in `tools/go.mod`, so the Go toolchain is the only prerequisite.
Run one step with `scripts/check.sh test` (or `vet`, `lint`, `vuln`, `gosec`).
`API_BASE=<commit> scripts/check.sh api` fails on incompatible API changes
since that commit; CI runs it against the pull request's base.
CI also runs `scripts/check-docs.sh` and a 10000-execution fuzz smoke for each
fuzz target. The module needs no services or test tags. Select one target for
longer active exploration:

```bash
GOMAXPROCS=2 go test -run '^$' -fuzz '^FuzzDelimitedReader$' -fuzztime=2s -parallel=1 -timeout=2m .
```

Release qualification retains the [release preconditions](docs/releasing.md)
and public consumer boundary. Report unavailable, skipped and failed
boundaries honestly.

glippy accepts the existing findings recorded in `.glippy-baseline.json`; new
findings fail. Fix a finding, or suppress it inline with
`//glippy:ignore <rule> <reason>`. Regenerate the baseline after fixing
findings with:

```bash
GOWORK=off go tool -modfile=tools/go.mod glippy lint --config=.glippy.toml --generate-baseline=.glippy-baseline.json ./...
```

Secret scanning runs gitleaks with `.gitleaks.toml`. Reviewed false positives
go in `.gitleaksignore` as exact finding fingerprints.

## Adding A Module

Follow [repository structure policy](AGENTS.md#repository-structure). New modules
require an explicit purpose, ownership boundary, dependency review, full
quality gates, documentation, changelog, license, security policy and
compatibility plan.
