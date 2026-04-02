# Contributing to dkt

Thanks for your interest in contributing! This document explains how to get
started, what we expect from pull requests, and how decisions are made.

## Getting Started

1. **Fork** the repository and clone your fork.
2. **Install prerequisites**: Go 1.22+, Docker, golangci-lint.
3. Run `make build test lint` to verify everything passes locally.

## Branching Strategy

- `main` is always deployable. All changes land via pull requests.
- Branch naming: `feat/short-description`, `fix/short-description`, `docs/short-description`.

## Commit Messages

Follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat(container): add label filtering to list command
fix(logs): handle empty timestamp in JSON logs
docs: update provisioning spec format reference
ci: add windows arm64 to build matrix
```

This drives the automated changelog in releases.

## Pull Request Checklist

- [ ] Code compiles: `make build`
- [ ] Tests pass: `make test`
- [ ] Linter is happy: `make lint`
- [ ] New public functions/types have doc comments
- [ ] New commands have `Short` and `Long` descriptions
- [ ] Breaking changes are called out in the PR description

## Code Style

- Follow idiomatic Go: `gofmt`, `goimports`, effective Go guidelines.
- Prefer returning `error` over `log.Fatal` or `os.Exit` inside library code.
- Use the `internal/docker.Client` interface — never import the Docker SDK
  directly in command files.
- Table-driven tests are preferred for anything with >2 cases.

## Adding a New Command

1. Create or edit a file in `cmd/dkt/`.
2. Register it in the parent command's `init()` or constructor.
3. Wire it to a function in `internal/` — keep Cobra handlers thin.
4. Add at least one unit test using `MockClient`.

## Reporting Bugs

Open an issue with:
- `dkt --version` output
- Docker version (`docker version`)
- OS and architecture
- Steps to reproduce
- Expected vs actual behavior

## Feature Requests

Open an issue tagged `enhancement`. Describe the use case, not just the solution.

## License

By contributing, you agree that your contributions will be licensed under the
MIT License.
