# dkt — CLI DevOps Toolkit

[![CI](https://github.com/brunokazadi/dkt/actions/workflows/ci.yaml/badge.svg)](https://github.com/brunokazadi/dkt/actions/workflows/ci.yaml)
[![Release](https://github.com/brunokazadi/dkt/actions/workflows/release.yaml/badge.svg)](https://github.com/brunokazadi/dkt/actions/workflows/release.yaml)
[![Go Report Card](https://goreportcard.com/badge/github.com/brunokazadi/dkt)](https://goreportcard.com/report/github.com/brunokazadi/dkt)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A CLI tool that wraps the Docker API to **automate container management, log parsing, and environment provisioning** — replacing scattered shell scripts with a single, tested binary that standardizes development workflows.

---

## Why dkt?

| Pain point | How dkt helps |
|---|---|
| `docker ps \| grep … \| awk …` one-liners everywhere | `dkt container list --label app=web` with structured output |
| `docker logs -f app 2>&1 \| grep ERROR` | `dkt logs tail app --level error` with color + timestamps |
| 15-step wiki page to set up a local stack | `dkt provision up` from a single `.dkt.yaml` spec |
| "Works on my machine" | Declarative, version-controlled environment specs |

---

## Quick Start

### Install

```bash
# Quick install (downloads latest release)
curl -sSfL https://raw.githubusercontent.com/brunokazadi/dkt/main/scripts/install.sh | bash

# Homebrew (macOS / Linux)
brew install brunokazadi/tap/dkt

# Go install
go install github.com/brunokazadi/dkt@latest

# From source
git clone https://github.com/brunokazadi/dkt.git
cd dkt && make build
./bin/dkt --help
```

### Shell Completions

```bash
# Bash (add to ~/.bashrc)
source <(dkt completion bash)

# Zsh (add to ~/.zshrc)
source <(dkt completion zsh)

# Fish
dkt completion fish | source
```

### Verify

```bash
dkt env doctor    # checks Docker connectivity
dkt version       # prints version, commit, Go version
```

---

## Usage

### Container Management

```bash
dkt container list                        # running containers
dkt container list -a --label app=web     # all containers, filtered
dkt container inspect my-api              # detailed view (ports, mounts, env, health)
dkt container stop my-api worker          # graceful stop
dkt container rm my-api worker --force    # force remove
```

### Log Parsing

```bash
dkt logs tail my-api                       # live stream
dkt logs tail my-api --level error         # only errors
dkt logs tail my-api --grep "timeout"      # grep filter
dkt logs search my-api "connection refused" -C 3  # search with context
dkt logs export my-api --format json -f out.json  # export
```

### Environment Provisioning

```bash
dkt provision validate                # lint the .dkt.yaml spec
dkt provision up                      # bring up the full stack
dkt provision status                  # health check dashboard
dkt provision down --volumes          # tear down + remove volumes
```

### Configuration

```bash
dkt env show                          # print active config
dkt env doctor                        # connectivity diagnostics
```

Global flags: `--output json|table|text`, `--verbose`, `--docker-host`, `--config`

---

## Environment Spec Format

Create a `.dkt.yaml` in your project root (see [`examples/.dkt.yaml`](examples/.dkt.yaml)):

```yaml
version: "1"
name: myapp-dev

services:
  postgres:
    image: postgres:16-alpine
    ports: ["5432:5432"]
    env:
      POSTGRES_USER: dev
      POSTGRES_PASSWORD: devpass
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "dev"]
      interval: "5s"
      retries: 5

  api:
    image: myapp-api:latest
    ports: ["8080:8080"]
    depends_on: [postgres]
    env:
      DATABASE_URL: "postgres://dev:devpass@postgres:5432/myapp"

networks:
  backend:
    driver: bridge
```

---

## Architecture

```
dkt
├── main.go                    # Entry point — injects version, calls cmd
├── cmd/dkt/                   # Cobra command tree
│   ├── root.go                # Root command, config init, global flags
│   ├── container.go           # container list|stop|rm|inspect
│   ├── logs.go                # logs tail|search|export
│   ├── provision.go           # provision up|down|status|validate
│   ├── env.go                 # env show|doctor
│   ├── completion.go          # Shell completions + dynamic container name completion
│   └── version.go             # Extended build info (commit, Go, VCS)
├── internal/
│   ├── docker/                # Docker API abstraction
│   │   ├── client.go          # Client interface — 18 methods
│   │   ├── sdk.go             # Real Docker SDK implementation
│   │   └── mock.go            # Test double with injectable functions
│   ├── logs/                  # Log parsing engine
│   │   ├── entry.go           # Entry model, Level enum, Filter struct
│   │   ├── parser.go          # Auto-detecting parser (JSON/logfmt/common/plain)
│   │   ├── filter.go          # Matcher pipeline (level, grep, time range)
│   │   └── formatter.go       # Output as text, JSON, or CSV
│   ├── provision/             # Provisioning engine
│   │   ├── spec.go            # .dkt.yaml schema types
│   │   ├── loader.go          # YAML loader + validation
│   │   ├── resolver.go        # Topological sort + cycle detection
│   │   └── engine.go          # Full Up/Down/Status orchestration
│   ├── config/                # Config bridge (Viper → Docker client)
│   └── ui/                    # Terminal output formatting (text/json/table)
├── pkg/errors/                # Sentinel errors + Wrap()
├── examples/                  # Example .dkt.yaml specs
├── testdata/                  # Test fixture YAML files
├── docs/                      # Architecture docs
├── scripts/                   # setup.sh + install.sh
├── .github/workflows/         # CI + Release pipelines
├── Makefile                   # Build, test, lint, release targets
├── Dockerfile                 # Multi-stage build
├── .goreleaser.yaml           # Cross-platform release config
└── CHANGELOG.md               # Release history
```

### Design Decisions

- **Interface-driven Docker layer**: `internal/docker.Client` is an interface. The real SDK implementation and the mock both satisfy it. Commands never import the Docker SDK directly — they depend on the interface. This makes unit testing fast and deterministic.
- **Cobra + Viper**: Flags, environment variables (`DKT_*`), and config file (`~/.dkt.yaml`) are all unified. Precedence: flags > env > config > defaults.
- **`internal/` vs `pkg/`**: Business logic lives in `internal/` (not importable by external code). Only truly reusable types go in `pkg/`.
- **Phased delivery**: Stub commands are wired from day one so the CLI is always runnable. Implementation fills in phase by phase.

---

## Development

### Prerequisites

- Go 1.22+
- Docker Engine running locally
- [golangci-lint](https://golangci-lint.run/) (for `make lint`)

### Common Tasks

```bash
make help          # show all targets
make build         # compile to bin/dkt
make test          # run tests with race detector
make lint          # run golangci-lint
make fmt           # format code
make build-all     # cross-compile for all platforms
```

---

## Roadmap

- [x] **Phase 1** — Project scaffolding, CLI skeleton, CI/CD pipeline
- [x] **Phase 2** — Docker client wiring, container lifecycle commands, `env doctor`
- [x] **Phase 3** — Log parser engine, provisioning engine, YAML spec validation
- [x] **Phase 4** — Shell completions, full provisioning API, version info, installer

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines. In short:

1. Fork and branch from `main`
2. Write tests for new functionality
3. Run `make lint test` before pushing
4. Open a PR with a clear description

---

## License

[MIT](LICENSE) — use it, fork it, ship it.
