package middleware

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	einomodel "github.com/Arnoedxd/Arnoex/internal/einoruntime/model"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type reactiveStreamStub struct {
	*fakeModel
	stream func([]*schema.Message) (*schema.StreamReader[*schema.Message], error)
}

func (s reactiveStreamStub) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return s.stream(in)
}

func reactiveRecv(t *testing.T, sr *schema.StreamReader[*schema.Message], want *schema.Message, cause error) error {
	t.Helper()
	type result struct {
		msg *schema.Message
		err error
	}
	done := make(chan result, 1)
	go func() {
		msg, err := sr.Recv()
		done <- result{msg, err}
	}()
	select {
	case got := <-done:
		if got.msg != want || !errors.Is(got.err, cause) {
			t.Fatalf("Recv = (%v, %v), want (%v, %v)", got.msg, got.err, want, cause)
		}
		return got.err
	case <-time.After(2 * time.Second):
		t.Fatal("Recv blocked")
		return nil
	}
}

func TestReactive413Stream(t *testing.T) {
	large := &einomodel.APIError{Provider: "test", StatusCode: 413, Body: "prompt is too long"}
	other := errors.New("stream failed")
	first := &schema.Message{Role: schema.Assistant, ReasoningContent: "think"}
	last := schema.AssistantMessage("answer", nil)
	input := []*schema.Message{schema.SystemMessage("sys"), schema.UserMessage("old"), schema.AssistantMessage("reply", nil), schema.UserMessage("latest")}
	for _, tc := range []struct {
		name                                                                              string
		sync413, partial, retryPartial, invalid, sumErr, retryOpenErr, earlyClose, cancel bool
		initial, retryErr, wantErr                                                        error
		calls, summaries, failures                                                        int
	}{
		{name: "sync recovery", sync413: true, calls: 2, summaries: 1},
		{name: "first recv recovery", initial: large, calls: 2, summaries: 1},
		{name: "invalid summary", initial: large, invalid: true, wantErr: large, calls: 1, summaries: 1, failures: 2},
		{name: "summary error", initial: large, sumErr: true, wantErr: large, calls: 1, summaries: 1, failures: 2},
		{name: "sync summary error", sync413: true, sumErr: true, wantErr: large, calls: 1, summaries: 1, failures: 2},
		{name: "partial 413", partial: true, initial: large, wantErr: large, calls: 1, failures: 1},
		{name: "other error", initial: other, wantErr: other, calls: 1, failures: 1},
		{name: "second 413", initial: large, retryErr: large, wantErr: large, calls: 2, summaries: 1, failures: 2},
		{name: "retry open error", initial: large, retryOpenErr: true, wantErr: other, calls: 2, summaries: 1, failures: 2},
		{name: "retry partial error", sync413: true, retryPartial: true, retryErr: other, wantErr: other, calls: 2, summaries: 1, failures: 2},
		{name: "early close", initial: large, earlyClose: true, calls: 2, summaries: 1, failures: 1},
		{name: "cancel before EOF", initial: large, cancel: true, wantErr: context.Canceled, calls: 2, summaries: 1, failures: 1},
		{name: "normal rearms breaker", calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			sum := &fakeModel{handler: func(int, []*schema.Message, []*schema.ToolInfo, []model.Option) (*schema.Message, error) {
				if tc.invalid {
					return schema.AssistantMessage(" \t", nil), nil
				}
				if tc.sumErr {
					return nil, other
				}
				return schema.AssistantMessage("summary", nil), nil
			}}
			mw := NewReactive413Middleware(sum, "skill", 2)
			mw.recordFailure()
			if tc.initial == nil && !tc.sync413 {
				mw.recordFailure()
			}
			var commits atomic.Int32
			mw.onCompacted = func([]*schema.Message) { commits.Add(1) }
			check := func(failures int, snapshot bool) {
				t.Helper()
				mw.mu.Lock()
				defer mw.mu.Unlock()
				if mw.failures != failures || mw.tripped != (failures >= 2) || (len(mw.pendingCompacted) > 0) != snapshot || (commits.Load() == 1) != snapshot || commits.Load() > 1 {
					t.Fatalf("failures=%d tripped=%v pending=%d commits=%d", mw.failures, mw.tripped, len(mw.pendingCompacted), commits.Load())
				}
			}
			calls := 0
			var writers []*schema.StreamWriter[*schema.Message]
			inner := reactiveStreamStub{stream: func(in []*schema.Message) (*schema.StreamReader[*schema.Message], error) {
				calls++
				if calls == 1 && tc.sync413 {
					return nil, large
				}
				if calls > 2 {
					return nil, other
				}
				terminal, partial := tc.initial, tc.partial
				if calls == 2 {
					if len(in) != 4 || in[0] != input[0] || !strings.Contains(in[1].Content, "summary") || in[3] != input[3] {
						return nil, errors.New("wrong compacted input")
					}
					if tc.retryOpenErr {
						return nil, other
					}
					terminal, partial = tc.retryErr, tc.retryPartial
				}
				r, w := schema.Pipe[*schema.Message](2)
				if partial || terminal == nil {
					w.Send(first, nil)
				}
				if terminal != nil {
					w.Send(nil, terminal)
					writers = append(writers, w)
				} else {
					w.Send(last, nil)
					if tc.earlyClose {
						writers = append(writers, w)
					} else {
						w.Close()
					}
				}
				return r, nil
			}}
			wrapped, err := mw.WrapModel(ctx, inner, nil)
			if err != nil {
				t.Fatal(err)
			}
			sr, err := wrapped.Stream(ctx, input)
			if tc.sync413 && tc.sumErr {
				if sr != nil || !errors.Is(err, large) || !strings.Contains(err.Error(), other.Error()) {
					t.Fatalf("sync error = %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				before := 1
				if tc.initial == nil && !tc.sync413 {
					before = 2
				}
				check(before, false)
				if tc.partial || tc.retryPartial || tc.wantErr == nil || tc.cancel {
					reactiveRecv(t, sr, first, nil)
					check(before, false)
				}
				if !tc.earlyClose {
					if tc.wantErr == nil || tc.cancel {
						reactiveRecv(t, sr, last, nil)
						check(before, false)
					}
					if tc.cancel {
						cancel()
					}
					if tc.wantErr != nil {
						err = reactiveRecv(t, sr, nil, tc.wantErr)
						if (tc.invalid || tc.sumErr) && !strings.Contains(err.Error(), "emergency compaction") {
							t.Fatalf("missing summary failure: %v", err)
						}
					} else {
						reactiveRecv(t, sr, nil, io.EOF)
					}
				}
				sr.Close()
			}
			for _, w := range writers {
				closed := make(chan bool, 1)
				go func(w *schema.StreamWriter[*schema.Message]) {
					defer w.Close()
					// Fill any free slots, then Send must observe reader closure.
					closed <- w.Send(nil, nil) || w.Send(nil, nil) || w.Send(nil, nil)
				}(w)
				select {
				case ok := <-closed:
					if !ok {
						t.Fatal("source still consumed")
					}
				case <-time.After(2 * time.Second):
					t.Fatal("source not closed")
				}
			}
			check(tc.failures, tc.failures == 0 && tc.calls == 2)
			if calls != tc.calls || sum.calls != tc.summaries {
				t.Fatalf("opens=%d summaries=%d", calls, sum.calls)
			}
		})
	}
}

func TestReactive413StreamConcurrent(t *testing.T) {
	m := &fakeModel{handler: func(int, []*schema.Message, []*schema.ToolInfo, []model.Option) (*schema.Message, error) {
		return schema.AssistantMessage("ok", nil), nil
	}}
	mw := NewReactive413Middleware(m, "skill", 2)
	wrapped, err := mw.WrapModel(context.Background(), m, nil)
	if err != nil {
		t.Fatal(err)
	}
	const n = 16
	done := make(chan bool, n)
	for i := 0; i < n; i++ {
		go func() {
			sr, err := wrapped.Stream(context.Background(), nil)
			if err != nil {
				done <- false
				return
			}
			defer sr.Close()
			msg, err := sr.Recv()
			_, end := sr.Recv()
			done <- err == nil && msg != nil && msg.Content == "ok" && end == io.EOF
		}()
	}
	timeout := time.After(3 * time.Second)
	for i := 0; i < n; i++ {
		select {
		case ok := <-done:
			if !ok {
				t.Fatal("bad concurrent result")
			}
		case <-timeout:
			t.Fatal("concurrent streams blocked")
		}
	}
}
