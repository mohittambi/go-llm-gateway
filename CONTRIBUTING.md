# Contributing to go-llm-gateway

Thanks for helping with this project. Bug reports, documentation fixes, tests, and code changes are all welcome. By participating, you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).

For a large change, open an issue first so we can agree on the approach. The planned work is listed in [docs/PLANNING.md](docs/PLANNING.md). Report security problems privately as described in [SECURITY.md](SECURITY.md).

## Development setup

Install Go 1.23 or later, Git, and Make. The race detector also requires a C compiler, such as GCC or Clang. No provider API key is required.

```bash
git clone https://github.com/mohittambi/go-llm-gateway.git
cd go-llm-gateway
make run
```

In another terminal, check that the server responds:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

Install the linter once, and make sure your Go binary directory (`bin` inside the directory printed by `go env GOPATH`, or `GOBIN` if set) is on your `PATH`:

```bash
make tools
```

Before opening a pull request, run:

```bash
make fmt
make tidy
make lint
make test
make build
```

If you add a Go dependency, commit both `go.mod` and `go.sum`, and enable module caching in [the CI workflow](.github/workflows/ci.yml).

## Branches

Create a branch from an up-to-date `main`. Use the form `type/short-kebab-summary`, for example:

- `feat/mock-provider`
- `fix/42-readiness-check`
- `docs/quickstart`

Allowed types are `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `ci`, `build`, and `chore`. Use `release/vX.Y.Z` for release preparation.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/):

```text
feat(provider): add deterministic mock responses
fix(config): reject negative shutdown duration
docs(readme): clarify local configuration
```

Keep the subject line within 72 characters. Mark breaking changes with `!`, as in `feat(api)!: change error response format`, and explain the migration in the commit body. Use the same format for the pull request title; the PR hygiene workflow checks it.

## Pull requests

- Keep each pull request focused on one change, ideally 200–400 lines of reviewable code.
- Fill in the [pull request template](.github/PULL_REQUEST_TEMPLATE.md). Explain the problem, the design and alternatives, the reading order, failure modes, and verification. Write for a reviewer who has never seen the project.
- Add tests for behavior changes. Use fictitious data in fixtures.
- Update documentation in the same pull request, and add user-visible changes under `[Unreleased]` in [CHANGELOG.md](CHANGELOG.md).
- Write an architecture decision record from [the ADR template](docs/adr/0000-adr-template.md) for a significant design decision.
- Do not publish benchmark numbers unless you measured them using the method in [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

## Using AGENTS.md, rules, skills, and agents

These files come from [principal-engineering-kit](https://github.com/mohittambi/principal-engineering-kit). They apply to people and to AI coding assistants.

1. Start with [AGENTS.md](AGENTS.md), which indexes the conventions.
2. Read the relevant files in [rules/](rules/): code craft, architecture and reliability, Git and pull requests, and documentation.
3. Follow a workflow in [skills/](skills/) when preparing a pull request, a release, or an article.
4. Use a role in [agents/](agents/) to focus on one activity: [architect](agents/architect.md), [implementer](agents/implementer.md), [reviewer](agents/reviewer.md), or [tech writer](agents/tech-writer.md).

If you use an AI assistant, ask it to read `AGENTS.md` before making changes. For example: "Read AGENTS.md and follow the implementer role to add GET /v1/models." A separate review request can ask the assistant to follow the reviewer role without editing files.

You remain responsible for reviewing and testing any change you submit, including changes produced with an AI assistant.

## License

By submitting a contribution, you agree that it is licensed under the [Apache License 2.0](LICENSE), without additional terms.
