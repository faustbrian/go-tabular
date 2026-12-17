# Releasing

[Documentation index](README.md) · [Repository entry](../README.md)

The active root source uses v2. Do not create a v2 tag until every required
producer release gate passes. Verify the actual public module before owned
consumer adoption; do not substitute local source or `replace` directives for
that boundary. Public tags and releases establish the actual publication state.

## Preconditions

Release from a clean, synchronized `main` branch. Add one dated release
section to `CHANGELOG.md`, document compatibility or migration impact, and
review `NOTICE` plus `THIRD_PARTY_NOTICES.md` whenever XLS provenance or
dependencies change.

The repository does not currently provide a release command or a tag-triggered
release workflow. Release publication is a maintainer-owned manual operation;
do not infer automation from the CI workflow.

## Verification

```sh
scripts/check.sh
```

The release is blocked unless CI is green on the release revision: vet, race
tests, glippy, govulncheck, gosec, the documentation check, parser fuzz smoke,
secret scanning and the API compatibility check. Run the benchmarks and
confirm meaningful 100% coverage before tagging.

## Tagging

After the preconditions pass, a maintainer selects the SemVer version, creates
and pushes a signed annotated tag at the verified revision, and publishes the
GitHub release with its reviewed notes and artifacts. Verify the public tag,
module proxy, checksum database, release assets, and package documentation
before reporting the version as available. These steps are not automated by
this repository today.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
