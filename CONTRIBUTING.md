# Contributing

Issues and pull requests are welcome. For larger changes, please open an issue
first.

You need the Go version named in `go.mod`. Before opening a pull request, run
what CI runs:

```sh
make lint test build vuln
```

- Add a test for every change in behaviour.
- The server stays read-only. Say so in the pull request if a change touches
  authentication, limits, hidden dimensions or logging.
- Run `make notices` after changing dependencies and commit the result.
- Use [Conventional Commits](https://www.conventionalcommits.org), like
  `fix: ...` or `feat: ...`.
- Do not include real flow data, addresses or hostnames. Use documentation
  values such as `192.0.2.0/24` and `AS64500`.

Please do not report security problems in a public issue. Use "Report a
vulnerability" under the repository's Security tab.

Contributions are licensed under the terms in [LICENSE](LICENSE).
