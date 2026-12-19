# Arnoex v0.1

ARNOEX 是基于 ARTEX 开源项目进行本地二次开发、独立维护的衍生版本。本仓库是 ARNOEX 的源码包，不是 ARTEX 官方仓库，也不连接原版 ARTEX 的自动更新渠道。

## 当前版本

`v0.1`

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
