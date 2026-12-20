# ARNOEX 系统技术架构

ARNOEX 使用 Go 单体后端、内嵌的 Vite + React SPA 前端和 SQLite。Agent 运行在 CloudWeGo Eino ADK 上。SQLite 保存资产图、探索图、任务策略、工具调用 journal、审计链、WebShell 记录、回归/复测记录以及业务配置。

ARNOEX 在 ARTEX 双图与 planner / worker 闭环之上，重点强化四条主线：

- **任务域隔离**：`pentest` 与 `shell` 通过不可变模式、策略快照、工具注册表和最终 ToolResolve 多层隔离；
- **可验证审计**：SHA-256 审计事件链、HMAC 签名检查点、CSV/JSON/ZIP 导出、离线校验器与 `/system/trace`；
- **独立第二意见**：`ask_advisor` 连接独立 LLM Profile，支持 general / defensive 模板，不执行工具、不修改任务；
- **可恢复执行**：工具调用 journal、恢复对账、finding 确定性回归、复测和报告 Agent。

详细分层、Agent 角色和生命周期见下文。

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
