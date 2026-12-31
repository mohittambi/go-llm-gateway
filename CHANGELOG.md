# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning 2.0.0](https://semver.org/).

## [Unreleased]

## [0.0.1] - 2026-12-31

### Added

- Planning document, proposed architecture, benchmark methodology, and ADRs 0001 and 0002.
- Go HTTP server with `GET /healthz` and `GET /readyz`, environment-based configuration, JSON access logs, request IDs, and graceful shutdown.
- Engineering rules, skills, and agent roles adopted from [principal-engineering-kit](https://github.com/mohittambi/principal-engineering-kit).
- GitHub Actions for build, test, lint, and pull request titles, plus Dependabot updates.
- Apache License 2.0 and open-source community files.

### Known limitations

- No chat completions, provider adapters, caching, redaction, or metrics are implemented yet.

[Unreleased]: https://github.com/mohittambi/go-llm-gateway/compare/v0.0.1...HEAD
[0.0.1]: https://github.com/mohittambi/go-llm-gateway/releases/tag/v0.0.1
