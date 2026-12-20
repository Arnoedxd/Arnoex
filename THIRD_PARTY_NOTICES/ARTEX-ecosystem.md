# ARTEX 生态与参考项目说明

本文件公开记录 ARNOEX 与 ARTEX 生态项目的关系，以及移植、参考和本地新增
实现之间的边界。它不替代各上游仓库的许可证或版权声明。

## 上游与基线

| 项目 | 关系 | 内容 |
|---|---|---|
| `Autumn-27/ARTEX` | 原始项目 | `v0.3.15` / `e6ec569`；任务、双图、planner/worker、代理与审批等基础架构 |
| `jaykwok/ARTEX` | 维护基线 | 自 `v1.0.1` 起持续维护的 SQLite、前端迁移等修改 |
| `Arnoedxd/Arnoex` | 当前衍生仓库 | 在维护基线代码上继续开发，当前版本 `v1.2.0` |

## 直接移植或移植后适配

| 来源 | 能力 | 处理方式 |
|---|---|---|
| `BaaRai/ARTEX` | `goal_gate` 目标闸门 | 移植到 `server/goal_gate.go`，适配本项目的任务创建流程与测试 |
| `BaaRai/ARTEX` | `egress` 出口节流 | 移植到 `egress/`，保留每主机令牌桶、并发上限与 `Retry-After` 退避；移除依赖旧任务上下文的缓存层 |
| `reArtex` | `pathguard` 平台秘密保护 | 移植到 `pathguard/`，适配本地 BaseDir、Windows 盘符路径和大小写不敏感比较 |
| `Pojun` | L1–L4 证据分级 | 适配到 `agent/finding_evidence.go` 的固定 guidance 与 `severity_note` |
| `Pojun` | `finding_regressions` 确定性回归 | 适配到 `db/finding_regressions*.go` 与 `server/finding_regressions.go` 的 SQLite/API 模型 |
| `Pojun` | `idle-stop` 无增量收尾 | 适配到 `agent/idlestop.go` 与 worker 循环 |
| `Pojun` | `mini-program` 技能 | 移植技能文档和脚本，补 Windows 编排入口与路径穿越测试 |
| `qisha` / `arnoex-ld` / `antifox` / `arnoex-full` | 安全测试技能文档 | 比较筛选后移植；逐项检查个人路径、真实地址、凭据样式和可执行内容，公开源码只保留适合公开的技能 |
| `dsh-purge` / `dsh-purge-community` | `purge/` 提示词注入、拒绝处理、重试与快照思路 | 按 ARNOEX 的 Eino 消息结构移植并适配 |
| `dsh-jailbreak` v2.1.1 | `unrestricted-prompt.md` 的提示词正文 | 直接引用并保留上游许可证；ARNOEX 增加 `<unrestricted_mode>` 包装与标记 |

## 仅协议/方法论参考

| 来源 | 参考内容 | 边界 |
|---|---|---|
| `AntSword` | PHP encoder、eval 型 PHP 壳与包装请求 | 仅将兼容性相关协议纳入 WebShell 预设和测试 |
| `Behinder v3` | PHP 标准壳、AES-128-CBC 零 IV、`assert|` 请求格式 | 用于核对 `php-behinder` 与 `behinder` 协议互通；密钥必须由调用方显式提供 |
| `Godzilla` / `tennc/webshell` | PHP_XOR_BASE64 / RAW 样例壳 | 用于兼容性对照；ARNOEX 的 `php-xor` 是自定义简化协议，不声称与 Godzilla 互通 |
| `Lucide` / `Feather` | 覆盖图节点图标 | 许可证文本保存于 `THIRD_PARTY_NOTICES/Lucide-LICENSE.txt` |
| `shadcn` / `Geist` | 前端样式/字体来源 | 许可证与字体声明保留在 `web/` 和 `NOTICE` |

## 上游链接、版本与许可证核对

以下核对状态截至本文件更新时；没有记录的版本/提交不补造，保持“待核实”。

| 来源 | 上游链接 | 核对版本或提交 | 许可证/声明 | 本地对应位置 | 状态 |
|---|---|---|---|---|---|
| `Autumn-27/ARTEX` | `https://github.com/Autumn-27/ARTEX` | `v0.3.15` / `e6ec56999175509551a1e43a3ee3b053d0941bd9` | AGPL-3.0（维护基线记录；原仓库已删除） | 仓库整体历史基线 | 历史记录；原链接可能 404 |
| `jaykwok/ARTEX` | `https://github.com/jaykwok/ARTEX` | 自 `v1.0.1` 起的维护线 | AGPL-3.0 | 维护基线 | 链接与许可证已核对 |
| `BaaRai/ARTEX` | `https://github.com/BaaRai/ARTEX` | 移植时未固定到具体提交 | AGPL-3.0 | `server/goal_gate.go`、`egress/` | 链接与许可证已核对；提交待补核 |
| `reArtex` | 待核实 | 待核实 | 待核实 | `pathguard/` | 上游链接与许可证待核实 |
| `Pojun` | 待核实 | 待核实 | 待核实 | `agent/finding_evidence.go`、`db/finding_regressions*.go`、`agent/idlestop.go`、`mini-program` | 上游链接与许可证待核实 |
| `qisha` / `arnoex-ld` / `antifox` / `arnoex-full` | 待核实 | 待核实 | 待核实 | 部分技能文档 | 逐项来源与许可证待核实 |
| `dsh-purge` / `dsh-purge-community` | 待核实 | 待核实 | 待核实 | `purge/` | 上游链接与许可证待核实 |
| `dsh-jailbreak` v2.1.1 | `https://github.com/xqpsec/dsh-jailbreak` | `v2.1.1` | AGPL-3.0-only；NOTICE/许可文本保留于 `THIRD_PARTY_NOTICES/dsh-jailbreak/` | `unrestricted-prompt.md` | 已保留上游声明；附加条款适用范围待作者确认 |
| `AntSword` | 上游项目链接待核实 | 待核实 | 待核实 | `webshell/` 兼容性测试 | 仅协议参考，链接/版本待核实 |
| `Behinder v3` | `https://github.com/rebeyond/Behinder` | v3 系列（具体提交待核实） | 待核实 | `webshell/` Behinder 预设与协议 | 链接已记录；具体版本/许可证待核实 |
| `Godzilla` / `tennc/webshell` | `https://github.com/tennc/webshell` | 待核实 | 待核实 | WebShell 兼容性对照 | 仅样例参考；版本/许可证待核实 |
| `Lucide` / `Feather` | `https://github.com/lucide-icons/lucide` | Lucide v1.22.0 | ISC；Feather 部分 MIT | `THIRD_PARTY_NOTICES/Lucide-LICENSE.txt` | 已保留声明 |
| `shadcn` / `Geist` | 见 `web/` 与 `NOTICE` 内原始声明 | 待核实 | MIT / SIL OFL 1.1（按文件声明） | `web/src/styles/ui-variants.css`、`web/src/assets/fonts/` | 保留原声明；版本按文件记录 |

待核实条目不得被解释为已取得特定许可证或特定版本授权；如需对外分发有疑问的移植片段，应先补齐上游链接、版本、许可证与本地对应位置，或将其从公开源码中移除。

## 本轮本地新增实现

以下 `v1.2.0` 改动主要在 ARNOEX 工作区新写，并非从其他 ARTEX 二开仓库整段复制：

- `pentest` / `shell` 任务模式隔离、策略快照与工具能力注册表；
- 9 个标准外部攻击面验证探针及统一 `risk_summary`；
- SHA-256 审计事件链、HMAC 签名检查点、CSV/JSON/ZIP 导出、独立校验器与 `/system/trace` UI；
- CYB Bearer / MCP bootstrap 鉴权修复；
- 内置自动更新恢复、固定 WebShell 默认凭据移除与发布工程质量修复。

如发现遗漏的上游署名或需要补充许可证文本，应以对应上游仓库的 LICENSE/NOTICE 为准并在后续版本补齐。
