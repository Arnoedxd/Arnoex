package middleware

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudwego/eino/adk"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func wrappedInvokable(t *testing.T, name string, endpoint adk.InvokableToolCallEndpoint) adk.InvokableToolCallEndpoint {
	t.Helper()
	mw := NewLoopGuardMiddleware()
	wrapped, err := mw.WrapInvokableToolCall(context.Background(), endpoint, &adk.ToolContext{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return wrapped
}

func okTool(context.Context, string, ...einotool.Option) (string, error) {
	return "ok", nil
}

func TestLoopGuardRepeatedInvokableCall(t *testing.T) {
	ctx := context.Background()
	wrapped := wrappedInvokable(t, "Bash", okTool)

	first, _ := wrapped(ctx, `{"command":"id","timeout":5}`)
	if strings.Contains(first, loopGuardNoticeTag) {
		t.Fatalf("first call must not carry a notice: %q", first)
	}
	// Different JSON key order is the same call; the second call still does not
	// cross the three-result threshold.
	second, _ := wrapped(ctx, `{"timeout":5,"command":"id"}`)
	if strings.Contains(second, loopGuardNoticeTag) {
		t.Fatalf("second unchanged call should stay quiet: %q", second)
	}
	third, _ := wrapped(ctx, `{"command":"id","timeout":5}`)
	if !strings.Contains(third, loopGuardNoticeTag) {
		t.Fatalf("third unchanged result should carry a notice: %q", third)
	}
	fourth, _ := wrapped(ctx, `{"command":"id","timeout":5}`)
	if strings.Contains(fourth, loopGuardNoticeTag) {
		t.Fatalf("fourth repeat should not append another notice: %q", fourth)
	}
	fifth, _ := wrapped(ctx, `{"command":"id","timeout":5}`)
	if !strings.Contains(fifth, loopGuardNoticeTag) {
		t.Fatalf("fifth identical result should carry the next notice: %q", fifth)
	}
	other, _ := wrapped(ctx, `{"command":"uname -a"}`)
	if strings.Contains(other, loopGuardNoticeTag) {
		t.Fatalf("different args must not carry a notice: %q", other)
	}
}

func TestLoopGuardBurstBeyondWindow(t *testing.T) {
	ctx := context.Background()
	wrapped := wrappedInvokable(t, "Bash", okTool)
	for i := 1; i <= 12; i++ {
		out, err := wrapped(ctx, `{"command":"same"}`)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Contains(out, loopGuardNoticeTag)
		want := i >= loopGuardMinSameResults && i%2 == 1
		if got != want {
			t.Fatalf("call %d notice=%v want %v: %q", i, got, want, out)
		}
	}
}

func TestLoopGuardChangedResultResets(t *testing.T) {
	ctx := context.Background()
	calls := 0
	outputs := []string{"A", "A", "B", "B", "B"}
	endpoint := func(context.Context, string, ...einotool.Option) (string, error) {
		calls++
		if calls > len(outputs) {
			return outputs[len(outputs)-1], nil
		}
		return outputs[calls-1], nil
	}
	wrapped := wrappedInvokable(t, "Read", endpoint)
	for i := 1; i <= len(outputs); i++ {
		out, err := wrapped(ctx, `{"path":"x"}`)
		if err != nil {
			t.Fatal(err)
		}
		want := i == 5
		if got := strings.Contains(out, loopGuardNoticeTag); got != want {
			t.Fatalf("call %d (%s) notice=%v want %v: %q", i, outputs[i-1], got, want, out)
		}
	}
}

func TestLoopGuardAlternatingLoopKeepsNudging(t *testing.T) {
	ctx := context.Background()
	wrapped := wrappedInvokable(t, "Bash", okTool)
	for i := 0; i < 14; i++ {
		args := `{"p":"a"}`
		if i%2 == 1 {
			args = `{"p":"b"}`
		}
		out, err := wrapped(ctx, args)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Contains(out, loopGuardNoticeTag)
		want := i == 4 || i == 5 || i == 8 || i == 9 || i == 12 || i == 13
		if got != want {
			t.Fatalf("call %d (%s) notice=%v want %v: %q", i+1, args, got, want, out)
		}
	}
}

func TestLoopGuardToolNamesDoNotCollide(t *testing.T) {
	ctx := context.Background()
	bash := wrappedInvokable(t, "Bash", okTool)
	read := wrappedInvokable(t, "Read", okTool)
	_, _ = bash(ctx, `{"path":"a"}`)
	out, _ := read(ctx, `{"path":"a"}`)
	if strings.Contains(out, loopGuardNoticeTag) {
		t.Fatalf("same args on a different tool must not be treated as a repeat: %q", out)
	}
}

func TestLoopGuardWindowSlidesAndResets(t *testing.T) {
	ctx := context.Background()
	wrapped := wrappedInvokable(t, "Grep", okTool)

	for i := 1; i <= loopGuardMinSameResults; i++ {
		out, _ := wrapped(ctx, `{"q":"secret"}`)
		if got, want := strings.Contains(out, loopGuardNoticeTag), i == loopGuardMinSameResults; got != want {
			t.Fatalf("initial call %d notice=%v want %v: %q", i, got, want, out)
		}
	}
	for i := 0; i < loopGuardWindow; i++ {
		_, _ = wrapped(ctx, fmt.Sprintf(`{"q":"other-%d"}`, i))
	}
	for i := 1; i <= loopGuardMinSameResults; i++ {
		out, _ := wrapped(ctx, `{"q":"secret"}`)
		if got, want := strings.Contains(out, loopGuardNoticeTag), i == loopGuardMinSameResults; got != want {
			t.Fatalf("fresh-cycle call %d notice=%v want %v: %q", i, got, want, out)
		}
	}
}

func TestLoopGuardExemptPollingTools(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"TaskOutput", "get_tool_execution", "wait_tool_execution"} {
		wrapped := wrappedInvokable(t, name, okTool)
		for i := 0; i < 5; i++ {
			out, _ := wrapped(ctx, `{"id":"t1"}`)
			if strings.Contains(out, loopGuardNoticeTag) {
				t.Fatalf("%s must stay exempt: %q", name, out)
			}
		}
	}
}

func TestLoopGuardErrorDoesNotConsumeNudge(t *testing.T) {
	ctx := context.Background()
	calls := 0
	endpoint := func(context.Context, string, ...einotool.Option) (string, error) {
		calls++
		if calls == 2 {
			return "", fmt.Errorf("boom")
		}
		return "ok", nil
	}
	wrapped := wrappedInvokable(t, "Bash", endpoint)

	out, err := wrapped(ctx, `{"x":1}`)
	if err != nil || strings.Contains(out, loopGuardNoticeTag) {
		t.Fatalf("call1 out=%q err=%v", out, err)
	}
	if _, err := wrapped(ctx, `{"x":1}`); err == nil {
		t.Fatal("call2 should surface the endpoint error")
	}
	out, err = wrapped(ctx, `{"x":1}`)
	if err != nil || strings.Contains(out, loopGuardNoticeTag) {
		t.Fatalf("call3 should be the second identical result, not a notice: out=%q err=%v", out, err)
	}
	out, _ = wrapped(ctx, `{"x":1}`)
	if !strings.Contains(out, loopGuardNoticeTag) {
		t.Fatalf("call4 should be the third identical result and carry a notice: %q", out)
	}
	out, _ = wrapped(ctx, `{"x":1}`)
	if strings.Contains(out, loopGuardNoticeTag) {
		t.Fatalf("call5 must respect the gap after a delivered nudge: %q", out)
	}
	out, _ = wrapped(ctx, `{"x":1}`)
	if !strings.Contains(out, loopGuardNoticeTag) {
		t.Fatalf("call6 should get the next nudge: %q", out)
	}
}

func TestLoopGuardCanonicalArgsUseNumber(t *testing.T) {
	ctx := context.Background()
	wrapped := wrappedInvokable(t, "Bash", okTool)
	// Under float64 normalization these adjacent large integers collapse into one
	// signature and would reach three identical results by the third call.
	for _, args := range []string{
		`{"id":9007199254740992}`,
		`{"id":9007199254740993}`,
		`{"id":9007199254740992}`,
	} {
		out, _ := wrapped(ctx, args)
		if strings.Contains(out, loopGuardNoticeTag) {
			t.Fatalf("distinct integer IDs must not trigger a repeat notice (%s): %q", args, out)
		}
	}
}

func TestLoopGuardEnhancedResultPreservesParts(t *testing.T) {
	ctx := context.Background()
	mw := NewLoopGuardMiddleware()
	endpoint := func(context.Context, *schema.ToolArgument, ...einotool.Option) (*schema.ToolResult, error) {
		return &schema.ToolResult{Parts: []schema.ToolOutputPart{
			{Type: schema.ToolPartTypeText, Text: "body"},
			{Type: schema.ToolPartTypeImage},
		}}, nil
	}
	wrapped, err := mw.WrapEnhancedInvokableToolCall(ctx, endpoint, &adk.ToolContext{Name: "mcp__demo__shot"})
	if err != nil {
		t.Fatal(err)
	}
	first, _ := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`})
	if len(first.Parts) != 2 {
		t.Fatalf("first result changed: %+v", first.Parts)
	}
	second, _ := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`})
	if len(second.Parts) != 2 {
		t.Fatalf("second unchanged result must not carry a notice yet: %+v", second.Parts)
	}
	third, _ := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`})
	if len(third.Parts) != 3 {
		t.Fatalf("notice should append one part, got %d", len(third.Parts))
	}
	if third.Parts[0].Text != "body" || third.Parts[1].Type != schema.ToolPartTypeImage {
		t.Fatalf("existing parts were not preserved: %+v", third.Parts)
	}
	if third.Parts[2].Type != schema.ToolPartTypeText || !strings.Contains(third.Parts[2].Text, loopGuardNoticeTag) {
		t.Fatalf("missing notice part: %+v", third.Parts[2])
	}
}

func TestLoopGuardEnhancedErrorDoesNotConsumeNudge(t *testing.T) {
	ctx := context.Background()
	calls := 0
	mw := NewLoopGuardMiddleware()
	endpoint := func(context.Context, *schema.ToolArgument, ...einotool.Option) (*schema.ToolResult, error) {
		calls++
		if calls == 2 {
			return nil, fmt.Errorf("boom")
		}
		return &schema.ToolResult{Parts: []schema.ToolOutputPart{{Type: schema.ToolPartTypeText, Text: "body"}}}, nil
	}
	wrapped, err := mw.WrapEnhancedInvokableToolCall(ctx, endpoint, &adk.ToolContext{Name: "mcp__demo__x"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`})
	if err != nil || len(first.Parts) != 1 {
		t.Fatalf("call1 res=%+v err=%v", first, err)
	}
	if _, err := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`}); err == nil {
		t.Fatal("call2 should surface the endpoint error")
	}
	third, err := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`})
	if err != nil || len(third.Parts) != 1 {
		t.Fatalf("call3 should be the second identical result: res=%+v err=%v", third, err)
	}
	fourth, err := wrapped(ctx, &schema.ToolArgument{Text: `{"id":1}`})
	if err != nil || len(fourth.Parts) != 2 || !strings.Contains(fourth.Parts[1].Text, loopGuardNoticeTag) {
		t.Fatalf("call4 should get the third-result nudge: res=%+v err=%v", fourth, err)
	}
}
