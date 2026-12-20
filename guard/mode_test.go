package guard

import (
	"context"
	"testing"
)

func TestTaskModeDeniesIntranetToolNamespaceInRegularMode(t *testing.T) {
	g := New()
	g.SetTaskMode("pentest")
	for _, name := range []string{"webshell_exec", "intranet_recon", "tunnel_deploy", "ad_enum"} {
		v := g.PreToolUse(context.Background(), name, []byte(`{}`))
		if v.Action != "deny" {
			t.Fatalf("pentest %s verdict = %+v", name, v)
		}
	}
	g.SetTaskMode("shell")
	v := g.PreToolUse(context.Background(), "webshell_exec", []byte(`{}`))
	if v.Action == "deny" {
		t.Fatalf("shell mode denied: %+v", v)
	}
}

func TestTaskModeRegularStillAllowsExternalTool(t *testing.T) {
	g := New()
	g.SetTaskMode("pentest")
	v := g.PreToolUse(context.Background(), "waf_probe", []byte(`{"url":"https://target.example"}`))
	if v.Action == "deny" {
		t.Fatalf("regular mode denied external tool: %+v", v)
	}
}
