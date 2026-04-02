# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.4.0] — Phase 4: Polish & Distribution

### Added
- `dkt completion` — generate shell completions for bash, zsh, fish, powershell
- `dkt version` — extended build info (commit, Go version, VCS metadata)
- Dynamic tab-completion for container names in all container/logs subcommands
- Full Docker API wiring for provisioning: `CreateContainer`, `StartContainer`, `CreateNetwork`, `RemoveNetwork`, `ConnectNetwork`, `CreateVolume`, `RemoveVolume`
- Provisioning engine now creates real Docker resources (networks, volumes, containers)
- Automatic rollback on provisioning failure — started containers are cleaned up
- Container labeling with `managed-by: dkt`, `dkt.environment`, `dkt.service`
- `scripts/install.sh` — curl-pipe installer for downloading latest release
- Engine integration tests covering full Up/Down lifecycle and rollback
- 5,500+ lines of Go across 30 source files, 55 files total

### Changed
- Provisioning engine `Up()` now creates/starts real containers via Docker API
- Provisioning engine `Down()` removes networks and volumes (with `--volumes` flag)
- Provisioning `Status()` queries containers by `dkt.environment` label

## [0.3.0] — Phase 3: Log Parser & Provisioning Engine

### Added
- `internal/logs/parser.go` — auto-detecting log parser (JSON, logfmt, common, plain)
- `internal/logs/filter.go` — filter pipeline with level, grep, time range support
- `internal/logs/formatter.go` — output as colored text, JSON, or CSV
- `dkt logs tail --level --grep --format` — structured log streaming
- `dkt logs search` — historical search with context lines
- `dkt logs export --format csv` — export to file in multiple formats
- `internal/provision/loader.go` — YAML spec loader with full validation
- `internal/provision/resolver.go` — topological sort with cycle detection
- `internal/provision/engine.go` — orchestrates Up/Down/Status lifecycle
- 367 lines of log parser tests, 257 lines of provision resolver tests

## [0.2.0] — Phase 2: Docker API Wiring

### Added
- Real Docker SDK implementation in `internal/docker/sdk.go`
- `dkt container list` — list running/all containers with label filtering
- `dkt container stop` — graceful stop with configurable timeout
- `dkt container rm` — remove with optional force flag
- `dkt container inspect` — detailed view (ports, mounts, env, health)
- `dkt env show` — print resolved configuration
- `dkt env doctor` — 5-check diagnostic (ping, version, info, memory, API)
- `internal/ui/output.go` — formatting layer (text, JSON, table modes)
- `internal/config/config.go` — Docker client factory from Viper config

## [0.1.0] — Phase 1: Project Scaffolding

### Added
- Cobra CLI skeleton with 4 command groups (container, logs, provision, env)
- Docker client interface with mock for testing
- `.dkt.yaml` environment spec format
- GitHub Actions CI (lint → test → cross-compile) and Release (GoReleaser)
- Multi-stage Dockerfile
- README, CONTRIBUTING, LICENSE, issue templates, PR template
- Architecture documentation
