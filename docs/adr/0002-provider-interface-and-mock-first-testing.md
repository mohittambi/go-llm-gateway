# ADR-0002: Use one Provider interface and test with a mock first

- **Status:** Accepted
- **Date:** 2026-12-31
- **Deciders:** Mohit Tambi
- **Related:** [ADR-0001](0001-go-stdlib-and-openai-compatible-api.md), [Benchmarks](../BENCHMARKS.md)

## Context

OpenAI, Anthropic Claude, and Google Gemini use different request bodies, streaming events, and error formats. Calling real providers in every test would make tests slower, non-deterministic, and dependent on paid accounts. External contributors, including those opening pull requests from forks, should be able to run the complete test suite without secrets.

## Decision drivers

- Add or change a provider without changing routing logic.
- Run all default tests and benchmarks locally and in CI at no cost.
- Reproduce rate limits, outages, and interrupted streams reliably.

## Alternatives

### Call provider SDKs directly from HTTP handlers

This is quick for a single provider, but spreads provider-specific behavior through the API and makes fallback harder to test.

### Rely only on recorded responses

Recorded responses are useful for checking translation, but they do not easily simulate timing, cancellation, or a sequence of failures. Recordings can also contain sensitive content if captured carelessly.

### Run tests against live providers

Live tests catch differences that mocks miss. They require secrets, cost money, can hit rate limits, and cannot run safely for untrusted pull requests.

## Decision

Define one `Provider` interface over the gateway's common chat request and response types. Implement adapters for OpenAI, Anthropic, and Gemini, plus a mock provider.

The mock provider is the default for local development. It will simulate deterministic responses, latency, streaming, HTTP 429 responses, and outages. Routing, caching, redaction, and budget tests will use this mock or `httptest` servers.

Run shared contract tests against all adapters. Adapter tests will use fictitious or sanitized fixtures served by `httptest`. Live smoke tests remain optional and explicitly enabled, using a Gemini key from Google AI Studio or OpenAI or Anthropic keys.

## Consequences

### Positive

- Contributors and CI need no API keys.
- Failure paths can be tested repeatedly.
- Benchmarks can isolate gateway overhead by using a predictable mock.
- Adding a provider is limited mainly to a new adapter and its configuration.

### Negative and risks

- A mock can drift from the behavior of a real provider. Contract tests and occasional live smoke tests reduce this risk.
- The common interface must choose a subset of features. Provider-specific features may be unavailable until the interface is extended.
- Results measured with the mock describe gateway overhead, not the latency or quality of real models.

## Implementation and migration

v0.1.0 adds the interface with mock and OpenAI adapters. v0.2.0 adds Anthropic, Gemini, and streaming contract tests. The interface is internal, so it can change without affecting API clients.

## Revisit when

A required feature, such as tool calling or multimodal input, cannot be represented cleanly by the common request and response types.
