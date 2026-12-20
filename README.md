<div align="center">

<img src="web/public/logo.png" width="88" alt="ARNOEX logo" />

# ARNOEX

**AI 自主渗透测试系统 · 可追溯的自动化安全测试工作台**

Go 后端（CloudWeGo Eino ADK）· React / Vite SPA · 内嵌 SQLite · 可验证审计链

[![Release](https://img.shields.io/github/v/release/Arnoedxd/Arnoex?label=release&color=0b7285)](https://github.com/Arnoedxd/Arnoex/releases)
[![CI](https://github.com/Arnoedxd/Arnoex/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Arnoedxd/Arnoex/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Arnoedxd/Arnoex?color=0b7285)](go.mod)
[![License](https://img.shields.io/github/license/Arnoedxd/Arnoex?color=0b7285)](LICENSE)

[更新亮点](#v120-更新亮点) · [相关项目](#相关项目与参考) · [安装](#安装) · [更新升级](#更新升级) · [安全报告](SECURITY.md) · [贡献指南](CONTRIBUTING.md) · [行为准则](CODE_OF_CONDUCT.md) · [系统架构](#系统技术架构) · [许可与免责](#许可与免责声明)

</div>

---

ARNOEX 是基于 ARTEX 的自维护衍生版本：planner 拆解目标并派发意图，worker 使用真实工具执行，发现、资产与 HTTP 流量在同一条可回溯链路中关联；常规任务与无限制任务通过模式、提示词、Guard、工具注册表和最终工具解析多层隔离。

> 提示词与归属说明：`unrestricted-prompt.md` 引用 [dsh-jailbreak](https://github.com/xqpsec/dsh-jailbreak) v2.1.1 的 `prompts/engine-v2.md` 正文；ARNOEX 不是 dsh-jailbreak 的官方发行版，也不包含其 gate 代码。上游 NOTICE/LICENSE 与 SCOPE 原样保存在 `THIRD_PARTY_NOTICES/dsh-jailbreak/`。

## 项目来源与三方归属

| 项目 | 原始项目 | 上游维护基线 | 当前 ARNOEX 仓库 |
|---|---|---|---|
| 仓库/名称 | `Autumn-27/ARTEX` | `jaykwok/ARTEX` | `Arnoedxd/Arnoex` |
| 版本线 | ARTEX `v0.3.15`（`e6ec569`） | 自 `v1.0.1` 起的维护修改 | 当前版本 `v1.2.0` |
| 数据库 | PostgreSQL | 内嵌 SQLite，首次启动自动建库 | 沿用 SQLite，无需外部数据库服务 |
| 前端 | Next.js | React + Vite + TypeScript | 沿用 React + Vite，构建后嵌入 Go 单二进制 |
| 自动更新 | 原版更新流程 | 更新源为其仓库 Release | 已启用，仅从 [Arnoedxd/Arnoex Releases](https://github.com/Arnoedxd/Arnoex/releases) 检查并安装正式版 |
| 许可证 | AGPL-3.0 | AGPL-3.0 | AGPL-3.0，另附第三方声明 |

- **原始项目**：ARTEX `v0.3.15`，对应原始提交 [`e6ec569`](https://github.com/Autumn-27/ARTEX/commit/e6ec56999175509551a1e43a3ee3b053d0941bd9)；原始仓库已删除，链接可能不可用。`v0.3.15` 及之前版本属于原作者。
- **维护基线**：`jaykwok/ARTEX` 自 `v1.0.1` 起独立维护；`e6ec569` 之后的维护改动（含 SQLite、前端迁移等）归属于该上游维护线，不是当前仓库的原创工作。
- **当前衍生**：`Arnoedxd/Arnoex` 在维护基线代码基础上继续开发；当前公开 `main` 版本为 `v1.2.0`，发布包以 [Releases](https://github.com/Arnoedxd/Arnoex/releases) 为准。

### ARNOEX 相对维护基线的明确改动

- 展示品牌与界面标识改为 ARNOEX。
- 新增独立顾问模型：支持 `general` / `defensive` 模板、任务内 `ask_advisor` 工具，以及按模板绑定不同 LLM Profile。
- 任务支持为主 Agent、态势研判 planner、Worker 分别配置 LLM。
- 新增 CYB 联动：支持手动填写地址、读取 CyberStrikeAI MCP 工具目录、同步与直接调用工具。
- 增强 Guard、审计脱敏、环境变量清洗、任务目录和进程隔离。
- 任务模式隔离、9 个标准外部攻击面探针、工具能力注册表、SHA-256 审计链、HMAC 签名检查点、审计导出与 `/system/trace` 溯源页面。
- 恢复内置自动更新；WebShell 生成移除固定默认凭据，改为显式密码/密钥输入。
- 当前发布包使用 `arnoex.exe`、`arnoex.sqlite`、`github.com/Arnoedxd/Arnoex`、`ARNOEX_*` 环境变量和 `arnoex_token` cookie；本包不代表官方 ARTEX 或上游官方发布。

### 客观说明

- ARNOEX 不是从零重写的扫描器或 Agent 引擎；任务、探索图、资产、流量、报告、MCP 和大部分底层实现继承自原始 ARTEX 与维护基线 `jaykwok/ARTEX`。
- 上表是代码与配置层面的实现说明，不代表已经完成安全性、漏洞检出率或性能方面的 A/B 对比，因此不作“强于原版”的结论。
- 原始项目信息来自其维护基线文档；上游仓库已删除，无法对原始产品做完整复核。
- ARNOEX 与原始 ARTEX 及维护基线不是官方关联项目，也不提供从旧 ARTEX 数据库升级的迁移承诺。

### 历史版本与基线核对

如需查看未包含当前 ARNOEX 改动的上游历史，请从维护基线或原始项目仓库核对对应提交；`e6ec569` 是原始 ARTEX 的历史提交，不应视为当前 GitHub 公开分支一定包含的提交：

```bash
git clone https://github.com/jaykwok/ARTEX.git
cd ARTEX
git checkout e6ec569
```

原始项目：<https://github.com/Autumn-27/ARTEX>（原作者已删库，链接可能返回 404）。当前 ARNOEX 仓库：<https://github.com/Arnoedxd/Arnoex>。

## v1.2.0 更新亮点

- **任务模式隔离**：常规 `pentest` 任务聚焦外部 Web/API 资产验证；无限制 `shell` 任务在授权范围内承载内网、后渗透、WebShell、隧道、横向、域/凭据复用、持久化与提权等能力域。模式由提示词、Guard、工具注册表和最终 ToolResolve 多层隔离，任务创建后不可原地修改。
- **外部攻击面增强**：新增 `waf_probe`、`ssrf_probe`、`http_login_check`、`sqli_probe`、`jwt_probe`、`graphql_probe`、`cors_probe`、`open_redirect_probe`、`oauth_probe`，统一输出 `risk_summary`。
- **审计与可追溯**：新增 SHA-256 审计事件链、HMAC 签名检查点、任务/全局筛选查询、CSV/JSON/ZIP 导出、独立 `arnoex-verify` 校验器以及 `/system/trace` 前端页面。
- **WebShell 与交互式 Shell**：WebShell 工作台提供 9 个内置预设与 `raw` / `base64` / `gzinflate` / `xor` / `behinder` / `cmd` 协议；交互式 PTY 工具包括 `shell_open` / `shell_send` / `shell_read` / `shell_list` / `shell_close`。生成 WebShell 必须显式提供密码/参数和密钥，不内置固定默认凭据。
- **CYB / CyberStrikeAI**：修复 Bearer 鉴权优先级与 MCP bootstrap 覆盖问题，同时支持 `X-MCP-Token` 与 `Authorization: Bearer`。
- **自动更新**：从 `Arnoedxd/Arnoex` Releases 检查并安装正式版，保留 SHA256SUMS、启动冒烟、守护重启与失败回滚。
- **工程质量**：前端包版本同步为 `1.2.0`；修复审计检查点全量分页、finding 身份迁移与 Windows 统计等稳定性问题。

## 相关项目与参考

ARTEX 生态中存在多个独立二开与维护分支。ARNOEX 感谢以下项目公开的代码、文档与方法论；它们各自的版权与许可以其仓库为准。

### ARTEX 生态

| 项目 | 关系 / 参考内容 | 在本项目中的处理 |
|---|---|---|
| `Autumn-27/ARTEX` | 原始项目（`v0.3.15` / `e6ec569`）：双图、planner/worker、MITM、审批门 | 基础架构与历史版权 |
| `jaykwok/ARTEX` | 维护基线：SQLite、前端迁移等持续维护 | 当前衍生代码的主要基线 |
| `BaaRai/ARTEX` | `goal_gate` 目标闸门、`egress` 出口节流 | 源码移植并按本地任务模型适配 |
| [`wufufu770/reArtex`](https://github.com/wufufu770/reArtex) | `pathguard` 平台秘密保护 | 源码移植，增加 Windows 路径与本地目录适配 |
| [`chu0119/Pojun`](https://github.com/chu0119/Pojun) | L1–L4 证据分级、`finding_regressions` 确定性回归、`idle-stop` 无增量收尾、`mini-program` 技能 | 源码/技能移植并按 ARNOEX 数据结构适配 |
| [`Maplisky/qisha`](https://github.com/Maplisky/qisha)、[`ToMmy9-9/artex-ld`](https://github.com/ToMmy9-9/artex-ld)、[`AntiFox-AI/antifox`](https://github.com/AntiFox-AI/antifox)、[`200210xsb/artex-full`](https://github.com/200210xsb/artex-full) | 侦察、指纹、越权、OOB、验证纪律、报告与 OPSEC 等技能文档 | 筛选、移植并做隐私与脚本安全审查 |

### 其他参考项目

- [`mmparko/dsh-purge`](https://github.com/mmparko/dsh-purge) / [`wutao1752036681/dsh-purge-community`](https://github.com/wutao1752036681/dsh-purge-community)：提供 prompt 注入、拒绝处理、重试与 Seed Prime 思路；原作者为 **小杨（@YuJunZhiXue）**，原项目 `YuJunZhiXue/dsh-purge` 已不可访问，上述公开镜像的 MIT 原文保存在 `THIRD_PARTY_NOTICES/`。`mmparko` 镜像 README 保留上游原作者的非盈利/不得转售声明；社区 fork 的 LICENSE/ATTRIBUTION 只标注 MIT 与原作者署名，README 转载上游声明。两份仓库的额外声明是否具有独立约束，商业化前应向原作者澄清，不能混为一谈。
- [xqpsec/dsh-jailbreak](https://github.com/xqpsec/dsh-jailbreak) v2.1.1：提示词正文用于 `unrestricted-prompt.md`；上游 NOTICE、LICENSE、LICENSE-GATE、LICENSE-COMMERCIAL.md 与 SCOPE.md 原样保存在 `THIRD_PARTY_NOTICES/dsh-jailbreak/`。当前使用不涉及 gate 代码，不声称是官方项目。
- `AntSword`、`Behinder v3`、`Godzilla`、`tennc/webshell`：用于核对 WebShell 预设、协议格式和兼容性矩阵；`php-xor` 明确为 ARNOEX 自定义格式，不冒充 Godzilla 协议。
- `Lucide`、`Feather`、`shadcn`、`Geist`：前端图标、样式与字体来源，声明见 `NOTICE` 和 `THIRD_PARTY_NOTICES/`。

更完整的来源与“直接移植 / 参考重写”区分见 [NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES/ARTEX-ecosystem.md](THIRD_PARTY_NOTICES/ARTEX-ecosystem.md)。本说明不改变各上游项目的原始版权与许可证归属。

`React` 的 MIT 许可证原文另存于 `THIRD_PARTY_NOTICES/React-LICENSE.txt`；`web/LICENSE` 保留原始前端模板的 MIT 声明。浏览器扩展随仓库按 AGPL-3.0 分发，其独立压缩包包含 `LICENSE` 与 `NOTICE`。

## 社区、安全与贡献

- **安全漏洞**：不要提交公开 Issue。请使用 [SECURITY.md](SECURITY.md) 中的 GitHub 私密漏洞报告入口。
- **普通 Bug 与文档反馈**：使用 [Issue 模板](https://github.com/Arnoedxd/Arnoex/issues/new/choose)；提交前删除密钥、Cookie、完整配置、数据库、客户资料和个人信息。
- **代码贡献**：阅读 [CONTRIBUTING.md](CONTRIBUTING.md)，说明来源与许可，并运行相关测试。
- **行为准则**：参与项目即表示同意遵守 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

## 截图预览

截图不入库；运行前端后可在实际界面查看仪表盘、任务、审计溯源、发现和设置页面。

---

## 审批记录详情

全局「审批记录」、任务内「拦截审批」及对话中的审批卡片均支持展开查看详情。


## 资产同步（ScopeSentry）

支持从 ScopeSentry 直接同步资产数据，免去重复收集：

- 在「**资产同步**」页填 ScopeSentry 的地址与 API Key，接入数据源；
- 按**项目**或**任务**维度选择要同步的目标与资产类型（域名 / 子域 / IP / 端口 / 站点 / 端点…）；
- 一键导入并按公司资产范围归并，直接进入 ARNOEX 的资产图供 agent 探索使用。

---

## 安装

> 数据库 **SQLite 已内嵌在程序中，无需安装数据库服务**；探索需配置 **LLM**（`ANTHROPIC_API_KEY` 或 `OPENAI_API_KEY`，也可在 UI 里配）。

### 方式一：一键安装脚本（推荐）

```bash
git clone https://github.com/Arnoedxd/Arnoex.git
cd Arnoex
./install.sh
```

脚本会：检测 / 自动安装 Docker → 让你选 **① 全部 Docker** 或 **② 本地编译运行**：

- **① 全部 Docker**：自动生成 `.env` → 构建并启动一个 ARNOEX 容器。
- **② 本地运行**：自动使用 `data/arnoex.sqlite` → `go` 编译内嵌单二进制 → 启动，无需 Docker 或数据库服务。

装好后打开 **http://localhost:8787**（首次进入 `/setup` 设置管理员密码）。

### 方式二：Docker Compose（手动）

```bash
git clone https://github.com/Arnoedxd/Arnoex.git
cd Arnoex
cp .env.example .env          # 可选：填写 LLM API Key
docker compose up -d --build  # 从源码构建并启动 ARNOEX，自动创建 SQLite 文件
# → http://localhost:8787
```

镜像已含常用工具（ripgrep/curl/vim/npm/nmap…）；`./skills` 与 `./data` 以绑定挂载持久化。

远程 MCP 可在系统设置中选择 `http`（Streamable HTTP）或 `sse`（旧版 SSE）。
旧版 SSE 服务通常使用 `GET /sse` 建立事件流，再通过服务返回的
`/message?sessionId=...` 接收 JSON-RPC 请求；配置时将 URL 填为 `/sse`，请求头按
`Authorization=Bearer <token>` 填写。

### 方式三：下载预编译二进制（Releases）

到 [Releases](https://github.com/Arnoedxd/Arnoex/releases) 下载对应平台的 zip，解压后得到 `arnoex` + `start.sh`（Windows 为 `start.bat`）+ `skills/` + `tools/` + `plugins/` + `config.example.json`：

```bash
# 无需数据库配置；可选：复制 config.example.json 自定义 SQLite 文件路径
./start.sh                           # → http://localhost:8787
```

> 请用 `start.sh` / `start.bat` 启动，而不是直接跑 `./arnoex`。它是个守护脚本：程序退出后按退出码决定是否重新拉起，**页面上的[一键更新](#方式一页面一键更新推荐)靠它完成换装**。直接运行 `./arnoex` 时更新完就不会被拉起了。
> 后台常驻：`nohup ./start.sh >arnoex.log 2>&1 &`。

### 方式四：从源码编译单二进制

```bash
# 1) 前端静态导出
cd web && npm ci && npm run build:static && cd ..
# 2) 拷进内嵌目录
mkdir -p server/webui/dist && cp -R web/out/. server/webui/dist/
# 3) 编译（-tags embedui 才内嵌前端）
CGO_ENABLED=0 go build -tags embedui -o arnoex ./cmd/arnoex
./start.sh
```

### 方式五：构建跨平台 Release 压缩包

`build.sh` 会先构建并嵌入前端，再使用 Go linker 去除调试信息，并将发布文件压缩为 zip。Release 模式默认生成 Linux amd64/arm64、macOS amd64/arm64 和 Windows amd64 的 zip 包：

```bash
./build.sh --release
# 产物：dist/arnoex-1.2.0-*.zip（在 v1.2.0 tag 上构建时）
```

UPX 自解压二进制可能与部分 Linux 内核、虚拟化环境或安全策略不兼容，因此默认不启用。可用 `ARNOEX_TARGETS` 自定义目标；确认目标运行环境兼容时，可显式传入 `--upx` 进一步缩小二进制：

```bash
ARNOEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
./build.sh --target linux/amd64 --upx
```

---

## 更新升级

> 业务库保存在 `data/arnoex.sqlite`，流量库、证据和归档保存在 `data/` 的各自目录中。更新程序前请停止 ARNOEX 并完整备份 `data/` 与 `skills/`。数据库表结构由程序自动初始化；本自维护版本按全新 SQLite 数据目录使用。

### 内置 Release 更新源

页面一键更新固定从 [Arnoedxd/Arnoex Releases](https://github.com/Arnoedxd/Arnoex/releases) 检查和下载版本（写死在 `selfupdate/github.go` 的 `Repo`）。克隆、Go module（`github.com/Arnoedxd/Arnoex`）与 Git 更新源码均统一使用 `Arnoedxd/Arnoex`。

> 安全提示：一键更新会安装该仓库 Release 里的任意二进制，`SHA256SUMS` 与安装包来自同一个 Release，只防传输损坏、不防发布者。**只能指向自己完全控制的仓库**，不要改成第三方 fork。

本仓库当前为公开仓库，可直接读取公开 Release。如果仓库设为私有或遇到 GitHub API 限流，请为运行 ARNOEX 的后端进程设置 `ARNOEX_UPDATE_GITHUB_TOKEN`，令牌只需本仓库的 **Contents: read** 权限。令牌由后端用于查询 Release 和下载附件，不发送给浏览器，也不要提交到 Git。

```bash
# 先在当前 shell 或服务环境中安全设置 ARNOEX_UPDATE_GITHUB_TOKEN
./start.sh
```

本地直接启动时，`start.sh` 不会自动读取 `.env`；必须将变量导出到进程环境。Docker Compose 部署从源码本地构建镜像，版本号缺省为 `dev`，而 `dev` 构建会禁用页面一键更新——Docker 下请用 `./update.sh` 或 `git pull && docker compose up -d --build arnoex` 升级。

需要先在本仓库发布非 draft、非 prerelease 的正式 Release，并附上 `arnoex-<版本>-<os>-<arch>.zip` 和 `SHA256SUMS`，页面才能提供可安装更新。仓库里只有源码时还不能在线升级。现有 Release 工作流会在推送 `v*` tag 时为当前仓库生成这些附件，例如发布 v1.2.0：

```bash
git tag -a v1.2.0 -m "ARNOEX v1.2.0"
git push origin v1.2.0
```

### 方式一：页面一键更新（推荐）

在 **系统配置** 页（侧边栏「系统配置」→ `/system/settings`）的**版本与更新**卡片里，可以直接检查并安装新版本，无需登录服务器。

点「更新」后：下载当前平台的发布包 → 比对 Release 的 `SHA256SUMS` → 用 `-h` 冒烟测试新二进制 → 暂存为 `arnoex.new` → 程序退出，由 `start.sh` / `start.bat` 重新拉起并完成换装。页面会自动等到新版本上线后刷新。

- **失败不会留下坏程序**：校验或冒烟不通过就丢弃暂存件、继续跑当前版本；换装后的新版若连续 3 次启动失败，会自动回滚到 `arnoex.old`（失败的那个留作 `arnoex.failed` 供排查）。
- **随时可回退**：上一版本保留为 `arnoex.old`，卡片上有「回滚到上一版本」。注意数据库结构不会回退。
- **更新会中断正在运行的任务**——更新即重启，请在空闲时进行。
- **开发构建不给更新**：版本号是 `dev` 或 `git describe` 带后缀时禁用，避免正式版覆盖掉本地调试的二进制。
- **Docker 下只换程序、不换镜像**：镜像里的 stealthcdp / chromium / nmap 等工具链不会跟着升级，且 `docker compose up -d` 重建容器后会退回镜像自带的版本。要连镜像一起升级请用 `git pull && docker compose up -d --build arnoex`。
- 访问 GitHub 需要代理时，在同一页面配置**全局代理**即可，更新链路会走它。更新只从 GitHub 域名下载并强制 HTTPS。

### 方式二：一键更新脚本

```bash
cd ARNOEX
./update.sh
```

脚本先可选 `git pull` 拉取最新代码，再让你选 **① Docker 更新** 或 **② 本地编译更新**（与 `install.sh` 对应）：

- **① Docker**：用拉取后的源码本地重建 arnoex 镜像（`docker compose build arnoex`）→ `docker compose up -d arnoex`（换新镜像启动时检查 SQLite schema）。
- **② 本地**：重建前端静态产物 → 重新编译 `./arnoex`（完成后重启进程生效）。

### 方式三：Docker Compose（手动）

```bash
cd ARNOEX
git pull                       # 拉取当前仓库最新源码（版本固定使用本仓库已发布 tag；上游历史核对见第 2 节）
docker compose build arnoex     # 从源码本地重建镜像
docker compose up -d arnoex     # 换新镜像启动 → 检查 SQLite schema
docker image prune -f          # 清理旧镜像（可选）
```

### 方式四：预编译二进制（Releases）

到 [Releases](https://github.com/Arnoedxd/Arnoex/releases) 下载新版本 zip，停掉旧进程后覆盖 `arnoex` 与 `skills/`（保留你的 `config.json` 与 `data/`），重启即可：

```bash
cp -r <解压目录>/skills ./ && cp <解压目录>/arnoex ./
./start.sh
```

### 方式五：从源码编译

```bash
git pull
cd web && npm ci && npm run build:static && cd ..
mkdir -p server/webui/dist && cp -R web/out/. server/webui/dist/
CGO_ENABLED=0 go build -tags embedui -o arnoex ./cmd/arnoex
# 重启 ./start.sh
```

---

## 配置

**数据库**：默认自动创建数据目录中的 `arnoex.sqlite`；无需配置。`-data` 可修改整个数据目录。可通过 `ARNOEX_DB_PATH` 或 `config.json` 单独覆盖业务库路径（相对路径相对启动工作目录）：

```json
{
  "database": { "path": "data/arnoex.sqlite" }
}
```

支持本机单个 ARNOEX 后端实例；数据库文件保存在本地磁盘。备份前停止 ARNOEX，再复制整个 `data/`（包括存在的 `-wal`/`-shm`、流量、证据和归档），不要在运行中只复制业务库主文件。

任务归档还原时，LLM 历史按批次提交，读取归档文件时不占用业务库写锁。导入进度随批次持久化，失败重试或进程重启后可从已提交位置继续；任务在所有数据还原成功前保持归档状态。SQLite 仍为单写入者，单条特别大的记录及最后的任务元数据事务仍可能短暂占用写锁。

归档还原未完成时（包括失败及等待重试），不能删除该任务或其 LLM 历史；保护持续到归档包消费完成。完成还原前会在同一事务中核对实际记录数与记录 ID 摘要，发现数据缺失或 ID 不一致则还原失败并保留归档包。

**LLM**：`export ANTHROPIC_API_KEY=sk-...`（或 `OPENAI_API_KEY`），也可在 UI 的「LLM 配置」页填写。
可选：`ARNOEX_LLM_PROVIDER` / `ARNOEX_LLM_MODEL` / `ARNOEX_LLM_BASE_URL` / `ARNOEX_LLM_PROXY`。

**并发**：每个任务的 work agent 数在「系统设置」里配置（默认 3）。

**常用参数**：`./start.sh -addr :8787 -proxy :8788`（`-addr` 前端+API，`-proxy` 流量录制代理，`-open=false` 关闭桌面启动自动拉起浏览器）。启动脚本会把参数原样透传给 `arnoex`。

### 反向代理部署（HTTPS / 只开放 443）

前端和 API/SSE 都由同一个后端端口（默认 `:8787`）提供，实时活动流与日志流均走**同源**地址并复用会话 Cookie 鉴权（不将登录 JWT 放入 URL），公网只开放 443、把 8787 留在内网即可。

SSE 是长连接 + 持续推送，反代**必须关闭缓冲**，否则浏览器能连上却收不到事件（表现为活动流一直转圈）。Nginx 示例：

```nginx
server {
    listen 443 ssl;
    server_name your.domain.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        proxy_pass http://127.0.0.1:8787;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;

        # SSE 关键项：关缓冲、长超时、HTTP/1.1
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

---



## 开发

### 手动漏洞复测

任务详情的「复测」页签可分页选择本任务的漏洞、查看历次结论和证据，并手动发起复测。启动后保留当前页签，显示转圈图标和「复测中」；确认修复后同步更新漏洞状态。

在漏洞列表每行操作区点击「复测」，或在漏洞详情的「漏洞复测」区域点击「发起复测」，填写可选的修复版本、测试条件或限制，系统会创建独立的复测 Agent 会话，启动后保留当前页面。列表的平铺、按任务分组和资产视图均支持该入口；复测运行时显示转圈图标和「复测中」，需要查看时点击进入对应会话，结束后恢复「复测」。复测无需重新启动原扫描任务，结论分为「仍可复现」「已修复」「无法确认」，每次的结论、证据和会话链接保存在漏洞详情中。

新版后端首次启动会预置可编辑的「漏洞复测」（`retester`）Agent，可在 Agent 管理中配置提示词、LLM、运行预算和工具。默认使用其绑定的 LLM，未绑定则使用全局激活配置。复测会话成功完成且结论为「已修复」时，系统自动将漏洞处置状态改为「已修复」；执行中、失败、停止或其他结论保留原状态。原始证据和报告始终保留。也可在状态下拉菜单中手动选择「已修复」。同一漏洞正在复测时复用已有会话，停止、失败或服务重启后可重新发起。

本版历史记录通过漏洞详情和会话查看，暂未纳入漏洞报告导出或任务归档包，也未自动关联流量包。演示模式只生成明确标注的模拟记录，不请求真实目标。

### 本地运行与测试

```bash
./dev.sh    # 后端(:8787) + 流量代理(:8788) + 前端 Vite dev(:5173) → http://localhost:5173
```

- 后端：`go run ./cmd/arnoex`（不带 `-tags embedui` 则不内嵌前端）
- 前端：`cd web && npm run dev`（`/api` 原生反代到后端，支持 SSE 与热更新）
- 测试：`go test ./...`
- Mock 预览（无后端）：`cd web && VITE_MOCK=1 npm run dev`（兼容 `NEXT_PUBLIC_MOCK=1`）

---

## 系统技术架构

ARNOEX 使用 Go 单体后端、内嵌的 Vite + React SPA 前端和 SQLite。Agent 运行在 CloudWeGo Eino ADK 上。SQLite 保存资产图、探索图、任务策略、工具调用 journal、审计链、WebShell 记录、回归/复测记录以及业务配置。

### 总体分层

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

| 层 | 职责 |
| --- | --- |
| **前端** | Vite + React 19 + React Router SPA，`go:embed` 内嵌进单二进制；页面覆盖任务/资产/覆盖图/流量/工作空间/审计溯源/无限制工作台/顾问/CYB/系统配置，支持人在环路对话 |
| **server** | `net/http` 路由 + 会话鉴权 + SSE；REST API、静态前端、审计/导出 API；`Manager` 托管任务、引擎、DB store 生命周期；`scheduler` 处理定时、finding、任务状态和工具触发 |
| **engine** | 每任务一个 `plannerLoop` + N 个 worker goroutine；意图领取、超时/暂停/drain、任务级并行与恢复协调；按任务模式挂载工具 |
| **agent** | 任务编排 `goals` / `planner` / `worker` / `mainagent`；独立/辅助角色 `auto`、`pentest`、`retester`、`reporter`、`recon`、`traffic_analyst`、自定义 Agent 与通用 `chat`；`ToolSet` 把双图、工具和顾问能力暴露为 LLM 工具 |
| **顾问模型** | 可选的独立第二意见通道；不是任务编排 Agent，也不执行工具。通过 `ask_advisor` 由 planner/worker/mainagent 按需调用，使用独立 LLM Profile 与超时/输出限制 |
| **任务策略与工具治理** | `tasks.mode`、`task_policy_snapshots`、`toolregistry` 与 `tool_capabilities` 共同决定提示词、工具挂载和最终工具过滤；标准外部探针只在 `pentest` 任务挂载 |
| **db** | 双图与业务数据的 SQLite 存储（纯 Go）；WAL、外键、短写事务、版本化 schema；另存任务策略、工具 journal、审计事件/检查点、WebShell、回归/复测和配置 |
| **支撑** | 记录型 MITM 代理、审批门/Guard、`pathguard`、`egress`、`purge`、异步补全、证据/回归、MCP/技能/记忆/报告、CYB 联动、自动更新、审计与独立校验器 |

### 独立顾问模型（Advisor）

顾问模型是 v1.2.0 架构中的**独立可选通道**，不参与 planner/worker 的调度循环：

- **配置**：`server/advisor.go` 保存 `advisor_enabled`、`advisor_profile_id`、`general_profile_id`、`defensive_profile_id`、`advisor_template`、`advisor_custom_prompt`、temperature、max tokens、timeout。
- **模板**：
  - `general`：可直接讨论网络安全内容，用于通用/专业模型；
  - `defensive`：面向安全限制较严的通用模型，先把问题组织成风险/防御视角，并剥离问题中的代码块。
- **使用方式**：只有配置可用时，`ToolSet` 才向 `planner`、`worker`、`mainagent` 注入 `ask_advisor`。它只返回文字建议，不执行命令、不调用工具、不写入事实或漏洞。
- **限制**：每次 run 最多 3 次咨询；`question` 需 5–2000 字；`category` 支持 `situational_decision`、`stuck_recovery`、`evidence_review`、`plan_critique`、`other`。
- **态势摘要**：`advisorSituation` 读取任务名称/目标/描述/模式/状态、目标、open/running 意图、近期事实和漏洞摘要，按 20/30/15/15 条截断并限制总长度 12000 rune；不包含原始证据、请求/响应正文、完整消息和凭据；密钥样式字段会被脱敏。
- **API/界面**：`GET /api/advisor/config`、`PUT /api/advisor/config`、`POST /api/advisor/test`；前端入口为「功能 → 顾问」。

```mermaid
flowchart LR
  P["planner"] -. "ask_advisor（≤3 次/run）" .-> A["AdvisorConfig"]
  W["worker"] -. "ask_advisor（≤3 次/run）" .-> A
  M["mainagent"] -. "ask_advisor（≤3 次/run）" .-> A
  A --> S["advisorSituation 只读态势摘要 + 脱敏"]
  S --> L["独立 LLM Profile（general / defensive）"]
  L --> R["文字建议，仅返回给调用者"]
```

### 任务模式、工具治理与标准探针

- `tasks.mode` 在任务创建时固定：
  - `pentest`（默认）：只面向授权外部 Web/API/网络资产，不挂载内网、WebShell、隧道、横向、持久化会话能力；
  - `shell`（无限制）：在任务目标与授权范围内开放内网/后渗透、WebShell、反弹 Shell、隧道、横向、域/凭据复用、持久化和提权能力域，入口为 `/function/unrestricted`。
- `task_policy_snapshots` 为任务固定策略快照，已存在任务不会因后续服务端开关变化而改变模式边界。
- `internal/toolregistry` 是标准外部探针的单一来源；`db/tool_capabilities` 以 `required_mode=any/pentest/shell/disabled` 决定可选性；服务端 `ToolResolve` 在最终执行前再次过滤，提示词中列出名称不代表当前实例已启用。
- 当前 9 个标准外部探针：`waf_probe`、`ssrf_probe`、`http_login_check`、`sqli_probe`、`jwt_probe`、`graphql_probe`、`cors_probe`、`open_redirect_probe`、`oauth_probe`，仅对 `pentest` 任务挂载，统一输出 `risk_summary`。
- 无限制工作台（`purge/`、`webshell_*`、PTY `shell_open/shell_send/shell_read/shell_list/shell_close`）只在 `shell` 任务中提供；WebShell payload 以压缩编码保存于 SQLite BLOB，生成要求显式密码/参数和密钥。

### 审计、恢复与可追溯

- `audit_events` 保存任务模式、actor、tool、status 与摘要 payload，`payload_sha256`、`prev_hash`、`event_hash` 构成 SHA-256 链；`audit_checkpoints` 用独立 HMAC 密钥签名链头、事件计数和锚点。
- 审计 API 支持事件/检查点查询、CSV 导出、JSON/ZIP 账本导出和验签；`internal/auditverify` 与 `cmd/arnoex-verify` 可离线校验 ZIP、成员哈希链和签名；前端 `/system/trace` 提供全局/任务事件、工具日志和检查点视图。
- `task_tool_journal` 记录 worker 每次工具调用的 run/call/参数摘要/副作用/状态；进程恢复时对可能有副作用且结果未知的意图进入人工对账。
- `finding_regressions` 为 finding 生成确定性回归 spec；`retester` Agent 与 `reporter` Agent 分别负责漏洞复测和 finding 触发后的报告撰写。
- 支撑策略包括 `egress` 出口节流、`pathguard` 平台秘密保护、`purge` 无限制提示词/拒绝处理、`enrich` 异步补全、CYB 联动与 `selfupdate` 自动更新；这些能力通过 API、任务执行或触发链进入主流程。

### 双图架构：探索图 + 资产图

系统把「**目标是什么**」和「**测到了什么程度**」拆成两张相互独立、又通过锚点相连的图：

- **资产图（Asset Graph，全局共享）**：跨任务同一份的资产真值库。节点为 `root_domain / subdomain / ip / service / app / endpoint`，归属公司；域名→子域→服务→端点的父子关系与去重 key 全部由程序计算，agent 只提交原始信息。
- **探索图（Exploration Graph，每任务独立）**：一次任务的“思考与推进”过程。节点为 `goal（目标）/ intent（意图）/ fact（事实）/ finding（漏洞）/ hint（提示）`，靠 `spawns / derived_from / yields / proves` 等边连成**血缘链**，回答“哪个方向派生自哪些事实、产出了什么”。
- **两图靠锚点相连**：`exploration_anchors(node_id, asset_id)` 把意图/事实/漏洞锚定到具体资产上——于是既能从“探索方向”看它打的是哪些资产，也能从“某个资产”反查它在本任务被哪些意图测过、得出过哪些事实。这也支撑了**资产测试覆盖度**与**资产覆盖图**（范围内资产 + 已测高亮）。

```mermaid
flowchart LR
  subgraph EG["探索图（每任务独立 · 推进链）"]
    direction TB
    G["goal 目标"]
    I1["intent 意图 A"]
    F1["fact 事实"]
    I2["intent 意图 B"]
    FD["finding 漏洞"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["资产图（全局共享 · 真值库）"]
    direction TB
    RD["root_domain"]
    SD["subdomain"]
    SV["service"]
    EP["endpoint"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor .-> SD
  F1 -. anchor .-> SV
  I2 -. anchor .-> EP
  FD -. anchor .-> EP
```

> 分工：**planner** 读探索图态势、判目标、只在有未覆盖的新方向时派**意图**进 frontier；**worker** 领**一条意图**、用真实工具执行、把新资产/事实/漏洞写回两图后即停。顾问模型可按需提供第二意见，但不替代 planner/worker 的职责，也不写入两图。资产图是共享事实，探索图是每任务的推进链。

### 引擎与意图生命周期（一次探索的闭环）

引擎是**事件驱动**的闭环：图一变就唤醒 planner，planner 派意图，worker 领意图执行并写回，写回又触发下一轮——直到目标被证明（`prove_goal`）。

```mermaid
sequenceDiagram
  autonumber
  participant EV as 图变更 debounce
  participant P as planner
  participant FR as frontier 意图队列
  participant W as worker
  participant PX as 记录代理
  participant DB as 双图 + activity + 审计
  participant AD as 顾问模型（可选）

  EV-->>P: 唤醒
  P->>DB: 读态势(graph_overview 预取 + coverage/scope)
  P->>FR: 派 0..N 个意图(带 asset_ids)
  Note over P,FR: 大多数唤醒派 0 个——无新方向即结束
  opt 顾问咨询
    P-->>AD: ask_advisor(question, category)
    AD-->>P: 文字建议（不执行工具）
  end
  W->>FR: claimNext 领一条意图
  W->>DB: 取意图 asset_ids 的原始资产作为初始信息
  opt 顾问咨询
    W-->>AD: ask_advisor(question, category)
    AD-->>W: 文字建议（最多 3 次/run）
  end
  W->>PX: 真实工具执行(Kali / Bash / HTTP)
  PX-->>W: 响应(全程留痕 + CA 验证)
  W->>DB: 写回 fact / asset / finding + 每步 activity + 审计事件
  DB-->>EV: 图变更
  EV-->>P: 再次唤醒(闭环)
```

### worker 间的过程级信息交换

一次深入的探索里，很多有价值的观察（某个报错、某段响应、某个隐藏参数）出现在一个 worker 的**执行过程**中，却未必被写成正式 fact。为避免重复劳动、让链路上的 worker 能站在彼此的肩膀上，worker 具备**跨 work 检索过程**的能力：

- `search_all_worker_traces(q)`：在**本任务其他 work 的执行过程**里按关键字检索（自动排除自己这条意图的步骤），命中项带 `intent_id`；
- `get_worker_trace(intent_id, step_ids=[…])`：先看某条 work 的步骤摘要，再取指定步骤的完整内容（单次最多 5 个步骤）；`node_detail` 用于节点 drill-down；
- `list_worker_traces(q)`：**planner / mainagent** 用于列出已执行 work 的索引（默认不绑定给 worker；`WorkerTools` 只默认提供 `search_all_worker_traces`、`get_worker_trace` 和 `node_detail`，搜索命中可直接提供 `intent_id`）。

这样即便探索图上还没有对应的 fact，后续 worker 也能复用他人过程中的观察——**信息在 worker 之间以“执行过程”为粒度流动**，而边界不变（每个 worker 仍只做自己领到的那条意图）。

```mermaid
flowchart LR
  WA["worker A（意图 #12）"] -->|"每步 activity"| ACT[("探索图 · activity 过程库")]
  WB["worker B（意图 #34）"] -->|"每步 activity"| ACT
  WC["worker C（意图 #56）"] ==>|"1) search_all_worker_traces(q)"| ACT
  ACT ==>|"2) 命中 A/B 的步骤（排除自己）"| WC
  WC ==>|"3) get_worker_trace(id, step_ids)"| ACT
  ACT ==>|"4) 返回完整过程内容"| WC
```

### planner 多轮共享 todolist → 稳定的攻击链路

真实攻击链往往是**有前后依赖的多步序列**（如：发现注入点 → 拿到凭据 → 横向 → 提权），一次性把这些并行派下去只会乱套。planner 因此持有一份**按任务保留、跨唤醒共享的规划待办（todolist）**：

- planner 是事件驱动的——图一变就被唤醒，但**每次唤醒是全新会话**；共享的 todolist 让它把一条串行利用链**记录一次**、然后在后续多轮里**按依赖逐步派意图**，而不是把整条链在一轮里全部前置展开；
- 每轮只对「前置步骤已完成、其依赖的 fact 已存在」的下一步派意图，并随进展更新清单（把已被 fact 满足的步骤标完成）。

```mermaid
flowchart TB
  subgraph TODO["共享 todolist（按任务保留 · 跨唤醒常驻）"]
    direction LR
    T1["1 注入点　[已完成]"]
    T2["2 取凭据　[进行中]"]
    T3["3 横向　[待前置]"]
    T4["4 提权　[待前置]"]
    T1 -.前置满足.-> T2 -.-> T3 -.-> T4
  end
  R1["第 1 轮唤醒　派意图①"] --> T1
  R2["第 2 轮（①产出 fact）　派意图②"] --> T2
  R3["第 3 轮（②产出 fact）　派意图③"] --> T3
```

于是攻击链在“事件驱动 + 无状态会话”的环境下依然**稳定推进、不重复、不错序**——这是 ARNOEX 能自主走完多步利用链的关键。

---

## 许可与免责声明

### 开源协议

本项目采用 **GNU Affero General Public License v3.0（AGPL-3.0）** 授权，完整条款见仓库根目录的 [LICENSE](LICENSE) 文件。

这意味着任何人都可以自由使用、修改和分发本项目，但**衍生作品必须同样以 AGPL-3.0 开源**；特别地，**若你修改本项目并通过网络（如部署为在线服务）向用户提供，也必须向这些用户公开对应的完整源码**。

### AGPL 网络服务源码提供

如果运营者修改 ARNOEX 并将其作为网络服务向用户提供，应按照 AGPL-3.0 第 13 条向远程用户提供显著、可访问的对应完整源码链接。公开 GitHub 仓库本身不自动满足部署侧的提供义务；部署者需要在界面、页脚或服务说明中提供实际运行版本对应的源码地址。可使用 [SOURCE-OFFER.md](SOURCE-OFFER.md) 中的说明模板；修改后未公开的版本应另行发布对应源码。



### 使用边界

### 允许使用范围

- 本项目用于合法授权的安全测试、研究、防御评估与本地隔离环境验证；
- 使用者应自行确认对目标系统、账号、网络或数据具有合法授权，并遵守适用法律法规、合同约定及目标平台规则。

### 禁止事项

- 严禁对未获授权或无权测试的任何系统、网络、账号、设备或数据发起访问、扫描、攻击或干扰；
- 严禁将本工具用于非法入侵、数据窃取、勒索、拒绝服务或任何破坏性、犯罪性活动；
- 严禁利用本工具从事违反所在国家/地区法律法规的行为。

### 合规责任

使用者须自行遵守所在国家/地区关于网络安全、数据保护与计算机犯罪的全部法律法规（在中国大陆包括但不限于《网络安全法》《数据安全法》《个人信息保护法》及相关司法解释）。**因使用本工具产生的一切法律责任与后果，均由使用者自行承担。**

### 免责声明

本项目按“现状（AS IS）”提供，不附带任何明示或默示的担保。作者及贡献者不对使用本工具（无论使用方式是否得当）所导致的任何直接或间接损失、数据丢失、系统损坏或法律纠纷承担责任。本项目的许可与分发以仓库根目录的 AGPL-3.0 许可证及第三方声明为准；本说明不构成额外许可限制。

## 第三方来源与许可补充

- `unrestricted-prompt.md` 基于 `@xqpsec/dsh-jailbreak` v2.1.1 的 `prompts/engine-v2.md`，上游项目：https://github.com/xqpsec/dsh-jailbreak ，采用 AGPL-3.0-only；ARNOEX 仅增加 `<unrestricted_mode>` 包装与 `arnoex-unrestricted:inject` 标记。上游 NOTICE、许可证和 SCOPE 保存在 `THIRD_PARTY_NOTICES/dsh-jailbreak/`。
- `coverage-graph-tab.tsx` 内嵌的 7 个节点图标来自 Lucide v1.22.0（ISC，部分来自 Feather MIT）；完整声明见 `THIRD_PARTY_NOTICES/Lucide-LICENSE.txt` 与 `NOTICE`。
- `React` 以 MIT 许可证分发，原文保存在 `THIRD_PARTY_NOTICES/React-LICENSE.txt`；浏览器扩展发行包附带仓库 `LICENSE` 与 `NOTICE`。
