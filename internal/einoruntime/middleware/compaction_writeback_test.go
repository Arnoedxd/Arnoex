package middleware

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
)

func messageDigest(msgs []*schema.Message) []string {
	out := make([]string, 0, len(msgs))
	for _, msg := range msgs {
		if msg == nil {
			out = append(out, "<nil>")
			continue
		}
		out = append(out, string(msg.Role)+":"+msg.Content)
	}
	return out
}

func TestReactive413WritebackRequiresIntactBasePrefix(t *testing.T) {
	ctx := context.Background()
	orig := []*schema.Message{
		schema.SystemMessage("sys"),
		schema.UserMessage("u1"),
		schema.AssistantMessage("a1", nil),
	}
	compacted := []*schema.Message{schema.UserMessage("summary")}
	newMW := func() *Reactive413Middleware {
		mw := NewReactive413Middleware(nil, "", 3)
		mw.recordCompacted(orig, compacted)
		return mw
	}

	t.Run("normal writeback keeps tail", func(t *testing.T) {
		mw := newMW()
		// Rebuild messages with fresh values to verify content-based matching.
		state := &adk.ChatModelAgentState{Messages: []*schema.Message{
			schema.SystemMessage("sys"),
			schema.UserMessage("u1"),
			schema.AssistantMessage("a1", nil),
			schema.UserMessage("new"),
		}}
		_, got, err := mw.BeforeModelRewriteState(ctx, state, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"system:sys", "user:summary", "user:new"}
		if strings.Join(messageDigest(got.Messages), "|") != strings.Join(want, "|") {
			t.Fatalf("messages=%v want=%v", messageDigest(got.Messages), want)
		}
	})

	t.Run("shorter current history is not overwritten", func(t *testing.T) {
		mw := newMW()
		state := &adk.ChatModelAgentState{Messages: []*schema.Message{
			schema.SystemMessage("sys"),
			schema.UserMessage("u1"),
		}}
		before := messageDigest(state.Messages)
		_, got, err := mw.BeforeModelRewriteState(ctx, state, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(messageDigest(got.Messages), "|") != strings.Join(before, "|") || len(got.Messages) != 2 {
			t.Fatalf("short history changed: before=%v after=%v", before, messageDigest(got.Messages))
		}
		// The stale snapshot must not stay armed for a later state.
		_, again, _ := mw.BeforeModelRewriteState(ctx, state, nil)
		if len(again.Messages) != 2 {
			t.Fatalf("stale compaction applied on second pass: %v", messageDigest(again.Messages))
		}
	})

	t.Run("changed prefix is not overwritten", func(t *testing.T) {
		mw := newMW()
		state := &adk.ChatModelAgentState{Messages: []*schema.Message{
			schema.SystemMessage("sys"),
			schema.UserMessage("u1-changed"),
			schema.AssistantMessage("a1", nil),
			schema.UserMessage("new"),
		}}
		before := messageDigest(state.Messages)
		_, got, err := mw.BeforeModelRewriteState(ctx, state, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(messageDigest(got.Messages), "|") != strings.Join(before, "|") {
			t.Fatalf("changed history overwritten: before=%v after=%v", before, messageDigest(got.Messages))
		}
	})

	t.Run("same length but changed prefix is not overwritten", func(t *testing.T) {
		mw := newMW()
		state := &adk.ChatModelAgentState{Messages: []*schema.Message{
			schema.SystemMessage("sys"),
			schema.UserMessage("u1"),
			schema.AssistantMessage("a1-changed", nil),
		}}
		before := messageDigest(state.Messages)
		_, got, err := mw.BeforeModelRewriteState(ctx, state, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(messageDigest(got.Messages), "|") != strings.Join(before, "|") {
			t.Fatalf("changed same-length history overwritten: before=%v after=%v", before, messageDigest(got.Messages))
		}
	})
}
