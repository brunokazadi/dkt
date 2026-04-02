# Architecture Overview

## Layered Design

dkt follows a strict three-layer architecture:

```
┌─────────────────────────────┐
│       cmd/dkt/ (CLI)        │  ← Cobra commands, flag parsing, output formatting
├─────────────────────────────┤
│      internal/ (Engine)     │  ← Business logic, orchestration, parsing
├─────────────────────────────┤
│   Docker API / Filesystem   │  ← External dependencies, abstracted behind interfaces
└─────────────────────────────┘
```

**Rule**: Each layer only calls the layer directly below it. `cmd/` never
touches the Docker SDK. `internal/` never prints to stdout.

## Key Interfaces

### `docker.Client`

Defined in `internal/docker/client.go`. This is the single point of contact
with the Docker daemon. Benefits:

- **Testability**: `MockClient` lets us test commands without a running daemon.
- **Portability**: If we ever support Podman or remote engines, we implement a
  new struct satisfying the same interface.
- **Clarity**: Commands declare exactly which Docker operations they need.

### `provision.Spec`

The YAML schema for environment definitions. Intentionally kept simpler than
docker-compose — we support the 20% of features that cover 80% of dev
environment use cases.

## Configuration Precedence

Viper merges configuration from three sources. Highest priority wins:

1. **CLI flags** (`--docker-host`, `--verbose`, `--output`)
2. **Environment variables** (`DKT_DOCKER_HOST`, `DKT_VERBOSE`, `DKT_OUTPUT`)
3. **Config file** (`~/.dkt.yaml` or `--config path`)
4. **Defaults** (hardcoded in `root.go`)

## Error Handling

- Sentinel errors live in `pkg/errors/`.
- Library code returns errors; it never calls `os.Exit()` or `log.Fatal()`.
- Cobra `RunE` handlers are the only place errors surface to the user.
- `--verbose` enables full error chain output; normal mode shows user-friendly messages.

## Testing Strategy

| Layer | Test type | Approach |
|---|---|---|
| `cmd/dkt/` | Integration | Execute commands with `MockClient`, assert stdout/stderr |
| `internal/docker/` | Unit | Test SDK translation logic; mock the raw Docker client |
| `internal/logs/` | Unit | Table-driven tests with sample log lines |
| `internal/provision/` | Unit | Parse sample YAML specs, validate output |
