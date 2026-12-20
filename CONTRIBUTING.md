# Contributing to ARNOEX

Thanks for helping improve ARNOEX. Please keep changes focused, reproducible and safe to publish.

## Choose the Right Channel

- **Security vulnerability**: do not open a public Issue. Use the private process in [SECURITY.md](SECURITY.md).
- **Bug or functional problem**: open an Issue using the bug report form.
- **Documentation correction**: use the documentation feedback form.
- **Feature proposal**: use the feature request form; describe the problem before the proposed implementation.
- **General usage questions**: not accepted as a separate channel; only submit them when they include a reproducible Bug or a concrete documentation correction.

Search existing Issues before opening a new one. Include the ARNOEX version or commit, environment, minimal reproduction steps, expected behavior, actual behavior and sanitized evidence.

## Privacy and Sensitive Data

Public Issues, Pull Requests and comments are visible to everyone. Never publish:

- API keys, access tokens, cookies, session identifiers or private keys;
- full `config.json` files or unredacted environment dumps;
- SQLite databases, raw traffic captures, customer data or private task archives;
- real internal IP addresses, hostnames, employee or customer information;
- screenshots containing the above information.

Redact logs and screenshots before uploading them. Attachments are optional; a concise text description is often enough.

## Pull Requests

- Keep each PR focused on one problem and link the related Issue when one exists.
- Explain the behavior change, implementation approach and any compatibility impact.
- Preserve existing public APIs unless the change is explicitly coordinated.
- Add or update tests for behavior changes.
- Do not include generated caches, binaries, databases, local logs, editor settings or personal configuration.
- Update documentation and [CHANGELOG.md](CHANGELOG.md) when behavior or public configuration changes.
- Do not remove existing license headers, attribution or third-party notices.

Before submitting, run the checks relevant to the changed files:

```bash
go test ./... -count=1 -timeout 180s
go vet ./...
go mod verify

cd web
npm ci
npm run typecheck
npm run lint
npm test
npm run build:static
```

If a check cannot run on your platform, state which check was skipped and why.

## Third-Party Material and Provenance

If a change ports, adapts or references code, documentation, prompts or protocol samples from another project:

- state the source project, repository URL, version or commit when known;
- state the source license and preserve its notice/license text where required;
- distinguish direct source ports from reimplementations or protocol references;
- do not claim migrated work as original work;
- remove personal paths, credentials, customer data and environment-specific details before submitting.

Update [NOTICE](NOTICE), [THIRD_PARTY_NOTICES/ARTEX-ecosystem.md](THIRD_PARTY_NOTICES/ARTEX-ecosystem.md) and relevant files when adding or changing attribution.

## Credentials and Defaults

Do not add fixed default passwords, API keys or encryption keys to production code. Test fixtures may use clearly fake values, but must not look like live credentials. User-facing workflows must require explicit credentials or generate a random secret at runtime.

## Code of Conduct

By participating, you agree to follow [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md). Report conduct concerns through GitHub's abuse reporting channel: https://github.com/contact/report-abuse. Do not post personal information or another person's private details in public threads.
