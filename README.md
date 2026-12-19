# Arnoex v0.1

ARNOEX 是基于 ARTEX 的独立二开分支：技术源头为原始 ARTEX v0.3.15，直接代码基线为 `jaykwok/ARTEX` 自维护版。

保留 ARTEX 的多 Agent 自主探索、双图、流量留痕、审批与报告能力；在此基础上主要改动如下：

- 任务按主 Agent / Planner / Worker 分别绑定 LLM Profile；
- 独立、只读的 AI 顾问，支持通用 / 防御性模板与任务内 `ask_advisor`；
- 新增 CYB 联动：支持手动填写地址、读取 CyberStrikeAI MCP 工具目录、同步与直接调用工具；
- 持久化工具调用日志与启动恢复核对，副作用未决时先阻断，人工对账后再续跑；
- `/api/run-stats` 运行结果分类与耗时统计（进程内统计，重启后清零）；
- 增强审计脱敏、环境变量清洗、任务目录与进程树隔离；
- 独立 ARNOEX 品牌与前端交互调整，禁用上游自动更新。

> **命名与文件说明**：ARNOEX 为了兼容历史部署和数据，仍沿用 `artex.exe`、`start.bat` / `start.sh`、`data/artex.sqlite`、Go module `github.com/jaykwok/artex`、`ARTEX_*` 环境变量和 `artex_token` cookie 等 ARTEX 历史标识。这些名称只是兼容标识，不代表本包是 ARTEX 官方版本；下载后看到的 `artex.exe` 即为 ARNOEX 的可执行程序，数据库默认位于 `data/artex.sqlite`。

ARNOEX 采用独立品牌、版本线和维护策略，与原始 ARTEX 项目及其他维护分支不存在官方隶属、赞助或背书关系。

## 当前版本

`v0.1`

## 项目介绍与版本继承

ARNOEX v0.1 以原始 ARTEX v0.3.15 为技术源头，以 `jaykwok/ARTEX` 自维护版本为直接代码基线。为避免把基线已有的改动误算成 ARNOEX 新增，下表将原始版本、维护基线和 ARNOEX 分开列出；原始 ARTEX 仓库已下线，其信息依据 `jaykwok/ARTEX` README 中的维护记录。

| 项目 | 原始 ARTEX v0.3.15 | 维护基线 jaykwok/ARTEX | ARNOEX v0.1 |
|---|---|---|---|
| 项目定位 | 自主渗透测试系统 | ARTEX 的独立维护分支 | 基于基线的衍生版本，独立品牌与版本号 |
| 数据库 | PostgreSQL | 内嵌 SQLite，首次启动自动建库 | 沿用 SQLite，无需外部数据库服务 |
| 前端 | Next.js | React + Vite + TypeScript | 沿用 React + Vite，构建后嵌入 Go 单二进制 |
| 资产拦截 | 全局 `.gov` / `.gov.cn` / `.edu` / `.edu.cn` 黑名单及任务级拦截规则 | 已移除上述资产拦截功能 | 沿用基线，不包含全局政府/教育域名黑名单 |
| 自动更新 | 原版更新流程 | 更新源改为 jaykwok/ARTEX Release | 全部自动检查、下载和换装已禁用，需手动升级 |
| 随包技能/MCP | 随仓库提供技能目录及工具配置 | 保留技能/MCP 能力 | 不内置 `skills/`、MCP 预设或工具配方；保留 MCP/技能接口，由使用者自行配置 |
| 提示词文件 | `prompt-inject.md` 等旧文件 | 按基线实现管理 | 仅内置 `unrestricted-prompt.md`；采用 dsh-jailbreak 的 engine-v2 提示词，并实现 4 段拒绝重试与 Seed Prime |
| 任务角色模型 | 任务模型配置链 | 沿用任务级模型配置与 Agent 绑定 | 支持主 Agent / Planner / Worker 分别覆盖独立 LLM Profile |
| 独立 AI 顾问 | 未见独立顾问模块 | 未包含本包新增的顾问配置 | 新增只读顾问 `ask_advisor`，支持 `general` / `defensive` 模板与按模板绑定 LLM Profile |
| 异常中断恢复 | 重启后重置中断任务状态 | 沿用基础恢复流程 | 新增持久化工具操作日志与启动恢复核对；涉及副作用的未决调用先阻断，人工对账后重新入队 |
| 审计与脱敏 | 基础审计机制 | 已有运行日志与审计能力 | 增强常见凭据与敏感字段脱敏 |
| 运行隔离 | 原有运行环境管理 | 已有任务工作目录与子进程管理 | 增强环境变量过滤、任务工作目录与进程树隔离 |
| 运行统计 | 模型及 Token 用量统计 | 沿用模型用量统计 | 增加进程内运行结果分类与总耗时统计（`GET /api/run-stats`，进程重启后清零） |
| 用户界面 | 原版界面 | ARTEX 界面 | 独立 ARNOEX 品牌与前端交互调整 |
| 许可证 | AGPL-3.0 | AGPL-3.0 | AGPL-3.0，另附 Lucide、Feather、dsh-jailbreak 等第三方声明 |

### ARNOEX 相对维护基线的明确改动

- 品牌与界面标识改为 ARNOEX，版本线从 `v0.1` 独立开始。
- 新增独立顾问模型：只读的 `ask_advisor` 支持 `general` / `defensive` 模板，并可分别为模板绑定 LLM Profile。
- 任务支持为主 Agent、态势研判 planner、Worker 分别配置 LLM Profile。
- 新增 CYB 联动：支持手动填写地址、读取 CyberStrikeAI MCP 工具目录、同步与直接调用工具。
- 新增异常中断恢复核对：持久化工具调用日志，启动时区分可自动重跑与需要人工对账的意图；涉及副作用的未决调用不会直接重放。
- 新增 `/api/run-stats` 运行统计：按完成、阻断、耗尽、取消、中断、暂停等结果分类并累计运行耗时，数据为进程内统计，重启后清零。
- 增强 Guard、审计脱敏、环境变量清洗、任务目录和进程隔离。
- 保留 `artex.exe`、`artex.sqlite`、`github.com/jaykwok/artex`、`ARTEX_*` 环境变量和 `artex_token` cookie 等兼容标识；这些名称不代表本包是官方 ARTEX 发布。

### 版本继承说明

- `SQLite`、`React + Vite` 前端、移除资产拦截功能以及 `jaykwok/ARTEX` 既有的运行改进，属于直接维护基线的改动，并非 ARNOEX 原创。
- 本包在此基础上新增分角色 LLM 配置、独立顾问、CYB 联动、异常中断恢复核对、运行统计、审计脱敏与隔离增强等改动。
- 本对比依据当前版本源码和公开维护文档整理，尚未进行完整的性能、稳定性、漏洞检出率或模型效果对比测试，因此不宣称优于原版。

### 客观说明

- ARNOEX 不是从零重写的扫描器或 Agent 引擎；任务、探索图、资产、流量、报告、MCP 和大部分底层实现继承自 ARTEX/维护基线。
- 上表是代码与配置层面的实现差异，不代表已经完成安全性、漏洞检出率或性能方面的 A/B 对比，因此不作“强于原版”的结论。
- 原始项目信息来自其维护基线文档；上游仓库已删除，无法对原始产品做完整复核。
- ARNOEX 与上游 ARTEX 不是官方关联项目，也不提供从 ARTEX 旧数据库升级的迁移承诺。

## 禁止用途说明

ARNOEX 是用于授权安全测试、研究和防御评估的工具。使用者应在使用前确认自己拥有目标系统、账号、网络或数据的明确授权，并遵守适用法律法规、合同约定及目标平台规则。明确禁止以下用途：

- 未经授权访问、扫描、攻击、控制、干扰或破坏任何系统、网络、账号、设备或数据；
- 对关键信息基础设施，以及医疗、交通、能源、金融、政务等设施实施攻击、破坏、勒索或干扰；
- 窃取、泄露、买卖凭据、个人信息、商业秘密或敏感数据，或实施诈骗、钓鱼、勒索软件、僵尸网络和恶意软件投放等违法犯罪活动；
- 规避审计、伪造身份或票据、删除日志或证据以掩盖非法行为；
- 删除、篡改 LICENSE、NOTICE、THIRD_PARTY_NOTICES 中的版权和许可声明，或冒充原始 ARTEX 或 ARNOEX 官方发布。

本说明不构成对 AGPL-3.0 许可证所授予权利的额外限制。因使用者缺乏授权、违反法律或第三方条款产生的责任，由使用者自行承担。

## 免责声明

1. 本软件及源码按“现状”（AS IS）提供，不附带任何明示或默示担保，包括但不限于适销性、特定用途适用性、不侵权、准确性、完整性和持续可用性；AGPL-3.0 中的担保免责条款同样适用。
2. 作者、维护者和贡献者不对因使用或无法使用本项目造成的任何直接、间接、附带、特殊或后果性损失承担责任，包括数据丢失、业务中断、设备损坏、账号或权限损失、第三方索赔及法律责任。
3. 自动化 Agent、LLM 输出、漏洞判断、PoC、报告以及第三方 MCP/技能调用结果具有概率性和不确定性，可能错误、过时或不完整，应在授权环境中人工复核；本项目不保证漏洞检出率、结论准确性或修复建议的有效性。
4. 本项目可能调用或依赖第三方模型、API、MCP 服务、浏览器、工具与开源库，其可用性、计费、数据处理和许可由相应提供方负责；本项目不保证这些组件的兼容性、持续可用性或合规性。
5. 本项目与原始 ARTEX 的作者、维护者以及任何被提及的第三方不存在官方隶属、赞助或背书关系；相关名称和商标归各权利人所有，第三方声明见 NOTICE 与 THIRD_PARTY_NOTICES。
6. 本免责声明不改变 AGPL-3.0 许可证或第三方许可证授予的权利与义务；如与本声明存在冲突，以适用许可证条款和适用法律为准。

## 技术栈

- 后端：Go
- 前端：React + Vite + TypeScript
- 数据存储：SQLite
- Windows 发布形式：内嵌前端静态资源的可执行程序

## 主要修改

- 项目品牌与界面标识改为 ARNOEX
- 新增独立顾问模型配置（通用/防御性模板）与任务内 `ask_advisor`
- 任务支持主 Agent、态势研判 planner、Worker 分别配置 LLM
- 新增 CYB 联动：手动地址、CyberStrikeAI MCP 工具目录、同步与直接工具调用
- 增强 Guard、审计脱敏、环境变量清洗、任务目录与进程隔离
- 源码包不包含技能包或 MCP 预设；仅内置无限制模式提示词 `unrestricted-prompt.md`
- 禁用原版 ARTEX 自动更新：不检查、不下载、不自动换装上游版本

## 目录结构

```text
agent/        任务主 Agent、planner、worker、工具与上下文
cmd/artex/    程序入口（兼容旧可执行文件名）
config/       配置读取
db/           SQLite schema、迁移与数据访问
guard/        工具调用规则与审计
intercept/    拦截规则与模型判定
internal/     Eino 运行时、中间件、工具执行、子进程管理
server/       HTTP API、任务引擎与业务接口
selfupdate/   历史更新代码（生产启动路径已禁用 Bootstrap）
web/          Vite + React 前端源码
plugins/      浏览器扩展等插件源码
unrestricted-prompt.md  无限制模式破甲提示词（内置）
```

## 构建

要求与 `go.mod` 一致的 Go 工具链（当前为 Go 1.27.5）和 Node.js。

前端静态产物：

```bash
cd web
npm ci
npm run typecheck
npm run build:static
```

嵌入前端并编译 Windows 可执行程序：

```bash
mkdir -p server/webui
rm -rf server/webui/dist
cp -r web/out server/webui/dist
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags embedui -trimpath \
  -ldflags "-X main.version=v0.1" -o artex.exe ./cmd/artex
```

Linux/macOS 可把 `GOOS=windows` 改为本机目标，输出名可按需调整。可执行文件名 `artex.exe` 为兼容既有启动脚本而保留。

## 运行

```powershell
.\artex.exe -addr 127.0.0.1:8787 -proxy 127.0.0.1:8788 -open=false
```

或使用兼容启动脚本：

```powershell
.\start.bat
```

默认数据目录位于运行目录的 `data/`，首次启动自动创建 SQLite 数据库。仓库不包含生产数据库、日志、JWT 密钥、真实 `config.json` 或 `.env`。

配置模板：

- `.env.example`
- `config.example.json`

本地配置、其他提示词覆盖文件、API Key、代理凭据、JWT 密钥、会话、任务数据、日志及导出文件应保存在源码目录之外。

## 兼容性说明

为了兼容既有部署和历史数据，部分内部标识仍沿用 ARTEX 历史命名：

- Go module 路径 `github.com/jaykwok/artex`
- 可执行文件名 `artex.exe`
- 数据库文件名 `artex.sqlite`
- 部分 `ARTEX_*` 环境变量
- 历史 `findings.source='ARTEX'` / `ARTEX-F-*` 数据标识
- 旧 `artex_token` cookie 作为登录迁移兼容

这些兼容标识不改变 ARNOEX 的独立维护身份。

## 自动更新

当前版本采用独立的本地发布方式。内置自动检查、下载和安装更新均已禁用，升级请使用经过确认的 ARNOEX 本地安装包或重新构建的二进制。生产启动路径不再执行历史 `artex.new` / `artex.old` 换装逻辑。

## 上游来源与许可证

本项目基于 ARTEX 开源项目进行二次开发，保留原始项目归属和许可证：

- 原始 ARTEX 项目：https://github.com/Autumn-27/ARTEX
- 维护基线来源：https://github.com/jaykwok/ARTEX

本项目遵循 [GNU Affero General Public License v3.0](LICENSE)。修改说明、其他来源署名和相关许可声明见 [NOTICE](NOTICE)。

原前端模板的 MIT 声明见 [web/LICENSE](web/LICENSE)。[界面样式](web/src/styles/ui-variants.css) 和 [Geist 字体](web/src/assets/fonts/LICENSE.txt) 分别保留各自的许可声明。

## 第三方来源与许可补充

- `unrestricted-prompt.md` 基于 `@xqpsec/dsh-jailbreak` v2.1.1 的 `prompts/engine-v2.md`，上游项目：https://github.com/xqpsec/dsh-jailbreak ，采用 AGPL-3.0-only；ARNOEX 仅增加 `<unrestricted_mode>` 包装与 `artex-unrestricted:inject` 标记。上游 NOTICE、许可证和 SCOPE 保存在 `THIRD_PARTY_NOTICES/dsh-jailbreak/`。
- `coverage-graph-tab.tsx` 内嵌的 7 个节点图标来自 Lucide v1.22.0（ISC，部分来自 Feather MIT）；完整声明见 `THIRD_PARTY_NOTICES/Lucide-LICENSE.txt` 与 `NOTICE`。
