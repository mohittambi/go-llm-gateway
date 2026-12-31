# go-llm-gateway

A self-hosted, OpenAI-compatible LLM gateway in Go that puts one endpoint in front of OpenAI, Anthropic Claude, and Google Gemini, with fallback routing, PII redaction, and OpenTelemetry tracing.

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go version](https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg)](go.mod)
[![CI](https://github.com/mohittambi/go-llm-gateway/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/mohittambi/go-llm-gateway/actions/workflows/ci.yml)

> **Status:** v0.0.1 is a planning scaffold. You can run the server and call its health endpoints today. The chat API and the features below are planned for later releases.

## Why this exists

Teams that use several LLM providers often end up with provider keys, retry logic, and cost controls scattered across services. A hosted router solves part of that problem, but every prompt then passes through another company.

go-llm-gateway is designed to run inside your own infrastructure, using your own provider keys. It is a self-hosted alternative in the same space as OpenRouter, LiteLLM, and Portkey, shipped as a single Go binary. Applications change their base URL and can keep using an OpenAI-compatible client. Redis is optional for sharing cache entries and budget counters across replicas.

## Features

| Feature | What it will do | Status |
| --- | --- | --- |
| Health and readiness | `GET /healthz` and `GET /readyz`, structured access logs, request IDs, graceful shutdown | Available in v0.0.1 |
| OpenAI-compatible chat API | `POST /v1/chat/completions` and `GET /v1/models`, with a Provider interface and mock and OpenAI adapters | Planned for v0.1.0 |
| Claude and Gemini | Adapters for Anthropic Claude and Google Gemini | Planned for v0.2.0 |
| Streaming | Server-Sent Events (SSE) for every provider, verified by shared contract tests | Planned for v0.2.0 |
| Routing and resilience | Model aliases, per-provider circuit breakers, timeouts, bounded retries with jitter, and fallback chains | Planned for v0.3.0 |
| Response cache | Redis, with a bounded in-memory LRU cache if Redis is unavailable | Planned for v0.3.0 |
| PII redaction | Removes emails, phone numbers, payment card numbers, PAN identifiers, and API keys before prompts leave your network | Planned for v0.4.0 |
| Tenants and budgets | Per-tenant virtual keys, token-bucket rate limits, and token and USD cost budgets | Planned for v0.4.0 |
| Observability | OpenTelemetry traces, Prometheus metrics at `GET /metrics`, and a Grafana dashboard | Planned for v1.0.0 |

The mock provider will simulate latency, streaming, HTTP 429 responses, and outages, so local development, CI, and benchmarks need no API keys.

LLM quality evaluation is outside this project's scope. The gateway will emit OpenTelemetry traces and JSONL logs that a separate evaluation tool, such as the proposed `rag-eval-harness`, can consume. A web UI and model hosting are also out of scope.

## How it works

This diagram shows the target design, not the current scaffold.

```mermaid
flowchart LR
    Clients["Applications, agents, and RAG pipelines"] --> Auth

    subgraph Gateway["go-llm-gateway"]
        Auth["Auth and tenant lookup"] --> Limits["Rate limit and budget"]
        Limits --> Redact["PII redaction"]
        Redact --> Cache["Response cache"]
        Cache -->|miss| Router["Router: circuit breaker, retry, fallback"]
        Telemetry["OpenTelemetry, Prometheus, JSON logs"]
    end

    Cache <--> Redis[("Redis")]
    Limits <--> Redis

    Router --> OpenAI["OpenAI"]
    Router --> Claude["Anthropic Claude"]
    Router --> Gemini["Google Gemini"]
    Router --> Mock["Mock provider"]

    Telemetry --> Jaeger["Jaeger"]
    Telemetry --> Prometheus["Prometheus"]
    Prometheus --> Grafana["Grafana"]
```

Every pipeline stage will send telemetry to the side output shown above. When the cache has a matching response, the gateway returns it without calling a provider. On a miss, the router tries the providers configured for the requested model alias. For example, if Claude returns 429 or a server error, the gateway can try OpenAI and then Gemini.

Redaction happens before the cache lookup, so neither cached entries nor cache keys are built directly from unredacted text. Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the request sequence, interfaces, and failure modes, and [docs/PLANNING.md](docs/PLANNING.md) for requirements and milestones.

## Tech stack

| Area | Technology | Status |
| --- | --- | --- |
| Language | Go 1.23+ | In use |
| HTTP server | Standard library `net/http`, method and path routing | In use |
| Logging | Standard library `log/slog`, JSON output | In use |
| Tracing | OpenTelemetry Go SDK, Jaeger | Planned |
| Metrics and dashboards | Prometheus `client_golang`, Grafana | Planned |
| Cache and shared counters | Redis with go-redis | Planned |
| Local environment | Docker and Docker Compose: gateway, Redis, Prometheus, Grafana, Jaeger | Planned |
| CI | GitHub Actions | Configured |
| Linting | golangci-lint, gofmt, go vet | Configured |
| Load testing | k6 | Planned |

Performance has not been measured. The target for proxy overhead is p95 under 5 ms, excluding provider time. See [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

## Project status

| Endpoint | v0.0.1 behavior |
| --- | --- |
| `GET /healthz` | Returns 200 while the process is running |
| `GET /readyz` | Returns 200 when the server accepts traffic, and 503 during shutdown |
| `POST /v1/chat/completions` | Not implemented; returns 404 |
| `GET /v1/models` | Not implemented; returns 404 |
| `GET /metrics` | Not implemented; returns 404 |

The current binary uses only the Go standard library and requires no account or API key.

## Quickstart

Requirements: Go 1.23 or later, Git, Make, and curl. A C compiler is needed only for the race detector used by `make test`.

```bash
git clone https://github.com/mohittambi/go-llm-gateway.git
cd go-llm-gateway
make run
```

In a second terminal:

```bash
curl -i localhost:8080/healthz
```

The body is:

```json
{"status":"ok","version":"dev"}
```

A build from a tagged checkout reports that tag instead of `dev`. Press Ctrl+C to stop the server gracefully.

### Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `LISTEN_ADDR` | `:8080` | Listening address in `host:port` form |
| `READ_TIMEOUT` | `10s` | Maximum time to read a request |
| `WRITE_TIMEOUT` | `60s` | Maximum time to write a response |
| `SHUTDOWN_GRACE_PERIOD` | `15s` | Total time to drain requests on shutdown |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |

For example:

```bash
LISTEN_ADDR=127.0.0.1:8080 LOG_LEVEL=debug make run
```

[.env.example](.env.example) also lists planned settings. The gateway does not load `.env` files automatically.

### Docker (coming in v0.1.0)

There is no Dockerfile or Compose file yet. From v0.1.0, the plan is to build and start the gateway with:

```bash
docker compose -f deploy/docker-compose.yml up --build
```

Redis, Prometheus, Grafana, and Jaeger will be added to that Compose stack as their corresponding features land.

### Development checks

```bash
make fmt
make lint
make test
make build
```

`make lint` needs golangci-lint v2. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Using it from your app

**Available from v0.1.0.** These examples show the planned API and do not work with v0.0.1.

```bash
curl localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $GATEWAY_API_KEY" \
  -d '{
    "model": "mock",
    "messages": [{"role": "user", "content": "Explain what an LLM gateway does."}]
  }'
```

With the OpenAI Python SDK:

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8080/v1",
    api_key=os.environ["GATEWAY_API_KEY"],
)

completion = client.chat.completions.create(
    model="mock",
    messages=[{"role": "user", "content": "Hello"}],
)
print(completion.choices[0].message.content)
```

The initial v0.1.0 models will be `mock` and the configured OpenAI models. Per-tenant virtual keys arrive in v0.4.0; before then, run the gateway only on a trusted local network. Streaming with `"stream": true` is planned for v0.2.0.

Building, testing, running CI, and benchmarking are free and need no API keys. For optional live smoke tests, you can use a free Gemini API key from [Google AI Studio](https://aistudio.google.com/), or OpenAI or Anthropic keys. Calls to paid providers are billed by those providers.

## Repository layout

```text
go-llm-gateway/
├── cmd/gateway/          Entry point: startup, wiring, and shutdown
├── internal/
│   ├── config/           Environment configuration and validation
│   ├── server/           HTTP server, health endpoints, and middleware
│   └── version/          Build version injected at link time
├── docs/
│   ├── PLANNING.md       Requirements, milestones, risks, and open questions
│   ├── ARCHITECTURE.md   Current components and target design
│   ├── BENCHMARKS.md     Benchmark methodology and results
│   ├── adr/              Architecture decision records
│   └── *.template.md     Templates for architecture and benchmark documents
├── rules/                Engineering standards
├── skills/               Step-by-step workflows
├── agents/               Role descriptions for design, coding, review, and writing
├── .github/              CI, Dependabot, ownership, and issue and PR templates
├── AGENTS.md             Entry point for contributors and AI coding assistants
└── Makefile              Local development commands
```

Later releases will add `internal/api`, `internal/provider`, `internal/router`, `internal/middleware`, `internal/cache`, `internal/telemetry`, and `deploy/`.

## How this repo is built

The development conventions come from [principal-engineering-kit](https://github.com/mohittambi/principal-engineering-kit). They are plain Markdown and work for human contributors as well as Claude Code, OpenAI Codex, GitHub Copilot, and any other AI coding assistant.

- [AGENTS.md](AGENTS.md) is the starting point and links to everything else.
- [rules/](rules/) defines how to write code, design reliable services, manage Git and versions, and document changes.
- [skills/](skills/) contains checklists for bootstrapping, writing pull requests, releasing, and turning a PR into a technical article.
- [agents/](agents/) describes four roles: architect, implementer, reviewer, and tech writer.

A contributor reads `AGENTS.md` and the rules that apply to the change, then follows the relevant skill. An AI assistant reads the same files and adopts the matching role, or passes that role to a separate agent. If your tool does not read `AGENTS.md` automatically, point it to that file.

## Roadmap

| Release | Scope |
| --- | --- |
| v0.0.1 | Planning scaffold and runnable HTTP server skeleton |
| v0.1.0 | HTTP chat server, Provider interface, mock and OpenAI adapters, CI, Docker packaging |
| v0.2.0 | Anthropic and Gemini adapters, SSE streaming for all providers, contract tests |
| v0.3.0 | Circuit breakers, retries, fallback router, Redis cache |
| v0.4.0 | PII redaction, tenant rate limits, and cost budgets |
| v1.0.0 | Full OpenTelemetry, Prometheus, and Grafana stack, with reproducible benchmark results |

Each release is broken into PR-sized tasks in [docs/PLANNING.md](docs/PLANNING.md#milestones). Releases follow Semantic Versioning; see the [changelog](CHANGELOG.md).

## Contributing

Issues and pull requests are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md), and follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Security

Please report vulnerabilities privately as described in [SECURITY.md](SECURITY.md). Pattern-based redaction reduces exposure of personal data, but it cannot guarantee that every sensitive value is detected.

## License

Licensed under the [Apache License 2.0](LICENSE). Copyright 2026 Mohit Tambi.

Maintained by [Mohit Tambi](https://github.com/mohittambi) · [LinkedIn](https://www.linkedin.com/in/mohit-tambi/) · [Medium](https://medium.com/@er.mohittambi)
