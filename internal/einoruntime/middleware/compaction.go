package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	einomodel "github.com/Arnoedxd/Arnoex/internal/einoruntime/model"
	"github.com/Arnoedxd/Arnoex/sidequestion"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/adk/middlewares/patchtoolcalls"
	"github.com/cloudwego/eino/adk/middlewares/reduction"
	"github.com/cloudwego/eino/adk/middlewares/summarization"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// CompactionConfig configures ARNOEX's native Eino compaction stack:
// patchtoolcalls + reduction (truncation + clear) + summarization (with skill
// preservation & thinking disabled) + reactive 413 retry circuit breaker.
type CompactionConfig struct {
	Model              model.ToolCallingChatModel
	ContextWindow      int    // default 200000
	MaxOutputTokens    int    // default 8000
	WorkingDir         string // agent tool working directory (Read resolves relative paths here)
	OutputDir          string // directory for offloaded large tool outputs
	ReadFileToolName   string // default "Read"
	SkillToolName      string // default "skill"
	MaxReactiveRetries int    // default 3
	// OnCompacted, when set, receives the non-system compacted conversation
	// messages after Reactive413Middleware succeeds so the runner can persist
	// them even if the turn ends without another model iteration.
	OnCompacted func([]*schema.Message)
}

func (c *CompactionConfig) defaults() {
	if c.ContextWindow <= 0 {
		c.ContextWindow = 200000
	}
	if c.MaxOutputTokens <= 0 {
		c.MaxOutputTokens = 8000
	}
	if c.ReadFileToolName == "" {
		c.ReadFileToolName = "Read"
	}
	if c.SkillToolName == "" {
		c.SkillToolName = "skill"
	}
	if c.MaxReactiveRetries <= 0 {
		c.MaxReactiveRetries = 3
	}
}

func (c CompactionConfig) summaryThreshold() int {
	reserved := c.MaxOutputTokens
	if reserved > 20000 {
		reserved = 20000
	}
	buffer := c.ContextWindow / 10
	if buffer < 8000 {
		buffer = 8000
	}
	if buffer > 20000 {
		buffer = 20000
	}
	t := c.ContextWindow - reserved - buffer
	if t < 8000 {
		t = 8000
	}
	return t
}

// BuildCompactionMiddlewares builds the ordered compaction middleware stack.
func BuildCompactionMiddlewares(ctx context.Context, cfg CompactionConfig) ([]adk.ChatModelAgentMiddleware, error) {
	cfg.defaults()
	var handlers []adk.ChatModelAgentMiddleware

	// 1. Always repair any unpaired tool_calls before model invocation.
	ptc, err := patchtoolcalls.New(ctx, nil)
	if err != nil {
		return nil, err
	}
	handlers = append(handlers, ptc)

	// 2. Two-phase tool reduction (offload large outputs + clear stale historical outputs).
	clearAt := cfg.ContextWindow * 7 / 10
	if clearAt < 8000 {
		clearAt = 8000
	}
	redCfg := &reduction.Config{
		ReadFileToolName:  cfg.ReadFileToolName,
		RootDir:           "reduction",
		MaxTokensForClear: int64(clearAt),
	}
	switch {
	case cfg.WorkingDir != "":
		// Anchor LocalFSBackend at the agent's WorkingDir so the relative path
		// printed by Eino reduction (RootDir/trunc/<id> or RootDir/clear/<id>)
		// can be passed straight into Read without a prefix mismatch.
		redCfg.Backend = NewLocalFSBackend(cfg.WorkingDir)
		rootDir := filepath.ToSlash(filepath.Join("cmd-output", "reduction"))
		if cfg.OutputDir != "" {
			if rel, err := filepath.Rel(cfg.WorkingDir, cfg.OutputDir); err == nil && filepath.IsLocal(rel) {
				if rel == "." {
					rootDir = "reduction"
				} else {
					rootDir = filepath.ToSlash(filepath.Join(rel, "reduction"))
				}
			}
		}
		redCfg.RootDir = rootDir
	case cfg.OutputDir != "":
		redCfg.Backend = NewLocalFSBackend(cfg.OutputDir)
	default:
		redCfg.SkipTruncation = true
	}
	redMW, err := reduction.New(ctx, redCfg)
	if err != nil {
		return nil, err
	}
	handlers = append(handlers, redMW)

	// 3. Automatic summarization when approaching context window, preserving loaded skills.
	if cfg.Model != nil {
		sumMW, err := summarization.New(ctx, &summarization.Config{
			Model:        cfg.Model,
			ModelOptions: []model.Option{einomodel.WithThinking("disabled")},
			Trigger: &summarization.TriggerCondition{
				ContextTokens: cfg.summaryThreshold(),
			},
			Finalize: preserveSkillsFinalize(cfg.SkillToolName),
		})
		if err != nil {
			return nil, err
		}
		handlers = append(handlers, sumMW)

		// 4. Reactive 413 / prompt-too-long emergency compression retry (circuit-broken).
		r413 := NewReactive413Middleware(cfg.Model, cfg.SkillToolName, cfg.MaxReactiveRetries)
		r413.onCompacted = cfg.OnCompacted
		handlers = append(handlers, r413)
	}

	return handlers, nil
}

// preserveSkillsFinalize appends any previously loaded Skill tool outputs as a
// standing reminder right after the compacted summary so the agent never forgets
// loaded pentest procedures after summarization.
func preserveSkillsFinalize(skillToolName string) summarization.FinalizeFunc {
	return func(ctx context.Context, originalMessages []*schema.Message, summary *schema.Message) ([]*schema.Message, error) {
		var out []*schema.Message
		for _, m := range originalMessages {
			if m != nil && m.Role == schema.System {
				out = append(out, m)
			} else {
				break
			}
		}
		if summary != nil {
			out = append(out, schema.UserMessage("[历史上下文压缩摘要]\n"+summary.Content))
		}
		if skills := extractLoadedSkills(originalMessages, skillToolName); len(skills) > 0 {
			out = append(out, schema.UserMessage("[已加载技能指令（压缩后原样保留）]\n"+strings.Join(skills, "\n\n---\n\n")))
		}
		return out, nil
	}
}

func extractLoadedSkills(msgs []*schema.Message, skillToolName string) []string {
	skillCallIDs := map[string]string{}
	for _, m := range msgs {
		if m == nil || m.Role != schema.Assistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			if strings.EqualFold(tc.Function.Name, skillToolName) {
				var in struct {
					Skill string `json:"skill"`
					Name  string `json:"name"`
				}
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &in)
				label := in.Skill
				if label == "" {
					label = in.Name
				}
				skillCallIDs[tc.ID] = label
			}
		}
	}
	if len(skillCallIDs) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var kept []string
	for _, m := range msgs {
		if m == nil || m.Role != schema.Tool {
			continue
		}
		label, ok := skillCallIDs[m.ToolCallID]
		if !ok || strings.TrimSpace(m.Content) == "" {
			continue
		}
		if label != "" && seen[label] {
			continue
		}
		if label != "" {
			seen[label] = true
		}
		kept = append(kept, m.Content)
	}
	return kept
}

// Reactive413Middleware catches prompt-too-long / HTTP 413 errors from the model,
// performs an emergency summary compression (with thinking disabled and skills
// preserved), and retries up to maxFails consecutive times before tripping.
type Reactive413Middleware struct {
	*adk.BaseChatModelAgentMiddleware
	summarizer       model.ToolCallingChatModel
	skillToolName    string
	maxFails         int
	onCompacted      func([]*schema.Message)
	mu               sync.Mutex
	failures         int
	tripped          bool
	pendingBaseLen   int
	pendingBaseHash  [32]byte
	pendingHashOK    bool
	pendingCompacted []*schema.Message
}

// NewReactive413Middleware creates a 413 reactive recovery middleware.
func NewReactive413Middleware(summarizer model.ToolCallingChatModel, skillToolName string, maxFails int) *Reactive413Middleware {
	if maxFails <= 0 {
		maxFails = 3
	}
	return &Reactive413Middleware{
		BaseChatModelAgentMiddleware: &adk.BaseChatModelAgentMiddleware{},
		summarizer:                   summarizer,
		skillToolName:                skillToolName,
		maxFails:                     maxFails,
	}
}

// BeforeModelRewriteState applies a prior turn's emergency 413 compaction back
// into Eino's ChatModelAgentState so subsequent iterations do not resend the
// oversized history and re-trigger 413 on every turn.
func (m *Reactive413Middleware) BeforeModelRewriteState(ctx context.Context, state *adk.ChatModelAgentState, _ *adk.ModelContext) (context.Context, *adk.ChatModelAgentState, error) {
	if m == nil || state == nil {
		return ctx, state, nil
	}
	m.mu.Lock()
	compacted := m.pendingCompacted
	baseLen := m.pendingBaseLen
	baseHash := m.pendingBaseHash
	hashOK := m.pendingHashOK
	m.pendingCompacted = nil
	m.pendingBaseLen = 0
	m.pendingBaseHash = [32]byte{}
	m.pendingHashOK = false
	m.mu.Unlock()
	if len(compacted) == 0 {
		return ctx, state, nil
	}
	sys, conv := splitLeadingSystemMsgs(state.Messages)
	// A deferred compaction snapshot may only replace the exact history it was
	// computed from. If another path shortened or changed that prefix meanwhile,
	// applying the snapshot would discard newer or unrelated turns. Drop the
	// stale writeback instead; another 413 can always re-summarize live history.
	if !hashOK || baseLen < 0 || baseLen > len(conv) {
		return ctx, state, nil
	}
	gotHash, gotOK := conversationFingerprint(conv[:baseLen])
	if !gotOK || gotHash != baseHash {
		return ctx, state, nil
	}
	newTail := conv[baseLen:]
	rewritten := make([]*schema.Message, 0, len(sys)+len(compacted)+len(newTail))
	rewritten = append(rewritten, sys...)
	rewritten = append(rewritten, compacted...)
	rewritten = append(rewritten, newTail...)
	state.Messages = rewritten
	return ctx, state, nil
}

func (m *Reactive413Middleware) recordCompacted(origInput, compacted []*schema.Message) {
	_, origConv := splitLeadingSystemMsgs(origInput)
	_, compConv := splitLeadingSystemMsgs(compacted)
	cp := append([]*schema.Message(nil), compConv...)
	baseHash, hashOK := conversationFingerprint(origConv)
	m.mu.Lock()
	m.pendingBaseLen = len(origConv)
	m.pendingBaseHash = baseHash
	m.pendingHashOK = hashOK
	m.pendingCompacted = cp
	cb := m.onCompacted
	m.mu.Unlock()
	if cb != nil {
		cb(append([]*schema.Message(nil), cp...))
	}
}

func splitLeadingSystemMsgs(msgs []*schema.Message) (sys, conv []*schema.Message) {
	for _, msg := range msgs {
		if msg == nil {
			continue
		}
		if msg.Role == schema.System && len(conv) == 0 {
			sys = append(sys, msg)
		} else {
			conv = append(conv, msg)
		}
	}
	return sys, conv
}

// conversationFingerprint identifies the exact conversation prefix used to
// build a deferred emergency-compaction snapshot. JSON serialization covers
// message roles, content, tool calls and tool results so equal prefixes compare
// equal even when callers rebuild message values between iterations.
func conversationFingerprint(msgs []*schema.Message) ([32]byte, bool) {
	clean := make([]*schema.Message, 0, len(msgs))
	for _, msg := range msgs {
		if msg != nil {
			clean = append(clean, msg)
		}
	}
	payload, err := json.Marshal(clean)
	if err != nil {
		return [32]byte{}, false
	}
	return sha256.Sum256(payload), true
}

func (m *Reactive413Middleware) WrapModel(_ context.Context, inner model.BaseChatModel, _ *adk.ModelContext) (model.BaseChatModel, error) {
	return &reactive413Model{inner: inner, mw: m}, nil
}

type reactive413Model struct {
	inner model.BaseChatModel
	mw    *Reactive413Middleware
}

func (r *reactive413Model) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	msg, err := r.inner.Generate(ctx, input, opts...)
	if err == nil {
		r.mw.resetFailures()
		return msg, nil
	}
	if !einomodel.IsPromptTooLongError(err) || !r.mw.canAttempt() {
		return nil, err
	}
	compacted, cErr := r.mw.emergencyCompact(ctx, input)
	if cErr != nil {
		r.mw.recordFailure()
		return nil, fmt.Errorf("%w (emergency compaction failed: %v)", err, cErr)
	}
	msg2, err2 := r.inner.Generate(ctx, compacted, opts...)
	if err2 != nil {
		r.mw.recordFailure()
		return nil, err2
	}
	r.mw.resetFailures()
	r.mw.recordCompacted(input, compacted)
	return msg2, nil
}

func (r *reactive413Model) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return r.openReactiveStream(ctx, input, opts...)
}

func (m *Reactive413Middleware) canAttempt() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.tripped && m.summarizer != nil
}

func (m *Reactive413Middleware) recordFailure() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failures++
	if m.failures >= m.maxFails {
		m.tripped = true
	}
}

func (m *Reactive413Middleware) resetFailures() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failures = 0
	// A real successful model call re-arms recovery. Without clearing tripped,
	// one streak of failures would disable emergency compaction for the rest of
	// this middleware instance's lifetime even after normal calls resume.
	m.tripped = false
}

// emergencySummaryEntry renders one complete historical message with its
// role/tool-call association. Deliberately no truncation, length budget, or
// call-count limit: emergency compaction prioritizes preserving information and
// producing a summary over cost/context-budget heuristics. It is better to let
// the summarizer fail (and surface/retry via the normal 413 path) than to hand it
// a silently shortened history.
func emergencySummaryEntry(msg *schema.Message) string {
	if msg == nil {
		return ""
	}
	var b strings.Builder
	b.WriteByte('[')
	b.WriteString(string(msg.Role))
	if msg.ToolName != "" {
		b.WriteString(" name=")
		b.WriteString(msg.ToolName)
	}
	if msg.ToolCallID != "" {
		b.WriteString(" tool_call_id=")
		b.WriteString(msg.ToolCallID)
	}
	b.WriteByte(']')
	wroteBody := false
	for _, tc := range msg.ToolCalls {
		name := tc.Function.Name
		if name == "" {
			name = "?"
		}
		id := tc.ID
		if id == "" {
			id = "?"
		}
		b.WriteString(" tool_call=")
		b.WriteString(name)
		b.WriteString(" id=")
		b.WriteString(id)
		b.WriteString(" args=")
		b.WriteString(tc.Function.Arguments)
		wroteBody = true
	}
	if msg.Content != "" {
		b.WriteString(": ")
		b.WriteString(msg.Content)
		wroteBody = true
	}
	if len(msg.MultiContent)+len(msg.UserInputMultiContent)+len(msg.AssistantGenMultiContent) > 0 {
		b.WriteString(" [non-text content omitted]")
		wroteBody = true
	}
	if !wroteBody {
		b.WriteString(": (empty)")
	}
	return b.String()
}

// buildEmergencySummaryTranscript forwards every earlier message chronologically
// with no budget, omission, or truncation. Long histories intentionally pass
// through in full.
func buildEmergencySummaryTranscript(head []*schema.Message) string {
	entries := make([]string, 0, len(head))
	for _, msg := range head {
		entry := emergencySummaryEntry(msg)
		if entry == "" {
			continue
		}
		entries = append(entries, entry)
	}
	return strings.Join(entries, "\n")
}

func (m *Reactive413Middleware) emergencyCompact(ctx context.Context, input []*schema.Message) ([]*schema.Message, error) {
	if m == nil || m.summarizer == nil {
		return nil, fmt.Errorf("emergency compaction: no summarizer configured")
	}
	var sys []*schema.Message
	var conv []*schema.Message
	for _, msg := range input {
		if msg == nil {
			continue
		}
		if msg.Role == schema.System && len(conv) == 0 {
			sys = append(sys, msg)
		} else {
			conv = append(conv, msg)
		}
	}
	// Keep the last 2 messages verbatim if possible; summarize the older head.
	// Never start the tail with a tool result: walk back to the owning assistant
	// tool_calls message so the pair stays intact (Anthropic rejects orphan
	// tool_result blocks with 400). If conv itself begins with orphan tool
	// results, advance past them instead.
	cut := len(conv) - 2
	if cut < 0 {
		cut = 0
	}
	for cut > 0 && cut < len(conv) && conv[cut].Role == schema.Tool {
		cut--
	}
	for cut < len(conv) && conv[cut].Role == schema.Tool {
		cut++
	}
	head := conv[:cut]
	tail := conv[cut:]

	transcript := buildEmergencySummaryTranscript(head)
	sumReq := []*schema.Message{
		schema.SystemMessage("将以下带角色、工具名与 tool_call_id 关联的完整历史执行过程压缩为精炼摘要。输入未做截断、省略或条数限制；请完整阅读后保留开头目标与约束、已确认结论、操作路径、工具调用关联、关键事实、报错和未完成步骤；不要编造未出现的信息。"),
		schema.UserMessage(transcript),
	}
	// Auxiliary summarization must not overwrite the side-question snapshot for
	// the in-flight main model attempt.
	sumMsg, err := m.summarizer.Generate(sidequestion.WithoutAttempt(ctx), sumReq, einomodel.WithThinking("disabled"))
	if err != nil {
		return nil, fmt.Errorf("emergency compaction: summarize: %w", err)
	}
	if sumMsg == nil {
		return nil, fmt.Errorf("emergency compaction: summarizer returned nil message")
	}
	summary := strings.TrimSpace(sumMsg.Content)
	if summary == "" {
		return nil, fmt.Errorf("emergency compaction: summarizer returned empty summary")
	}
	out := make([]*schema.Message, 0, len(sys)+len(tail)+2)
	out = append(out, sys...)
	out = append(out, schema.UserMessage("[紧急上下文压缩摘要]\n"+summary))
	if skills := extractLoadedSkills(input, m.skillToolName); len(skills) > 0 {
		out = append(out, schema.UserMessage("[已加载技能指令（压缩后原样保留）]\n"+strings.Join(skills, "\n\n---\n\n")))
	}
	out = append(out, tail...)
	return out, nil
}
