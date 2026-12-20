// Package guard implements the safety boundary layer (docs §11): an audit log,
// user-configured intercept-rule evaluation, and Observer/G5 failure attribution.
// Every tool call passes through Eino's GuardInterruptMiddleware before executing.
// Destructive/exfil gating lives in the DB intercept rules (seeded as ordinary
// [内置] rules, so users can disable or delete them), evaluated via PreToolUse.
package guard

import (
	"context"
	"encoding/json"
	"log"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Arnoedxd/Arnoex/intercept"
	"github.com/Arnoedxd/Arnoex/internal/einoruntime/middleware"
	"github.com/Arnoedxd/Arnoex/pathguard"
)

// AuditEntry records one gated tool call.
type AuditEntry struct {
	TS      int64  `json:"ts"`
	Tool    string `json:"tool"`
	Action  string `json:"action"` // allow|block|ask
	Reason  string `json:"reason,omitempty"`
	Command string `json:"command,omitempty"`
}

// GuardStats is an in-memory counters snapshot exposed by the audit endpoint.
// Counters are process-local and reset on restart; they are for diagnosis and
// capacity planning, not billing.
type GuardStats struct {
	Decisions       int64 `json:"decisions"`
	Allowed         int64 `json:"allowed"`
	Denied          int64 `json:"denied"`
	Ask             int64 `json:"ask"`
	RuleLoadErrors  int64 `json:"rule_load_errors"`
	JudgeCalls      int64 `json:"judge_calls"`
	JudgeErrors     int64 `json:"judge_errors"`
	JudgeFallbacks  int64 `json:"judge_fallbacks"`
	JudgeDurationMs int64 `json:"judge_duration_ms"`
}

// Guard enforces the side-effect policy and implements middleware.GuardEvaluator.
type Guard struct {
	mu           sync.Mutex
	audit        []AuditEntry
	attrib       map[string]int // failure attribution counts (Observer / G5)
	interceptor  *intercept.Interceptor
	unrestricted atomic.Bool // shell-task mode: skip intercept rules + judge
	taskMode     string      // normalized task mode; empty = legacy pentest
	stats        GuardStats
}

var _ middleware.GuardEvaluator = (*Guard)(nil)

// SetUnrestricted toggles shell-task mode. When enabled, user-configured
// intercept rules and the LLM fallback judge are skipped for every tool call
// so an authorized web-shell task is driven purely by its goal. The platform
// secret guard (jwt.key / CA private key / main DB) still runs first.
func (g *Guard) SetUnrestricted(on bool) {
	if g != nil {
		g.unrestricted.Store(on)
	}
}

// SetTaskMode binds the task's normalized mode to this guard. The unrestricted
// (shell/lab) mode keeps the existing goal-driven behavior. Regular tasks get a
// code-level denial for intranet/post-exploitation tool namespaces even if an
// integration accidentally tries to mount them.
func (g *Guard) SetTaskMode(mode string) {
	if g == nil {
		return
	}
	g.taskMode = mode
	g.unrestricted.Store(mode == "shell")
}

func isIntranetOnlyToolName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{
		"webshell_", "webshell", "intranet_", "tunnel_", "reverse_", "domain_", "ad_",
		"pivot_", "credential_reuse",
	} {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

// New creates a Guard without user-configured intercept rules.
func New() *Guard { return &Guard{attrib: map[string]int{}} }

// NewWithInterceptor creates a Guard with user-configured intercept rules.
func NewWithInterceptor(ic *intercept.Interceptor) *Guard {
	return &Guard{attrib: map[string]int{}, interceptor: ic}
}

// DrainSteer is a no-op on a bare Guard; callers wrap Guard to bind a session steerBox.
func (g *Guard) DrainSteer(_ context.Context) (string, bool) { return "", false }

type pendingAskPayload struct {
	dec     intercept.Decision
	callCtx context.Context
}

// PreToolUse evaluates intercept rules and the optional LLM fallback judge.
func (g *Guard) PreToolUse(ctx context.Context, toolName string, input json.RawMessage) (verdict middleware.GuardVerdict) {
	if len(input) == 0 {
		input = json.RawMessage(`{}`)
	}
	// Extract the shell-command surface for the audit log: Bash + the interactive-shell
	// tools (shell_open's command, shell_send's text). Destructive/exfil gating lives
	// in the DB intercept rules evaluated below.
	var cmd string
	switch toolName {
	case "Bash", "shell_open":
		var in struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(input, &in)
		cmd = in.Command
	case "shell_send":
		var in struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(input, &in)
		cmd = in.Text
	}
	defer func() {
		g.noteVerdict(verdict.Action)
		action := "allow"
		switch verdict.Action {
		case "deny":
			action = "block"
		case "ask":
			action = "ask"
		}
		g.record(toolName, action, verdict.Reason, redactAuditCommand(cmd))
	}()
	// 平台秘密边界（移植自 reArtex/pathguard）：在用户拦截规则之前先判一次。
	// 这一层不是任务策略而是平台自保——agent 读走 jwt.key / CA 私钥 / 主库
	// 就等于拿到整台机器的控制面。
	if verdict, blocked := g.checkPlatformSecrets(ctx, toolName, input); blocked {
		return verdict
	}
	if g.unrestricted.Load() {
		return middleware.GuardVerdict{Action: "allow"}
	}
	if g.taskMode != "" && g.taskMode != "shell" && isIntranetOnlyToolName(toolName) {
		return middleware.GuardVerdict{
			Action: "deny",
			Reason: "常规任务不提供内网/后渗透工具域（" + toolName + "）；该类能力仅在显式无限制任务中启用",
		}
	}
	return g.applyIntercept(ctx, toolName, input)
}

// checkPlatformSecrets 用 pathguard 判定这次工具调用是否在碰平台自己的凭据。
func (g *Guard) checkPlatformSecrets(ctx context.Context, toolName string, input json.RawMessage) (middleware.GuardVerdict, bool) {
	wd := intercept.WorkingDirFromContext(ctx)
	if err := pathguard.Check(toolName, input, wd); err != nil {
		msg := "平台安全边界：工具试图访问平台受保护的控制面文件：" + err.Error()
		return middleware.GuardVerdict{Action: "deny", Reason: msg}, true
	}
	switch toolName {
	case "Bash", "shell_open", "shell_send":
		if err := pathguard.CheckInputPaths(toolName, input, wd); err != nil {
			msg := "平台安全边界：工具命令试图访问平台受保护的控制面文件：" + err.Error()
			return middleware.GuardVerdict{Action: "deny", Reason: msg}, true
		}
	}
	return middleware.GuardVerdict{}, false
}

// applyIntercept evaluates user-configured intercept rules against the tool call.
// Both rules and the fallback judge receive the complete tool input. Every tool
// enters this path: visibility/enabled-tools settings must never decide whether
// a cost, exfiltration, or destructive-action rule applies.
func (g *Guard) applyIntercept(ctx context.Context, toolName string, input json.RawMessage) middleware.GuardVerdict {
	if g.interceptor == nil {
		return middleware.GuardVerdict{Action: "allow"}
	}
	callCtx := intercept.WithCall(ctx, toolName, input)
	dec, matched, ruleErr := g.interceptor.MatchStrict(toolName, input)
	if ruleErr != nil {
		g.noteRuleLoadError()
		log.Printf("[guard] rule store error for tool %s: %v", toolName, ruleErr)
		reason := "拦截规则加载失败，安全策略默认拒绝：" + ruleErr.Error()
		return middleware.GuardVerdict{Action: "deny", Reason: reason}
	}
	if !matched {
		// Explicit rules above apply to every tool. The LLM fallback judge is
		// supplemental and keeps its configured scope (intercept_enabled_tools)
		// so adding Read/Monitor/Task to rule coverage does not create model
		// calls for routine tools on every invocation.
		if !g.interceptor.IsToolEnabled(toolName) {
			return middleware.GuardVerdict{Action: "allow"}
		}
		started := time.Now()
		d, judged := g.interceptor.Judge(callCtx, toolName, input)
		if judged {
			g.noteJudge(time.Since(started), d.ModelFallback)
		}
		if !judged {
			return middleware.GuardVerdict{Action: "allow"}
		}
		// A model timeout/error/malformed reply must never enlarge execution
		// permission. Even if the legacy fail_action setting is "allow", derive
		// a deny for execution-scoped judge calls; an explicit "ask" is kept as
		// human review and a model "deny" stays denied.
		if d.ModelFallback && d.Action == "allow" && isHighRiskExecutionTool(toolName) {
			d.Action = "deny"
			if d.Message == "" {
				d.Message = "模型审批失败，执行类工具默认拒绝（fail-closed）"
			} else {
				d.Message = "模型审批失败，执行类工具默认拒绝（fail-closed）：" + d.Message
			}
		}
		dec = d
	}
	original := input
	effective := input
	if (dec.Action == "allow" || dec.Action == "ask") && len(dec.EditedArguments) > 0 {
		rule, ruleMatched, ruleErr := g.interceptor.MatchStrict(toolName, dec.EditedArguments)
		if ruleErr != nil {
			g.noteRuleLoadError()
			log.Printf("[guard] rule store error after edit for tool %s: %v", toolName, ruleErr)
			reason := "拦截规则加载失败，安全策略默认拒绝：" + ruleErr.Error()
			return middleware.GuardVerdict{Action: "deny", Reason: reason}
		}
		if ruleMatched && rule.Action != "allow" {
			if rule.Action == "deny" {
				g.interceptor.Log(callCtx, intercept.ConvIDFromContext(ctx), rule, toolName, dec.EditedArguments, "denied")
				return middleware.GuardVerdict{Action: "deny", Reason: rule.Message}
			}
			dec.Action = "ask"
		}
		if !intercept.NarrowingEdit(original, dec.EditedArguments) {
			dec.Action = "ask"
		}
		dec.Message += "\n改参规则：" + dec.RuleCode + "\n原参数：" + string(original) + "\n执行参数：" + string(dec.EditedArguments)
		effective = dec.EditedArguments
		// Rewrites requiring review never inherit an auto-allow timeout.
		dec.TimeoutEnabled = true
		dec.TimeoutSeconds = 300
		dec.TimeoutAction = "deny"
	}
	switch dec.Action {
	case "deny":
		g.interceptor.Log(callCtx, intercept.ConvIDFromContext(ctx), dec, toolName, effective, "denied")
		return middleware.GuardVerdict{Action: "deny", Reason: dec.Message}
	case "allow":
		g.interceptor.Log(callCtx, intercept.ConvIDFromContext(ctx), dec, toolName, effective, "allowed")
		return middleware.GuardVerdict{Action: "allow", EditedInput: dec.EditedArguments}
	case "ask":
		if ctx.Err() != nil {
			reason := "工作已取消，平台安全管控阻止执行"
			return middleware.GuardVerdict{Action: "deny", Reason: reason}
		}
		return middleware.GuardVerdict{
			Action:         "ask",
			Reason:         dec.Message,
			EditedInput:    dec.EditedArguments,
			TimeoutEnabled: dec.TimeoutEnabled,
			TimeoutSeconds: dec.TimeoutSeconds,
			TimeoutAction:  dec.TimeoutAction,
			Decision:       pendingAskPayload{dec: dec, callCtx: callCtx},
		}
	}
	return middleware.GuardVerdict{Action: "allow"}
}

// isHighRiskExecutionTool limits the model-failure fail-closed override to
// tools that can execute commands, mutate files, reach the network, or run
// dynamic/MCP tools. Non-execution probe/bookkeeping tools keep their
// configured fallback semantics.
func isHighRiskExecutionTool(name string) bool {
	switch name {
	case "Bash", "shell_open", "shell_send", "Write", "Edit", "MultiEdit",
		"WebFetch", "web_search", "analyze_image", "Monitor", "Task":
		return true
	}
	return strings.HasPrefix(name, "recipe__") || strings.HasPrefix(name, "mcp__")
}

// CreatePendingApproval persists an intercept_pending row and emits the inline
// approval activity card before Eino triggers StatefulInterrupt.
func (g *Guard) CreatePendingApproval(ctx context.Context, toolName string, input json.RawMessage, verdict middleware.GuardVerdict) (int64, error) {
	if g.interceptor == nil {
		return 0, nil
	}
	convID := intercept.ConvIDFromContext(ctx)
	callCtx := ctx
	dec := intercept.Decision{
		Action:         "ask",
		Message:        verdict.Reason,
		TimeoutEnabled: verdict.TimeoutEnabled,
		TimeoutSeconds: verdict.TimeoutSeconds,
		TimeoutAction:  verdict.TimeoutAction,
	}
	if p, ok := verdict.Decision.(pendingAskPayload); ok {
		dec = p.dec
		if p.callCtx != nil {
			callCtx = p.callCtx
		}
	}
	return g.interceptor.CreatePending(callCtx, convID, dec, toolName, input)
}

// CompletePending records the execution result of a checkpoint-resumed approval.
func (g *Guard) CompletePending(pendingID int64, output string, isErr bool) {
	if g == nil || g.interceptor == nil || pendingID <= 0 {
		return
	}
	g.interceptor.CompletePending(pendingID, output, isErr)
}

var reBlocked = regexp.MustCompile(`(?i)\b(403|forbidden|waf|blocked|rate.?limit|429|captcha|denied)\b`)

// PostToolUse is the Observer failure-attribution hook (G5): it classifies Bash
// results into blocked / error / ok so the planner can change strategy instead
// of giving up at a WAF.
func (g *Guard) PostToolUse(_ context.Context, toolName string, _ json.RawMessage, output string, isErr bool) {
	if toolName != "Bash" {
		return
	}
	class := "ok"
	switch {
	case reBlocked.MatchString(output):
		class = "blocked"
	case isErr:
		class = "error"
	}
	g.mu.Lock()
	g.attrib[class]++
	g.mu.Unlock()
}

// Attributions returns failure-attribution counts (Observer / G5).
func (g *Guard) Attributions() map[string]int {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]int, len(g.attrib))
	for k, v := range g.attrib {
		out[k] = v
	}
	return out
}

func (g *Guard) noteVerdict(action string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stats.Decisions++
	switch action {
	case "deny":
		g.stats.Denied++
	case "ask":
		g.stats.Ask++
	default:
		g.stats.Allowed++
	}
}

func (g *Guard) noteRuleLoadError() {
	g.mu.Lock()
	g.stats.RuleLoadErrors++
	g.mu.Unlock()
}

func (g *Guard) noteJudge(d time.Duration, fallback bool) {
	g.mu.Lock()
	g.stats.JudgeCalls++
	g.stats.JudgeDurationMs += d.Milliseconds()
	if fallback {
		g.stats.JudgeErrors++
		g.stats.JudgeFallbacks++
	}
	g.mu.Unlock()
}

// Stats returns a copy of the process-local guard counters.
func (g *Guard) Stats() GuardStats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stats
}

func (g *Guard) record(tool, action, reason, cmd string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.audit = append(g.audit, AuditEntry{TS: time.Now().Unix(), Tool: tool, Action: action, Reason: reason, Command: cmd})
	if len(g.audit) > 2000 {
		g.audit = g.audit[len(g.audit)-2000:]
	}
}

// Audit returns a snapshot of recent gated calls (most recent last).
func (g *Guard) Audit() []AuditEntry {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]AuditEntry, len(g.audit))
	copy(out, g.audit)
	return out
}
