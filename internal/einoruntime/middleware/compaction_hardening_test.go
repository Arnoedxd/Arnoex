package middleware

import (
	"context"
	"strings"
	"testing"

	einomodel "github.com/Arnoedxd/Arnoex/internal/einoruntime/model"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestReactive413RejectsInvalidSummary(t *testing.T) {
	ctx := context.Background()
	input := []*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("earlier"),
		schema.AssistantMessage("reply", nil),
		schema.UserMessage("latest"),
	}
	cases := []struct {
		name string
		out  *schema.Message
		err  error
	}{
		{name: "nil_message", out: nil},
		{name: "empty_content", out: schema.AssistantMessage("", nil)},
		{name: "whitespace_only", out: schema.AssistantMessage(" \n\t ", nil)},
		{name: "summarizer_error", err: context.DeadlineExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			summarizer := &fakeModel{handler: func(_ int, _ []*schema.Message, _ []*schema.ToolInfo, _ []model.Option) (*schema.Message, error) {
				calls++
				return tc.out, tc.err
			}}
			mw := NewReactive413Middleware(summarizer, "skill", 3)
			out, err := mw.emergencyCompact(ctx, input)
			if err == nil || out != nil {
				t.Fatalf("emergencyCompact out=%v err=%v, want error and no snapshot", out, err)
			}
			if !strings.Contains(err.Error(), "emergency compaction") {
				t.Fatalf("error missing compaction context: %v", err)
			}
			if calls != 1 {
				t.Fatalf("summarizer calls=%d, want 1", calls)
			}
		})
	}

	// Through the wrapped model: invalid output must not panic, must not retry
	// with a bad snapshot, and must preserve the original 413 classification/cause.
	sumCalls := 0
	summarizer := &fakeModel{handler: func(_ int, _ []*schema.Message, _ []*schema.ToolInfo, _ []model.Option) (*schema.Message, error) {
		sumCalls++
		return nil, nil
	}}
	mainCalls := 0
	main := &fakeModel{handler: func(_ int, _ []*schema.Message, _ []*schema.ToolInfo, _ []model.Option) (*schema.Message, error) {
		mainCalls++
		return nil, &einomodel.APIError{Provider: "test", StatusCode: 413, Body: "prompt is too long"}
	}}
	mw := NewReactive413Middleware(summarizer, "skill", 3)
	wrapped, err := mw.WrapModel(ctx, main, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = wrapped.Generate(ctx, input)
	if err == nil {
		t.Fatal("wrapped Generate unexpectedly succeeded")
	}
	if !strings.Contains(err.Error(), "prompt is too long") || !strings.Contains(err.Error(), "returned nil message") {
		t.Fatalf("error lost original 413 or compaction cause: %v", err)
	}
	if mainCalls != 1 {
		t.Fatalf("main model calls=%d, want 1 (no retry with invalid summary)", mainCalls)
	}
	if sumCalls != 1 {
		t.Fatalf("summarizer calls=%d, want 1", sumCalls)
	}
}

func TestReactive413CircuitBreakerReArmsAfterNormalSuccess(t *testing.T) {
	ctx := context.Background()
	input := []*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("earlier"),
		schema.AssistantMessage("reply", nil),
		schema.UserMessage("latest"),
	}
	sumCalls := 0
	summarizer := &fakeModel{handler: func(_ int, _ []*schema.Message, _ []*schema.ToolInfo, _ []model.Option) (*schema.Message, error) {
		sumCalls++
		return schema.AssistantMessage("compressed summary", nil), nil
	}}
	mode := "fail"
	retryAttempt := 0
	inner := &fakeModel{handler: func(_ int, _ []*schema.Message, _ []*schema.ToolInfo, _ []model.Option) (*schema.Message, error) {
		switch mode {
		case "success":
			return schema.AssistantMessage("normal success", nil), nil
		case "recover":
			retryAttempt++
			if retryAttempt == 1 {
				return nil, &einomodel.APIError{Provider: "test", StatusCode: 413, Body: "prompt is too long"}
			}
			return schema.AssistantMessage("recovered", nil), nil
		default:
			return nil, &einomodel.APIError{Provider: "test", StatusCode: 413, Body: "prompt is too long"}
		}
	}}
	mw := NewReactive413Middleware(summarizer, "skill", 3)
	wrapped, err := mw.WrapModel(ctx, inner, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Three consecutive failed recoveries trip the breaker.
	for i := 0; i < 3; i++ {
		if _, err := wrapped.Generate(ctx, input); err == nil {
			t.Fatalf("failing Generate #%d unexpectedly succeeded", i+1)
		}
	}
	if sumCalls != 3 {
		t.Fatalf("summarizer calls=%d after 3 failing requests, want 3", sumCalls)
	}
	// Once tripped, an immediate fourth 413 must not attempt compaction.
	if _, err := wrapped.Generate(ctx, input); err == nil {
		t.Fatal("fourth failing Generate unexpectedly succeeded")
	}
	if sumCalls != 3 {
		t.Fatalf("tripped breaker still compacted: summarizer calls=%d, want 3", sumCalls)
	}

	// A normal successful call re-arms the breaker.
	mode = "success"
	msg, err := wrapped.Generate(ctx, input)
	if err != nil || msg == nil || msg.Content != "normal success" {
		t.Fatalf("normal success msg=%+v err=%v", msg, err)
	}

	// A later 413 must again be recoverable via compaction.
	mode = "recover"
	msg, err = wrapped.Generate(ctx, input)
	if err != nil {
		t.Fatalf("recovery after re-arm failed: %v", err)
	}
	if msg == nil || msg.Content != "recovered" {
		t.Fatalf("recovery msg=%+v, want recovered", msg)
	}
	if sumCalls != 4 {
		t.Fatalf("summarizer calls=%d after re-armed recovery, want 4", sumCalls)
	}
	if retryAttempt != 2 {
		t.Fatalf("inner retry attempts=%d, want 2 (initial 413 + recovered retry)", retryAttempt)
	}
}
