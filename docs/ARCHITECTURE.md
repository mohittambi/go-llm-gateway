# Architecture

This document describes the v0.0.1 server and the target design for later releases. Only the HTTP server, configuration, health endpoints, request IDs, access logs, and shutdown exist today.

## Context

go-llm-gateway is a single service that applications call through an OpenAI-compatible API. It will translate each request for one of several model providers. See [PLANNING.md](PLANNING.md) for goals and non-goals.

The current public interface consists of `GET /healthz`, `GET /readyz`, the `X-Request-ID` header, and the environment variables in [.env.example](../.env.example). From v1.0.0, Semantic Versioning will protect the documented HTTP endpoints and their schemas, response headers used for routing information, configuration options, and the opt-in JSONL event format. Packages under `internal/` are not public contracts.

## Target components

```mermaid
flowchart TB
    Client["Client or agent"] -->|"HTTPS or internal HTTP"| API["HTTP API and middleware"]

    subgraph Process["go-llm-gateway process"]
        API --> Auth["Tenant authenticator"]
        Auth --> Budget["Rate limiter and budget manager"]
        Budget --> Redactor["Redactor"]
        Redactor --> Cache["Cache coordinator"]
        Cache --> Router["Router"]
        Router --> Breakers["Circuit breakers and retry policy"]
        Breakers --> OpenAIAdapter["OpenAI adapter"]
        Breakers --> AnthropicAdapter["Anthropic adapter"]
        Breakers --> GeminiAdapter["Gemini adapter"]
        Breakers --> MockAdapter["Mock adapter"]
        Telemetry["Telemetry and slog"]
    end

    Cache --> Redis[("Redis")]
    Cache --> Memory["In-memory LRU"]
    Budget --> Redis

    OpenAIAdapter --> OpenAI["OpenAI API"]
    AnthropicAdapter --> Claude["Anthropic API"]
    GeminiAdapter --> Gemini["Google Gemini API"]

    Telemetry -->|OTLP| Jaeger["Jaeger"]
    Telemetry -->|"GET /metrics"| Prometheus["Prometheus"]
    Prometheus --> Grafana["Grafana"]
```

`cmd/gateway` creates concrete components and passes them to their callers. HTTP handlers depend on the routing and policy components. Those components define the small interfaces they need. Provider adapters translate external APIs and do not depend on HTTP handlers.

## Component responsibilities

| Component | Location | Responsibility | Release |
| --- | --- | --- | --- |
| Entry point | `cmd/gateway/main.go` | Load configuration, create the logger, bind the listener, and handle SIGINT and SIGTERM | v0.0.1 |
| Configuration | `internal/config` | Read settings once, apply defaults, and reject invalid values | v0.0.1 |
| HTTP server | `internal/server` | Apply timeouts, health routes, request IDs, access logs, and panic recovery | v0.0.1 |
| Version | `internal/version` | Report the version embedded at build time | v0.0.1 |
| API | `internal/api` | Decode and validate chat requests, list models, and encode JSON and SSE responses | v0.1.0–v0.2.0 |
| Providers | `internal/provider` | Translate between the gateway format and OpenAI, Anthropic, and Gemini; provide a mock | v0.1.0–v0.2.0 |
| Router | `internal/router` | Resolve aliases, enforce deadlines, retry, and fall back | v0.3.0 |
| Cache | `internal/cache` | Store eligible responses in Redis or a bounded local LRU cache | v0.3.0 |
| Policy middleware | `internal/middleware` | Authenticate tenants, limit rates, redact PII, and enforce budgets | v0.4.0 |
| Telemetry | `internal/telemetry` | Export traces and metrics | v1.0.0 |

## Sequence: cache miss and fallback from Claude to OpenAI

In this example, the alias `general` maps to Claude first, OpenAI second, and Gemini third. Claude returns HTTP 429 with a `Retry-After` value that does not fit within the remaining deadline, so the router moves directly to OpenAI.

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant G as Gateway
    participant R as Redis
    participant A as Anthropic Claude
    participant O as OpenAI

    C->>G: POST /v1/chat/completions (model: general)
    G->>G: Authenticate virtual key and identify tenant
    G->>R: Check rate limit and reserve budget
    R-->>G: Reservation accepted
    G->>G: Redact PII from messages
    G->>R: Look up tenant-scoped cache key
    R-->>G: Cache miss
    G->>A: Send redacted request
    A-->>G: 429 Too Many Requests
    G->>G: Record failure and select next provider
    G->>O: Send redacted request
    O-->>G: 200 completion with token usage
    G->>R: Store response and settle budget
    G-->>C: 200 completion (served by OpenAI)
```

## Request lifecycle

1. **Receive.** The server assigns or validates an `X-Request-ID`, starts a trace, limits the body size, and validates the request. Unknown models return 400 or 404 before any provider is called.
2. **Authenticate.** The gateway hashes the bearer token and looks up the virtual key. Expired or revoked keys return 401. A key that is not allowed to use the requested model returns 403.
3. **Admit.** The rate limiter takes a token from the tenant's bucket. The budget manager atomically reserves the estimated input tokens plus the maximum output tokens, and the corresponding worst-case cost across eligible providers.
4. **Redact.** The redactor replaces supported sensitive patterns in every message. If redaction fails, the request is rejected.
5. **Check cache.** For eligible non-streaming requests, the gateway looks up a tenant-scoped key. A hit returns the stored response and releases the provider budget reservation.
6. **Route.** The router resolves the model alias and skips providers whose circuit is open. It calls each remaining provider within the overall deadline.
7. **Retry or fall back.** Retryable errors are connection failures, timeouts, 429, 500, 502, 503, and 504. Invalid requests and caller authorization errors are not retried. Retries use capped exponential backoff with full jitter. If `Retry-After` exceeds the remaining time, the router tries the next provider.
8. **Respond.** Non-streaming responses are normalized to the OpenAI format. Streaming responses are flushed as chunks arrive. Once the first chunk is sent, a later failure ends the stream with an error event instead of switching providers.
9. **Settle.** The gateway records actual usage for each attempt, releases unused reservation, and stores the response if it is cacheable. Settlement uses a short context independent of client cancellation so that disconnects do not erase spent usage.

During the v0.1.0 and v0.2.0 releases, the API will call the selected provider directly, before the surrounding policy stages exist.

## Interfaces

The following sketches are documentation. They are not compiled code, and supporting types such as `ChatRequest` will be defined in v0.1.0. The consuming package will declare each interface, keeping the implementation replaceable.

```go
// Provider calls one model service or the local mock.
type Provider interface {
    // Name returns a stable identifier such as "openai" or "anthropic".
    Name() string

    // Complete sends a non-streaming request and returns a normalized response.
    Complete(ctx context.Context, request ChatRequest) (ChatResponse, error)

    // Stream sends chunks to emit until the response ends or ctx is canceled.
    // An error from emit, such as a disconnected client, stops the stream.
    Stream(ctx context.Context, request ChatRequest, emit func(ChatChunk) error) error
}

// Router resolves a model alias and executes the request with resilience policies.
type Router interface {
    Complete(ctx context.Context, request ChatRequest) (RoutedResponse, error)
    Stream(ctx context.Context, request ChatRequest, emit func(ChatChunk) error) error
}

// Cache stores responses for a limited time.
type Cache interface {
    // Get returns found=false on a miss; an error means the backing store failed.
    Get(ctx context.Context, key string) (response ChatResponse, found bool, err error)
    Set(ctx context.Context, key string, response ChatResponse, timeToLive time.Duration) error
}

// Redactor removes supported sensitive values before text leaves the trust boundary.
type Redactor interface {
    // Redact returns new messages without modifying the caller's input.
    Redact(ctx context.Context, messages []Message) (RedactionResult, error)
}

// BudgetStore reserves and records tenant usage atomically.
type BudgetStore interface {
    Reserve(ctx context.Context, tenantID string, estimate Usage) (Reservation, error)
    Settle(ctx context.Context, reservationID string, actual Usage) error
    Release(ctx context.Context, reservationID string) error
}
```

Adapters will return a typed provider error containing the provider name, HTTP status, whether the failure is retryable, and any `Retry-After` duration. The router will use `errors.As` to inspect it rather than parsing error text.

Streaming will use callbacks so that the adapter does not own an unbounded channel. The callback also applies backpressure naturally when the client reads slowly.

## Data model

### Tenant

| Field | Type | Notes |
| --- | --- | --- |
| `id` | string | Stable identifier, for example `support-team` |
| `name` | string | Human-readable name |
| `allowed_models` | list of strings | Model aliases the tenant may call |
| `rate_limit.requests_per_second` | number | Token-bucket refill rate |
| `rate_limit.burst` | integer | Maximum bucket size |
| `cache_enabled` | boolean | Whether this tenant allows response caching |
| `budget` | object | Budget definition below |

### Virtual key

| Field | Type | Notes |
| --- | --- | --- |
| `id` | string | Non-secret identifier used to revoke or audit a key |
| `tenant_id` | string | Owning tenant |
| `secret_sha256` | string | SHA-256 hash of a randomly generated high-entropy key; the raw key is shown only when created |
| `created_at` | timestamp | Creation time in UTC |
| `expires_at` | timestamp | Optional expiry |
| `revoked` | boolean | Whether the key is disabled |

### Budget

| Field | Type | Notes |
| --- | --- | --- |
| `tenant_id` | string | Owner of the budget |
| `period` | string | Proposed default: UTC calendar month |
| `token_limit` | integer | Maximum input and output tokens in the period |
| `cost_limit_micro_usd` | integer | USD limit stored in millionths of a dollar to avoid floating-point accumulation errors |
| `soft_alert_percent` | integer | Usage percentage that emits a warning |
| `consumed_tokens`, `consumed_micro_usd` | integers | Settled usage |
| `reserved_tokens`, `reserved_micro_usd` | integers | Capacity held by in-flight requests |
| `pricing_version` | string | Version of the price table used to calculate cost |

Tenants and virtual keys will be loaded from a mounted configuration file. Budget counters will live in Redis and use atomic scripts. Settlement will be idempotent by reservation ID. Reservations will expire after the maximum request duration plus a safety margin, so a crashed process cannot hold capacity forever.

### Cache entry

The cache key will be a SHA-256 hash of a canonical JSON representation containing:

- cache schema version;
- tenant ID;
- requested model alias and the resolved routing configuration version;
- redacted messages;
- generation parameters such as temperature, maximum output tokens, and stop sequences.

Whitespace is preserved because changing whitespace can change a model's answer. Each entry contains the normalized response, the provider that served it, and an expiry time. Streaming requests and failed responses will not be cached initially.

## Failure modes

| Failure | Detection | System behavior | Recovery |
| --- | --- | --- | --- |
| Invalid startup configuration | Validation at startup | Process exits with a message naming the invalid settings | Operator fixes configuration and restarts |
| Invalid client request | API validation | Return 400; do not call a provider | Client corrects the request |
| Provider returns 429 | HTTP status | Retry after backoff if time allows; otherwise try the next provider | Provider rate limit resets |
| Provider timeout or 5xx | Deadline or HTTP status | Limited retry, then fallback; count as a circuit-breaker failure | Circuit moves to half-open after a cooldown |
| Gateway's provider credential is rejected | Provider returns 401 or 403 | Do not retry that provider; log an operator warning without the key. Fallback is allowed only if the route explicitly permits it | Operator rotates the credential |
| All providers fail or have open circuits | Router exhausts the chain | Return 503 or 504 and settle any billable attempts | Client retries later |
| Stream fails after the first chunk | Read error or timeout | Send an SSE error event and close; do not fall back | Client starts a new request |
| Client disconnects | Request context canceled | Cancel the provider call and settle known usage | None needed |
| Redis unavailable for cache | Cache operation error or timeout | Use the bounded local LRU cache and log a warning | Resume Redis use when it responds |
| Redis unavailable for hard budgets | Reservation error | Reject requests with 503 rather than allow untracked spending | Resume when Redis is available |
| Budget or rate limit exceeded | Atomic check fails | Return 429 with `Retry-After` where applicable | Wait for refill or the next budget period |
| Redaction fails | Redactor returns an error | Reject the request; never forward the original prompt | Operator investigates |
| Trace exporter unavailable | Export error | Drop telemetry from a bounded queue and continue serving | Exporter reconnects; dropped spans are counted |
| Server shutdown | SIGINT or SIGTERM | Mark readiness as failing, wait briefly for load balancers, then drain requests until the grace period ends | Orchestrator starts another instance |

The liveness endpoint never depends on Redis or model providers, because restarting the gateway cannot repair those services.

## Security model

Trust boundaries are between the client and the gateway, between the gateway and external providers, and between the gateway and its telemetry and storage systems.

- **Client authentication.** Applications receive virtual keys and never receive provider keys. Keys are generated with `crypto/rand`, stored as hashes, and compared using constant-time comparison.
- **Authorization.** Each tenant has an allowlist of models. Provider destination URLs come only from operator configuration, which prevents clients from directing the gateway to arbitrary hosts.
- **Redaction.** Redaction runs before caching, provider calls, and any optional content export. Initial detectors cover emails, phone numbers, payment card numbers (checked with the Luhn algorithm), Indian Permanent Account Number (PAN) identifiers, and common API key formats. Redaction is best effort.
- **Secrets.** Provider keys are injected from the environment or a secret manager. They are excluded from YAML files committed to source control.
- **Transport.** Operator deployments should terminate TLS at an ingress or load balancer. Connections to providers always verify TLS certificates. Redis should be reachable only on a private network, with authentication and TLS where supported.
- **Data minimization.** Logs, traces, and metrics exclude prompts, completions, authorization headers, and raw virtual keys. Cache entries may still contain sensitive business text, so they have short expiry times and Redis access is restricted.
- **Operational endpoints.** `GET /healthz` and `GET /readyz` remain unauthenticated for probes and return no sensitive details. `GET /metrics` should be exposed on a separate internal listener or restricted by the network.
- **Abuse limits.** The current server bounds headers and connection time. Later releases will bound request bodies and concurrent requests.

v0.0.1 has no authentication and serves only health endpoints.

## Observability plan

JSON access logs and request IDs exist now. Traces and metrics are planned for v1.0.0.

### Spans

| Span | Purpose |
| --- | --- |
| `gateway.request` | Root server span for the incoming request |
| `gateway.authenticate` | Virtual key lookup |
| `gateway.rate_limit` | Rate-limit decision |
| `gateway.budget.reserve` | Budget reservation |
| `gateway.redact` | Redaction; records counts by category only |
| `gateway.cache.get` | Cache lookup; records hit or miss |
| `gateway.cache.set` | Cache write |
| `gateway.route` | Alias resolution and provider selection |
| `gateway.provider.attempt` | One provider call; records provider, model, attempt number, and outcome |
| `gateway.budget.settle` | Final usage accounting |

The gateway will accept and propagate W3C `traceparent` headers. Fallback and circuit-breaker transitions will be recorded as span events.

### Metrics

| Metric | Type | Labels |
| --- | --- | --- |
| `gateway_http_requests_total` | counter | `route`, `method`, `status_class` |
| `gateway_http_request_duration_seconds` | histogram | `route`, `method`, `status_class` |
| `gateway_provider_request_duration_seconds` | histogram | `provider`, `model`, `outcome` |
| `gateway_provider_time_to_first_token_seconds` | histogram | `provider`, `model` |
| `gateway_tokens_total` | counter | `provider`, `model`, `direction` |
| `gateway_cost_usd_total` | counter | `provider`, `model` |
| `gateway_fallbacks_total` | counter | `from_provider`, `to_provider`, `reason` |
| `gateway_retries_total` | counter | `provider`, `reason` |
| `gateway_circuit_breaker_state` | gauge | `provider` |
| `gateway_cache_requests_total` | counter | `backend`, `result` |
| `gateway_redactions_total` | counter | `category` |
| `gateway_budget_rejections_total` | counter | `limit_type` |
| `gateway_rate_limit_rejections_total` | counter | none |

Metrics use bounded labels. Request IDs and tenant IDs stay in logs and traces; tenant-level billing data comes from the budget store. Suggested alerts are a sustained increase in 5xx responses, a circuit breaker remaining open, repeated budget-store failures, and a tenant approaching its budget.

### Log fields

| Field | Meaning |
| --- | --- |
| `time`, `level`, `msg` | Standard `slog` fields |
| `request_id` | Correlation ID returned in `X-Request-ID` |
| `trace_id`, `span_id` | Active trace identifiers, once tracing is enabled |
| `method`, `route`, `status`, `response_bytes`, `duration_ms` | HTTP access information |
| `tenant_id`, `key_id` | Non-secret identifiers for the caller |
| `provider`, `model`, `attempt`, `outcome` | Provider attempt details |
| `input_tokens`, `output_tokens`, `cost_micro_usd`, `usage_estimated` | Usage and whether it was estimated |
| `cache_result` | `hit`, `miss`, or `bypass` |

Successful health probes are logged at debug level to reduce noise. The optional JSONL evaluation output will be a separate, opt-in stream with a documented schema. It will contain metadata by default; exporting redacted content will require an explicit operator setting.

## Configuration

Settings are read once at startup.

- **v0.0.1:** environment variables only, with defaults defined in `internal/config`. An explicitly empty or invalid value stops startup.
- **From v0.1.0:** `CONFIG_FILE` will point to a YAML file for model aliases, provider order, timeouts, and cache settings. Unknown YAML fields will be rejected.
- **Precedence:** environment variables override YAML, and YAML overrides built-in defaults.
- **Secrets:** YAML refers to secret environment variable names; it does not contain the secret values.

Example of the proposed YAML format, which is not loaded yet:

```yaml
models:
  general:
    - provider: anthropic
      model: configured-claude-model
    - provider: openai
      model: configured-openai-model
    - provider: gemini
      model: configured-gemini-model

providers:
  anthropic:
    api_key_env: ANTHROPIC_API_KEY
    timeout: 30s
  openai:
    api_key_env: OPENAI_API_KEY
    timeout: 30s
  gemini:
    api_key_env: GEMINI_API_KEY
    timeout: 30s

cache:
  enabled: true
  ttl: 5m
  memory_max_entries: 1000
```

Model names in this example are placeholders; the operator fills in the provider's actual model identifiers. Initial releases will require a restart to apply configuration changes.

## Deployment view

```mermaid
flowchart LR
    Apps["Internal applications"] --> Ingress["Ingress or load balancer with TLS"]
    Ingress --> G1["Gateway replica 1"]
    Ingress --> G2["Gateway replica 2"]
    G1 --> SharedRedis[("Shared Redis")]
    G2 --> SharedRedis
    Secrets["Secret manager"] -.-> G1
    Secrets -.-> G2
    G1 --> Providers["External model providers"]
    G2 --> Providers
    G1 --> Collector["Telemetry backends"]
    G2 --> Collector
```

Gateway replicas hold no unique durable state. A single local process can use memory alone. Multiple replicas need Redis for consistent budgets and rate limits.

The local Docker Compose stack will eventually contain the gateway, Redis, Prometheus, Grafana, and Jaeger. The container will run as a non-root user.

On shutdown, the current process marks itself unready and continues serving for up to two seconds, or a quarter of the grace period if that is shorter. It then stops accepting connections and waits for active requests. When the grace period expires, remaining connections are closed. The orchestrator's termination grace period should be longer than `SHUTDOWN_GRACE_PERIOD`.

## Testing strategy

- Unit tests cover configuration, translation, routing, redaction, and accounting.
- HTTP tests use `httptest` and do not contact external services.
- Shared contract tests run the same cases against every provider adapter.
- Redis integration tests use a local Redis container starting in v0.3.0.
- Live provider smoke tests are opt-in and use separate credentials.

## Decisions

| ADR | Decision | Status |
| --- | --- | --- |
| [0001](adr/0001-go-stdlib-and-openai-compatible-api.md) | Use Go, the standard HTTP library, and an OpenAI-compatible API | Accepted |
| [0002](adr/0002-provider-interface-and-mock-first-testing.md) | Use a provider interface and test with a mock first | Accepted |
