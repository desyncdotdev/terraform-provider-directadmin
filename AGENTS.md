# Agent notes

OpenTofu provider for DirectAdmin (Terraform works too), built on the Terraform Plugin Framework.
Validate every change with `mise run test` and `mise run lint`. Use Conventional Commits. Never
edit `CHANGELOG.md` or `.release-please-manifest.json`; release-please owns them.

OpenTofu comes first: write examples and docs with `tofu`, and do not use features that only
Terraform has, such as actions.

## Scope

The provider does one thing: install the TLS certificate and private key of a domain. Keep it
that way. Add a resource only when it is needed, not because the API has it.

## Private information

This repository is public. Never write anything about a real DirectAdmin server or account in it:
no server addresses, usernames, domain names anyone owns, certificates or keys. Use `example.com`
and `da.example.com` instead. This goes for code, tests, docs, commit messages, pull request
titles and descriptions, comments, issues and release notes.

## The API

The provider uses DirectAdmin's JSON API (`/api/...`), with HTTP Basic auth and a login key. The
API description is served by every DirectAdmin server at `/static/swagger.json`. The calls are in
`internal/directadmin`; the tests use a fake server in `internal/provider/provider_test.go`. Keep
it in step with the real API.
