# Standard tool access controls

## Registration and persistence

Each entry in [toolregistry.StandardAttackTools](../internal/toolregistry/registry.go) registers metadata, not permission to run. Its `Name` is the capability key.

At startup, [SeedBuiltinToolCapabilities](../db/tool_capability.go) inserts missing `tool_capabilities` rows in one transaction. Each row takes its key, domain, required mode and note from the registry name, domain, required mode and description. `INSERT OR IGNORE` preserves existing overrides, including `disabled`, across restarts.

## Mounting and filtering

[standardAttackTools](../server/standard_attack_tools.go) returns no standard tools for a nil task or any mode other than `pentest`. Changing a capability does not expand this mount list.

The resolver returned by [seedToolsAndResolver](../server/assembly.go) reads the task mode and capability rows on each resolution. For a known task mode, `disabled` rejects the tool, `pentest` and `shell` require an exact match, and `any` or a missing row imposes no mode restriction. Global enablement and agent bindings are separate checks. Enforcement depends on successful task and policy reads.

## Disable a standard tool

Find the exact `standard_tools[].name` in `GET /api/security/tool-capabilities`. Substitute it for `{key}` in `PUT /api/security/tool-capabilities/{key}`. For an external tool, send:

```json
{"domain":"external","required_mode":"disabled","note":"Disabled pending review"}
```

The [API handler](../server/tool_capabilities.go) validates the mode and saves the row by key. Repeat the GET and verify that the matching entry reports `required_mode: "disabled"` and `effective_enabled: false`. The registry default remains unchanged.
