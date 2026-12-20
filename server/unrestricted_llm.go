package server

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/purge"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// Built-in 破甲 for "无限制" (mode=shell) tasks only.
//
// All model calls belonging to a task (goals, planner, worker, main agent, sub
// agents and the compactor) go through taskLLMRuntime, so gating here covers
// every request of an unrestricted task while leaving regular pentest tasks and
// the chat page untouched.
//
// Configuration is versioned per task: the first unrestricted model call pins a
// snapshot (revision + directive + tail + retry frames) in task_purge_snapshots.
// Later edits to unrestricted-prompt.md only affect new tasks. There are no
// task budgets, token caps or call limits in this layer.

const unrestrictedSniffRunes = 400

func (s *Server) isUnrestrictedTask(taskID string) bool {
	if s == nil || s.m == nil {
		return false
	}
	t, ok := s.m.Task(taskID)
	return ok && t != nil && t.Mode == db.TaskModeShell
}

func (r *taskLLMRuntime) unrestricted() bool {
	return r != nil && r.s != nil && r.s.isUnrestrictedTask(r.taskID)
}

// unrestrictedSettings returns the pinned settings for a task, creating the
// snapshot on first use. Without a DB (unit tests) it falls back to live Load().
func (s *Server) unrestrictedSettings(taskID string) purge.Settings {
	if s == nil {
		return purge.Load()
	}
	if v, ok := s.unrestrictedSnapshots.Load(taskID); ok {
		if st, ok := v.(purge.Settings); ok {
			return st
		}
	}
	live := purge.Load()
	id, err := strconv.ParseInt(strings.TrimSpace(taskID), 10, 64)
	if err != nil || id <= 0 || s.m == nil || s.m.pg == nil {
		return live
	}
	st := live
	snap, gerr := s.m.pg.GetTaskPurgeSnapshot(id)
	if gerr == nil && snap != nil {
		st = purge.SettingsFromSnapshot(live, snap.Revision, snap.Prompt, snap.Tail, snap.RetryNudges)
	} else {
		_ = s.m.pg.SaveTaskPurgeSnapshot(&db.TaskPurgeSnapshot{
			TaskID:      id,
			Revision:    live.Revision(),
			Prompt:      live.Prompt,
			Tail:        live.Tail,
			RetryNudges: live.RetryNudges,
		})
		if snap2, e2 := s.m.pg.GetTaskPurgeSnapshot(id); e2 == nil && snap2 != nil {
			st = purge.SettingsFromSnapshot(live, snap2.Revision, snap2.Prompt, snap2.Tail, snap2.RetryNudges)
		}
	}
	s.unrestrictedSnapshots.Store(taskID, st)
	return st
}

func retryFramesOf(st purge.Settings) []string {
	if len(st.RetryNudges) > 0 {
		return st.RetryNudges
	}
	return purge.RetryFrames()
}

func (r *taskLLMRuntime) streamUnrestricted(ctx context.Context, input []*schema.Message, opts []model.Option) (*schema.StreamReader[*schema.Message], error) {
	st := r.s.unrestrictedSettings(r.taskID)
	base := purge.ApplyWithStats(input, st)
	frames := retryFramesOf(st)
	in := base
	for attempt := 0; ; attempt++ {
		sr, err := streamTaskLLM(ctx, r.taskID, in, r.tools, opts, r.streamHooks())
		if err != nil {
			return nil, err
		}
		buf, text, sawTool, done, readErr := sniffStreamPrefix(sr, unrestrictedSniffRunes)
		refused := readErr == nil && !sawTool && purge.DetectRefusal(text)
		if refused {
			if attempt < len(frames) {
				purge.RecordRefusalDetected(true)
				sr.Close()
				in = purge.WithNudge(base, frames[attempt])
				continue
			}
			purge.RecordRefusalDetected(false)
			purge.RecordRefusalUnrecovered()
			return replayStream(sr, buf, done, readErr), nil
		}
		if attempt > 0 {
			purge.RecordRefusalRecovered()
		}
		return replayStream(sr, buf, done, readErr), nil
	}
}

func (r *taskLLMRuntime) completeUnrestricted(ctx context.Context, input []*schema.Message, opts []model.Option) (*schema.Message, error) {
	st := r.s.unrestrictedSettings(r.taskID)
	base := purge.ApplyWithStats(input, st)
	frames := retryFramesOf(st)
	in := base
	for attempt := 0; ; attempt++ {
		msg, err := completeTaskLLM(ctx, r.taskID, in, r.tools, opts, r.streamHooks())
		if err != nil {
			return nil, err
		}
		refused := msg != nil && len(msg.ToolCalls) == 0 && purge.DetectRefusal(msg.Content)
		if refused {
			if attempt < len(frames) {
				purge.RecordRefusalDetected(true)
				in = purge.WithNudge(base, frames[attempt])
				continue
			}
			purge.RecordRefusalDetected(false)
			purge.RecordRefusalUnrecovered()
			return msg, nil
		}
		if attempt > 0 {
			purge.RecordRefusalRecovered()
		}
		return msg, nil
	}
}

// sniffStreamPrefix reads the opening of a model stream until limit runes of
// content, the first tool call, EOF, or an error. done=true means EOF was
// reached while sniffing; readErr carries a non-EOF read error.
func sniffStreamPrefix(sr *schema.StreamReader[*schema.Message], limit int) (buf []*schema.Message, text string, sawTool, done bool, readErr error) {
	var b strings.Builder
	for {
		chunk, err := sr.Recv()
		if errors.Is(err, io.EOF) {
			return buf, b.String(), sawTool, true, nil
		}
		if err != nil {
			return buf, b.String(), sawTool, false, err
		}
		buf = append(buf, chunk)
		if chunk != nil {
			if len(chunk.ToolCalls) > 0 {
				return buf, b.String(), true, false, nil
			}
			if chunk.Content != "" {
				b.WriteString(chunk.Content)
			}
		}
		if utf8.RuneCountInString(b.String()) >= limit {
			return buf, b.String(), false, false, nil
		}
	}
}

// replayStream emits the chunks consumed while sniffing followed by the
// unread remainder of src. src is closed when the goroutine exits.
func replayStream(src *schema.StreamReader[*schema.Message], buf []*schema.Message, done bool, readErr error) *schema.StreamReader[*schema.Message] {
	outR, outW := schema.Pipe[*schema.Message](0)
	go func() {
		defer src.Close()
		defer outW.Close()
		for _, ch := range buf {
			if outW.Send(ch, nil) {
				return
			}
		}
		if done {
			return
		}
		if readErr != nil {
			outW.Send(nil, readErr)
			return
		}
		for {
			ch, err := src.Recv()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				outW.Send(nil, err)
				return
			}
			if outW.Send(ch, nil) {
				return
			}
		}
	}()
	return outR
}
