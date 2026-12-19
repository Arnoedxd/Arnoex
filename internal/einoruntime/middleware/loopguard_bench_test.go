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

const loopGuardBenchPayloadBytes = 64 << 10

func loopGuardBenchArgs() []string {
	args := make([]string, 1024)
	for i := range args {
		args[i] = fmt.Sprintf(`{"step":%d}`, i)
	}
	return args
}

func BenchmarkLoopGuardInvokableText(b *testing.B) {
	ctx := context.Background()
	payload := strings.Repeat("x", loopGuardBenchPayloadBytes)
	args := loopGuardBenchArgs()
	endpoint := func(context.Context, string, ...einotool.Option) (string, error) {
		return payload, nil
	}
	wrapped, err := NewLoopGuardMiddleware().WrapInvokableToolCall(ctx, endpoint, &adk.ToolContext{Name: "Bash"})
	if err != nil {
		b.Fatal(err)
	}
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, _ = endpoint(ctx, args[i%len(args)])
		}
	})
	b.Run("guarded", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, _ = wrapped(ctx, args[i%len(args)])
		}
	})
}

func BenchmarkLoopGuardEnhancedResult(b *testing.B) {
	ctx := context.Background()
	payload := strings.Repeat("y", loopGuardBenchPayloadBytes)
	res := &schema.ToolResult{Parts: []schema.ToolOutputPart{
		{Type: schema.ToolPartTypeText, Text: payload},
		{Type: schema.ToolPartTypeImage},
	}}
	args := loopGuardBenchArgs()
	toolArgs := make([]*schema.ToolArgument, len(args))
	for i := range args {
		toolArgs[i] = &schema.ToolArgument{Text: args[i]}
	}
	endpoint := func(context.Context, *schema.ToolArgument, ...einotool.Option) (*schema.ToolResult, error) {
		return res, nil
	}
	wrapped, err := NewLoopGuardMiddleware().WrapEnhancedInvokableToolCall(ctx, endpoint, &adk.ToolContext{Name: "mcp__bench__result"})
	if err != nil {
		b.Fatal(err)
	}
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, _ = endpoint(ctx, toolArgs[i%len(toolArgs)])
		}
	})
	b.Run("guarded", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, _ = wrapped(ctx, toolArgs[i%len(toolArgs)])
		}
	})
}
