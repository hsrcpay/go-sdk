# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue. Report privately through GitHub's **Report a vulnerability** button
(Security tab, Advisories) on this repository, or email **info@phineup.com**.

Include a description, the affected SDK version, and reproduction steps. You can expect an acknowledgement within
7 days. Please allow reasonable time for a fix before public disclosure.

Never include real API keys, card data or customer data in a report. Rotate any key that was exposed.

## Supported versions

Only the latest released version receives security fixes.

## Scope

In scope: this SDK, its build and release pipeline. Vulnerabilities in the HSRCPay platform or API itself are
reported the same way and routed to the platform team.

## How releases are protected

- Versions are tagged only by the `Release` workflow of this repository (release-please). Go modules are served
  from the tag through the Go module proxy and checksum database, so a published version cannot change.
- The module has no third-party dependencies.
- `fmt` output of card data and provider credentials is masked, so they do not end up in logs by accident.

## For SDK users

- Keep secret API keys (`sk_live_...`) on the server. Never ship them in apps you distribute.
- Use `sk_test_...` keys for development; they use the sandbox.
- Pin the SDK through `go.mod` and `go.sum`, and watch the GitHub releases for security notes.
