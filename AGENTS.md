# Agent notes

OpenTofu provider for DirectAdmin (Terraform works too), built on the Terraform Plugin Framework.
Validate every change with `mise run test` and `mise run lint`. Use Conventional Commits. Never
edit `CHANGELOG.md` or `.github/.release-please-manifest.json`; release-please owns them.

OpenTofu comes first: write examples and docs with `tofu`, and do not use features that only
Terraform has, such as actions.

## Scope

The provider does one thing: install the TLS certificate and private key of a domain. Keep it
that way. Add a resource only when it is needed, not because the API has it.

## Private information

This repository is public. Never write anything about a real DirectAdmin server or account in it:
no server addresses, hostnames, usernames, reseller or user account names, domain names anyone
owns or manages, IP addresses, certificates, keys or login keys. Use `example.com`,
`da.example.com` and addresses from `192.0.2.0/24` instead. This goes for code, tests, examples,
docs, commit messages, pull request titles and descriptions, comments, issues and release notes.

Results of a test against a real server stay out of the repository and out of pull requests:
report them only to the person you work with. Before every commit, push, pull request, comment or
issue, check the text for real servers, domains and account details.

## The API

The provider uses DirectAdmin's JSON API (`/api/...`), with HTTP Basic auth and a login key. The
API description is served by every DirectAdmin server at `/static/swagger.json`. The calls are in
`internal/directadmin`; the tests use a fake server in `internal/provider/provider_test.go`. Keep
it in step with the real API.
