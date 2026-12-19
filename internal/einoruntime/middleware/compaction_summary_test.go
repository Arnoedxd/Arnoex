package middleware

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestEmergencySummaryPreservesFullStructuredHistory(t *testing.T) {
	ctx := context.Background()
	var captured string
	summarizer := &fakeModel{
		handler: func(_ int, msgs []*schema.Message, _ []*schema.ToolInfo, _ []model.Option) (*schema.Message, error) {
			if len(msgs) > 1 {
				captured = msgs[1].Content
			}
			return schema.AssistantMessage("full summary", nil), nil
		},
	}
	mw := NewReactive413Middleware(summarizer, "skill", 3)

	input := []*schema.Message{
		schema.SystemMessage("system prompt"),
		schema.UserMessage("GOAL-MARKER " + strings.Repeat("g", 1800)),
		{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:   "call-42",
				Type: "function",
				Function: schema.FunctionCall{
					Name:      "search_tool",
					Arguments: `{"query":"needle","limit":5}`,
				},
			}},
		},
		schema.ToolMessage("TOOL-RESULT-MARKER", "call-42"),
	}
	// No cap on tool-call count or argument length.
	manyCalls := make([]schema.ToolCall, 16)
	for i := range manyCalls {
		manyCalls[i] = schema.ToolCall{
			ID:   fmt.Sprintf("bulk-%02d", i),
			Type: "function",
			Function: schema.FunctionCall{
				Name:      fmt.Sprintf("bulk_tool_%02d", i),
				Arguments: fmt.Sprintf(`{"index":%d,"payload":"%s"}`, i, strings.Repeat("z", 700)),
			},
		}
	}
	input = append(input, &schema.Message{Role: schema.Assistant, ToolCalls: manyCalls})
	for i := 0; i < 40; i++ {
		input = append(input, schema.UserMessage(fmt.Sprintf("MIDDLE-%02d ", i)+strings.Repeat("中", 1800)))
	}
	input = append(input,
		schema.UserMessage("RECENT-HEAD-MARKER"),
		schema.UserMessage("TAIL-1-MARKER"),
		schema.UserMessage("TAIL-2-MARKER"),
	)

	out, err := mw.emergencyCompact(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if got := utf8.RuneCountInString(captured); got < 50000 {
		t.Fatalf("summary input was unexpectedly shortened: %d runes", got)
	}
	for _, want := range []string{
		"GOAL-MARKER",
		"tool_call=search_tool",
		"id=call-42",
		"TOOL-RESULT-MARKER",
		"tool_call_id=call-42",
		"bulk_tool_15",
		"bulk-15",
		strings.Repeat("z", 700),
		"MIDDLE-00 ",
		"MIDDLE-20 ",
		"MIDDLE-39 ",
		"RECENT-HEAD-MARKER",
	} {
		if !strings.Contains(captured, want) {
			t.Errorf("full transcript is missing %q (length=%d runes)", want, utf8.RuneCountInString(captured))
		}
	}
	for _, unwanted := range []string{"中间省略", "(truncated)"} {
		if strings.Contains(captured, unwanted) {
			t.Fatalf("transcript must not contain truncation marker %q", unwanted)
		}
	}
	if len(out) != 4 || out[0].Content != "system prompt" ||
		out[1].Content != "[紧急上下文压缩摘要]\nfull summary" ||
		out[2].Content != "TAIL-1-MARKER" || out[3].Content != "TAIL-2-MARKER" {
		t.Fatalf("unexpected compacted messages: %+v", messageDigest(out))
	}
}

func TestEmergencySummarySmallHistoryAndHugeMessageNotClipped(t *testing.T) {
	small := []*schema.Message{
		schema.UserMessage("hello"),
		{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       "c1",
				Function: schema.FunctionCall{Name: "Read", Arguments: `{"path":"a"}`},
			}},
		},
		schema.ToolMessage("file body", "c1"),
	}
	got := buildEmergencySummaryTranscript(small)
	for _, want := range []string{"hello", "tool_call=Read", "id=c1", "tool_call_id=c1", "file body"} {
		if !strings.Contains(got, want) {
			t.Errorf("small transcript missing %q: %q", want, got)
		}
	}

	hugeBody := strings.Repeat("大", 50000)
	huge := []*schema.Message{schema.UserMessage(hugeBody)}
	full := buildEmergencySummaryTranscript(huge)
	if n := utf8.RuneCountInString(full); n <= 50000 {
		t.Fatalf("single huge message was shortened: %d runes", n)
	}
	if !strings.Contains(full, hugeBody) {
		t.Fatal("single huge message content was not preserved in full")
	}
	if strings.Contains(full, "truncated") || strings.Contains(full, "省略") {
		t.Fatalf("huge message must not be clipped: %q", full[:80])
	}
}
