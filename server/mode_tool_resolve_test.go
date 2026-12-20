package server

import (
	"context"
	"strconv"
	"testing"

	"github.com/Arnoedxd/Arnoex/agent"
	"github.com/Arnoedxd/Arnoex/db"
	einotools "github.com/Arnoedxd/Arnoex/internal/einoruntime/tools"
	einotool "github.com/cloudwego/eino/components/tool"
)

func TestToolResolveDropsIntranetNamesForRegularTasks(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	regular, err := m.CreateTaskWithOptions("regular resolve", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatalf("create regular task: %v", err)
	}
	labTask, err := m.CreateTaskWithOptions("lab resolve", "goal", db.TaskCreateOptions{Mode: "unrestricted"})
	if err != nil {
		t.Fatalf("create lab task: %v", err)
	}
	regularID, _ := strconv.ParseInt(regular.ID, 10, 64)
	labID, _ := strconv.ParseInt(labTask.ID, 10, 64)

	fixture := einotools.NewFuncTool("webshell_dummy", "test fixture", map[string]any{"type": "object"}, true, true,
		func(context.Context, string) (string, error) { return "ok", nil })

	resolve := seedToolsAndResolver(m.pg, nil)
	base := []einotool.BaseTool{fixture}
	regularOut := names(resolve(agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: regularID}), "worker", base))
	if _, exists := regularOut["webshell_dummy"]; exists {
		t.Fatal("regular task must not keep webshell_* tool after ToolResolve")
	}
	labOut := names(resolve(agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: labID}), "worker", base))
	if _, exists := labOut["webshell_dummy"]; !exists {
		t.Fatal("unrestricted task must keep webshell_* tool after ToolResolve")
	}
}
