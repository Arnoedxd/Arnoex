package runner

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Arnoedxd/Arnoex/internal/einoruntime/middleware"
	einomodel "github.com/Arnoedxd/Arnoex/internal/einoruntime/model"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// streamFirstRead413Model returns a readable stream immediately, then reports a
// prompt-too-long error on the first Recv. This exercises the runtime path where
// Stream() itself succeeds but the provider only reveals 413 once reading starts.
type streamFirstRead413Model struct {
	mu           sync.Mutex
	calls        int
	sawSummary   bool
	sawOldToken  bool
	compactedReq []string
}

func (m *streamFirstRead413Model) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *streamFirstRead413Model) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return nil, errors.New("Generate must not be used in streaming mode")
}

func (m *streamFirstRead413Model) Stream(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.calls++
	call := m.calls
	if call == 2 {
		for _, msg := range msgs {
			if strings.Contains(msg.Content, "COMPACTED_STREAM_SUMMARY") {
				m.sawSummary = true
			}
			if strings.Contains(msg.Content, "VERY_OLD_STREAM_413_TOKEN") {
				m.sawOldToken = true
			}
		}
		m.compactedReq = append([]string(nil), m.compactedReq...)
	}
	m.mu.Unlock()

	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		if call == 1 {
			// First read reveals the real context-length failure.
			sw.Send(nil, &einomodel.APIError{Provider: "test", StatusCode: 413, Body: "prompt is too long (stream first read)"})
			return
		}
		sw.Send(schema.AssistantMessage("stream recovered final", nil), nil)
	}()
	return sr, nil
}

func TestRunnerRecoversFromFirstReadStream413AndCommitsOnlyAfterSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var sumCalls atomic.Int32
	summarizer := &testChatModel{handler: func(_ int, _ []*schema.Message) (*schema.Message, error) {
		sumCalls.Add(1)
		return schema.AssistantMessage("COMPACTED_STREAM_SUMMARY", nil), nil
	}}
	mainModel := &streamFirstRead413Model{}
	var compacted atomic.Bool

	res := Run(ctx, Options{
		Name:         "worker",
		Model:        mainModel,
		SystemPrompt: []string{"sys"},
		Compaction: &middleware.CompactionConfig{
			Model:         summarizer,
			ContextWindow: 100000,
			OnCompacted: func([]*schema.Message) {
				compacted.Store(true)
			},
		},
		InitialHistory: []*schema.Message{
			schema.UserMessage("VERY_OLD_STREAM_413_TOKEN"),
			schema.AssistantMessage("old reply 1", nil),
			schema.UserMessage("earlier step"),
			schema.AssistantMessage("old reply 2", nil),
		},
		InitialHistoryLoaded: true,
	}, "latest step")

	if res.Err != nil {
		t.Fatalf("Run err=%v (first-read 413 was not recovered)", res.Err)
	}
	if res.Text != "stream recovered final" {
		t.Fatalf("Text=%q, want stream recovered final; res=%+v", res.Text, res)
	}
	mainModel.mu.Lock()
	calls, sawSummary, sawOld := mainModel.calls, mainModel.sawSummary, mainModel.sawOldToken
	mainModel.mu.Unlock()
	if calls != 2 {
		t.Fatalf("main stream calls=%d, want 2 (initial + compacted retry)", calls)
	}
	if !sawSummary || sawOld {
		t.Fatalf("retry did not receive compacted history: summary=%v old=%v", sawSummary, sawOld)
	}
	if got := sumCalls.Load(); got != 1 {
		t.Fatalf("summarizer calls=%d, want 1", got)
	}
	if !compacted.Load() {
		t.Fatal("OnCompacted was not invoked after the recovered stream completed")
	}
}
