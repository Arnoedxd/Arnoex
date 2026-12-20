package middleware

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	einotools "github.com/Arnoedxd/Arnoex/internal/einoruntime/tools"
	"github.com/cloudwego/eino/adk"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// ToolJournalRecorder receives durable before/after records for tool calls. The
// DB adapter lives in the db package; runner only depends on this interface.
type ToolJournalRecorder interface {
	// ToolCallStarted is called immediately before the real tool executes and
	// returns a row id used to finalize the entry (0 = journaling unavailable).
	ToolCallStarted(ctx context.Context, callID, toolName, args string) int64
	// ToolCallFinished is called once the tool returns, fails, is interrupted or
	// panics. status is completed|failed|interrupted.
	ToolCallFinished(ctx context.Context, id int64, status, output string, isErr bool)
}

// ToolJournalMiddleware records every actually-executed tool call in a durable
// journal. It is placed inside GuardInterruptMiddleware so denied/approval-pending
// calls are not recorded as started.
type ToolJournalMiddleware struct {
	*adk.BaseChatModelAgentMiddleware
	rec ToolJournalRecorder
	seq atomic.Uint64
}

// NewToolJournalMiddleware constructs the journal middleware.
func NewToolJournalMiddleware(rec ToolJournalRecorder) *ToolJournalMiddleware {
	return &ToolJournalMiddleware{
		BaseChatModelAgentMiddleware: &adk.BaseChatModelAgentMiddleware{},
		rec:                          rec,
	}
}

func (m *ToolJournalMiddleware) callMeta(tCtx *adk.ToolContext) (toolName, callID string) {
	if tCtx != nil {
		toolName = tCtx.Name
		callID = tCtx.CallID
	}
	if strings.TrimSpace(toolName) == "" {
		toolName = "unknown"
	}
	if strings.TrimSpace(callID) == "" {
		callID = fmt.Sprintf("local-%d", m.seq.Add(1))
	}
	return toolName, callID
}

func journalStatusForError(err error) string {
	if err == nil {
		return "completed"
	}
	if _, ok := compose.IsInterruptRerunError(err); ok {
		return "interrupted"
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "interrupt") {
		return "interrupted"
	}
	return "failed"
}

func (m *ToolJournalMiddleware) WrapInvokableToolCall(
	_ context.Context,
	endpoint adk.InvokableToolCallEndpoint,
	tCtx *adk.ToolContext,
) (adk.InvokableToolCallEndpoint, error) {
	if m == nil || m.rec == nil {
		return endpoint, nil
	}
	toolName, callID := m.callMeta(tCtx)
	return func(ctx context.Context, args string, opts ...einotool.Option) (out string, err error) {
		id := m.rec.ToolCallStarted(ctx, callID, toolName, args)
		defer func() {
			if r := recover(); r != nil {
				m.rec.ToolCallFinished(ctx, id, "failed", fmt.Sprintf("panic: %v", r), true)
				panic(r)
			}
			status := "completed"
			isErr := false
			if err != nil {
				status = journalStatusForError(err)
				isErr = true
			} else if einotools.IsErrorOutput(out) {
				isErr = true
			}
			m.rec.ToolCallFinished(ctx, id, status, out, isErr)
		}()
		return endpoint(ctx, args, opts...)
	}, nil
}

func (m *ToolJournalMiddleware) WrapEnhancedInvokableToolCall(
	_ context.Context,
	endpoint adk.EnhancedInvokableToolCallEndpoint,
	tCtx *adk.ToolContext,
) (adk.EnhancedInvokableToolCallEndpoint, error) {
	if m == nil || m.rec == nil {
		return endpoint, nil
	}
	toolName, callID := m.callMeta(tCtx)
	return func(ctx context.Context, arg *schema.ToolArgument, opts ...einotool.Option) (res *schema.ToolResult, err error) {
		args := ""
		if arg != nil {
			args = arg.Text
		}
		id := m.rec.ToolCallStarted(ctx, callID, toolName, args)
		defer func() {
			if r := recover(); r != nil {
				m.rec.ToolCallFinished(ctx, id, "failed", fmt.Sprintf("panic: %v", r), true)
				panic(r)
			}
			textOut := einotools.ToolResultText(res)
			status := "completed"
			isErr := false
			if err != nil {
				status = journalStatusForError(err)
				isErr = true
			} else if einotools.IsErrorOutput(textOut) {
				isErr = true
			}
			m.rec.ToolCallFinished(ctx, id, status, textOut, isErr)
		}()
		return endpoint(ctx, arg, opts...)
	}, nil
}
