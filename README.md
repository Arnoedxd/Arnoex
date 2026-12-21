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

ARNOEX 由 Go 单体后端、CloudWeGo Eino ADK Agent 运行时、React / Vite 内嵌前端和 SQLite 组成；在 ARTEX 双图探索闭环之上，加入任务模式隔离、独立顾问、可验证审计和可恢复执行。

```mermaid
flowchart TB
  subgraph FE["前端 React / Vite SPA（go:embed 内嵌单二进制）"]
    UI["任务 · 资产 · 覆盖图 · 流量 · 工作空间 · 审计溯源 · 无限制工作台 · 顾问 · CYB · 系统配置"]
  end
  subgraph SRV["server（Go net/http）"]
    API["REST /api/* · 会话鉴权 · SSE · 静态前端"]
    ENG["engine 调度循环"]
    MGR["Manager 任务/引擎/store 生命周期"]
    SCHED["scheduler / triggers 定时、finding、任务与工具触发"]
    AUD["审计/溯源查询、检查点与导出 API"]
  end
  subgraph AG["agent（Eino ADK）"]
    GO["goals 目标拆解"]
    PL["planner 规划者（唯一意图生成者）"]
    WK["worker 执行者 ×N"]
    MA["mainagent 人在环路"]
    AUTO["auto 平台操作"]
    PT["pentest 独立渗透"]
    RT["retester 漏洞复测"]
    REP["reporter 报告撰写（finding 触发）"]
    SUB["recon / traffic_analyst 只读子代理"]
    CHAT["自定义 Agent / chat 通用会话"]
  end
  subgraph ADV["独立顾问模型（可选）"]
    ADX["AdvisorConfig：general / defensive 模板 + 独立 LLM Profile"]
    ADI["advisorSituation：有界只读态势摘要 + 敏感字段脱敏"]
  end
  subgraph MODE["任务策略与工具治理"]
    TM["tasks.mode：pentest / shell（创建后不可变）"]
    PS["task_policy_snapshots"]
    TR["toolregistry + tool_capabilities（any/pentest/shell/disabled）"]
    P9["9 个标准外部探针（仅 pentest）"]
    TRES["模式提示词 + Guard + ToolResolve 二次过滤"]
  end
  subgraph DB["SQLite"]
    AGRAPH["资产图 assets / companies / task_scope"]
    EGRAPH["探索图 exploration_nodes / anchors / activity"]
    OPS["任务 / 工具 / 审计 / WebShell / 回归复测 / 配置等业务表"]
  end
  subgraph SUP["支撑子系统"]
    PROXY["流量记录代理 MITM + CA 留痕"]
    GUARD["guard / intercept 工具审批与路径保护"]
    AE["audit_events SHA-256 链 + audit_checkpoints HMAC 签名"]
    SYS["egress / pathguard / purge / enrich / finding_regressions"]
    EXT["MCP · skills · memory · report · CYB"]
    UPD["selfupdate 发布检查 / 换装 / 回滚"]
  end

  UI -->|HTTP / SSE| API
  API --> MGR --> ENG
  API --> MA
  API --> GO
  API --> AUD
  API --> CHAT
  API --> PT
  API --> AUTO
  API --> UPD
  SCHED --> MA
  SCHED --> RT
  SCHED --> REP
  SCHED --> CHAT
  ENG --> PL
  ENG --> WK
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  RT --> DB
  REP --> DB
  PL -.->|ask_advisor| ADX
  WK -.->|ask_advisor| ADX
  MA -.->|ask_advisor| ADX
  ADX --> ADI
  ADI --> EGRAPH
  API --> TM
  API --> TR
  TM --> TRES
  TR --> TRES
  TR --> P9
  TRES --> ENG
  PL --> TRES
  WK --> TRES
  MA --> TRES
  WK -->|工具执行 / HTTP| PROXY
  WK --> GUARD
  RT --> GUARD
  PL --> AE
  WK --> AE
  RT --> AE
  API --> AE
  AE --> AUD
  AE --> OPS
  AUD --> OPS
  PROXY --> DB
  API --> EXT
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
  GUARD -.-> SYS
  SYS -.-> OPS
```

- **探索闭环**：`goals` 拆解目标 → `planner` 派意图 → `worker × N` 执行并写回双图 → 图变更唤醒 `planner`；`mainagent` 负责人的观察、约束和转向。
- **ARNOEX 控制面**：`pentest` / `shell` 不可变模式与策略快照约束提示词、Guard 和 ToolResolve；9 个标准探针只在 `pentest` 任务挂载。
- **独立顾问**：`planner` / `worker` / `mainagent` 可通过 `ask_advisor` 调用独立 LLM Profile（`general` / `defensive`，每次 run 最多 3 次）；只返回文字建议。
- **可验证与可恢复**：审计事件链、HMAC 检查点、导出校验与 `/system/trace`；工具 journal、人工对账、finding 回归和 `retester`。
- **隔离能力域**：WebShell、PTY Shell、`purge`、`pathguard` 等高风险/支撑能力按任务模式隔离；CYB、ScopeSentry、MCP、`selfupdate` 负责集成与运维。

更细的分层、生命周期、worker 过程交换和 planner todolist 见 [docs/architecture.md](docs/architecture.md)。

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
- **网络服务源码提供**：修改后对外提供服务时，须在界面/页脚提供实际运行版本对应的完整源码链接（优先使用不可变 commit 或受保护 tag，不能只指向不带版本的上游主页）。
- 使用本项目须遵守适用法律法规、目标授权范围和第三方许可证。

## 使用边界与免责声明

> 本项目以 AGPL-3.0 发布。以下内容用于说明合法使用场景，不构成对 AGPL-3.0 已授予权利的额外限制。

### 允许使用范围

- 仅可用于阅读、学习、研究本项目源码，以及在本人拥有或取得明确授权的系统、网络、账号和环境中进行技术验证；
- 适用于个人学习、学术研究、代码审阅、授权的安全测试、防御评估和本地隔离环境验证；
- 使用时应遵守适用法律法规、合同约定、目标平台规则及第三方许可证。

### 禁止事项

- 严禁使用本工具对未获授权或无权测试的任何网站、线上服务、联网系统、账号、设备或数据发起扫描、探测、利用或攻击；
- 严禁用于非法入侵、数据窃取、勒索、拒绝服务、破坏性活动或其他违法犯罪用途；
- 严禁规避授权范围、盗用他人身份或违反所在国家/地区法律法规。

### 合规责任

使用者须自行遵守所在国家/地区关于网络安全、数据保护与计算机犯罪的全部法律法规（在中国大陆包括但不限于《网络安全法》《数据安全法》《个人信息保护法》及相关司法解释）。因使用本工具产生的一切法律责任与后果，均由使用者自行承担。

### 免责声明

本项目按“现状（AS IS）”提供，不附带任何明示或默示的担保。作者及贡献者不对使用本工具（无论使用方式是否得当）所导致的任何直接或间接损失、数据丢失、系统损坏或法律纠纷承担责任。本项目的许可与分发以根目录 LICENSE 及第三方声明为准；下载、安装或使用本项目，即表示你已阅读、理解并同意上述条款（在适用法律允许范围内）。

## 第三方来源与许可补充

- `unrestricted-prompt.md` 基于 `xqpsec/dsh-jailbreak` v2.1.1 的 `prompts/engine-v2.md`，采用 AGPL-3.0-only；上游 NOTICE、许可证与 SCOPE 保存在 `THIRD_PARTY_NOTICES/dsh-jailbreak/`。
- 覆盖图图标来自 Lucide v1.22.0（ISC，部分来自 Feather MIT）；`web/LICENSE` 保留前端模板 MIT；React MIT 存放在 `THIRD_PARTY_NOTICES/React-LICENSE.txt`。
- 浏览器扩展随 ARNOEX 以 AGPL-3.0 分发，独立压缩包包含 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES/` 说明。
