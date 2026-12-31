# Security policy

## Reporting a vulnerability

Report suspected vulnerabilities privately by email to **er.mohittambi@gmail.com**. Use the subject line **go-llm-gateway security report**.

Please include:

- the affected version or commit;
- a description of the issue and its impact;
- steps to reproduce, using fictitious data;
- any suggested fix or mitigation, if you have one.

Do not open a public issue, pull request, or discussion containing details of an unfixed vulnerability. Do not include real credentials or personal data in your report.

The maintainer aims to acknowledge reports within five business days and to send updates as the investigation progresses. Once a fix is available, the maintainer will coordinate disclosure with the reporter and publish a security advisory.

## Supported versions

| Version | Supported |
| --- | --- |
| Latest released version | Yes |
| Older versions | No; upgrade to the latest release |

Current releases are early pre-1.0 versions. **v0.0.1 exposes only health and readiness endpoints and has no authentication.** Run it locally. Do not treat any release before v0.4.0 as suitable for prompts containing personal data, because PII redaction and per-tenant authentication are planned for that release.

## Handling secrets

Provider API keys and gateway virtual keys must be supplied through the environment or a secret manager. If you commit a key by accident, revoke and rotate it first, then remove it from the repository.
