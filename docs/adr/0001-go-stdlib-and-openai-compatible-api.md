# ADR-0001: Use Go, the standard HTTP library, and an OpenAI-compatible API

- **Status:** Accepted
- **Date:** 2026-12-31
- **Deciders:** Mohit Tambi
- **Related:** [ADR-0002](0002-provider-interface-and-mock-first-testing.md), [Architecture](../ARCHITECTURE.md)

## Context

The gateway needs to handle many concurrent requests, including long-lived streaming responses, and should be simple for another team to deploy inside its own network. Existing applications and SDKs commonly speak the OpenAI chat completions protocol. The project also needs to keep its dependency and maintenance burden small.

## Decision drivers

- Distribute the gateway as a single binary.
- Let existing clients connect by changing their base URL.
- Support cancellation, timeouts, and streaming without custom infrastructure.
- Keep the number of third-party dependencies small.

## Alternatives

### Python web framework

Python has a large AI ecosystem and frameworks such as FastAPI, and LiteLLM shows that a Python LLM gateway is practical. Deployment usually involves more runtime packaging, and the project specifically aims to provide one compiled binary.

### Go with a third-party web framework

Gin, Echo, and similar frameworks offer convenient binding and middleware ecosystems. Go 1.22 and later already support method and path patterns in `net/http`, which covers the small set of routes this gateway needs.

### A custom gateway API

A custom API could expose every provider's features directly. It would require each client to write a new integration and would not work with existing OpenAI SDKs.

### gRPC API

gRPC provides strict contracts and efficient internal communication, but most LLM clients and SDKs use HTTP and JSON.

## Decision

Write the gateway in Go 1.23 or later. Use `net/http` for the server and clients, `encoding/json` for JSON, and `log/slog` for structured logging. Expose an OpenAI-compatible subset of the chat completions API:

- `POST /v1/chat/completions`, with JSON responses and, from v0.2.0, Server-Sent Events;
- `GET /v1/models`;
- operational endpoints for health, readiness, and metrics.

Add third-party libraries only where the standard library does not provide the capability, such as Redis, OpenTelemetry, Prometheus, and YAML parsing.

## Consequences

### Positive

- The service builds into one binary and uses well-known standard library behavior.
- Request cancellation and deadlines pass through `context.Context` to provider calls.
- Existing OpenAI-compatible clients can use the documented text-chat subset.
- The initial server has no external dependencies.

### Negative and risks

- Providers differ in features and error formats, so adapters must reject or clearly document unsupported fields.
- The standard library leaves middleware, such as request IDs and access logs, to the project itself.
- Future dependencies may drop support for Go 1.23. The project will then pin older compatible versions or raise the minimum version in a documented change.

## Implementation and migration

v0.0.1 implements the server and health endpoints. Chat completions arrive in v0.1.0, and streaming in v0.2.0. The API can evolve before v1.0.0; breaking changes will be recorded in the changelog.

## Revisit when

The API needs capabilities that become substantially harder to implement with the standard library, or clients require a second protocol such as gRPC.
