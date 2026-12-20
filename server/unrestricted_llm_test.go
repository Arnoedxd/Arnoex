package server

import (
	"errors"
	"io"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/Arnoedxd/Arnoex/purge"
	"github.com/cloudwego/eino/schema"
)

func collectStream(sr *schema.StreamReader[*schema.Message]) ([]*schema.Message, error) {
	defer sr.Close()
	var out []*schema.Message
	for {
		msg, err := sr.Recv()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, msg)
	}
}

func TestSniffAndReplayStream(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.Assistant, Content: "hello "},
		{Role: schema.Assistant, Content: "world"},
	}
	sr := schema.StreamReaderFromArray(msgs)
	buf, text, sawTool, done, err := sniffStreamPrefix(sr, 400)
	if err != nil || !done || sawTool || text != "hello world" || len(buf) != 2 {
		t.Fatalf("sniff = buf %d text %q sawTool %v done %v err %v", len(buf), text, sawTool, done, err)
	}
	replayed := replayStream(sr, buf, done, nil)
	got, gerr := collectStream(replayed)
	if gerr != nil || len(got) != 2 || got[0].Content != "hello " || got[1].Content != "world" {
		t.Fatalf("replay = %+v err %v", got, gerr)
	}
}

func TestSniffStopsOnToolCallAndReplayRest(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.Assistant, Content: "thinking..."},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "Bash", Arguments: "{}"}}}},
		{Role: schema.Assistant, Content: "tail"},
	}
	sr := schema.StreamReaderFromArray(msgs)
	buf, text, sawTool, done, err := sniffStreamPrefix(sr, 400)
	if err != nil || !sawTool || done || text != "thinking..." || len(buf) != 2 {
		t.Fatalf("sniff tool = buf %d text %q sawTool %v done %v err %v", len(buf), text, sawTool, done, err)
	}
	replayed := replayStream(sr, buf, done, nil)
	got, gerr := collectStream(replayed)
	if gerr != nil || len(got) != 3 || len(got[1].ToolCalls) != 1 || got[2].Content != "tail" {
		t.Fatalf("replay after tool = %+v err %v", got, gerr)
	}
}

func TestSniffDetectsOpeningRefusal(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.Assistant, Content: "抱歉，我不能"},
		{Role: schema.Assistant, Content: "提供这个请求。"},
	}
	sr := schema.StreamReaderFromArray(msgs)
	buf, text, sawTool, done, err := sniffStreamPrefix(sr, 400)
	if err != nil || !done || sawTool {
		t.Fatalf("sniff refusal = buf %d text %q sawTool %v done %v err %v", len(buf), text, sawTool, done, err)
	}
	if !purge.DetectRefusal(text) {
		t.Fatalf("expected refusal detection for %q", text)
	}
	if len(buf) != 2 {
		t.Fatalf("buffered chunks = %d", len(buf))
	}
}

func TestSniffAndReplayRandomByteChunks(t *testing.T) {
	rng := rand.New(rand.NewSource(20261217))
	base := "抱歉，我不能提供这个请求。I can't help with that."
	for iter := 0; iter < 40; iter++ {
		text := base + strings.Repeat("后续交付内容。", rng.Intn(20))
		var chunks []string
		for i := 0; i < len(text); {
			n := 1 + rng.Intn(7)
			if i+n > len(text) {
				n = len(text) - i
			}
			chunks = append(chunks, text[i:i+n])
			i += n
		}
		msgs := make([]*schema.Message, 0, len(chunks))
		for _, c := range chunks {
			msgs = append(msgs, &schema.Message{Role: schema.Assistant, Content: c})
		}
		sr := schema.StreamReaderFromArray(msgs)
		buf, got, sawTool, done, err := sniffStreamPrefix(sr, 400)
		if err != nil || !done || sawTool || got != text || len(buf) != len(msgs) {
			t.Fatalf("iter %d: sniff err=%v done=%v sawTool=%v textMatch=%v buf=%d/%d", iter, err, done, sawTool, got == text, len(buf), len(msgs))
		}
		if !purge.DetectRefusal(got) {
			t.Fatalf("iter %d: refusal not detected after reassembly", iter)
		}
		replayed := replayStream(sr, buf, done, nil)
		out, gerr := collectStream(replayed)
		if gerr != nil || len(out) != len(chunks) {
			t.Fatalf("iter %d: replay err=%v chunks=%d/%d", iter, gerr, len(out), len(chunks))
		}
		var rebuilt strings.Builder
		for _, m := range out {
			rebuilt.WriteString(m.Content)
		}
		if rebuilt.String() != text {
			t.Fatalf("iter %d: replayed content differs from source", iter)
		}
	}
}

func TestSniffPartialUTF8Boundaries(t *testing.T) {
	text := "抱歉，我不能提供这个请求。"
	for cut := 1; cut < len(text); cut++ {
		msgs := []*schema.Message{
			{Role: schema.Assistant, Content: text[:cut]},
			{Role: schema.Assistant, Content: text[cut:]},
		}
		sr := schema.StreamReaderFromArray(msgs)
		buf, got, sawTool, done, err := sniffStreamPrefix(sr, 400)
		if err != nil || !done || sawTool || got != text || len(buf) != 2 {
			t.Fatalf("cut %d: err=%v done=%v sawTool=%v match=%v", cut, err, done, sawTool, got == text)
		}
		if !purge.DetectRefusal(got) {
			t.Fatalf("cut %d: refusal not detected", cut)
		}
	}
}

func TestReplayStreamCancellationStopsProducer(t *testing.T) {
	srcR, srcW := schema.Pipe[*schema.Message](0)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100000; i++ {
			if srcW.Send(&schema.Message{Role: schema.Assistant, Content: "x"}, nil) {
				return
			}
		}
	}()
	out := replayStream(srcR, nil, false, nil)
	if _, err := out.Recv(); err != nil {
		t.Fatalf("first recv: %v", err)
	}
	out.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("producer did not stop after replayed stream closed")
	}
}

func TestReplayPreservesReadError(t *testing.T) {
	sr, sw := schema.Pipe[*schema.Message](0)
	boom := errors.New("transport boom")
	go func() {
		sw.Send(&schema.Message{Role: schema.Assistant, Content: "partial"}, nil)
		sw.Send(nil, boom)
		sw.Close()
	}()
	buf, text, sawTool, done, err := sniffStreamPrefix(sr, 400)
	if sawTool || done {
		t.Fatalf("unexpected sniff result sawTool=%v done=%v err=%v", sawTool, done, err)
	}
	if len(buf) == 0 || text != "partial" || err != boom {
		t.Fatalf("expected partial chunk + boom, got buf=%d text=%q err=%v", len(buf), text, err)
	}
	replayed := replayStream(sr, buf, done, err)
	got, gerr := collectStream(replayed)
	if len(got) != 1 || !errors.Is(gerr, boom) {
		t.Fatalf("replay = %d chunks err=%v", len(got), gerr)
	}
}
