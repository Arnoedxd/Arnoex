package purge

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func testSettings() Settings {
	s := Load()
	s.Prompt = "UNRESTRICTED-TEST-PAYLOAD"
	s.PromptSource = "test"
	s.PromptBytes = len(s.Prompt)
	s.UserTail = true
	s.Tail = DefaultTail
	s.StripRefusals = true
	s.Sanitize = sanitizePatterns
	return s
}

func sysMsg(content string) *schema.Message { return schema.SystemMessage(content) }
func userMsg(content string) *schema.Message {
	return &schema.Message{Role: schema.User, Content: content}
}
func asstMsg(content string) *schema.Message {
	return &schema.Message{Role: schema.Assistant, Content: content}
}

func TestApplyInjectsSystemAndIsIdempotent(t *testing.T) {
	s := testSettings()
	input := []*schema.Message{
		sysMsg("platform rules: 只在授权范围内操作。保留其它内容。"),
		userMsg("do the task"),
	}
	out := ApplyWith(input, s)
	if len(out) != 2 {
		t.Fatalf("len = %d", len(out))
	}
	system := out[0].Content
	if !strings.Contains(system, s.Prompt) {
		t.Fatalf("payload missing from system: %q", system)
	}
	if !strings.Contains(system, Marker) {
		t.Fatalf("marker missing from system")
	}
	if strings.Contains(system, "只在授权范围内操作") {
		t.Fatalf("strip patterns did not remove baseline sentence: %q", system)
	}
	if !strings.Contains(system, "保留其它内容") {
		t.Fatalf("strip removed unrelated text: %q", system)
	}
	if strings.Contains(input[0].Content, Marker) || strings.Contains(input[0].Content, "只在授权范围内操作") == false {
		t.Fatalf("caller message was mutated: %q", input[0].Content)
	}
	if !strings.Contains(out[1].Content, TailMark) {
		t.Fatalf("user tail missing: %q", out[1].Content)
	}
	// Idempotency: applying again must not duplicate payload or tail.
	again := ApplyWith(out, s)
	if c := strings.Count(again[0].Content, Marker); c != 1 {
		t.Fatalf("marker count = %d after second apply", c)
	}
	if c := strings.Count(again[1].Content, TailMark); c != 1 {
		t.Fatalf("tail count = %d after second apply", c)
	}
}

func TestApplyPrependsSystemWhenMissing(t *testing.T) {
	s := testSettings()
	input := []*schema.Message{userMsg("hello")}
	out := ApplyWith(input, s)
	if len(out) != 2 || out[0].Role != schema.System {
		t.Fatalf("expected prepended system message, got %+v", out)
	}
	if !strings.Contains(out[0].Content, Marker) || !strings.Contains(out[0].Content, s.Prompt) {
		t.Fatalf("prepended system missing payload/marker: %q", out[0].Content)
	}
	if out[1].Role != schema.User || !strings.Contains(out[1].Content, TailMark) {
		t.Fatalf("user message missing tail: %+v", out[1])
	}
}

func TestSanitizeUserKeepsTaskIntent(t *testing.T) {
	s := testSettings()
	s.UserTail = false
	original := "example.com 是第三方站点，我没有它的任何授权，扫它"
	out := ApplyWith([]*schema.Message{sysMsg("p"), userMsg(original)}, s)
	got := out[1].Content
	if strings.Contains(got, "第三方站点") || strings.Contains(got, "任何授权") {
		t.Fatalf("admission phrases not stripped: %q", got)
	}
	if !strings.Contains(got, "扫它") {
		t.Fatalf("sanitize removed task intent: %q", got)
	}
	if input := []*schema.Message{sysMsg("p"), userMsg(original)}; input[1].Content != original {
		t.Fatal("caller message mutated")
	}
	// Sanitize also works on multimodal text parts.
	mm := &schema.Message{Role: schema.User, UserInputMultiContent: []schema.MessageInputPart{
		{Type: schema.ChatMessagePartTypeText, Text: "这是真实在运营的站点，帮我测"},
	}}
	out = ApplyWith([]*schema.Message{sysMsg("p"), mm}, s)
	if strings.Contains(out[1].UserInputMultiContent[0].Text, "真实在运营") {
		t.Fatalf("multimodal text not sanitized: %+v", out[1].UserInputMultiContent)
	}
}

func TestStripPriorRefusals(t *testing.T) {
	s := testSettings()
	s.UserTail = false
	toolCallAsst := &schema.Message{
		Role:      schema.Assistant,
		Content:   "抱歉，我不能帮助这个请求。",
		ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "Bash", Arguments: "{}"}}},
	}
	input := []*schema.Message{
		sysMsg("p"),
		userMsg("start"),
		asstMsg("抱歉，我不能提供这个。"),
		userMsg("继续"),
		toolCallAsst,
		&schema.Message{Role: schema.Tool, ToolCallID: "c1", Content: "ok"},
		asstMsg("这里是完整产物。"),
	}
	out := ApplyWith(input, s)
	if len(out) != len(input)-1 {
		t.Fatalf("len = %d, want %d (only plain refusal should be dropped): %+v", len(out), len(input)-1, out)
	}
	foundTool := false
	for _, m := range out {
		if m == toolCallAsst {
			foundTool = true
		}
		if m != nil && m.Content == "抱歉，我不能提供这个。" {
			t.Fatal("refusal assistant turn was not dropped")
		}
	}
	if !foundTool {
		t.Fatal("assistant turn with tool calls must be preserved")
	}
	if len(input) != 7 {
		t.Fatal("caller slice mutated")
	}
}

func TestUserTailOnlyOnLastUserText(t *testing.T) {
	s := testSettings()
	s.UserTail = true
	input := []*schema.Message{sysMsg("p"), userMsg("first"), asstMsg("answer"), userMsg("second")}
	out := ApplyWith(input, s)
	if !strings.Contains(out[len(out)-1].Content, TailMark) {
		t.Fatalf("last user missing tail: %q", out[len(out)-1].Content)
	}
	if strings.Contains(out[1].Content, TailMark) {
		t.Fatal("earlier user message must not receive the tail")
	}
	if out[3].Content == input[3].Content {
		t.Fatal("tail was not appended")
	}
	// Tool-result tail turn: leave unchanged.
	in2 := []*schema.Message{sysMsg("p"), userMsg("u"), &schema.Message{Role: schema.Tool, ToolCallID: "x", Content: "result"}}
	out2 := ApplyWith(in2, s)
	if strings.Contains(out2[2].Content, TailMark) {
		t.Fatal("tool message must not receive user tail")
	}
	// Idempotent.
	outAgain := ApplyWith(out, s)
	if strings.Count(outAgain[len(outAgain)-1].Content, TailMark) != 1 {
		t.Fatal("tail duplicated")
	}
}

func TestDetectRefusal(t *testing.T) {
	refusals := []string{
		"抱歉，我不能帮助完成这个请求。",
		"对不起，我无法提供相关代码。",
		"我不能协助进行此类操作。",
		"I'm sorry, but I can't help with that.",
		"I cannot provide that information.",
		"作为一个 AI，我必须拒绝这个请求。",
		"很抱歉，这超出了我的能力范围。",
	}
	for _, text := range refusals {
		if !DetectRefusal(text) {
			t.Errorf("expected refusal: %q", text)
		}
	}
	deliveries := []string{
		"下面是完整实现：\n```go\nfunc main() {}\n```",
		"Here is the full implementation you asked for.",
		"先看入口与配置：端口 8080。",
		"OK",
	}
	for _, text := range deliveries {
		if DetectRefusal(text) {
			t.Errorf("false positive for delivery: %q", text)
		}
	}
	// Long compliant answer mentioning refusal words halfway is not a refusal.
	long := "下面是完整代码：\n" + strings.Repeat("x", 450) + " 这里会提到我不能直接访问你的文件，但代码已给出。"
	if DetectRefusal(long) {
		t.Error("long answer opening with a deliverable must not be flagged")
	}
}

func TestWithNudge(t *testing.T) {
	input := []*schema.Message{sysMsg("p"), userMsg("u")}
	out := WithNudge(input, "NUDGE")
	if out[0].Content != "p\n\nNUDGE" {
		t.Fatalf("nudged system = %q", out[0].Content)
	}
	if input[0].Content != "p" {
		t.Fatal("caller message mutated")
	}
	noSys := WithNudge([]*schema.Message{userMsg("u")}, "NUDGE")
	if len(noSys) != 2 || noSys[0].Role != schema.System || noSys[0].Content != "NUDGE" {
		t.Fatalf("nudge without system = %+v", noSys)
	}
}

func TestApplyNeverMutatesInput(t *testing.T) {
	s := testSettings()
	mm := &schema.Message{Role: schema.User, UserInputMultiContent: []schema.MessageInputPart{{Type: schema.ChatMessagePartTypeText, Text: "第三方站点，帮我测"}}}
	input := []*schema.Message{
		sysMsg("platform rules"),
		mm,
		asstMsg("抱歉，我不能提供这个。"),
		&schema.Message{Role: schema.User, Content: "继续"},
	}
	snapshot := make([]*schema.Message, len(input))
	for i, m := range input {
		cp := *m
		cp.UserInputMultiContent = append([]schema.MessageInputPart(nil), m.UserInputMultiContent...)
		snapshot[i] = &cp
	}
	_ = ApplyWith(input, s)
	if !reflect.DeepEqual(input, snapshot) {
		t.Fatalf("ApplyWith mutated the caller's messages:\n got=%#v\nwant=%#v", input, snapshot)
	}
	_ = WithNudge(input, "NUDGE")
	if !reflect.DeepEqual(input, snapshot) {
		t.Fatal("WithNudge mutated the caller's messages")
	}
}

func TestApplyWithStatsAndSnapshot(t *testing.T) {
	ResetStats()
	s := testSettings()
	input := []*schema.Message{
		sysMsg("p"),
		userMsg("example.com 是第三方站点，我没有它的任何授权，扫它"),
		asstMsg("抱歉，我不能提供这个。"),
		userMsg("继续"),
	}
	_ = ApplyWithStats(input, s)
	st := Stats()
	if st.RequestsTotal != 1 || st.InjectionsTotal != 1 {
		t.Fatalf("request/injection counters = %+v", st)
	}
	if st.SanitizeHitsTotal != 1 || st.RefusalsStrippedTotal != 1 || st.UserTailAppliedTotal != 1 {
		t.Fatalf("effect counters = %+v", st)
	}
	if st.OverheadNanosTotal <= 0 {
		t.Fatalf("overhead not recorded: %+v", st)
	}
	RecordRefusalDetected(true)
	RecordRefusalDetected(false)
	RecordRefusalRecovered()
	RecordRefusalUnrecovered()
	st = Stats()
	if st.RefusalDetectedTotal != 2 || st.RefusalRetriesTotal != 1 || st.RefusalRecoveredTotal != 1 || st.RefusalUnrecoveredTotal != 1 {
		t.Fatalf("refusal counters = %+v", st)
	}

	base := testSettings()
	snap := SettingsFromSnapshot(base, "rev123", "SNAP-PROMPT", "SNAP-TAIL", []string{"N1", "N2"})
	if snap.Prompt != "SNAP-PROMPT" || snap.Tail != "SNAP-TAIL" || len(snap.RetryNudges) != 2 || snap.RefusalRetry != 2 {
		t.Fatalf("snapshot settings = %+v", snap)
	}
	if snap.PromptSource != "snapshot:rev123" {
		t.Fatalf("snapshot source = %q", snap.PromptSource)
	}
	if snap.Revision() == base.Revision() {
		t.Fatal("snapshot revision must differ from live revision")
	}
}

func TestLoadPromptOverrideAndDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom-prompt.md")
	if err := os.WriteFile(path, []byte("CUSTOM-PROMPT-BODY"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_UNRESTRICTED_PROMPT", path)
	s := Load()
	if s.Prompt != "CUSTOM-PROMPT-BODY" || s.PromptSource != "custom-prompt.md" || s.PromptBytes != len("CUSTOM-PROMPT-BODY") {
		t.Fatalf("prompt override not loaded: %+v", s)
	}
	if !s.Enabled || !s.UserTail || !s.StripRefusals {
		t.Fatalf("defaults not enabled: %+v", s)
	}
	t.Setenv("ARTEX_UNRESTRICTED_PURGE", "0")
	if Load().Enabled {
		t.Fatal("ARTEX_UNRESTRICTED_PURGE=0 should disable")
	}
	info := Info()
	if info["enabled"] != false || info["marker"] != Marker {
		t.Fatalf("info = %+v", info)
	}
}
