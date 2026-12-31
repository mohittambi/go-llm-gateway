# Planning

- **Project:** go-llm-gateway
- **Status:** Planning scaffold, v0.0.1 (2026-12-31)
- **Related:** [Architecture](ARCHITECTURE.md), [ADRs](adr/)

This document records what the project should do and the order in which to build it. Numeric goals are targets unless the document says they were measured.

## Problem statement

An application team that calls more than one large language model (LLM) provider has to integrate different request formats, distribute provider credentials, implement retries, and work out which team spent how much money. Prompts may also contain personal data that the team does not want to send to an external provider.

A hosted routing service reduces integration work but adds another party to the data path. go-llm-gateway gives teams one OpenAI-compatible endpoint that they run themselves, with their own provider keys.

## Goals

1. Let existing OpenAI-compatible clients use OpenAI, Anthropic Claude, and Google Gemini through one API.
2. Keep requests succeeding when an individual provider is rate-limited or unavailable.
3. Remove common forms of personally identifiable information (PII) before prompts are sent to providers.
4. Give operators control over usage and cost for each tenant.
5. Make latency, failures, token usage, and cost observable without recording prompt content.
6. Allow anyone to build, test, and benchmark the project locally without accounts or paid services.

## Non-goals

- **LLM quality evaluation.** A separate future repository, `rag-eval-harness`, will handle retrieval and answer evaluation. The gateway will emit OpenTelemetry traces and JSONL logs that it can consume.
- **Web UI.** Configuration will use a YAML file and environment variables.
- **Model hosting or training.** The gateway only forwards requests to configured providers.
- **Full coverage of every provider-specific feature.** The first stable API will support text chat. Tool calling, multimodal input, embeddings, and audio are deferred until the text API is stable.
- **Multi-region active-active coordination.** Operators can run multiple stateless replicas, but this project will not build cross-region replication.

## Target users and use cases

| User | Use case | What the gateway provides |
| --- | --- | --- |
| Platform team at a product company | Internal AI gateway shared by many services | Central provider credentials, model aliases, and one integration to maintain |
| Backend team running customer-facing AI | Support assistant or search feature that must remain available | Timeouts, circuit breakers, and fallback to another provider |
| Engineering team in a regulated industry | Finance, healthcare, or other workloads with personal data | Redaction before external calls, tenant isolation, and logs without prompt content |
| SaaS company | Multi-tenant product with different usage plans | Virtual keys, rate limits, and token and USD budgets per tenant |
| AI engineer building agents or retrieval-augmented generation (RAG) | A single user task that makes many model calls | Traces for each provider attempt, plus token and cost metrics |

The project does not by itself make a deployment compliant with a regulation. Operators remain responsible for access control, retention, and provider agreements.

## Requirements

### Functional requirements

| ID | Requirement | Release |
| --- | --- | --- |
| F1 | Serve `GET /healthz` and `GET /readyz`, attach request IDs, write JSON access logs, and shut down gracefully. **Done.** | v0.0.1 |
| F2 | Serve non-streaming `POST /v1/chat/completions` for text messages and `GET /v1/models`. | v0.1.0 |
| F3 | Provide a common `Provider` interface with mock and OpenAI adapters. | v0.1.0 |
| F4 | Let the mock provider simulate latency, streaming, 429 responses, server errors, and outages. Basic mock responses start in v0.1.0; the full simulation set is complete in v0.2.0. | v0.1.0–v0.2.0 |
| F5 | Translate requests, responses, usage, and errors for Anthropic Claude and Google Gemini. | v0.2.0 |
| F6 | Support SSE streaming for all providers and run the same contract tests against each adapter. | v0.2.0 |
| F7 | Map public model aliases to an ordered list of provider models. | v0.3.0 |
| F8 | Apply per-provider circuit breakers, timeouts, bounded retries with full jitter, and fallback on retryable failures. | v0.3.0 |
| F9 | Cache eligible non-streaming responses in Redis, falling back to a bounded in-memory LRU cache. | v0.3.0 |
| F10 | Redact emails, phone numbers, payment cards, PAN identifiers, and API keys from outgoing prompts. | v0.4.0 |
| F11 | Authenticate per-tenant virtual keys and enforce token-bucket rate limits. | v0.4.0 |
| F12 | Enforce token and USD cost budgets, with soft alerts and hard limits. | v0.4.0 |
| F13 | Export OpenTelemetry traces and Prometheus metrics, and provide a Grafana dashboard. | v1.0.0 |

Basic authentication for the first provider-backed release is covered as a risk below: until virtual keys exist, the gateway must remain bound to a trusted network.

### Non-functional requirements

| Area | Target | How to verify |
| --- | --- | --- |
| Latency | Proxy overhead p95 under 5 ms, excluding provider time. Not yet measured. | [Benchmark methodology](BENCHMARKS.md) |
| Reliability | No retry after response bytes have been sent to a streaming client. The number of attempts is bounded by configuration and an overall deadline. | Router and streaming tests |
| Isolation | A tenant can never read another tenant's cached response or consume another tenant's budget. | Integration tests with two tenants |
| Privacy | Prompts, responses, and credentials do not appear in logs, traces, or metrics by default. | Tests with fictitious sensitive values |
| Resource limits | Request bodies, cache memory, concurrent work, and connection time are bounded. | Limit and overload tests |
| Dependencies | Local development, CI, and default benchmarks cost $0 and need no API keys. | Clean checkout running with the mock provider |
| Deployment | The gateway is a single binary for Linux and macOS; a container image is available from v0.1.0. | CI build and container smoke test |
| Shutdown | In-flight requests finish or are closed within `SHUTDOWN_GRACE_PERIOD`. | Shutdown integration test |
| Compatibility | Support Go 1.23 and later. From v1.0.0, preserve the documented HTTP API and configuration within the major version. | CI on the minimum supported Go version |

## Milestones

Each bullet is intended to be one pull request. Tests and documentation ship with the behavior they describe.

### v0.0.1 — Planning scaffold

- [x] Add planning documents, architecture, ADRs, community files, and engineering conventions.
- [x] Add the HTTP server skeleton, configuration, health endpoints, tests, and CI.

### v0.1.0 — First working chat requests

- [ ] Add YAML configuration loading with environment overrides and strict validation of unknown fields.
- [ ] Define the common chat request, response, usage, and error types, and the `Provider` interface.
- [ ] Implement a deterministic mock provider for non-streaming responses.
- [ ] Implement the OpenAI adapter for non-streaming chat completions.
- [ ] Add `POST /v1/chat/completions` with request size limits and consistent error responses.
- [ ] Add `GET /v1/models`.
- [ ] Add a non-root Dockerfile and Docker Compose file for the gateway.
- [ ] Extend CI to build the container and run a smoke test; document the quickstart.

### v0.2.0 — Multiple providers and streaming

- [ ] Define the stream event format and add SSE support to the HTTP API, including cancellation and per-stream deadlines.
- [ ] Add streaming and simulated failures to the mock provider.
- [ ] Add streaming to the OpenAI adapter.
- [ ] Add the Anthropic adapter for non-streaming requests.
- [ ] Add Anthropic streaming and map its events to OpenAI-compatible chunks.
- [ ] Add the Gemini adapter for non-streaming requests.
- [ ] Add Gemini streaming.
- [ ] Run shared contract tests across all adapters using recorded or hand-written fictitious fixtures.
- [ ] Add opt-in live smoke tests that never run in pull request CI.

### v0.3.0 — Resilience and caching

- [ ] Write ADR-0003 for circuit breaking, retries, and fallback.
- [ ] Add model aliases and resolve them to ordered provider targets.
- [ ] Add per-provider circuit breakers.
- [ ] Add bounded retries with full jitter and `Retry-After` handling.
- [ ] Add fallback routing and report the provider and model that answered.
- [ ] Add the cache interface and a bounded in-memory LRU cache with time-to-live expiry.
- [ ] Add Redis caching and fallback to local memory when Redis is unavailable.
- [ ] Add Redis to Docker Compose and run cache integration tests in CI.

### v0.4.0 — Privacy and tenant controls

- [ ] Write ADR-0004 for the redaction boundary and its limitations.
- [ ] Add redaction for emails and phone numbers.
- [ ] Add redaction for payment cards with Luhn validation, Indian PAN identifiers, and API key patterns.
- [ ] Apply redaction to every outgoing message and add tests that providers never receive the original values.
- [ ] Add per-tenant virtual keys stored as hashes, with expiry and revocation.
- [ ] Add token-bucket rate limiting.
- [ ] Add a versioned pricing table and token and USD usage accounting.
- [ ] Add atomic budget reservations and settlement, soft alerts, and hard limits.

### v1.0.0 — Observability and stable release

- [ ] Add OpenTelemetry tracing and W3C trace-context propagation.
- [ ] Add Prometheus metrics and `GET /metrics`.
- [ ] Add Prometheus, Grafana, and Jaeger to Docker Compose with a provisioned Grafana dashboard.
- [ ] Define and document the opt-in JSONL event format for evaluation tools.
- [ ] Add k6 scripts and record reproducible benchmark runs in `docs/BENCHMARKS.md`.
- [ ] Review the public API, configuration, and security model; resolve or document remaining open questions.
- [ ] Publish the v1.0.0 release notes and compatibility policy.

The numbering of the future ADRs above is tentative and depends on the order in which decisions are made.

## Infrastructure and accounts

| Activity | Required resources |
| --- | --- |
| Build, unit tests, CI, load tests | Go, Docker for the local Compose stack, and k6 for load tests. No external account. |
| Optional Gemini smoke test | A free Gemini API key from Google AI Studio |
| Optional OpenAI smoke test | An OpenAI API key, with usage billed by OpenAI |
| Optional Claude smoke test | An Anthropic API key, with usage billed by Anthropic |
| Production deployment | A container platform or virtual machine operated by the user; Redis for multiple replicas; optional OpenTelemetry and Prometheus backends |

## Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| Pattern-based redaction misses some PII or removes harmless text | Document detection limits, test each pattern, use checksum validation for cards, and allow stricter tenant policies later. Do not claim complete detection. |
| Retries multiply load and cost during an outage | Retry in the gateway only, cap attempts, apply an overall deadline, and open the circuit breaker. Advise clients to disable SDK retries. |
| LLM requests are not idempotent and a failed attempt may still be billed | Count every attempt in usage records and reserve budget for the maximum expected output. Never retry after streaming starts. |
| Cached answers leak across tenants | Include tenant ID and all generation parameters in the cache key, cache only after redaction, and test isolation. |
| Redis outage weakens shared limits | Cache failures degrade to local memory. Hard budget checks fail closed if shared budget state cannot be verified. Local rate limits remain available only if explicitly configured. |
| Early releases expose unauthenticated provider access | Before v0.4.0, document local-only use and bind containers to localhost by default. Move basic authentication earlier if a release is deployed more widely. |
| Provider APIs change | Keep translation inside adapters, use contract tests, and run optional live smoke tests manually. |
| Provider pricing changes or usage data is missing | Store versioned prices with a source and date. Flag estimated usage rather than presenting it as exact. |
| Streaming conflicts with fixed HTTP write timeouts | Use per-request deadlines through `http.ResponseController` when streaming is added. |
| Dependencies require a newer Go version | Check the Go requirement before adding a dependency; pin compatible versions or record a decision to raise the minimum. |
| Documentation gets ahead of the code | Mark planned behavior clearly and update status tables in the same PR as each feature. |

## Open questions

1. Should caching be opt-in per request, or enabled by default only when the temperature is zero?
2. Should any regulated deployment support restoring redacted values in the response to the original client? The current design replaces values permanently.
3. Which phone-number formats should be detected initially, and how should the default region be configured?
4. Should budgets reset monthly on UTC calendar boundaries, or should tenants choose the period?
5. When will tool calling and multimodal messages be added after v1.0.0?
6. Should readiness ignore Redis, since the cache can fall back to memory? The current proposal is yes for cache-only failures and no when hard budget enforcement cannot reach Redis.
7. What retention period should the opt-in JSONL event output use for downstream evaluation?

## Success criteria

- A new contributor can clone the repository, run the gateway with the mock provider, and receive both normal and streaming responses without an API key.
- Contract tests pass for the mock, OpenAI, Anthropic, and Gemini adapters.
- A simulated Claude outage or 429 response falls back to the next configured provider, and the fallback is visible in traces and metrics.
- Tests show that supported PII patterns are removed before any provider call and that tenants are isolated.
- Concurrent requests cannot exceed a hard budget when Redis is available, apart from usage that a provider reports above the reserved estimate.
- Published benchmark results include the hardware, commands, and raw data needed to reproduce them, and either meet the overhead target or explain the gap.
- A reader of a pull request or a linked technical article can understand the change from the repository alone.
