# CYB / CyberStrikeAI MCP 鉴权

ARNOEX 的 CYB 联动默认面向 CyberStrikeAI 的 MCP 端点（`/mcp`）。

## 两种鉴权模式

### 1. `X-MCP-Token`（CYB 默认）

```text
ARNOEX cyb_auth_type = api_key
ARNOEX cyb_auth_header = X-MCP-Token
请求头: X-MCP-Token: <token>
```

CyberStrikeAI 侧必须开启全局静态凭证访问，否则该请求头不会被接受：

```yaml
mcp:
  auth_header: "X-MCP-Token"
  auth_header_value: "<token>"
  allow_global_access: true
```

### 2. 用户 Bearer 模式

```text
ARNOEX cyb_auth_type = bearer
请求头: Authorization: Bearer <token>
```

CyberStrikeAI 默认使用用户 Bearer Token，不需要 `allow_global_access`。
ARNOEX 保存的显式 `cyb_auth_type=bearer` 会优先于 `mcp_servers` 中
`cyberstrike-ai` 条目的 `X-MCP-Token` 引导值，不再被覆盖为 `api_key`。

## 引导与优先级

1. 已保存 `cyb_auth_type=bearer` → 保持 Bearer；若未保存 CYB token，可从
   `mcp_servers.env.Authorization` 的 `Bearer ...` 作为回退。
2. 已保存 `cyb_auth_type=api_key` → 使用保存的 token 与 header，不被
   `mcp_servers.env` 中的静态 token 覆盖。
3. 未保存显式类型时：`X-MCP-Token` 优先；否则读取
   `mcp_servers.env.Authorization: Bearer ...`；都没有则回退到
   `api_key` + `X-MCP-Token`。

可用 `GET /api/cyb/config`（或 CYB 设置页）查看脱敏配置，通过
`PUT /api/cyb/config` 切换 `auth_type` 并更新 token。
