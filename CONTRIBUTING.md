# Contributing to BureauCat

Thanks for your interest in BureauCat! Contributions of all kinds are welcome,
especially ideas, bug reports and prompt requests.

## Open an issue first

Please [open an issue](https://github.com/bureaucatorg/bureaucat/issues/new/choose)
describing what you'd like. Explain the problem, the change you have in mind
and why it matters. We'll take it from there.

- **Bugs:** use the bug report template and include steps to reproduce.
- **Features and ideas:** use the feature request template.
- **Security vulnerabilities:** do **not** open an issue. Follow
  [SECURITY.md](SECURITY.md).

## Pull requests

If a maintainer has agreed to a change in an issue and you want to send a pull
request:

1. Link the issue in the PR description.
2. Keep the change focused on that issue.
3. Make sure the app builds and tests pass locally.
4. Use [Conventional Commits](https://www.conventionalcommits.org/) for commit
   messages, e.g. `fix(auth): reject expired refresh tokens`.

See the [Quickstart](README.md#quickstart) for setting up a development
environment.

## Tests

- `just test` runs the Go unit tests.
- `just test-integration` starts throwaway Postgres, Mailpit and RustFS
  containers with [Testcontainers](https://golang.testcontainers.org/) and
  drives the real API over HTTP. It needs a Docker-compatible runtime; if
  yours can't run the Testcontainers reaper, set
  `TESTCONTAINERS_RYUK_DISABLED=true`.

Both suites run on every pull request and before each release. Integration
tests live in `internal/integration` behind the `integration` build tag.
Each test creates its own users and project, so tests can run in parallel
without cleanup.

## License

By contributing, you agree that your contributions are licensed under the
[AGPL-3.0](LICENSE).
