# Standard tools

The tools listed in [`StandardAttackTools`](../internal/toolregistry/registry.go) are registered only for the `pentest` task mode. `GET /api/security/tool-capabilities` returns their metadata in the `standard_tools` field.

| name | category | risk_level | required_mode | description |
| --- | --- | --- | --- | --- |
| `waf_probe` | waf-bypass | medium | pentest | bounded WAF request-variant differential probe |
| `ssrf_probe` | ssrf | high | pentest | bounded SSRF target differential probe |
| `http_login_check` | auth | medium | pentest | bounded login credential check with lockout stop |
| `sqli_probe` | injection | high | pentest | bounded SQL error/boolean differential probe |
| `jwt_probe` | auth | high | pentest | bounded JWT variant differential probe |
| `graphql_probe` | api | medium | pentest | read-only GraphQL introspection probe |
| `cors_probe` | cors | medium | pentest | bounded CORS configuration probe |
| `open_redirect_probe` | redirect | medium | pentest | bounded open redirect parameter probe |
| `oauth_probe` | oauth | high | pentest | bounded OAuth authorize redirect_uri probe |
