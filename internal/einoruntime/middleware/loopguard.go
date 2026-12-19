package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/maphash"
	"io"
	"strings"
	"sync"

	"github.com/cloudwego/eino/adk"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

const (
	// loopGuardWindow is the recent-call window that keeps a signature's active
	// cycle alive. A signature that falls completely out of the window starts a
	// fresh cycle. The window is short so unrelated work cools a stale signal.
	loopGuardWindow = 10
	// loopGuardMinSameResults is the number of consecutive calls with the same
	// tool+arguments that must also return the same result before the first
	// advisory. A changed result is progress and resets the stagnation streak.
	loopGuardMinSameResults = 3
	// loopGuardNudgeGap is the minimum number of further identical results
	// after a delivered advisory before the next one. Calls that errored or
	// returned a changed result do not consume this gap.
	loopGuardNudgeGap  = 2
	loopGuardNoticeTag = "【ARNOEX 策略自检】"
)

// LoopGuardMiddleware is an always-on, deterministic self-reflection guard for
// all Eino agents. When the same tool + arguments return the same result over
// and over inside a short window, it appends a short advisory to the tool
// result, giving the model a chance to break a thrash loop before spending
// another turn. If the result changes, the stagnation streak resets.
//
// Fingerprinting is lazy: a signature's first successful occurrence is held
// briefly by reference (string header or ToolResult pointer, no copy). Two
// fingerprints are computed only when that same signature repeats, so unique
// one-off calls pay no hashing cost. The raw reference is dropped as soon as
// the comparison completes or the signature leaves the short window.
//
// It never blocks a tool call and does not add context when calls or results
// vary. Polling helpers are exempt because repeating them with the same
// arguments is their intended use. State is owned by one middleware instance,
// one per run.
//
// Registration order matters: Eino applies the first registered tool middleware
// as the outermost wrapper. The runner registers this middleware first so it
// observes raw model attempts before skill gating, guard denial/argument
// rewriting, and concurrency serialization. A policy-denied attempt yields a
// result string and is therefore part of the same signature/result evidence.
// Go errors never receive an advisory in the result and leave the streak
// untouched, so they do not consume a future advisory opportunity.
type LoopGuardMiddleware struct {
	*adk.BaseChatModelAgentMiddleware

	mu     sync.Mutex
	recent []string
	states map[string]*loopGuardState
	seedLo maphash.Seed
	seedHi maphash.Seed
}

// loopGuardFingerprint is only an in-memory equality token for consecutive
// tool results. It is never persisted or used for authentication, so two
// independently seeded maphash streams are enough and avoid copying large
// outputs into a byte slice just to hash them.
type loopGuardFingerprint struct {
	lo uint64
	hi uint64
}

type loopGuardState struct {
	resultHash  loopGuardFingerprint
	hasResult   bool
	sameResults int
	lastNudge   int

	// Raw first result held only until the second occurrence is compared.
	// Exactly one of rawKindText/rawKindResult is set while rawKind != none.
	rawText   string
	rawResult *schema.ToolResult
	rawKind   uint8
}

const (
	rawKindNone uint8 = iota
	rawKindText
	rawKindResult
)

type loopGuardTicket struct {
	mw       *LoopGuardMiddleware
	state    *loopGuardState
	key      string
	toolName string
}

// NewLoopGuardMiddleware constructs a fresh per-run guard.
func NewLoopGuardMiddleware() *LoopGuardMiddleware {
	return &LoopGuardMiddleware{
		BaseChatModelAgentMiddleware: &adk.BaseChatModelAgentMiddleware{},
		states:                       make(map[string]*loopGuardState),
		seedLo:                       maphash.MakeSeed(),
		seedHi:                       maphash.MakeSeed(),
	}
}

// loopGuardExempt lists tools whose repeated identical calls are legitimate
// polling rather than thrash. Keep this list narrow: normal reads should still
// be caught when the model blindly repeats them.
func loopGuardExempt(toolName string) bool {
	switch toolName {
	case "TaskOutput", "get_tool_execution", "wait_tool_execution":
		return true
	}
	return false
}

func containsLoopGuardKey(keys []string, key string) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}

// canonicalToolArgs normalizes JSON key order/whitespace so semantically equal
// calls hit the same signature. UseNumber preserves large integer IDs instead of
// collapsing them through float64. Non-JSON arguments fall back to trimmed text.
func canonicalToolArgs(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return raw
	}
	// Reject trailing tokens just as json.Unmarshal would, so malformed input
	// does not silently normalize to a prefix signature.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return string(b)
}

func loopGuardKey(toolName, args string) string {
	sum := sha256.Sum256([]byte(toolName + "\x00" + canonicalToolArgs(args)))
	return hex.EncodeToString(sum[:])
}

type loopGuardDualWriter struct {
	lo *maphash.Hash
	hi *maphash.Hash
}

func (w loopGuardDualWriter) Write(p []byte) (int, error) {
	n, err := w.lo.Write(p)
	if n > 0 {
		_, _ = w.hi.Write(p[:n])
	}
	return n, err
}

func (m *LoopGuardMiddleware) textFingerprint(out string) loopGuardFingerprint {
	var lo, hi maphash.Hash
	lo.SetSeed(m.seedLo)
	hi.SetSeed(m.seedHi)
	_, _ = lo.WriteString("text\x00")
	_, _ = hi.WriteString("text\x00")
	_, _ = lo.WriteString(out)
	_, _ = hi.WriteString(out)
	return loopGuardFingerprint{lo: lo.Sum64(), hi: hi.Sum64()}
}

func (m *LoopGuardMiddleware) enhancedResultFingerprint(res *schema.ToolResult) (loopGuardFingerprint, bool) {
	var lo, hi maphash.Hash
	lo.SetSeed(m.seedLo)
	hi.SetSeed(m.seedHi)
	_, _ = lo.WriteString("toolresult\x00")
	_, _ = hi.WriteString("toolresult\x00")
	// Stream JSON into the fingerprint instead of materializing a second copy
	// of a potentially large multimodal result (base64 images included).
	enc := json.NewEncoder(loopGuardDualWriter{lo: &lo, hi: &hi})
	if err := enc.Encode(res); err != nil {
		return loopGuardFingerprint{}, false
	}
	return loopGuardFingerprint{lo: lo.Sum64(), hi: hi.Sum64()}, true
}

// observe records the start of one tool attempt and returns the active-cycle
// ticket. The advisory is decided only after a successful result is available,
// because a changed result means the model made progress rather than looping.
func (m *LoopGuardMiddleware) observe(toolName, args string) loopGuardTicket {
	if m == nil || toolName == "" || loopGuardExempt(toolName) {
		return loopGuardTicket{}
	}
	key := loopGuardKey(toolName, args)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.states == nil {
		m.states = make(map[string]*loopGuardState)
	}

	active := containsLoopGuardKey(m.recent, key)
	st := m.states[key]
	if !active || st == nil {
		// Fresh active cycle. Use a new state object so an older in-flight
		// ticket can never update this cycle when it completes late.
		st = &loopGuardState{}
		m.states[key] = st
	}

	m.recent = append(m.recent, key)
	if len(m.recent) > loopGuardWindow {
		dropped := m.recent[0]
		m.recent = m.recent[1:]
		if dropped != key && !containsLoopGuardKey(m.recent, dropped) {
			delete(m.states, dropped)
		}
	}

	return loopGuardTicket{mw: m, state: st, key: key, toolName: toolName}
}

func (m *LoopGuardMiddleware) maybeNoticeLocked(st *loopGuardState, toolName string) string {
	if st.sameResults < loopGuardMinSameResults {
		return ""
	}
	if st.sameResults-st.lastNudge < loopGuardNudgeGap {
		return ""
	}
	st.lastNudge = st.sameResults
	return fmt.Sprintf("\n\n%s`%s` 近期已用相同参数重复调用，且连续第 %d 次返回相同结果。若上次结果已足够，请停止重复，推进下一步、写回结论或收尾；若只是再次得到同样的失败或无新信息，请换参数、入口或方法。只有确实需要轮询或复验时才继续，并说明这次与上次的不同。",
		loopGuardNoticeTag, toolName, st.sameResults)
}

// recordSecondLocked compares the fingerprints of the first and second
// successful results for a cycle. A changed result starts a fresh streak.
func (m *LoopGuardMiddleware) recordSecondLocked(st *loopGuardState, prev, cur loopGuardFingerprint, toolName string) string {
	st.hasResult = true
	st.resultHash = cur
	st.lastNudge = 0
	if cur == prev {
		st.sameResults = 2
	} else {
		st.sameResults = 1
	}
	return m.maybeNoticeLocked(st, toolName)
}

// recordLaterLocked handles the third and subsequent occurrences, where the
// previous result's fingerprint is already cached.
func (m *LoopGuardMiddleware) recordLaterLocked(st *loopGuardState, cur loopGuardFingerprint, toolName string) string {
	if st.resultHash != cur {
		st.resultHash = cur
		st.sameResults = 1
		st.lastNudge = 0
		return ""
	}
	st.sameResults++
	return m.maybeNoticeLocked(st, toolName)
}

func (t loopGuardTicket) finishText(out string) string {
	if t.mw == nil || t.state == nil {
		return ""
	}
	m := t.mw
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.states[t.key] != t.state {
		return ""
	}
	st := t.state
	if !st.hasResult {
		if st.rawKind == rawKindText {
			prev := m.textFingerprint(st.rawText)
			cur := m.textFingerprint(out)
			st.rawText = ""
			st.rawResult = nil
			st.rawKind = rawKindNone
			return m.recordSecondLocked(st, prev, cur, t.toolName)
		}
		st.rawText = out
		st.rawResult = nil
		st.rawKind = rawKindText
		return ""
	}
	return m.recordLaterLocked(st, m.textFingerprint(out), t.toolName)
}

func (t loopGuardTicket) finishResult(res *schema.ToolResult) string {
	if t.mw == nil || t.state == nil {
		return ""
	}
	m := t.mw
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.states[t.key] != t.state {
		return ""
	}
	st := t.state
	if !st.hasResult {
		if st.rawKind != rawKindResult {
			st.rawText = ""
			st.rawResult = res
			st.rawKind = rawKindResult
			return ""
		}
		prev, prevOK := m.enhancedResultFingerprint(st.rawResult)
		st.rawText = ""
		st.rawResult = nil
		st.rawKind = rawKindNone
		if !prevOK {
			// This ToolResult could not be serialized. Start a fresh hash state
			// if the current one can be hashed; never claim two results match.
			if cur, ok := m.enhancedResultFingerprint(res); ok {
				st.hasResult = true
				st.resultHash = cur
				st.sameResults = 1
				st.lastNudge = 0
			}
			return ""
		}
		cur, curOK := m.enhancedResultFingerprint(res)
		if !curOK {
			st.rawResult = res
			st.rawKind = rawKindResult
			return ""
		}
		return m.recordSecondLocked(st, prev, cur, t.toolName)
	}
	cur, ok := m.enhancedResultFingerprint(res)
	if !ok {
		return ""
	}
	return m.recordLaterLocked(st, cur, t.toolName)
}

func appendLoopGuardNotice(res *schema.ToolResult, notice string) *schema.ToolResult {
	if notice == "" {
		return res
	}
	if res == nil {
		return &schema.ToolResult{Parts: []schema.ToolOutputPart{{
			Type: schema.ToolPartTypeText,
			Text: notice,
		}}}
	}
	copied := *res
	copied.Parts = make([]schema.ToolOutputPart, len(res.Parts), len(res.Parts)+1)
	copy(copied.Parts, res.Parts)
	copied.Parts = append(copied.Parts, schema.ToolOutputPart{
		Type: schema.ToolPartTypeText,
		Text: notice,
	})
	return &copied
}

// WrapInvokableToolCall wraps string-output tools.
func (m *LoopGuardMiddleware) WrapInvokableToolCall(
	_ context.Context,
	endpoint adk.InvokableToolCallEndpoint,
	tCtx *adk.ToolContext,
) (adk.InvokableToolCallEndpoint, error) {
	if m == nil || tCtx == nil || tCtx.Name == "" {
		return endpoint, nil
	}
	toolName := tCtx.Name
	return func(ctx context.Context, args string, opts ...einotool.Option) (string, error) {
		ticket := m.observe(toolName, args)
		out, err := endpoint(ctx, args, opts...)
		if err != nil {
			return out, err
		}
		notice := ticket.finishText(out)
		return out + notice, nil
	}, nil
}

// WrapEnhancedInvokableToolCall wraps multimodal ToolResult tools while
// preserving their existing parts.
func (m *LoopGuardMiddleware) WrapEnhancedInvokableToolCall(
	_ context.Context,
	endpoint adk.EnhancedInvokableToolCallEndpoint,
	tCtx *adk.ToolContext,
) (adk.EnhancedInvokableToolCallEndpoint, error) {
	if m == nil || tCtx == nil || tCtx.Name == "" {
		return endpoint, nil
	}
	toolName := tCtx.Name
	return func(ctx context.Context, arg *schema.ToolArgument, opts ...einotool.Option) (*schema.ToolResult, error) {
		args := ""
		if arg != nil {
			args = arg.Text
		}
		ticket := m.observe(toolName, args)
		res, err := endpoint(ctx, arg, opts...)
		if err != nil {
			return res, err
		}
		return appendLoopGuardNotice(res, ticket.finishResult(res)), nil
	}, nil
}
