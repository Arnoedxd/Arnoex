# ARNOEX v1.2.0 更新详情与对比说明

## 基线说明

- 对比基线：公开 GitHub 仓库旧版源码（复核快照 `42721a5`，README 标注 `v0.1`）。
- 当前版本：ARNOEX `v1.2.0`（GitHub tag `v1.2.0`；发布资产见 Releases）。
- 仓库：`https://github.com/Arnoedxd/Arnoex`
- 上游归属：
  - 原始项目：`Autumn-27/ARTEX`（`v0.3.15` / `e6ec569`）
  - 维护基线：`jaykwok/ARTEX`
  - 当前衍生仓库：`Arnoedxd/Arnoex`

> 本文分为两部分：更新日志摘要，以及详细技术对比与功能说明。

---

## 一、更新日志摘要

### ARNOEX v1.2.0 更新日志摘要

本次更新在旧版开源基线上补齐了任务模式隔离、外部攻击面验证、审计溯源、CYB 鉴权、自动更新与一系列稳定性修复，并强化了无限制任务域的内网与后渗透工作流。

#### 1. 内网渗透、横向与持久化能力域增强（无限制任务模式）

- 优化无限制任务（`shell` 模式）的任务提示与能力编排，允许在授权范围内执行内网侦察、后渗透、横向移动、隧道/代理、域与凭据复用、持久化与提权等能力域。
- 完善 WebShell 工作台：
  - 支持 PHP / JSP / ASP / ASPX 多类预设；
  - 支持 `raw` / `base64` / `gzinflate` / `xor` / `behinder` / `cmd` 等协议；
  - 支持生成、登记、上传、测试、执行、模板管理与记录管理；
  - 载荷压缩编码保存，不落盘明文；
  - 生成 `xor` / `behinder` 壳必须显式提供密钥，移除固定默认密钥；所有预设都必须显式提供密码/参数名，不再回退固定默认凭据。
- 提供交互式 PTY Shell 工具链：`shell_open` / `shell_send` / `shell_read` / `shell_list` / `shell_close`，用于 SSH、msfconsole、数据库客户端、反弹 Shell 等需要持续交互的场景。
- 强化任务模式隔离：内网、WebShell、隧道、横向相关工具与提示词只在无限制任务域开放；常规外部任务不会挂载这些能力。
- 通过出口节流配置（`off` / `quiet` / `balanced` / `aggressive`）提供低噪声请求节奏控制，便于在授权演练中减少无意义的并发和封禁风险。

#### 2. 外部攻击面增强（常规 pentest 模式）

- 新增 9 个标准外部攻击面验证探针：
  - `waf_probe`：WAF 请求变形与拦截信号差分；
  - `ssrf_probe`：受限 SSRF 目标差分；
  - `http_login_check`：有界登录验证；
  - `sqli_probe`：SQL 注入错误/布尔差分；
  - `jwt_probe`：JWT 常见签名与声明篡改变体；
  - `graphql_probe`：GraphQL introspection 只读探测；
  - `cors_probe`：CORS 配置与 credentials 组合检测；
  - `open_redirect_probe`：开放重定向参数探测；
  - `oauth_probe`：OAuth `redirect_uri` 配置探测。
- 所有标准探针统一输出 `risk_summary`：
  - `signal`
  - `suggested_severity`
  - `reasons`
  - `manual_review_required`
  - `next_action`
- 常规任务提示词动态生成标准工具列表，并与报告 Agent 共享 `risk_summary` 复核纪律，避免把单一信号误判为已确认漏洞。

#### 3. 工具能力治理

- 新增工具能力注册表 `tool_capabilities`：
  - `required_mode` 支持 `any` / `pentest` / `shell` / `disabled`；
  - 支持通过 API 覆写 MCP/自定义工具的可用模式；
  - 禁用工具对所有任务隐藏；
  - 服务端最终 ToolResolve 再次过滤，防止绕过提示词或注入路径。
- 新增任务模式策略快照 `task_policy_snapshots`，记录任务创建时的模式和内网/后渗透/持久化/隧道横向能力域状态；任务模式创建后不可原地修改。

#### 4. 审计、溯源与可验证导出

- 新增 SHA-256 全局审计事件链，覆盖任务创建、工具调用、审批、漏洞登记、复测、报告更新、恢复、检查点和鉴权能力更新等事件。
- 新增 HMAC 签名检查点与验签机制。
- 新增任务级和全局级审计查询接口，支持：
  - 游标分页；
  - 事件类型/工具/actor/status 精确过滤；
  - 时间范围过滤；
  - 任务审计 CSV 与全局审计 CSV 导出。
- 新增全账本 JSON/ZIP 导出、`SHA256SUMS`、`verify.ps1` / `verify.sh` 离线校验脚本和独立校验器。
- 新增审计溯源页面与任务详情内嵌审计标签，支持事件、全局事件、检查点、工具日志、模式与能力管理，并支持筛选条件 URL 同步和刷新恢复。

#### 5. CYB / CyberStrikeAI 集成

- 修复 CYB MCP 鉴权覆盖逻辑：
  - 已保存 `auth_type=bearer` 时优先使用 `Authorization: Bearer <token>`；
  - 已保存 `api_key` token/header 不被 MCP bootstrap 覆盖；
  - 未显式设置时支持从 `mcp_servers.env.Authorization: Bearer ...` 回退；
  - 默认仍支持 `X-MCP-Token` 静态模式。
- 明确两种部署模式：
  - `X-MCP-Token`：CyberStrikeAI 需开启 `allow_global_access: true`；
  - Bearer：使用 CyberStrikeAI 默认用户 Bearer Token，不需要全局访问开关。

#### 6. 自动更新

- 重新启用内置自动更新，发布源固定为 `Arnoedxd/Arnoex`。
- 恢复更新检查、应用、回滚、进度流接口与前端提示。
- 保留 HTTPS 限制、GitHub 域名白名单、Release 资产 SHA-256 校验、暂存文件启动冒烟和失败回滚。
- 通过 `start.bat` / `start.sh` 守护脚本确保更新退出码 `75` 后自动重新拉起并完成换装。

#### 7. 品牌、配置与稳定性

- 对外展示统一为 ARNOEX，入口、二进制、数据库、脚本、环境变量和前端标题统一命名。
- 当前 Go module 路径与仓库一致：`github.com/Arnoedxd/Arnoex`。
- 修复 finding 身份迁移中误删 `finding_seq:ARNOEX` 的问题。
- 修复检查点导出/验签只读取前 200 条的问题，改为按上限分页遍历。
- 修复 Windows 下 `purge` 统计零耗时记录问题。
- 统一前端包版本为 `1.2.0`。

#### 8. 验证范围摘要

- Go 源码包构建、测试与 `go vet` 通过；
- 前端类型检查与 25 项单元测试通过；
- 隔离浏览器 E2E 覆盖审计页面、检查点、筛选同步、CSV 下载、能力管理和更新界面相关链路；
- 未把真实第三方系统、真实生产凭据或杀毒软件环境作为本版本验证结论的一部分。

---

## 二、详细技术对比与功能说明

### 2.1 旧版基线的主要特征

公开 GitHub 旧版快照的主要定位是基础 ARNOEX/ARTEX 平台：

- 任务、探索图、资产与流量基础模型；
- 基础 Web/API 启发式测试能力；
- Agent 与工具调用；
- 任务/报告/漏洞基础流程；
- 基础 CYB 概览集成；
- 不包含本轮新增的统一标准探针注册表、可验证审计链、检查点、独立离线校验器、全量溯源 UI 和显式任务策略快照体系。

### 2.2 内网与后渗透能力域的实现方式

当前版本对“内网渗透/横向/持久化”的增强，不是简单增加一个名为“横向扫描”的单点工具，而是通过以下组合实现：

1. **任务模式隔离**
   - `pentest`：只面向授权外部 Web/API/网络资产，不挂载内网/WebShell/隧道能力。
   - `shell`：无限制任务域，允许在任务目标与授权范围内使用内网侦察、后渗透、WebShell、反弹 Shell、隧道、横向、域与凭据复用、持久化、提权等能力。

2. **专用 WebShell 工作台工具**
   - `webshell_templates`：查看预设和模板；
   - `webshell_generate`：生成 PHP/JSP/ASP/ASPX 载荷；
   - `webshell_upload`：上传生成的载荷或本地文件；
   - `webshell_register`：登记已有连接；
   - `webshell_list` / `webshell_test` / `webshell_exec` / `webshell_delete`：管理、测试和执行；
   - 支持 `raw` / `base64` / `gzinflate` / `xor` / `behinder` / `cmd` 六类协议；
   - `xor` / `behinder` 生成必须显式提供 16 字节密钥，不内置固定默认密钥；
   - payload 压缩编码后保存在数据库记录中，减少明文文件落地。

3. **交互式 PTY Shell**
   - `shell_open` / `shell_send` / `shell_read` / `shell_list` / `shell_close`；
   - 适用于 SSH 登录、msfconsole、数据库 REPL、反弹 Shell 等需要持续交互的会话。

4. **通用命令执行与后渗透编排**
   - 无限制任务可使用 Bash/Python 及外部工具链执行内网侦察、隧道建立、横向移动、凭据复用和持久化操作；
   - 服务端在最终工具解析点按任务模式过滤，避免普通任务误挂载内网能力；
   - 审计链记录工具调用和关键操作，便于回溯。

5. **低噪声请求控制**
   - `egress` 节流器支持 profile：
     - `off`：直通；
     - `quiet`：低频、低并发；
     - `balanced`：中等速率；
     - `aggressive`：更高速率；
   - 支持每主机令牌桶、抖动、并发上限和 429/503 `Retry-After` 退避；
   - 只作用于授权目标请求，不改变任务授权边界。

### 2.3 外部攻击面工具对比

| 工具 | 实现能力 | 关键限制 |
|---|---|---|
| `waf_probe` | 基线 + 编码/大小写/注释/headers/JSON 变体差分 | 单 URL、请求次数有上限 |
| `ssrf_probe` | 回环/元数据/私网候选目标差分 | 受限目标、`max_targets` 上限 |
| `http_login_check` | 最多 5 组凭据，form/json，成功/锁定熔断 | 不回显密码 |
| `sqli_probe` | 错误/布尔差分，query/form/json/json_path/cookie/header | 最多 8 个探针，不自动提取数据 |
| `jwt_probe` | alg=none、空签名、签名翻转、kid、jku、claim 篡改 | 不回显 token 原文 |
| `graphql_probe` | `__typename` + `__schema` 只读 introspection | 不执行 mutation |
| `cors_probe` | GET + OPTIONS 预检，Origin 反射/通配符/credentials | 不跟随重定向 |
| `open_redirect_probe` | 基线、绝对 URL、协议相对、URL 编码变体 | 不跟随重定向 |
| `oauth_probe` | direct / query `redirect_uri` 探测 | 不跟随重定向 |

所有探针均返回统一 `risk_summary`，并通过 `toolregistry` 注册表驱动：

- 挂载顺序；
- 能力种子；
- 提示词工具列表；
- 前端能力展示；
- 测试清单。

### 2.4 审计链与检查点

#### 审计事件链

新增 `audit_events` 表：

```text
id
ts
task_id
task_mode
event_type
actor
intent_id
run_id
tool_call_id
tool_name
status
payload_json
payload_sha256
prev_hash
event_hash
```

特性：

- 事件追加写；
- `payload_sha256`、`prev_hash`、`event_hash` 形成哈希链；
- `POST /api/audit/verify` 校验完整链；
- 校验结果写入 `audit.chain.verified`。

#### 签名检查点

新增 `audit_checkpoints` 表：

```text
id
ts
last_event_id
event_count
head_hash
key_id
version
signature
```

特性：

- 独立 HMAC 密钥（`audit.key`）；
- 创建前校验当前审计链；
- 验签检查签名、事件计数和链头锚点；
- 验签结果写入 `audit.checkpoints.verified`；
- 检查点列表支持 `after` / `limit` / `since` / `until`；
- 导出/验签按上限分页遍历：
  - 全账本导出最多 10,000 个检查点；
  - 验签最多 50,000 个检查点；
  - 超过上限报错。

### 2.5 API 与导出

任务级：

```text
GET /api/tasks/{id}/audit
GET /api/tasks/{id}/audit.csv
GET /api/tasks/{id}/trace
GET /api/tasks/{id}/export
GET /api/tasks/{id}/policy
```

全局：

```text
GET  /api/audit/events
GET  /api/audit/events.csv
GET  /api/audit/export
GET  /api/audit/export.zip
POST /api/audit/verify
POST /api/audit/checkpoint
GET  /api/audit/checkpoints
POST /api/audit/checkpoints/verify
```

过滤参数：

```text
after
limit
task_id
event_type
tool
actor
status
since
until
```

CSV：

- 15 列：id、ts、task_id、task_mode、event_type、actor、intent_id、run_id、tool_call_id、tool_name、status、payload_sha256、prev_hash、event_hash、payload_json；
- UTF-8；
- 单次最多 10,000 行；
- 支持任务级与全局级过滤。

ZIP：

```text
audit-export.json
README.txt
verify.ps1
verify.sh
SHA256SUMS
```

独立校验器：

```text
internal/auditverify
cmd/arnoex-verify
```

支持 JSON/ZIP 直接校验、SHA256SUMS 成员覆盖检查、哈希链检查、检查点签名检查和可选 HMAC 密钥。

### 2.6 前端审计界面

新增 `/system/trace` 页面及任务详情内嵌审计 Tab：

- 审计事件；
- 全局事件；
- 工具日志；
- 检查点；
- 模式与能力；
- 事件文本/时间/类型筛选；
- 全局事件文本与 `event_type` / `actor` / `status` 精确筛选；
- 检查点文本与时间筛选；
- 加载更多分页；
- 任务事件 CSV 与全局事件 CSV 导出；
- 链校验、检查点创建与验签；
- URL 筛选同步与刷新恢复。

### 2.7 CYB 鉴权优先级

```text
1. 显式 auth_type=bearer
   → Authorization: Bearer <token>
   → 不被 mcp_servers.env.X-MCP-Token 覆盖

2. 显式 auth_type=api_key
   → 使用保存的 token/header
   → 不被 MCP bootstrap 覆盖

3. 未显式设置
   → X-MCP-Token 优先
   → 其次 Authorization: Bearer ...
   → 否则回退 api_key + X-MCP-Token
```

### 2.8 自动更新流程

```text
GET /api/update/check
  → 获取 Arnoedxd/Arnoex 最新 Release
  → 比较当前正式版本

POST /api/update/apply
  → 下载当前平台资产
  → 校验 SHA256SUMS
  → 暂存 arnoex.new
  → 进程退出码 75

start.bat / start.sh
  → 自动重新拉起
  → selfupdate.Bootstrap()
  → 校验 + 冒烟 + 换装
  → 成功确认 / 失败回滚 arnoex.old
```

### 2.9 参考项目与实现说明

- 更早一批能力参考/移植自：
  - `BaaRai/ARTEX`：目标闸门、出口节流；
  - `wufufu770/reArtex`：秘密路径保护；
  - `chu0119/Pojun`：证据分级、确定性回归、无增量自动收尾、小程序技能；
  - `Maplisky/qisha` / `ToMmy9-9/artex-ld` / `AntiFox-AI/antifox` / `200210xsb/artex-full`：部分技能；
  - `mmparko/dsh-purge` / `wutao1752036681/dsh-purge-community` / `xqpsec/dsh-jailbreak`：提示词注入与拒绝处理思路；
  - `AntSword` / `Behinder` / `Godzilla` / `tennc/webshell`：WebShell 协议兼容性参考。
- 本轮新增的任务模式隔离、9 个标准探针、工具注册表、审计链、检查点、导出校验器、溯源 UI、CYB 鉴权修复、自动更新恢复与默认凭据移除，主要是在当前代码库上本地新增实现，不是从其他 ARTEX fork 直接复制。

### 2.10 当前已知边界

1. 标准外部探针只对常规任务挂载，不提供内网/后渗透能力。
2. 内网/后渗透/横向/持久化能力属于无限制任务域，必须由任务目标与授权范围约束。
3. 探针输出是候选信号和复核建议，不自动把全部信号当作已确认漏洞。
4. 审计 CSV 单次最多 10,000 行；全账本检查点导出/验签有明确上限。
5. 自动更新依赖守护脚本；直接运行二进制时进程退出后不会被自动拉起。
6. 未包含真实第三方系统、真实生产凭据或杀毒软件环境的验证结论。

---

## 相关文档

- [README](README.md)：项目定位、安装、更新和社区入口；
- [NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES/ARTEX-ecosystem.md](THIRD_PARTY_NOTICES/ARTEX-ecosystem.md)：第三方来源、移植与参考边界；
- [SECURITY.md](SECURITY.md)：安全漏洞私密报告流程；
- [CONTRIBUTING.md](CONTRIBUTING.md)：贡献流程、隐私检查与第三方材料要求。
