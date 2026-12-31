# Instructions for AI coding agents

go-llm-gateway is a self-hosted, OpenAI-compatible LLM gateway in Go. At v0.0.1 it is a planning scaffold: the HTTP server, health endpoints, configuration, and graceful shutdown work, while provider integrations and other gateway features are planned.

Any AI coding agent working in this repository must read this file before starting a task. All paths below are relative to the repository root. Start with [README.md](README.md), [docs/PLANNING.md](docs/PLANNING.md), and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

The conventions in this repository come from [principal-engineering-kit](https://github.com/mohittambi/principal-engineering-kit).

## Rules

Follow these rules in every task:

1. [`rules/01-principal-code-craft.md`](rules/01-principal-code-craft.md): readable code, naming, comments, and error handling.
2. [`rules/02-architecture-and-reliability.md`](rules/02-architecture-and-reliability.md): architecture, resilience, observability, and security.
3. [`rules/03-git-versioning-and-prs.md`](rules/03-git-versioning-and-prs.md): branches, commits, versioning, and pull requests.
4. [`rules/04-docs-and-benchmarks.md`](rules/04-docs-and-benchmarks.md): documentation, architecture decision records, and benchmarks.

Also check each rule's `Applies to:` line, and follow any additional project-specific rules in `rules/` whose scope matches the task.

## Workflows

Before starting one of these tasks, read and follow its skill:

| Task | Skill |
| --- | --- |
| Start a new project | [`skills/repo-bootstrap/SKILL.md`](skills/repo-bootstrap/SKILL.md) |
| Prepare a pull request | [`skills/pr-authoring/SKILL.md`](skills/pr-authoring/SKILL.md) |
| Prepare or publish a release | [`skills/release-versioning/SKILL.md`](skills/release-versioning/SKILL.md) |
| Write an article from a pull request | [`skills/medium-article-from-pr/SKILL.md`](skills/medium-article-from-pr/SKILL.md) |

## Roles

Adopt the matching role specification yourself, or pass it to a separate agent if your environment supports delegating work:

| Activity | Role |
| --- | --- |
| Planning and design | [`agents/architect.md`](agents/architect.md) |
| Implementation | [`agents/implementer.md`](agents/implementer.md) |
| Review | [`agents/reviewer.md`](agents/reviewer.md) (read-only; do not modify files) |
| Documentation | [`agents/tech-writer.md`](agents/tech-writer.md) |

## Working in this repository

- Read the project's README and existing architecture documents before changing code. Run the build, lint, and test commands defined by the project.
- Use the templates in `.github/` and `docs/` when writing pull requests, issues, and design documents.
- Report what changed and how you verified it. Do not publish releases, change repository visibility, or take other externally visible actions unless the user has asked you to.

## Project-specific instructions

- Format Go code with `gofmt`. Run `make lint`, `make test`, and `make build` before finishing a code change.
- The current code uses only the Go standard library. Add dependencies only when the milestone requires them, and keep compatibility with Go 1.23.
- Never commit provider keys, virtual keys, or real prompts. Use fictitious values in tests and examples.
- Keep planned features clearly marked as planned. Do not report benchmark results that have not been measured.
