# Security Policy

## Supported Versions

| Version | Supported |
| --- | --- |
| `v1.2.x` | Yes |
| `< v1.2.0` | No |

Security fixes are applied to the current `main` branch and the latest published release.

## Reporting a Vulnerability

Do **not** report vulnerabilities, proof-of-concept details, credentials or customer data in public Issues, Pull Requests, Discussions or screenshots.

Use GitHub's private vulnerability reporting for this repository:

https://github.com/Arnoedxd/Arnoex/security/advisories/new

GitHub requires sign-in to open a private advisory. If that entry point is unavailable, contact the maintainer privately through the contact method listed on the maintainer's GitHub profile; do not post exploit details in a public repository channel.

This policy covers vulnerabilities in the ARNOEX source code, default configuration, packaging, update flow and documentation in this repository. Reports about third-party forks, upstream ARTEX forks, third-party services or infrastructure operated by someone else should be sent to their respective maintainers.

## What to Include

- affected ARNOEX version or commit;
- affected component, file or endpoint;
- environment details relevant to reproduction (OS, Go/Node versions, database mode);
- minimal reproduction steps or a small proof of concept;
- expected and actual behavior;
- sanitized logs or screenshots when needed;
- impact and any conditions that make the issue exploitable.

Never include real API keys, access tokens, cookies, private keys, full configuration files, SQLite databases, raw customer traffic, customer personal data or real internal addresses. Replace secrets with clearly marked placeholders and redact personal information from screenshots and logs.

## Response

Maintainers will review reports on a best-effort basis and may ask for clarifying information through the private advisory. No fixed response or remediation deadline is promised. Please allow time for triage and a coordinated fix before public disclosure. Credit can be included in the advisory or release notes when requested.

## Scope

The following are generally out of scope unless they demonstrate a concrete vulnerability in ARNOEX itself:

- findings that require access to an unrelated third-party system;
- social engineering or physical attacks;
- denial-of-service through unrealistic resource exhaustion;
- missing hardening headers without a demonstrated impact;
- automated scanner output without a reproducible issue.

If a real credential was exposed, revoke or rotate it immediately before doing anything else. Do not send the live credential to the maintainer.
