# Contributing

Issues and pull requests are welcome.

* Run `go vet ./... && go test -race ./...` before opening a PR. Integration tests against a real Uptime Kuma need `-tags integration` (see `.github/workflows/ci.yml`).
* Never put real credentials, tokens or Push URLs in code, tests, examples or issues.
* Keep the probe independent: do not copy code from other projects.
* PRs are squash-merged.

By contributing you agree that your contribution is licensed under the [GNU General Public License v3.0 or later](LICENSE) (GPL-3.0-or-later), the same as the project.
