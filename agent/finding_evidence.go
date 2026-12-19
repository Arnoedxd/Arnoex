package agent

import (
	"strconv"
	"strings"
)

// 证据分级与上报门槛（移植自 Pojun/agent/finding_workflow.go 的 evidenceDisciplineGuidance）。
//
// 为什么需要：本地原先只区分"确认/未确认"两档，实际跑起来最常见的自欺是
// 把"版本号命中某个 CVE""参数看起来可注入""报错里出现了 SQL 关键字"当成已确认
// 漏洞入库。这类 finding 一旦进报告，要么被厂商驳回，要么复测不了。
//
// 这里借鉴 Shannon 的 L1–L4 证据阶梯，把它做成**代码固定注入的 guidance**
// （不进 DB 可编辑的 prompt 正文）：升级即生效，用户改自己的 agent prompt 也不会
// 把它改没，和 workerTrafficBlock / artifactSpec 同一个模式。

const evidenceDisciplineGuidance = `

**证据分级与上报门槛（调 report_finding 之前先自查）**：
- 证据分四级：
  - **L1**：接口有响应，参数被后端处理（能观测到差异，但没证明影响）；
  - **L2**：证明输入真实影响了后端逻辑（引号闭合、条件真假差异、报错差异、时序差异）；
  - **L3**：真实影响达成（数据外带、越权读到他人数据、命令执行回显、登录绕过）；
  - **L4**：关键影响（全量数据、系统接管、批量凭据泄露）。
- **只有达到 L3 才允许上报 critical / high**；L2 最多报 medium，并在 evidence 里写清利用条件；
  L1 不要报漏洞，记进 TodoWrite 存疑项，继续验证。
- 被挡住时先问一句：**挡住你的是"安全机制"（输入校验、权限判定、框架/ORM 防护、参数化查询），
  还是"外部运维约束"（网关、WAF、IP 白名单、组件未部署、网络隔离）？**
  安全机制挡住 = 不是漏洞（顶多写加固建议），不要上报；外部约束挡住 = 可以上报，但 evidence
  必须写明该前置条件，severity 按"绕过该约束后实际能拿到什么"评估并注明。
- 观察 ≠ 推断：evidence 只写你**亲眼看到的**请求/响应原文与命令输出；从响应里"推断出"的
  结论写进 summary 或分析，不能当作证据。
- severity 自查：给 critical / high 之前自问"最终谁受损、攻击者拿到了什么本不该拿的东西？"
  如果理由里出现"需要管理员配合 / 影响有限 / 本来就能看到"，那就不该评高危——
  **你的理由不能反驳你的定级**。critical 只留给：无权限或零前置，直接拿到敏感数据或执行命令。`

// findingGateGuidance 是给 report_finding 调用点用的短版提醒（挂在工具描述后面）。
const findingGateGuidance = "\n上报前自查证据等级：L1 不报、L2 最高 medium、**critical/high 必须 L3+**（真实达成影响，而不只是可观测差异）。evidence 只写亲眼看到的请求/响应原文与命令输出，推断写进 summary。"

// severityEvidenceNote 在 critical/high 但证据明显偏薄时给一条**非阻塞**提醒。
//
// 为什么不做硬拒绝：渗透现场的合法高危常常只有一条命令回显（`id` 输出、一条
// UNION 结果），机械的"证据必须多长/含多少关键字"会把真洞拦下来。硬拦的代价
// 是漏报，而漏报比"报了一个带提醒的高危"更糟。所以这里只把判断依据摆到
// 调用方和操作员眼前，由人和后续的复测环节决定，而不是替他们做决定。
//
// 判定口径（全部基于可观测特征，不做语义理解）：
//   - 证据为空或极短（< 40 字符）→ 几乎不可能承载 L3；
//   - 证据里没有任何"回显样"内容（既没有 HTTP 报文特征，也没有命令输出特征）。
func severityEvidenceNote(severity, evidence string) string {
	sev := strings.ToLower(strings.TrimSpace(severity))
	if sev != "critical" && sev != "high" {
		return ""
	}
	e := strings.TrimSpace(evidence)
	if e == "" {
		return "⚠ 证据等级自查：severity=" + sev + " 但 evidence 为空。critical/high 要求 L3+（真实达成影响）；若尚未达成，请改判为 medium 或先补验证。"
	}
	if len([]rune(e)) < 40 {
		return "⚠ 证据等级自查：severity=" + sev + " 但 evidence 只有 " + strconv.Itoa(len([]rune(e))) + " 个字符，通常不足以证明 L3。请确认里面是亲眼看到的请求/响应原文或命令输出。"
	}
	// 回显样特征：HTTP 报文 / 命令输出 / 数据库结果，命中任一即认为"像证据"。
	markers := []string{
		"HTTP/", "Content-Type", "Content-Length", "Set-Cookie", // HTTP 报文
		"uid=", "gid=", "root:", "whoami", "nt authority", // 命令回显
		"SELECT", "UNION", "sqlmap", "Parameter:", "DBMS:", // SQL 注入工具输出
		"<script>", "alert(", "onerror=", // XSS 回显
		"{\"", "token", "password", "secret", // 结构化数据外带
	}
	low := strings.ToLower(e)
	for _, m := range markers {
		if strings.Contains(low, strings.ToLower(m)) {
			return ""
		}
	}
	return "⚠ 证据等级自查：severity=" + sev + " 但 evidence 里没有看到请求/响应原文或命令输出样内容。请确认不是仅凭版本号、CVE 匹配或\"看起来可注入\"下的结论。"
}
