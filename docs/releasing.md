# Releasing (maintainers)

`main` is the only branch. Versions, tags and the changelog are automated with
[release-please](https://github.com/googleapis/release-please). A Go module needs no registry upload: a `vX.Y.Z`
tag is the release, and the Go module proxy serves it from there.

## How it works

1. Merge pull requests into `main` with a conventional-commit title (squash merge uses the PR title as the commit):
   `feat:`, `fix:`, `perf:`, `docs:`, `chore:`, `test:`, `refactor:`.
2. Every push to `main` runs CI. The release workflow then opens or updates one **release pull request** that sets
   the next version in `hsrcpay.go` (`Version`, sent in the User-Agent) and adds the `CHANGELOG.md` entry.
3. Merge the release pull request when you want to ship. That creates the tag and the GitHub release. The same
   workflow tests the tagged code and asks `proxy.golang.org` to fetch it, so `go get` and pkg.go.dev see it.

Nothing is released from a plain push to `main`, and nobody tags by hand. A tag can never be moved or reused: the
Go checksum database remembers every published version.

## Versions

The first release is `v1.0.0-rc.1` (`initial-version` in `release-please-config.json`). While `prerelease` and
`versioning: prerelease` are set, every release bumps the release candidate: `v1.0.0-rc.2`, `v1.0.0-rc.3`, ...

To ship the stable version, remove `prerelease` and `versioning` from `release-please-config.json` and merge a commit
with a `Release-As: 1.0.0` footer. After that:

| Commit | Bump |
|---|---|
| `fix:`, `perf:` | patch |
| `feat:` | minor |
| `feat!:` or a `BREAKING CHANGE:` footer | major |

A new major version (v2 and later) also needs the `/v2` suffix in the module path (`go.mod`), as Go requires.

## Requirements

The organization must allow GitHub Actions to create and approve pull requests (Organization settings, Actions,
General). Without it the release pull request cannot be opened. No secrets are needed.

## What CI checks

`gofmt`, `go vet`, `go test -race` (unit tests and the `e2e` flows against a local fake API) on the oldest supported
Go and the newest release, `go mod tidy`, and `govulncheck`. No test calls a real environment.
