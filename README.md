# Arnoex v0.1

ARNOEX 是基于 ARTEX 开源项目进行本地二次开发、独立维护的衍生版本。本仓库是 ARNOEX 的源码包，不是 ARTEX 官方仓库，也不连接原版 ARTEX 的自动更新渠道。

## 当前版本

`v0.1`

## 与 ARTEX 的对比

ARNOEX v0.1 的直接代码基线是 `jaykwok/ARTEX` 自维护版，而不是 `Autumn-27/ARTEX` 的最原始版本。为避免把基线已有的改动误算成 ARNOEX 的新增，下表将原始版本、维护基线和 ARNOEX 分开列出；原始 ARTEX 仓库已下线，其信息依据 `jaykwok/ARTEX` README 中的维护记录。

| 项目 | 原始 ARTEX v0.3.15 | 维护基线 jaykwok/ARTEX | ARNOEX v0.1 |
|---|---|---|---|
| 项目定位 | 自主渗透测试系统 | ARTEX 的独立维护分支 | 基于基线的衍生版本，独立品牌与版本号 |
| 数据库 | PostgreSQL | 内嵌 SQLite，首次启动自动建库 | 沿用 SQLite，无需外部数据库服务 |
| 前端 | Next.js | React + Vite + TypeScript | 沿用 React + Vite，构建后嵌入 Go 单二进制 |
| 资产拦截 | 全局 `.gov` / `.gov.cn` / `.edu` / `.edu.cn` 黑名单及任务级拦截规则 | 已移除上述资产拦截功能 | 沿用基线，不包含全局政府/教育域名黑名单 |
| 自动更新 | 原版更新流程 | 更新源改为 jaykwok/ARTEX Release | 全部自动检查、下载和换装已禁用，需手动升级 |
| 随包技能/MCP | 随仓库提供技能目录及工具配置 | 保留技能/MCP 能力 | 不内置 `skills/`、MCP 预设或工具配方；保留 MCP/技能接口，由使用者自行配置 |
| 提示词文件 | `prompt-inject.md` 等旧文件 | 按基线实现管理 | 仅内置 `unrestricted-prompt.md`；采用 dsh-jailbreak 的 engine-v2 提示词，并实现 4 段拒绝重试与 Seed Prime |
| 许可证 | AGPL-3.0 | AGPL-3.0 | AGPL-3.0，另附 Lucide、Feather、dsh-jailbreak 等第三方声明 |

### ARNOEX 相对维护基线的明确改动

- 品牌与界面标识改为 ARNOEX，版本线从 `v0.1` 独立开始。
- 新增独立顾问模型：支持 `general` / `defensive` 模板、任务内 `ask_advisor` 工具，以及按模板绑定不同 LLM Profile。
- 任务支持为主 Agent、态势研判 planner、Worker 分别配置 LLM。
- 新增 CYB 联动：支持手动填写地址、读取 CyberStrikeAI MCP 工具目录、同步与直接调用工具。
- 增强 Guard、审计脱敏、环境变量清洗、任务目录和进程隔离。
- 保留 `artex.exe`、`artex.sqlite`、`github.com/jaykwok/artex`、`ARTEX_*` 环境变量和 `artex_token` cookie 等兼容标识；这些名称不代表本包是官方 ARTEX 发布。

### 客观说明

- ARNOEX 不是从零重写的扫描器或 Agent 引擎；任务、探索图、资产、流量、报告、MCP 和大部分底层实现继承自 ARTEX/维护基线。
- 上表是代码与配置层面的实现差异，不代表已经完成安全性、漏洞检出率或性能方面的 A/B 对比，因此不作“强于原版”的结论。
- 原始项目信息来自其维护基线文档；上游仓库已删除，无法对原始产品做完整复核。
- ARNOEX 与上游 ARTEX 不是官方关联项目，也不提供从 ARTEX 旧数据库升级的迁移承诺。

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
