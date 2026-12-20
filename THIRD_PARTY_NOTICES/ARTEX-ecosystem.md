# ARTEX 生态与参考项目说明

本文件公开记录 ARNOEX 与 ARTEX 生态项目的关系，以及移植、参考和本地新增实现之间的边界。
核对日期：2026-12-20。它不替代各上游仓库的许可证或版权声明。

## 上游与基线

| 项目 | 关系 | 内容 |
|---|---|---|
| `Autumn-27/ARTEX` | 原始项目 | `v0.3.15` / `e6ec569`；任务、双图、planner/worker、代理与审批等基础架构 |
| `jaykwok/ARTEX` | 维护基线 | 自 `v1.0.1` 起持续维护的 SQLite、前端迁移等修改 |
| `Arnoedxd/Arnoex` | 当前衍生仓库 | 在维护基线代码上继续开发，当前发布版本 `v1.2.0` |

## 直接移植或移植后适配

以下项目均在公开仓库中核对到对应文件或能力，许可证由 GitHub 仓库元数据及许可证原文确认。

| 来源 | 能力 | 本地对应位置 | 处理方式 |
|---|---|---|---|
| `BaaRai/ARTEX` | `goal_gate` 目标闸门 | `server/goal_gate.go` | 源码移植，适配任务创建流程与测试 |
| `BaaRai/ARTEX` | `egress` 出口节流 | `egress/` | 源码移植，保留每主机令牌桶、并发上限与 `Retry-After` 退避；移除依赖旧任务上下文的缓存层 |
| `wufufu770/reArtex` | `pathguard` 平台秘密保护 | `pathguard/` | 源码移植，适配本地 BaseDir、Windows 盘符路径和大小写不敏感比较 |
| `chu0119/Pojun` | L1–L4 证据分级 | `agent/finding_evidence.go` | 适配为固定 guidance 与 `severity_note` |
| `chu0119/Pojun` | `finding_regressions` 确定性回归 | `db/finding_regressions*.go`、`server/finding_regressions.go` | 适配 SQLite/API 模型 |
| `chu0119/Pojun` | `idle-stop` 无增量收尾 | `agent/idlestop.go` | 适配 worker 循环 |
| `chu0119/Pojun` | `mini-program` 技能 | `skills/mini-program/`（本机保留技能目录） | 移植技能文档和脚本，补 Windows 编排入口与路径穿越测试 |
| `Maplisky/qisha` | 安全测试技能文档 | 部分技能文档 | 比较筛选后移植并脱敏 |
| `ToMmy9-9/artex-ld` | 安全测试技能文档 | 部分技能文档 | 比较筛选后移植并脱敏 |
| `AntiFox-AI/antifox` | 安全测试技能文档 | 部分技能文档 | 比较筛选后移植并脱敏 |
| `200210xsb/artex-full` | 安全测试技能文档 | 部分技能文档 | 比较筛选后移植并脱敏 |
| `mmparko/dsh-purge` | 提示词注入/拒绝处理机制参考 | `purge/` | 按 ARNOEX 的 Eino 消息结构移植并适配 |
| `wutao1752036681/dsh-purge-community` | 拒绝重试、Seed Prime、注入位置等实现 | `purge/purge.go` | 移植并适配 |
| `xqpsec/dsh-jailbreak` v2.1.1 | `unrestricted-prompt.md` 的提示词正文 | `unrestricted-prompt.md` | 直接引用 `prompts/engine-v2.md`，保留上游许可与 NOTICE；ARNOEX 增加包装与标记 |

## 仅协议/方法论参考

| 来源 | 参考内容 | 边界 |
|---|---|---|
| `AntSword` | PHP encoder、eval 型 PHP 壳与包装请求 | 仅兼容性相关协议进入 WebShell 预设和测试 |
| `Behinder v3` | PHP 标准壳、AES-128-CBC 零 IV、`assert|` 请求格式 | 用于核对 `php-behinder` 与 `behinder` 协议互通；未复制客户端源码 |
| `Godzilla` / `tennc/webshell` | PHP_XOR_BASE64 / RAW 样例壳 | 用于兼容性对照；ARNOEX 的 `php-xor` 是自定义简化协议，不声称与 Godzilla 互通 |
| `Lucide` / `Feather` | 覆盖图节点图标 | 许可证文本保存于 `THIRD_PARTY_NOTICES/Lucide-LICENSE.txt` |
| `shadcn` / `Geist` | 前端样式/字体来源 | 许可证与字体声明保留在 `web/` 和 `NOTICE` |

## 上游链接、版本与许可证核对

核对方式：GitHub 仓库元数据和许可证文件；表的“核对版本/提交”是 2026-12-20 读取到的公开仓库 HEAD 或已知发布标签，不代表当时实际移植的精确提交（未记录的仍明确标注）。

| 来源 | 上游链接 | 核对版本/提交 | 许可证/声明 | 结论 |
|---|---|---|---|---|
| `Autumn-27/ARTEX` | `https://github.com/Autumn-27/ARTEX` | `v0.3.15` / `e6ec56999175509551a1e43a3ee3b053d0941bd9` | AGPL-3.0（维护基线记录；原仓库已删除） | 历史基线；原链接可能 404，公开 fork 保留同源版本 |
| `jaykwok/ARTEX` | `https://github.com/jaykwok/ARTEX` | HEAD `820ed00c0aeb`（2026-12-14） | AGPL-3.0 | 维护基线，可继续按 AGPL 使用 |
| `BaaRai/ARTEX` | `https://github.com/BaaRai/ARTEX` | HEAD `1c5ddfc12bc8`（2026-12-20）；移植时精确提交未记录 | AGPL-3.0 | `goal_gate`、`egress` 已确认存在并可移植；提交待补核 |
| `wufufu770/reArtex` | `https://github.com/wufufu770/reArtex` | HEAD `4087ff7b1681`（2026-12-12）；`pathguard/pathguard.go` 存在 | AGPL-3.0 | 可移植并保留署名/AGPL |
| `chu0119/Pojun` | `https://github.com/chu0119/Pojun` | HEAD `53d480c98680`（2026-12-20）；`db/finding_regressions.go` 存在 | AGPL-3.0 | 证据分级、回归、idle-stop、技能可移植 |
| `Maplisky/qisha` | `https://github.com/Maplisky/qisha` | HEAD `335daab9d1c3`（2026-11-25）；`skills/src-hunting/SKILL.md` 存在 | AGPL-3.0 | 技能文档可移植并保留署名 |
| `ToMmy9-9/artex-ld` | `https://github.com/ToMmy9-9/artex-ld` | HEAD `7cc160575cd1`（2026-11-25）；`skills/fingerprint-finder/SKILL.md` 存在 | AGPL-3.0 | 技能文档可移植；另有 `shdow-xx/artex-ld` 仓库，但对应技能路径核对命中本仓库 |
| `AntiFox-AI/antifox` | `https://github.com/AntiFox-AI/antifox` | HEAD `83551e82c038`（2026-12-20）；`skills/report-generation/SKILL.md` 存在 | AGPL-3.0 | 技能文档可移植并保留署名 |
| `200210xsb/artex-full` | `https://github.com/200210xsb/artex-full` | HEAD `2ce470adf5ed`（2026-11-30）；`skills/llm-recon/SKILL.md` 存在 | AGPL-3.0 | 技能文档可移植并保留署名 |
| `mmparko/dsh-purge` | `https://github.com/mmparko/dsh-purge` | 公开镜像；标签 `v1.1.71` / commit `5e757260a0be`；本地精确移植提交未记录 | MIT，Copyright (c) 2026 小杨；原文见 `THIRD_PARTY_NOTICES/dsh-purge-LICENSE.txt`；原作者 **小杨（@YuJunZhiXue）**，原仓库 `YuJunZhiXue/dsh-purge` 已不可访问 | MIT 原文已核对；该镜像 README 保留了上游原作者的非盈利/不得转售声明。该声明属于 README 文本，不是 MIT LICENSE 正文；商业化前需向原作者澄清 |
| `wutao1752036681/dsh-purge-community` | `https://github.com/wutao1752036681/dsh-purge-community` | 标签 `v1.1.80` / HEAD `0e2a020df8c2`；`ATTRIBUTION.md` 标注基线 dsh-purge `1.1.71` / commit `6c1d638`（原作者版本）；本地精确移植提交未记录 | MIT，Copyright (c) 2026 小杨；原文见 `THIRD_PARTY_NOTICES/dsh-purge-community-LICENSE.txt`；改动维护者 @wutao1752036681，社区非官方 fork | 该 fork 的 LICENSE 与 ATTRIBUTION 为 MIT + 原作者署名，未另行给出独立商业许可；其 README 转载了上游非盈利声明。是否对 fork 或继续再分发产生额外约束，应与原作者声明区分核实，不能直接推定为所有镜像共同条款 |
| `xqpsec/dsh-jailbreak` v2.1.1 | `https://github.com/xqpsec/dsh-jailbreak` | `v2.1.1`；NOTICE、LICENSE、LICENSE-GATE、LICENSE-COMMERCIAL.md、SCOPE.md 与上游逐字节一致 | AGPL-3.0-only + AGPL-3.0 第 7 条附加署名条款；`lib/gate.js`、`gate.json`、`scope.txt` 为 MIT | 未取得作者书面确认。当前只引用 `prompts/engine-v2.md`、保留全部上游文件与 README 链接、不发行 gate、不声称官方；附加条款对局部提示词引用的适用范围仍待核实，不标记为完全合规 |
| `AntSwordProject/antSword` | `https://github.com/AntSwordProject/antSword` | 公开仓库 | MIT | 仅协议参考；可保留署名后复用 |
| `rebeyond/Behinder` | `https://github.com/rebeyond/Behinder` | 公开仓库 | 未声明开源许可证 | 仅核对协议/行为，未复制客户端源码；如需复制源码应先取得许可 |
| `tennc/webshell` | `https://github.com/tennc/webshell` | 公开仓库 | MIT | 样例壳参考，保留署名/许可 |
| `Lucide` / `Feather` | `https://github.com/lucide-icons/lucide` | Lucide v1.22.0 | ISC；Feather 部分 MIT | 已保留声明 |
| `React` | `https://github.com/facebook/react` | 以 `web/package-lock.json` 锁定为准 | MIT，Copyright (c) Meta Platforms, Inc. and affiliates；原文见 `THIRD_PARTY_NOTICES/React-LICENSE.txt` | 已单独保留原始 MIT 全文；`web/LICENSE` 另为原前端模板 MIT 声明 |
| `shadcn` / `Geist` | 见 `web/` 与 `NOTICE` 内原始声明 | 待核实 | MIT / SIL OFL 1.1（按文件声明） | 保留原声明；版本按文件记录 |

## 许可证结论（仅依据公开文本）

- **AGPL-3.0 项目**（ARTEX 系列、reArtex、Pojun、qisha、artex-ld、antifox、artex-full）：可以复制、修改、再分发，前提是保留原版权/许可证/署名、标明修改，并让衍生作品继续按 AGPL-3.0 提供完整对应源码；通过网络提供服务时需按 AGPL 第 13 条提供源码。ARNOEX 本身按 AGPL-3.0 发布，当前使用方式与这些上游兼容。无需逐个联系作者取得额外许可。
- **MIT 项目**（React、AntSword、tennc/webshell、dsh-purge、dsh-purge-community）：MIT 许可证允许复制、修改、再分发（包括闭源分发），但必须在副本或实质部分中保留版权声明和许可声明。两份 dsh-purge 镜像的 MIT 原文已分别保存并在 `NOTICE` 中保留“Copyright (c) 2026 小杨”。需要单独区分：`mmparko/dsh-purge` 的 README 保留了原作者/上游的非盈利与不得转售声明；`wutao...dsh-purge-community` 的 LICENSE/ATTRIBUTION 只标注 MIT 与原作者署名，README 转载了该声明，但是否对社区 fork 产生额外限制，公开材料不足以判断。**商业化前应向原作者权利人澄清，不能把一份 README 声明简单推及两个仓库。**
- **dsh-jailbreak**：主项目为 AGPL-3.0-only，gate 相关文件单独为 MIT。当前 ARNOEX 只引用 `prompts/engine-v2.md` 的提示词正文，不是 dsh-jailbreak 的改名 fork，不发行 gate；保留 NOTICE/LICENSE/LICENSE-GATE/LICENSE-COMMERCIAL/SCOPE 原文、保留 README 上游链接，并按 AGPL-3.0 公开 ARNOEX 源码。我们未联系作者取得单独书面回复，也不把“当前引用”认定为已完全满足第 7 条附加条款；该附加条款对局部提示词引用的适用范围仍是待核实项，商业化、改名、移除 SCOPE/gate 前应重新核对或取得作者确认。
- **Behinder v3**：上游仓库未声明开源许可证；当前只参考协议行为，未复制其客户端代码。不要将未授权的 Behinder 源码复制进仓库。
- 以上是公开许可证文本的核对结论，不改变各项目的商标、名称或作者署名；`ARTEX`、`dsh-jailbreak` 等名称不表示官方关联或背书。

## 本轮本地新增实现

以下 `v1.2.0` 改动主要在 ARNOEX 工作区新写，并非从其他 ARTEX 二开仓库整段复制：

- `pentest` / `shell` 任务模式隔离、策略快照与工具能力注册表；
- 9 个标准外部攻击面验证探针及统一 `risk_summary`；
- SHA-256 审计事件链、HMAC 签名检查点、CSV/JSON/ZIP 导出、独立校验器与 `/system/trace` UI；
- CYB Bearer / MCP bootstrap 鉴权修复；
- 内置自动更新恢复、固定 WebShell 默认凭据移除与发布工程质量修复。
