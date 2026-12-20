## Summary

Describe the change and link the related Issue when applicable.

## Scope

- [ ] This PR is focused on one problem.
- [ ] Compatibility impact is described.
- [ ] Documentation and `CHANGELOG.md` are updated when behavior or configuration changes.

## Privacy and Publication Check

- [ ] No API keys, access tokens, cookies, private keys or live credentials are included.
- [ ] No personal paths, usernames, real internal addresses or customer data are included.
- [ ] Logs, screenshots and configuration examples are redacted.
- [ ] No SQLite databases, raw traffic captures or private task archives are included.
- [ ] Attachments are optional and contain only information needed to reproduce the issue.

## Third-Party Material

- [ ] Any ported, adapted or referenced code/documentation states its source project, version or commit when known, and license.
- [ ] Direct source ports are distinguished from reimplementations or protocol references.
- [ ] `NOTICE` and `THIRD_PARTY_NOTICES/ARTEX-ecosystem.md` are updated when attribution changes.
- [ ] Existing license headers and notices are preserved.

## Tests

- [ ] `go test ./... -count=1 -timeout 180s`
- [ ] `go vet ./...` and `go mod verify`
- [ ] `npm run typecheck`
- [ ] `npm run lint`
- [ ] `npm test`
- [ ] `npm run build:static`
- [ ] Manually verified the affected workflow

If a check was not run, explain why.

## Notes

Add rollout, rollback or compatibility notes if needed.
