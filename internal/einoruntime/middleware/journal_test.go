package middleware

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/cloudwego/eino/adk"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type fakeToolJournal struct {
	mu      sync.Mutex
	events  []string
	outputs []string
	isErrs  []bool
}

func (f *fakeToolJournal) ToolCallStarted(_ context.Context, callID, toolName, args string) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, "start:"+callID+":"+toolName)
	return 1
}

func (f *fakeToolJournal) ToolCallFinished(_ context.Context, id int64, status, output string, isErr bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, "finish:"+status)
	f.outputs = append(f.outputs, output)
	f.isErrs = append(f.isErrs, isErr)
}

func TestToolJournalInvokableLifecycle(t *testing.T) {
	fj := &fakeToolJournal{}
	mw := NewToolJournalMiddleware(fj)
	ep := func(ctx context.Context, args string, opts ...einotool.Option) (string, error) {
		fj.mu.Lock()
		fj.events = append(fj.events, "exec:"+args)
		fj.mu.Unlock()
		return "ok:" + args, nil
	}
	wrapped, err := mw.WrapInvokableToolCall(context.Background(), ep, &adk.ToolContext{Name: "Bash", CallID: "call-1"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := wrapped(context.Background(), `{"command":"whoami"}`)
	if err != nil || out != `ok:{"command":"whoami"}` {
		t.Fatalf("out=%q err=%v", out, err)
	}
	want := []string{`start:call-1:Bash`, `exec:{"command":"whoami"}`, "finish:completed"}
	if strings.Join(fj.events, "|") != strings.Join(want, "|") {
		t.Fatalf("events=%v want=%v", fj.events, want)
	}
	if len(fj.isErrs) != 1 || fj.isErrs[0] || fj.outputs[0] != out {
		t.Fatalf("finish record output=%q isErr=%v", fj.outputs[0], fj.isErrs[0])
	}

	// Error-flagged string output marks isErr without failing the Go error path.
	fj2 := &fakeToolJournal{}
	mw2 := NewToolJournalMiddleware(fj2)
	epErrOutput := func(ctx context.Context, args string, opts ...einotool.Option) (string, error) {
		return "Error: target refused", nil
	}
	wrapped2, _ := mw2.WrapInvokableToolCall(context.Background(), epErrOutput, &adk.ToolContext{Name: "Bash", CallID: "call-2"})
	if _, err := wrapped2(context.Background(), "{}"); err != nil {
		t.Fatal(err)
	}
	if len(fj2.isErrs) != 1 || !fj2.isErrs[0] || fj2.events[len(fj2.events)-1] != "finish:completed" {
		t.Fatalf("error-output journal = events %v isErr %v", fj2.events, fj2.isErrs)
	}

	// Hard error marks failed.
	fj3 := &fakeToolJournal{}
	mw3 := NewToolJournalMiddleware(fj3)
	epHardErr := func(ctx context.Context, args string, opts ...einotool.Option) (string, error) {
		return "", errors.New("transport down")
	}
	wrapped3, _ := mw3.WrapInvokableToolCall(context.Background(), epHardErr, &adk.ToolContext{Name: "Bash", CallID: "call-3"})
	if _, err := wrapped3(context.Background(), "{}"); err == nil {
		t.Fatal("expected error")
	}
	if len(fj3.isErrs) != 1 || !fj3.isErrs[0] || fj3.events[len(fj3.events)-1] != "finish:failed" {
		t.Fatalf("hard-error journal = events %v isErr %v", fj3.events, fj3.isErrs)
	}
}

func TestToolJournalEnhancedAndFallbackCallID(t *testing.T) {
	fj := &fakeToolJournal{}
	mw := NewToolJournalMiddleware(fj)
	ep := func(ctx context.Context, arg *schema.ToolArgument, opts ...einotool.Option) (*schema.ToolResult, error) {
		return &schema.ToolResult{Parts: []schema.ToolOutputPart{{Type: schema.ToolPartTypeText, Text: "enhanced-ok"}}}, nil
	}
	wrapped, err := mw.WrapEnhancedInvokableToolCall(context.Background(), ep, &adk.ToolContext{Name: "WebFetch"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := wrapped(context.Background(), &schema.ToolArgument{Text: `{"url":"http://203.0.113.10"}`})
	if err != nil || res == nil {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if len(fj.events) != 2 || !strings.HasPrefix(fj.events[0], "start:local-1:WebFetch") || fj.events[1] != "finish:completed" {
		t.Fatalf("enhanced events = %v", fj.events)
	}
	if len(fj.outputs) != 1 || fj.outputs[0] != "enhanced-ok" || fj.isErrs[0] {
		t.Fatalf("enhanced finish = %v %v", fj.outputs, fj.isErrs)
	}
}
