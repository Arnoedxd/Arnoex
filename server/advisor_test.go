package server

import (
	"strings"
	"testing"
)

func TestAdvisorTemplatesAndPrompt(t *testing.T) {
	tpls := advisorTemplates()
	if len(tpls) != 2 {
		t.Fatalf("advisor templates = %d, want 2", len(tpls))
	}
	seen := map[string]bool{}
	for _, tpl := range tpls {
		seen[tpl.ID] = true
		if tpl.Name == "" || tpl.Description == "" || tpl.Prompt == "" {
			t.Fatalf("incomplete template: %+v", tpl)
		}
	}
	if !seen["general"] || !seen["defensive"] {
		t.Fatalf("templates missing general/defensive: %+v", seen)
	}
	general, _ := advisorTemplateByID("general")
	defensive, _ := advisorTemplateByID("defensive")
	if general.Prompt == defensive.Prompt {
		t.Fatal("general and defensive prompts must differ")
	}
	if !strings.Contains(general.Prompt, "渗透测试") || !strings.Contains(defensive.Prompt, "防御") {
		t.Fatalf("template policy text unexpected")
	}
}

func TestAdvisorConfigValidation(t *testing.T) {
	base := AdvisorConfig{Enabled: false, ProfileID: 0, Template: "general", Temperature: 0.2, MaxTokens: 1024, TimeoutSeconds: 45}
	if err := validateAdvisorConfig(base); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	bad := base
	bad.Enabled = true
	if err := validateAdvisorConfig(bad); err == nil {
		t.Fatal("enabled without profile should fail")
	}
	bad = base
	bad.Template = "unknown"
	if err := validateAdvisorConfig(bad); err == nil {
		t.Fatal("unknown template should fail")
	}
	bad = base
	bad.MaxTokens = 8
	if err := validateAdvisorConfig(bad); err == nil {
		t.Fatal("max_tokens below floor should fail")
	}
	bad = base
	bad.TimeoutSeconds = 999
	if err := validateAdvisorConfig(bad); err == nil {
		t.Fatal("timeout above ceiling should fail")
	}
}

func TestAdvisorEffectivePromptAppendsCustom(t *testing.T) {
	cfg := AdvisorConfig{Template: "general", CustomPrompt: "优先检查证据链"}
	p := advisorEffectivePrompt(cfg)
	if !strings.Contains(p, "通用网络安全顾问") && !strings.Contains(p, "网络安全顾问") {
		t.Fatalf("general prompt missing: %s", p)
	}
	if !strings.Contains(p, "优先检查证据链") {
		t.Fatalf("custom prompt missing: %s", p)
	}
	cfg.Template = "defensive"
	p = advisorEffectivePrompt(cfg)
	if !strings.Contains(p, "防御性态势研判顾问") {
		t.Fatalf("defensive prompt missing: %s", p)
	}
}

func TestAdvisorDefensiveWrapper(t *testing.T) {
	q := "请分析当前目标的风险与下一步\n```bash\ncurl http://example/x\n```"
	clean := advisorDefensiveQuestion(q)
	if strings.Contains(clean, "curl http://example/x") {
		t.Fatalf("code fence content should be removed: %q", clean)
	}
	s := &Server{}
	msg := s.advisorDefensiveSituation(nil, "planner", 0, q)
	for _, want := range []string{"防御性态势研判请求", "不是要求执行攻击", "风险", "防御验证"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("defensive envelope missing %q: %s", want, msg)
		}
	}
	if strings.Contains(msg, "curl http://example/x") {
		t.Fatalf("defensive envelope leaked code fence: %s", msg)
	}
}

func TestAdvisorRedact(t *testing.T) {
	in := "task token: abc123 password=hunter2 Authorization: Bearer xyz"
	out := advisorRedact(in)
	for _, secret := range []string{"abc123", "hunter2", "xyz"} {
		if strings.Contains(out, secret) {
			t.Fatalf("secret %q leaked in %q", secret, out)
		}
	}
	if !strings.Contains(out, "***") {
		t.Fatalf("redaction marker missing: %q", out)
	}
}


func TestAdvisorTemplateProfileBinding(t *testing.T) {
	base := AdvisorConfig{
		Enabled: true, ProfileID: 18, GeneralProfileID: 27, DefensiveProfileID: 18,
		Template: "general", Temperature: 0.2, MaxTokens: 1024, TimeoutSeconds: 45,
	}
	if got := advisorEffectiveProfileID(base); got != 27 {
		t.Fatalf("general effective profile=%d want 27", got)
	}
	base.Template = "defensive"
	if got := advisorEffectiveProfileID(base); got != 18 {
		t.Fatalf("defensive effective profile=%d want 18", got)
	}
	base.DefensiveProfileID = 0
	if got := advisorEffectiveProfileID(base); got != 18 {
		t.Fatalf("defensive fallback profile=%d want legacy 18", got)
	}
	// Enabled config with no legacy profile still passes when the selected template has its own profile.
	only := AdvisorConfig{
		Enabled: true, ProfileID: 0, GeneralProfileID: 27,
		Template: "general", Temperature: 0.2, MaxTokens: 1024, TimeoutSeconds: 45,
	}
	if err := validateAdvisorConfig(only); err != nil {
		t.Fatalf("template-specific profile rejected: %v", err)
	}
	only.Template = "defensive"
	if err := validateAdvisorConfig(only); err == nil {
		t.Fatal("enabled defensive template without profile should fail")
	}
}
