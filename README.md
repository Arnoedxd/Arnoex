<div align="center">

<img src="web/public/logo.png" width="88" alt="ARNOEX logo" />

# ARNOEX

**AI 自主渗透测试系统**

Go · CloudWeGo Eino ADK · React / Vite · 内嵌 SQLite

[![Release](https://img.shields.io/github/v/release/Arnoedxd/Arnoex?label=release&color=0b7285)](https://github.com/Arnoedxd/Arnoex/releases)
[![CI](https://github.com/Arnoedxd/Arnoex/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Arnoedxd/Arnoex/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Arnoedxd/Arnoex?color=0b7285)](go.mod)
[![License](https://img.shields.io/github/license/Arnoedxd/Arnoex?color=0b7285)](LICENSE)

[核心能力](#核心能力) · [快速开始](#快速开始) · [配置](#配置) · [架构](#架构概览) · [更新升级](#更新升级) · [安全](SECURITY.md) · [贡献](CONTRIBUTING.md)

</div>

---

ARNOEX 是基于 ARTEX 的自维护衍生版本。planner 将目标拆解为意图，worker 使用真实工具执行，并将事实、漏洞和流量写回探索图与资产图；所有关键操作可进入审计链。

- **原始项目**：[`Autumn-27/ARTEX`](https://github.com/Autumn-27/ARTEX)（`v0.3.15` / `e6ec569`，原仓库可能不可访问）
- **维护基线**：[`jaykwok/ARTEX`](https://github.com/jaykwok/ARTEX)
- **当前仓库**：[`Arnoedxd/Arnoex`](https://github.com/Arnoedxd/Arnoex)

## 核心能力

- **双图与多 Agent 闭环**：目标、意图、事实、漏洞形成可追溯探索图；资产库全局共享，worker 间可复查执行过程。
- **任务模式隔离**：常规 `pentest` 任务聚焦外部攻击面；无限制 `shell` 任务在授权范围内承载内网、后渗透、WebShell、隧道与横向能力域，二者通过策略快照、Guard 和 ToolResolve 多层隔离。
- **标准外部探针**：内置 `waf_probe`、`ssrf_probe`、`http_login_check`、`sqli_probe`、`jwt_probe`、`graphql_probe`、`cors_probe`、`open_redirect_probe`、`oauth_probe`，统一输出 `risk_summary`。
- **独立顾问模型**：planner / worker / mainagent 可通过 `ask_advisor` 向独立配置的顾问模型咨询第二意见；支持 `general` 与 `defensive` 模板，每次 run 最多 3 次，不执行工具或修改任务。
- **审计与溯源**：SHA-256 审计事件链、HMAC 签名检查点、CSV/JSON/ZIP 导出、离线校验器 `arnoex-verify` 和 `/system/trace` 页面。
- **WebShell 与交互式 Shell**：支持 PHP/JSP/ASP/ASPX 预设与多种协议、显式密码/密钥输入、压缩加密存储；提供 `shell_open` / `shell_send` / `shell_read` / `shell_list` / `shell_close`。
- **集成与运维**：CYB / CyberStrikeAI 联动、ScopeSentry 资产同步、MCP / skills / memory、漏洞复测与报告 Agent、内置自动更新。
- **安全与恢复**：工具审批门、`pathguard`、`egress` 出口节流、工具调用 journal、中断恢复对账、确定性漏洞回归。

## 快速开始

### Docker Compose

```bash
git clone https://github.com/Arnoedxd/Arnoex.git
cd Arnoex
docker compose up -d --build arnoex
```

访问 `http://localhost:8787`。

### 本地运行

```bash
git clone https://github.com/Arnoedxd/Arnoex.git
cd Arnoex

cd web
npm ci
npm run build:static
cd ..

mkdir -p server/webui/dist
cp -R web/out/. server/webui/dist/

CGO_ENABLED=0 go build -tags embedui -o arnoex ./cmd/arnoex

# Windows 使用 start.bat；Linux/macOS 使用 start.sh
./start.sh -addr 127.0.0.1:8787 -proxy 127.0.0.1:8788 -open=false
```

`start.sh` / `start.bat` 是守护入口，更新完成后依赖它自动拉起新进程。

### 预编译包

从 [Releases](https://github.com/Arnoedxd/Arnoex/releases) 下载对应平台压缩包，保留自己的 `config.json` 与 `data/`，覆盖程序并重启启动脚本。

## 配置

默认使用：

```text
数据库：data/arnoex.sqlite
监听：127.0.0.1:8787
流量代理：127.0.0.1:8788
```

可复制 `config.example.json` 自定义路径，或使用常用环境变量：

```text
ARNOEX_DB_PATH
ARNOEX_LLM_PROVIDER / ARNOEX_LLM_MODEL / ARNOEX_LLM_BASE_URL
ARNOEX_LLM_API_KEY
ARNOEX_NOISE_PROFILE
```

完整配置项以 `config.example.json` 与启动参数为准；开发、部署与代理细节见 `docs/` 目录。

## 架构概览

ARNOEX 沿用 ARTEX 的双图与 planner / worker 内核，在同类 ARTEX 二开的能力之外，重点补齐 **任务域隔离、独立顾问、可验证审计和可恢复执行**。

### 三个核心角色

| 角色 | 职责 |
|---|---|
| **planner** | 读取态势、判定目标，只在确有未覆盖方向时派发意图；是意图的唯一生成者 |
| **worker** | 领取一条意图，调用真实工具执行，把事实、资产和漏洞写回后停止；可回看其他 worker 的执行过程 |
| **mainagent** | 面向人的窗口：观察进展、回答问题，把人的提示、约束和新目标转成 hint、意图或目标 |

按需补充的角色还有：`goals`（开局目标拆解）、`retester`（漏洞复测）、`reporter`（finding 触发报告）、`auto` / `pentest` / `chat`（独立会话）、`recon` / `traffic_analyst`（只读子代理），以及独立顾问模型。

```mermaid
flowchart LR
  P["planner"] -->|"意图"| Q["frontier 队列"]
  Q -->|"领取"| W["worker × N"]
  W -->|"事实 / 资产 / 漏洞"| G[("探索图 + 资产图")]
  G -->|"变更唤醒"| P
  W -. "ask_advisor（≤3 次/run）" .-> A["独立顾问模型（可选）"]
```

### 两张图

- **资产图**全局共享：企业、根域名、子域名、IP、服务、应用的归属与父子关系。
- **探索图**按任务保存：goal / intent / fact / finding / hint 通过 `spawns` / `derived_from` / `yields` / `proves` 形成血缘链。
- **锚点**把探索节点挂到具体资产，既支持资产覆盖度，也能从资产反查测过它的意图和证据。

### ARNOEX 的特点

- **任务域防火墙**：`tasks.mode` 区分 `pentest` / `shell`，`task_policy_snapshots` 固定策略；`toolregistry` + `tool_capabilities`、模式提示词、Guard、ToolResolve 多层过滤，常规任务不挂载内网 / WebShell / 隧道能力。
- **独立顾问模型**：`ask_advisor` 使用独立 LLM Profile，支持 `general` / `defensive` 模板；只返回文字建议，不执行工具、不修改图；态势摘要只读、脱敏并有长度/条数上限。
- **可验证审计**：`audit_events` SHA-256 链 + `audit_checkpoints` HMAC 签名；CSV / JSON / ZIP 导出、`arnoex-verify` 离线校验和 `/system/trace` 页面。
- **可恢复执行**：`task_tool_journal` 记录工具副作用与状态，中断后对未知副作用进入人工对账；`finding_regressions` 保存确定性回归 spec，`retester` 负责复测。
- **受限的无限制工作台**：`purge`、WebShell 工作台、显式密码/密钥和 PTY `shell_*` 工具只在 `shell` 任务域提供，避免污染常规任务。
- **集成与支撑**：9 个标准外部探针统一输出 `risk_summary`；CYB / ScopeSentry / MCP / skills、`pathguard`、`egress`、`enrich`、`selfupdate` 作为集成和运维支撑。

详细分层、生命周期、worker 过程交换和 planner todolist 见 [docs/architecture.md](docs/architecture.md)。

## 相关项目与参考

| 项目 | 参考内容 |
|---|---|
| [`Autumn-27/ARTEX`](https://github.com/Autumn-27/ARTEX)、[`jaykwok/ARTEX`](https://github.com/jaykwok/ARTEX) | 原始项目与维护基线 |
| [`BaaRai/ARTEX`](https://github.com/BaaRai/ARTEX) | `goal_gate`、`egress` |
| [`wufufu770/reArtex`](https://github.com/wufufu770/reArtex) | `pathguard` |
| [`chu0119/Pojun`](https://github.com/chu0119/Pojun) | 证据分级、确定性回归、`idle-stop`、`mini-program` 技能 |
| [`Maplisky/qisha`](https://github.com/Maplisky/qisha)、[`ToMmy9-9/artex-ld`](https://github.com/ToMmy9-9/artex-ld)、[`AntiFox-AI/antifox`](https://github.com/AntiFox-AI/antifox)、[`200210xsb/artex-full`](https://github.com/200210xsb/artex-full) | 部分安全测试技能 |
| [`mmparko/dsh-purge`](https://github.com/mmparko/dsh-purge)、[`wutao1752036681/dsh-purge-community`](https://github.com/wutao1752036681/dsh-purge-community) | 提示词注入、拒绝处理与重试机制；原作者 小杨（@YuJunZhiXue） |
| [`xqpsec/dsh-jailbreak`](https://github.com/xqpsec/dsh-jailbreak) v2.1.1 | `unrestricted-prompt.md` 的提示词正文 |
| [`AntSwordProject/antSword`](https://github.com/AntSwordProject/antSword)、[`rebeyond/Behinder`](https://github.com/rebeyond/Behinder)、[`tennc/webshell`](https://github.com/tennc/webshell) | WebShell 协议兼容性参考 |
| [`facebook/react`](https://github.com/facebook/react)、Lucide / Feather、shadcn、Geist | 前端依赖、样式与字体声明 |

版权、许可证原文、镜像/版本证据与“直接移植 / 参考实现”的区分见 [NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES/ARTEX-ecosystem.md](THIRD_PARTY_NOTICES/ARTEX-ecosystem.md)。dsh-purge 的商业限制声明、dsh-jailbreak 的附加条款仍按上述文件中的待核实说明处理。

## 更新升级

- 页面一键更新：系统设置 → 版本与更新；发布源固定为 `Arnoedxd/Arnoex` Releases。
- 脚本更新：`./update.sh`。
- Docker：`git pull && docker compose up -d --build arnoex`。
- 更新前请备份 `data/` 与 `skills/`；WebShell/任务数据库 schema 不会回滚。

发布检查、更新校验与回滚流程见 [CHANGELOG.md](CHANGELOG.md) 和相关文档。

## 社区与许可

- **安全漏洞**：不要公开发布，使用 [SECURITY.md](SECURITY.md) 中的 GitHub 私密报告入口。
- **Bug / 功能建议 / 文档反馈**：使用 [Issue 模板](https://github.com/Arnoedxd/Arnoex/issues/new/choose)。
- **贡献指南**：[CONTRIBUTING.md](CONTRIBUTING.md)；**行为准则**：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)（投诉使用 https://github.com/contact/report-abuse）。
- **许可证**：GNU AGPL-3.0，见 [LICENSE](LICENSE)；第三方声明见 [NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES/)。
- **网络服务源码提供**：修改后对外提供服务时，请按 [SOURCE-OFFER.md](SOURCE-OFFER.md) 在界面/页脚提供实际运行版本的源码链接。
- 使用本项目须遵守适用法律法规、目标授权范围和第三方许可证。

## 第三方来源与许可补充

- `unrestricted-prompt.md` 基于 `xqpsec/dsh-jailbreak` v2.1.1 的 `prompts/engine-v2.md`，采用 AGPL-3.0-only；上游 NOTICE、许可证与 SCOPE 保存在 `THIRD_PARTY_NOTICES/dsh-jailbreak/`。
- 覆盖图图标来自 Lucide v1.22.0（ISC，部分来自 Feather MIT）；`web/LICENSE` 保留前端模板 MIT；React MIT 存放在 `THIRD_PARTY_NOTICES/React-LICENSE.txt`。
- 浏览器扩展随 ARNOEX 以 AGPL-3.0 分发，独立压缩包包含 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES/` 说明。
