# Contributing to hsrcpay (Go)

Thanks for helping improve the HSRCPay Go SDK. Please read the [Code of Conduct](CODE_OF_CONDUCT.md) first.

## Ground rules

- **Tests required.** Bug fixes need a regression test, features need tests.
- **The API is the contract.** Request and response types mirror the HSRCPay API (the backend handlers are the
  source of truth). Client-side validation catches mistakes early; the API still has the final word.
- **Never break reading.** Response structs ignore unknown fields and enums are plain string types, so a new API
  value decodes instead of failing.
- **Standard library only.** The module has no dependencies. Keep it that way.
- **Deterministic code.** Time, randomness and the network stay behind the backend so tests can fix them.
- **Document exported identifiers.** Every exported type, function, method and constant has a doc comment.

## Development

Go 1.24 or newer.

```sh
gofmt -l .        # must print nothing
go vet ./...
go test -race ./...
```

## Layout

- `client.go`, `http.go`, `errors.go`, `classify.go`, `query.go`, `page.go`, `key.go`, `hsrcpay.go`: the core
  (clients, retries, error mapping, query encoding, pagination, helpers).
- `<resource>.go`: one file per API resource with its types, params and service. `refunds.go` is a small complete
  example, `customers.go` a medium one.
- `<resource>_test.go`: unit tests against a local mock server (`helpers_test.go`).
- `e2e/`: end-to-end flows through the public API against a stateful fake of the HSRCPay API. Nothing in the test
  suite talks to a real environment.

## Branching and releases

`main` is the only long-lived branch. Open pull requests against `main`; they are squash merged, and the pull
request title must be a [conventional commit](https://www.conventionalcommits.org/) (`feat:`, `fix:`, ...).

Releases are automated with release-please. See [docs/releasing.md](docs/releasing.md). Nobody tags by hand.

## Pull request process

1. Open an issue first for large changes or new API surface.
2. Create a topic branch from `main`, keep the pull request small and focused.
3. Fill in the pull request template and make sure CI is green.
4. A maintainer review (see `.github/CODEOWNERS`) is required before merge.

## Licensing

This repository is under the [HSRCPAY API Client License](LICENSE). By submitting a contribution you confirm that you
have the right to submit it and that it is provided under the same license.

## Security

Do not open public issues for vulnerabilities. See [SECURITY.md](SECURITY.md).
